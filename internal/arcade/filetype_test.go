package arcade

import "testing"

func TestKindOf(t *testing.T) {
	for path, want := range map[string]int{
		"src/main.go":              Code,
		"lib/util.c":               Code,
		"Makefile":                 Configuration,
		"makefile.am":              Configuration,
		"go.mod":                   Code, // no rule says otherwise
		"config/app.yaml":          Configuration,
		".github/workflows/ci.yml": Configuration,
		".gitignore":               Configuration,
		"Dockerfile":               Configuration,
		"README":                   Documents,
		"docs/guide.md":            Documents,
		"LICENSE":                  Documents,
		"report.DOCX":              Documents,
		"test/helper.rb":           Tests,
		"pkg/tests/data.json":      Tests, // the folder wins over the extension
		"src/parser_test.go":       Tests,
		"src/parser.test.ts":       Tests,
		"app/test_models.py":       Tests,
		"web/app.spec.js":          Tests,
		"src/contest/entry.go":     Code, // "test" inside a word is not a test
		"assets/logo.PNG":          Binaries,
		"test/fixtures/photo.jpg":  Binaries, // a picture, even in a folder of tests
		"vendor/lib.so":            Binaries,
		"fonts/a.woff2":            Binaries,
		"no-extension":             Code,
		"trailing.":                Code,
		"dir.with.dots/script":     Code,
		"":                         Code,
		"a/b/c/d.TXT":              Documents,
		"build/CHANGELOG":          Documents,
	} {
		if got := KindOf(path); got != want {
			t.Errorf("KindOf(%q) = %s, want %s", path, KindNames[got], KindNames[want])
		}
	}
}
