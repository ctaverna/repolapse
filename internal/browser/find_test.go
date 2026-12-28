package browser

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
)

// fakeSystem is a machine with the given files and names in PATH.
func fakeSystem(goos string, files []string, path map[string]string) system {
	have := map[string]bool{}
	for _, f := range files {
		have[f] = true
	}
	return system{
		goos: goos,
		getenv: func(k string) string {
			return map[string]string{"ProgramFiles": `C:\Program Files`, "ProgramFiles(x86)": `C:\Program Files (x86)`, "LocalAppData": `C:\Users\u\AppData\Local`}[k]
		},
		home:   "/home/u",
		isFile: func(p string) bool { return have[p] || goos == "darwin" && have[filepath.ToSlash(p)] },
		lookPath: func(n string) (string, error) {
			if p, ok := path[n]; ok {
				return p, nil
			}
			return "", errors.New("not found")
		},
	}
}

func TestFindLooksInTheOrderChromeChromiumEdge(t *testing.T) {
	chrome := "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	chromium := "/Applications/Chromium.app/Contents/MacOS/Chromium"
	edge := "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"
	mine := "/home/u/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	for _, c := range []struct {
		name  string
		files []string
		path  map[string]string
		want  string
	}{
		{"all three", []string{edge, chromium, chrome}, nil, chrome},
		{"chromium and edge", []string{edge, chromium}, nil, chromium},
		{"edge alone", []string{edge}, nil, edge},
		{"the browser before the place", []string{mine, chromium}, nil, mine},
		{"the system before the user", []string{mine, chrome}, nil, chrome},
		{"the user's applications", []string{mine}, nil, mine},
		{"PATH when nothing is in the places", nil, map[string]string{"chromium": "/opt/bin/chromium"}, "/opt/bin/chromium"},
		{"PATH order", nil, map[string]string{"microsoft-edge": "/e", "chromium": "/c", "google-chrome": "/g"}, "/g"},
	} {
		got, err := fakeSystem("darwin", c.files, c.path).find("")
		got = filepath.ToSlash(got) // the test runs on Windows too
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	if _, err := fakeSystem("darwin", nil, nil).find(""); !errors.Is(err, ErrNotFound) {
		t.Errorf("nothing: %v", err)
	}
}

func TestFindOnLinuxLooksInPathOnly(t *testing.T) {
	s := fakeSystem("linux", []string{"/usr/bin/chromium"}, map[string]string{"chromium-browser": "/usr/bin/chromium-browser"})
	if got, err := s.find(""); err != nil || got != "/usr/bin/chromium-browser" {
		t.Errorf("%q, %v", got, err)
	}
}

func TestFindOnWindowsLooksInTheUsualFolders(t *testing.T) {
	edge := filepath.Join(`C:\Program Files (x86)`, "Microsoft", "Edge", "Application", "msedge.exe")
	local := filepath.Join(`C:\Users\u\AppData\Local`, "Google", "Chrome", "Application", "chrome.exe")
	got, err := fakeSystem("windows", []string{edge, local}, nil).find("")
	if err != nil || got != local {
		t.Errorf("%q, %v; want %q", got, err, local)
	}
	got, err = fakeSystem("windows", []string{edge}, nil).find("")
	if err != nil || got != edge {
		t.Errorf("%q, %v; want %q", got, err, edge)
	}
}

func TestFindTakesTheNamedBrowser(t *testing.T) {
	s := fakeSystem("linux", []string{"/opt/mine/browser"}, map[string]string{"brave": "/usr/bin/brave"})
	if got, err := s.find("/opt/mine/browser"); err != nil || got != "/opt/mine/browser" {
		t.Errorf("a path: %q, %v", got, err)
	}
	if got, err := s.find("brave"); err != nil || got != "/usr/bin/brave" {
		t.Errorf("a name: %q, %v", got, err)
	}
	for _, name := range []string{"/opt/missing", "missing"} {
		_, err := s.find(name)
		var named *NamedError
		if !errors.As(err, &named) || named.Name != name {
			t.Errorf("%s: %v", name, err)
		}
		if errors.Is(err, ErrNotFound) {
			t.Errorf("%s: a browser that was named is not the same as none installed", name)
		}
	}
}

func TestCandidatesAreInThePreferredOrder(t *testing.T) {
	var got []string
	for _, c := range fakeSystem("darwin", nil, nil).candidates() {
		got = append(got, filepath.ToSlash(c.path)+c.name)
	}
	want := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/home/u/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"google-chrome", "google-chrome-stable",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/home/u/Applications/Chromium.app/Contents/MacOS/Chromium",
		"chromium", "chromium-browser",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/home/u/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"microsoft-edge", "microsoft-edge-stable",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}
