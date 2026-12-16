package histfile

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ctaverna/repolapse/internal/history"
	"github.com/ctaverna/repolapse/internal/plain"
	"github.com/ctaverna/repolapse/internal/plan"
	"github.com/ctaverna/repolapse/internal/scene/skyline"
	"github.com/ctaverna/repolapse/internal/testrepo"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// small returns a history made by hand, so that the golden file does not
// depend on git.
func small() *history.History {
	return &history.History{
		Repo:    "/somewhere/else",
		Initial: []string{"old/a.go"},
		Commits: []history.Commit{
			{Hash: "aaaaaaaaaaaa", Short: "aaaaaaa", Author: "Ada", Date: "2024-03-01", Hour: 9.5, TZ: "+01:00",
				CTime: 1709283000, Subject: "first <&> \"quoted\"",
				Changes: []history.Change{{Status: 'A', Path: "README.md"}, {Status: 'A', Path: "src/main.go"}}},
			{Hash: "bbbbbbbbbbbb", Short: "bbbbbbb", Author: "Grace", Date: "2024-03-02", Hour: 23.25, TZ: "Z",
				CTime: 1709400000, Subject: "second, with accents: èé 漢字",
				Changes: []history.Change{{Status: 'M', Path: "src/main.go"}, {Status: 'D', Path: "old/a.go"}}},
		},
	}
}

func encode(t *testing.T, h *history.History, m Meta, gz bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Encode(&buf, h, m, gz); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGolden(t *testing.T) {
	got := encode(t, small(), Meta{Name: "demo", URL: "https://github.com/o/demo"}, false)
	path := filepath.Join("testdata", "small.json")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s (run with -update)\n got: %s\nwant: %s", path, got, want)
	}
}

func TestNoLocalPathNoFullHash(t *testing.T) {
	out := string(encode(t, small(), Meta{Name: "demo"}, false))
	if strings.Contains(out, "somewhere") || strings.Contains(out, "aaaaaaaaaaaa") {
		t.Errorf("the file holds the local path or a full hash:\n%s", out)
	}
	if strings.Contains(out, "@") {
		t.Errorf("the file holds an at sign (email?):\n%s", out)
	}
}

func TestSameBytesEveryTime(t *testing.T) {
	a := encode(t, small(), Meta{Name: "demo"}, false)
	b := encode(t, small(), Meta{Name: "demo"}, false)
	if !bytes.Equal(a, b) {
		t.Errorf("two encodings of the same history differ")
	}
	ga := encode(t, small(), Meta{Name: "demo"}, true)
	gb := encode(t, small(), Meta{Name: "demo"}, true)
	if !bytes.Equal(ga, gb) {
		t.Errorf("two gzip encodings of the same history differ")
	}
}

// same compares what the replay uses: everything but the full hash and the
// repository path.
func same(t *testing.T, a, b *history.History) {
	t.Helper()
	if !reflect.DeepEqual(a.Initial, b.Initial) && (len(a.Initial) != 0 || len(b.Initial) != 0) {
		t.Errorf("initial: %v != %v", a.Initial, b.Initial)
	}
	if len(a.Commits) != len(b.Commits) {
		t.Fatalf("%d commits != %d commits", len(a.Commits), len(b.Commits))
	}
	for i := range a.Commits {
		x, y := a.Commits[i], b.Commits[i]
		if x.Short != y.Short || x.Author != y.Author || x.Date != y.Date || x.Hour != y.Hour ||
			x.TZ != y.TZ || x.CTime != y.CTime || x.Subject != y.Subject {
			t.Fatalf("commit %d: %+v != %+v", i, x, y)
		}
		if len(x.Changes) != len(y.Changes) || (len(x.Changes) > 0 && !reflect.DeepEqual(x.Changes, y.Changes)) {
			t.Fatalf("commit %d: changes %v != %v", i, x.Changes, y.Changes)
		}
	}
}

func TestRoundTripSmall(t *testing.T) {
	for _, gz := range []bool{false, true} {
		h := small()
		got, m, err := Decode(bytes.NewReader(encode(t, h, Meta{Name: "demo", URL: "https://x/y", Anonymized: true}, gz)), 0)
		if err != nil {
			t.Fatalf("gz=%v: %v", gz, err)
		}
		same(t, h, got)
		if got.Repo != "demo" || m.URL != "https://x/y" || !m.Anonymized {
			t.Errorf("gz=%v: meta %+v repo %q", gz, m, got.Repo)
		}
	}
}

const frames = 40

func plainOf(t *testing.T, h *history.History) string {
	t.Helper()
	c := skyline.New(plan.Build(h, 0), h, skyline.Schedule(h.Commits, frames), 12)
	var buf bytes.Buffer
	if err := plain.Write(&buf, c, frames); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func roundTrip(t *testing.T, h *history.History) {
	t.Helper()
	got, _, err := Decode(bytes.NewReader(encode(t, h, Meta{Name: "x"}, true)), 0)
	if err != nil {
		t.Fatal(err)
	}
	same(t, h, got)
	if a, b := plainOf(t, h), plainOf(t, got); a != b {
		t.Errorf("--plain output differs after a round trip")
	}
}

func TestRoundTripSyntheticRepository(t *testing.T) {
	r := testrepo.New(t)
	for i := 0; i < 4; i++ {
		for j := 0; j < 5; j++ {
			r.Write(fmt.Sprintf("src/m%d/f%d.go", i, j), "x")
		}
		r.Commit(fmt.Sprintf("module %d", i))
	}
	r.Author("Grace Hopper")
	r.Write("doc/readme.md", "r")
	r.Commit("docs")
	r.Remove("src/m1/f1.go")
	r.Commit("delete")
	h, err := history.Load(context.Background(), r.Dir, history.Options{})
	if err != nil {
		t.Fatal(err)
	}
	roundTrip(t, h)
}

func TestRoundTripThisRepository(t *testing.T) {
	h, err := history.Load(context.Background(), filepath.Join("..", ".."), history.Options{})
	if err != nil {
		t.Skipf("this is not a git checkout: %v", err)
	}
	roundTrip(t, h)
}

func TestRoundTripWithInitialFiles(t *testing.T) {
	r := testrepo.New(t)
	r.Write("a/one.go", "1")
	r.Commit("one")
	r.Skip(48 * 3600)
	r.Write("a/two.go", "2")
	r.Commit("two")
	r.Skip(48 * 3600)
	r.Write("b/three.go", "3")
	r.Commit("three")
	h, err := history.Load(context.Background(), r.Dir, history.Options{Since: "1990-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	h.Initial = []string{"a/one.go", "z/zero.go"}
	roundTrip(t, h)
}

func TestDecodeErrors(t *testing.T) {
	valid := string(encode(t, small(), Meta{Name: "demo"}, false))
	cases := []struct{ name, in, want string }{
		{"empty", ``, "EOF"},
		{"not json", `hello`, ""},
		{"array", `[]`, "expected"},
		{"other format", `{"format":"x","version":1,"commits":[]}`, "not a repolapse history file"},
		{"newer version", strings.Replace(valid, `"version":1`, `"version":2`, 1), "version 2"},
		{"unknown field", strings.Replace(valid, `"anonymized"`, `"extra":1,"anonymized"`, 1), "unknown field"},
		{"author out of range", strings.Replace(valid, `{"a":0`, `{"a":9`, 1), "author index"},
		{"negative author", strings.Replace(valid, `{"a":0`, `{"a":-1`, 1), "author index"},
		{"bad date", strings.Replace(valid, `2024-03-01`, `March 1st`, 1), "bad date"},
		{"bad hour", strings.Replace(valid, `"h":9.5`, `"h":24`, 1), "hour"},
		{"bad offset", strings.Replace(valid, `+01:00`, `+1`, 1), "UTC offset"},
		{"path out of range", strings.Replace(valid, `"c":"A1 A2"`, `"c":"A1 A99"`, 1), "path index"},
		{"bad status", strings.Replace(valid, `"c":"A1 A2"`, `"c":"a1 A2"`, 1), "bad change"},
		{"missing field", strings.Replace(valid, `"t":1709283000,`, ``, 1), "field is missing"},
		{"truncated", valid[:len(valid)/2], ""},
		{"no commits", `{"format":"repolapse-history","version":1,"authors":[],"paths":[],"commits":[]}`, "no commits"},
		{"commits first", `{"format":"repolapse-history","version":1,"commits":[]}`, "comes before"},
		{"initial out of range", `{"format":"repolapse-history","version":1,"authors":[],"paths":["a"],"initial":[3]}`, "out of range"},
	}
	for _, c := range cases {
		_, _, err := Decode(strings.NewReader(c.in), 0)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not contain %q", c.name, err, c.want)
		}
	}
}

func TestDecodeLimit(t *testing.T) {
	valid := encode(t, small(), Meta{Name: "demo"}, false)
	_, _, err := Decode(bytes.NewReader(valid), 100)
	if !errors.Is(err, ErrLimit) {
		t.Errorf("limit on plain text: %v", err)
	}
	// A small compressed file that grows a lot.
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write([]byte(`{"format":"repolapse-history","version":1,"authors":["`))
	_, _ = zw.Write(bytes.Repeat([]byte("a"), 5<<20))
	_ = zw.Close()
	if buf.Len() > 100<<10 {
		t.Fatalf("test input is not small: %d bytes", buf.Len())
	}
	_, _, err = Decode(&buf, 1<<20)
	if !errors.Is(err, ErrLimit) {
		t.Errorf("limit after decompression: %v", err)
	}
}

func TestDecodeNeverPanics(t *testing.T) {
	valid := encode(t, small(), Meta{Name: "demo"}, false)
	for i := range valid {
		_, _, _ = Decode(bytes.NewReader(valid[:i]), 0)
		b := append([]byte(nil), valid...)
		b[i] ^= 0x55
		_, _, _ = Decode(bytes.NewReader(b), 0)
	}
}

func FuzzDecode(f *testing.F) {
	h := small()
	var buf bytes.Buffer
	_ = Encode(&buf, h, Meta{Name: "demo"}, false)
	f.Add(buf.Bytes())
	f.Add([]byte(`{"format":"repolapse-history","version":1}`))
	f.Add([]byte{0x1f, 0x8b})
	f.Fuzz(func(t *testing.T, in []byte) {
		got, _, err := Decode(bytes.NewReader(in), 1<<20)
		if err != nil {
			return
		}
		// Whatever is accepted must be safe to replay.
		c := skyline.New(plan.Build(got, 0), got, skyline.Schedule(got.Commits, 5), 12)
		if err := plain.Write(&bytes.Buffer{}, c, 5); err != nil {
			t.Fatal(err)
		}
	})
}
