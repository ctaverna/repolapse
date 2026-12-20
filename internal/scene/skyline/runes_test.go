package skyline

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var updateRunes = flag.Bool("update-runes", false, "rewrite web/test/used-runes.json")

// The web player draws block and line characters as rectangles, and needs to
// know which ones the drawing uses. This test lists them from the source, so a
// new character cannot be added to the drawing without the web page learning
// of it: web/test/used-runes.json is checked in, and the page's own test
// checks that every character in it can be drawn.
func TestUsedRunesAreListedForTheWebPlayer(t *testing.T) {
	// Every scene the web player can show: the city and the territory map.
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	more, err := filepath.Glob(filepath.Join("..", "territory", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, more...)
	used := map[rune]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range string(data) {
			if r >= 0x2500 && r <= 0x259f {
				used[r] = true
			}
		}
	}
	var list []string
	for r := range used {
		list = append(list, fmt.Sprintf("U+%04X", r))
	}
	sort.Strings(list)
	want, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')

	path := filepath.Join("..", "..", "..", "web", "test", "used-runes.json")
	if *updateRunes {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run: go test ./internal/scene/skyline -run UsedRunes -update-runes)", err)
	}
	if string(got) != string(want) {
		t.Errorf("%s is out of date: run go test ./internal/scene/skyline -run UsedRunes -update-runes", path)
	}
}
