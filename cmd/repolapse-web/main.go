//go:build js && wasm

// Command repolapse-web is the program of the web player, compiled to
// WebAssembly. It puts one object, repolapse, in the page; the work is done
// by internal/webapi.
package main

import (
	"syscall/js"

	"github.com/ctaverna/repolapse/internal/webapi"
)

// version is set by the build (scripts/build-web.sh).
var version = "dev"

var player *webapi.Player

func fail(err error) any { return map[string]any{"error": err.Error()} }

func errMsg(s string) any { return map[string]any{"error": s} }

// stringList reads a JavaScript array of strings. Anything else is left out, and
// so is everything past the limit that webapi would refuse anyway.
func stringList(v js.Value) []string {
	if v.Type() != js.TypeObject || !v.InstanceOf(js.Global().Get("Array")) {
		return nil
	}
	n := min(v.Length(), webapi.MaxPatterns+1)
	var out []string
	for i := 0; i < n; i++ {
		if e := v.Index(i); e.Type() == js.TypeString {
			out = append(out, e.String())
		}
	}
	return out
}

// durationArg reads a length from the page: a number of seconds, or the
// string "auto". Anything else is not given.
func durationArg(v js.Value) (seconds float64, auto, ok bool) {
	switch v.Type() {
	case js.TypeNumber:
		return v.Float(), false, true
	case js.TypeString:
		if v.String() == "auto" {
			return 0, true, true
		}
	}
	return 0, false, false
}

// pacingFields is what the page learns of the length and the pace.
func pacingFields(info webapi.Info) map[string]any {
	return map[string]any{
		"steps": info.Steps, "frames": info.Frames, "seconds": info.Seconds,
		"pace": info.Pace, "autoDuration": info.AutoDuration, "autoPace": info.AutoPace,
	}
}

func fn(f func(args []js.Value) any) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) (out any) {
		defer func() {
			if v := recover(); v != nil {
				out = errMsg("internal error")
			}
		}()
		return f(args)
	})
}

func main() {
	api := map[string]any{
		// load(bytes, {duration, pace, hasStart, fps, style, scenery, hud, exclude, only, highlight}) ->
		// {style, name, url, commits, authors, files, anonymized, steps, frames, fps, seconds,
		// pace, autoDuration, autoPace, highlight, notices}
		// duration is a number of seconds or "auto"; pace is commits, time or auto;
		// hasStart is true when the link has a start time (see webapi.LinkStartDuration).
		// exclude and only are arrays of patterns. notices is an array of short
		// messages for the visitor: a filter or a highlight that was left out.
		"load": fn(func(a []js.Value) any {
			if len(a) < 1 || a[0].Type() != js.TypeObject {
				return errMsg("load needs the bytes of the file")
			}
			data := make([]byte, a[0].Get("length").Int())
			js.CopyBytesToGo(data, a[0])
			var o webapi.Options
			if len(a) > 1 && a[1].Type() == js.TypeObject {
				if sec, auto, ok := durationArg(a[1].Get("duration")); ok {
					o.Duration, o.AutoDuration = sec, auto
				}
				if v := a[1].Get("pace"); v.Type() == js.TypeString {
					o.Pace = v.String()
				}
				if v := a[1].Get("hasStart"); v.Type() == js.TypeBoolean {
					o.HasStart = v.Bool()
				}
				if v := a[1].Get("fps"); v.Type() == js.TypeNumber {
					o.FPS = v.Int()
				}
				if v := a[1].Get("style"); v.Type() == js.TypeString {
					o.Style = v.String()
				}
				if v := a[1].Get("scenery"); v.Type() == js.TypeString {
					o.Scenery = v.String()
				}
				if v := a[1].Get("hud"); v.Type() == js.TypeString {
					o.HUD = v.String()
				}
				o.Exclude, o.Only = stringList(a[1].Get("exclude")), stringList(a[1].Get("only"))
				if v := a[1].Get("highlight"); v.Type() == js.TypeString {
					o.Highlight = v.String()
				}
			}
			p, info, err := webapi.LoadWith(data, o)
			if err != nil {
				return fail(err)
			}
			player = p
			notices := js.Global().Get("Array").New()
			for _, n := range info.Notices {
				notices.Call("push", n)
			}
			out := pacingFields(info)
			out["highlight"], out["notices"] = info.Highlight, notices
			out["style"], out["name"], out["url"] = info.Style, info.Name, info.URL
			out["commits"], out["authors"], out["files"] = info.Commits, info.Authors, info.Files
			out["anonymized"], out["fps"] = info.Anonymized, info.FPS
			return out
		}),
		// setPacing({pace, duration}) -> {steps, frames, seconds, pace, autoDuration, autoPace}
		// or {error}. pace is commits, time or auto; duration is a number of seconds or
		// "auto". The history is not read again; a value that load refuses is refused here
		// and the replay stays as it was.
		"setPacing": fn(func(a []js.Value) any {
			if player == nil || len(a) < 1 || a[0].Type() != js.TypeObject {
				return errMsg("no history is loaded")
			}
			pace := ""
			if v := a[0].Get("pace"); v.Type() == js.TypeString {
				pace = v.String()
			}
			sec, auto, _ := durationArg(a[0].Get("duration"))
			info, err := player.SetPacing(pace, sec, auto)
			if err != nil {
				return fail(err)
			}
			return pacingFields(info)
		}),
		// switches(style) -> [{group, id, label, default}] or {error}: the choices
		// the page may offer for a style; the panel is built from them.
		"switches": fn(func(a []js.Value) any {
			style := ""
			if len(a) > 0 && a[0].Type() == js.TypeString {
				style = a[0].String()
			}
			list, err := webapi.Switches(style)
			if err != nil {
				return fail(err)
			}
			out := js.Global().Get("Array").New()
			for _, s := range list {
				item := js.Global().Get("Object").New()
				item.Set("group", s.Group)
				item.Set("id", s.ID)
				item.Set("label", s.Label)
				item.Set("default", s.Default)
				out.Call("push", item)
			}
			return out
		}),
		// configure({style, scenery, hud, highlight}) -> {steps, style, notice} or
		// {error}; a missing style keeps the one on show, a missing highlight
		// turns it off. notice is a message when the highlight name is unknown:
		// the highlight is then off and the rest is applied.
		"configure": fn(func(a []js.Value) any {
			if player == nil || len(a) < 1 || a[0].Type() != js.TypeObject {
				return errMsg("no history is loaded")
			}
			str := func(k string) string {
				if v := a[0].Get(k); v.Type() == js.TypeString {
					return v.String()
				}
				return ""
			}
			steps, notice, err := player.Configure(str("style"), str("scenery"), str("hud"), str("highlight"))
			if err != nil {
				return fail(err)
			}
			return map[string]any{"steps": steps, "style": player.Style(), "notice": notice}
		}),
		// styles() -> [name]: the styles the page may offer, the default first.
		"styles": fn(func([]js.Value) any {
			out := js.Global().Get("Array").New()
			for _, s := range webapi.Styles() {
				out.Call("push", s)
			}
			return out
		}),
		// setSize(cols, rows) -> {} or {error}
		"setSize": fn(func(a []js.Value) any {
			if player == nil || len(a) < 2 {
				return errMsg("no history is loaded")
			}
			if err := player.SetSize(a[0].Int(), a[1].Int()); err != nil {
				return fail(err)
			}
			return map[string]any{}
		}),
		// render(step, runes, fg, bg) -> {cols, rows} or {error}; the three
		// arguments are Uint8Arrays of the sizes webapi.CellBytes gives.
		"render": fn(func(a []js.Value) any {
			if player == nil || len(a) < 4 {
				return errMsg("no history is loaded")
			}
			nr, nc := player.CellBytes()
			runes, fg, bg := make([]byte, nr), make([]byte, nc), make([]byte, nc)
			cols, rows, err := player.Render(a[0].Int(), runes, fg, bg)
			if err != nil {
				return fail(err)
			}
			js.CopyBytesToJS(a[1], runes)
			js.CopyBytesToJS(a[2], fg)
			js.CopyBytesToJS(a[3], bg)
			return map[string]any{"cols": cols, "rows": rows}
		}),
		// summary() -> the line for the text alternative
		"summary": fn(func(_ []js.Value) any {
			if player == nil {
				return ""
			}
			return player.Summary()
		}),
	}
	obj := js.Global().Get("Object").New()
	for k, v := range api {
		obj.Set(k, v)
	}
	obj.Set("version", version)
	js.Global().Set("repolapse", obj)
	select {}
}
