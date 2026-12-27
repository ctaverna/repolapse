package arcade

import "strings"

// The types of file. The crystals of the authors view take the colour of the
// type of the file that changed.
const (
	Code = iota
	Tests
	Documents
	Configuration
	Binaries
	numKinds
)

// KindNames are the names of the types, as the legend shows them.
var KindNames = [numKinds]string{"code", "tests", "documents", "configuration", "images and binaries"}

// Extensions, in lower case and without the dot.
var (
	binaryExts = words("png jpg jpeg gif svg webp ico bmp tif tiff heic pdf zip gz tar jar exe dll so " +
		"woff woff2 ttf otf mp4 mp3 wav stl step bin db pptx ppt")
	documentExts = words("md txt rst adoc asc docx doc xlsx xls odt html htm csv in")
	configExts   = words("json yml yaml toml ini conf cfg xml lock env tf tfvars hcl properties plist " +
		"pem crt key cer cnf ac am m4 mk sln vcxproj")
	// Names with no extension, or whose extension says nothing.
	documentNames = words("readme license copying changelog todo bugs")
	configNames   = words("configure dockerfile manifest manifest.uuid version")
)

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// KindOf tells the type of a file from its path alone: images and binaries
// first, then tests, documents and configuration, and the rest is code.
func KindOf(path string) int {
	lower := strings.ToLower(path)
	base := lower[strings.LastIndex(lower, "/")+1:]
	ext := ""
	if i := strings.LastIndex(base, "."); i >= 0 {
		ext = base[i+1:]
	}
	switch {
	case binaryExts[ext]:
		return Binaries
	case isTest(lower, base):
		return Tests
	case documentExts[ext] || documentNames[base]:
		return Documents
	case configExts[ext] || configNames[base] || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "makefile"):
		return Configuration
	}
	return Code
}

// isTest tells whether a path is in a folder of tests, or has the name of a
// test file. lower is the whole path and base its last element, both lower case.
func isTest(lower, base string) bool {
	return strings.HasPrefix(lower, "test/") || strings.HasPrefix(lower, "tests/") ||
		strings.Contains(lower, "/test/") || strings.Contains(lower, "/tests/") ||
		strings.HasPrefix(base, "test_") || strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.") || strings.Contains(base, "_test.")
}
