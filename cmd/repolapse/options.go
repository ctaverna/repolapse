package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/ctaverna/repolapse/internal/pathfilter"
	"github.com/ctaverna/repolapse/internal/replay"
	"github.com/ctaverna/repolapse/internal/scene"
	"github.com/ctaverna/repolapse/internal/source"
)

// The groups of the help of a command, in the order they are printed.
const (
	groupPart  = iota // which part of the history
	groupDrawn        // how it is drawn
	groupSaved        // how it is saved
	groupOther
	groupCount
)

var groupTitles = [groupCount]string{"Which part of the history", "How it is drawn", "How it is saved", "Other"}

// flagSet is the options of a command: a flag.FlagSet that also knows the
// group of each option, for the help.
type flagSet struct {
	*flag.FlagSet
	groups [groupCount][]string
	// applies are the options that do not work with every output of the command.
	applies []applyRule
}

// newFlagSet makes the options of the command called name, with the messages
// of the parser written to stderr. The usage is left to the command: the
// parser must print the mistake and nothing else.
func newFlagSet(name string, stderr io.Writer) *flagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {}
	return &flagSet{FlagSet: fs}
}

// in puts options in a group of the help, in the order given.
func (c *flagSet) in(group int, names ...string) {
	c.groups[group] = append(c.groups[group], names...)
}

// dateFlags adds --since and --until.
func dateFlags(c *flagSet) (since, until *string) {
	since = c.String("since", "", "first commit `date` to include"+dateFormats)
	until = c.String("until", "", "last commit `date` to include (see --since)")
	c.in(groupPart, "since", "until")
	return since, until
}

// dateFormats says what --since and --until take.
const dateFormats = "\nany date git log takes: 2012-03-29, 2012-03-29T18:00:00, 2012-03-29T18:00:00+02:00, \"2 years ago\"" +
	"\n(git gives a date alone the time of day it is now: add T00:00:00 for the start of the day)"

// filterFlags adds --only and --exclude. The function it returns, called
// after the flags are parsed, compiles them: nil when none was given.
func filterFlags(c *flagSet) func() (*pathfilter.Filter, error) {
	var only, exclude patternList
	c.Var(&only, "only", "keep only the files that match this `pattern`; can be given more than once"+
		"\nlike a line of .gitignore: vendor and *.pb.go match at any depth, src/gen from the root of the repository;"+
		"\n* ? [a-z] match inside a name, ** any number of folders, and a folder matches all that is in it")
	c.Var(&exclude, "exclude", "leave out the files that match this `pattern`, even those of --only; can be given more than once")
	c.in(groupPart, "only", "exclude")
	return func() (*pathfilter.Filter, error) { return pathfilter.Compile(only, exclude) }
}

// cloneFlag adds --clone-timeout.
func cloneFlag(c *flagSet) *time.Duration {
	d := c.Duration("clone-timeout", source.DefaultCloneTimeout, "longest `time` to clone a repository given as a URL (default "+source.DefaultCloneTimeout.String()+")")
	c.in(groupOther, "clone-timeout")
	return d
}

// paceFlags adds --pace and --duration. The function it returns, called after
// the flags are parsed, checks --pace and gives what was asked for. Whether a
// number of seconds is positive is for the caller to check, with its message.
func paceFlags(c *flagSet) func() (replay.Pacing, error) {
	d := durationValue{Seconds: replay.DefaultPacing.Duration, Auto: replay.DefaultPacing.AutoDuration}
	c.Var(&d, "duration", "length of the replay in `seconds`, or auto to take it from the history\n"+
		"(the picture held at the end is not counted; default "+d.String()+"; with auto a GIF is at most "+
		strconv.FormatFloat(gifFormat.autoSeconds, 'f', -1, 64)+" seconds long)")
	pace := c.String("pace", "", "how screen time is shared among the commits: commits (the same for each, with a bonus for long\n"+
		"silences), time (follows the dates, with a limit on silences) or auto (time when it gives a lively\n"+
		"picture, else commits) (default "+string(replay.DefaultPacing.Pace)+")")
	c.in(groupDrawn, "duration", "pace")
	return func() (replay.Pacing, error) {
		p, err := replay.ParsePace(*pace)
		if err != nil {
			return replay.Pacing{}, err
		}
		return replay.Pacing{Pace: p, Duration: d.Seconds, AutoDuration: d.Auto}, nil
	}
}

// lookFlags adds the options that choose how the replay is drawn. Their
// default is empty: the default of the style.
func lookFlags(c *flagSet) (style, scenery, hud, highlight *string) {
	style = c.String("style", "", "how to show the history: "+strings.Join(replay.Styles, ", ")+" (default skyline)")
	usage := "what to draw besides the data: all, none, or a list of the style's own (default all):"
	for _, s := range replay.Styles {
		usage += fmt.Sprintf("\n  %-8s %s", s, strings.Join(replay.SceneryNames(s), ", "))
	}
	scenery = c.String("scenery", "", usage)
	hud = c.String("hud", "", "which panels to draw, for every style: all, none, or a list of "+strings.Join(scene.PanelNames, ", ")+" (default all but summary)")
	highlight = c.String("highlight", "", "draw the author called `NAME` in their colour and the others in grey, for every style\n(whole name, any case, as in the history; has no visible effect with --color none)")
	c.in(groupDrawn, "style", "scenery", "hud", "highlight")
	return style, scenery, hud, highlight
}

// parseInterspersed parses flags that may come before, between or after the
// positional arguments, as in `repolapse REPO --until DATE`.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, nil
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

// An applyRule says, for an option that does not work with every output, the outputs it works with. Where is
// what the help and the message say.
type applyRule struct {
	name  string
	kinds int
	where string
}

// The outputs of the terminal command: what a set of options can be used with.
const (
	outScreen  = 1 << iota // the replay played in the terminal
	outText                // the replay printed as text
	outVideo               // -o FILE.mp4 or FILE.gif
	outPicture             // -o FILE.png
)

// terminalApplies are the rules of the terminal. The first option given that does not fit its output is refused.
var terminalApplies = []applyRule{
	{"size", outVideo | outPicture, "with -o"},
	{"font", outVideo | outPicture, "with -o"},
	{"at", outPicture, "with -o FILE.png"},
	{"color", outScreen | outText, "without -o"},
	{"plain", outScreen | outText, "without -o"},
}

// checkApplies refuses the first option that was given and does not work with
// the output chosen. It must be called after the parse.
func (c *flagSet) checkApplies(kind int) error {
	set := map[string]bool{}
	c.Visit(func(f *flag.Flag) { set[f.Name] = true })
	for _, a := range c.applies {
		if set[a.name] && a.kinds&kind == 0 {
			return fmt.Errorf("--%s works only %s", a.name, a.where)
		}
	}
	return nil
}

// given tells whether an option was written on the command line.
func (c *flagSet) given(name string) bool {
	var set bool
	c.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

// helpText is what a command says about itself.
type helpText struct {
	usage string // the command line, without "repolapse "
	intro string // what REPO is, and what the command does
	outro string // what follows the options
	more  string // where to look for more, after a mistake
}

// parse reads the arguments of a command. When done is true the command is
// over, with status: a help that was asked for goes to stdout with status 0;
// a mistake goes to stderr with status 2, as the usage line and the way to
// the help.
func (c *flagSet) parse(args []string, h helpText, stdout, stderr io.Writer) (rest []string, status int, done bool) {
	rest, err := parseInterspersed(c.FlagSet, args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		c.printHelp(stdout, h)
		return nil, 0, true
	case err != nil:
		h.mistake(stderr)
		return nil, 2, true
	}
	return rest, 0, false
}

// mistake prints the usage line and the way to the help.
func (h helpText) mistake(w io.Writer) {
	printf(w, "usage: repolapse %s\n%s\n", h.usage, h.more)
}

// printHelp prints the options of a command in groups.
func (c *flagSet) printHelp(w io.Writer, h helpText) {
	printf(w, "usage: repolapse %s\n\n%s\n", h.usage, h.intro)
	for g, names := range c.groups {
		if len(names) == 0 {
			continue
		}
		printf(w, "\n%s:\n", groupTitles[g])
		for _, n := range names {
			c.printOption(w, c.Lookup(n))
		}
	}
	if h.outro != "" {
		printf(w, "\n%s\n", h.outro)
	}
}

// printOption prints an option, its note when it does not work with every
// output, and its text.
func (c *flagSet) printOption(w io.Writer, f *flag.Flag) {
	name, usage := flag.UnquoteUsage(f)
	head := "  --" + f.Name
	if len(f.Name) == 1 {
		head = "  -" + f.Name
	}
	if name != "" && !isBoolFlag(f) {
		head += " " + placeholder(name)
	}
	for _, a := range c.applies {
		if a.name == f.Name {
			head += "  (only " + a.where + ")"
		}
	}
	printf(w, "%s\n", head)
	for _, line := range strings.Split(usage, "\n") {
		printf(w, "        %s\n", line)
	}
}

// placeholder is how the help writes the value of an option: the name the
// text gave it, in capitals when it is a plain word, or the type of the value.
func placeholder(name string) string {
	switch name {
	case "string":
		return "VALUE"
	case "int":
		return "N"
	}
	if strings.ToLower(name) == name {
		return strings.ToUpper(name)
	}
	return name
}

func isBoolFlag(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}
