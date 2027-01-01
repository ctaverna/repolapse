package arcade

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"strings"
)

// The page is one file that works from disk, with no network: its scripts,
// style, font and data are inside it, and a content security policy forbids it any request.
//
//go:embed page/index.html page/style.css page/base.js page/settings.js page/authors.js page/sediments.js page/light.js page/main.js page/capture.js
//go:embed page/jersey15-latin.woff2 page/jersey15-latin-ext.woff2 page/OFL.txt
var embeddedAssets embed.FS

// assets is where the files of the page are read from. A test puts other files in its place.
var assets fs.FS = embeddedAssets

// readText reads a text file of the page with every line end made a line feed (see lineFeeds): a checkout
// on Windows may have written the files with carriage returns, and the page must be the same.
func readText(fsys fs.FS, name string) (string, error) {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return "", err
	}
	return lineFeeds(string(b)), nil
}

// scripts are the files of the one script of the page, in the order they run: each can use
// what the ones before it define.
var scripts = []string{"base.js", "settings.js", "authors.js", "sediments.js", "light.js", "main.js", "capture.js"}

// The views that the page can show first.
const (
	StyleAuthors   = "authors"
	StyleSediments = "sediments"
)

// fontFaces are the two parts of Jersey 15 that the page holds, with the characters of each.
var fontFaces = []struct{ file, ranges string }{
	{"jersey15-latin-ext.woff2", "U+0100-02BA, U+02BD-02C5, U+02C7-02CC, U+02CE-02D7, U+02DD-02FF, U+0304, U+0308, U+0329, U+1D00-1DBF, U+1E00-1E9F, U+1EF2-1EFF, U+2020, U+20A0-20AB, U+20AD-20C4, U+2113, U+2C60-2C7F, U+A720-A7FF"},
	{"jersey15-latin.woff2", "U+0000-00FF, U+0131, U+0152-0153, U+02BB-02BC, U+02C6, U+02DA, U+02DC, U+0304, U+0308, U+0329, U+2000-206F, U+20AC, U+2122, U+2191, U+2193, U+2212, U+2215, U+FEFF, U+FFFD"},
}

// pageFields is what the template of the page is filled with.
type pageFields struct {
	Title   string
	Policy  string
	Style   template.CSS
	Script  template.JS
	Data    template.HTML // base64: nothing in it can close an element
	Licence template.HTML
	View    string
}

// WritePage writes the page of a history, which opens with the given view: StyleAuthors or
// StyleSediments. The same data gives the same bytes.
func WritePage(w io.Writer, d *Data, view string) error {
	if view != StyleAuthors && view != StyleSediments {
		return fmt.Errorf("arcade: no view called %q", view)
	}
	encoded, err := encodeData(d)
	if err != nil {
		return err
	}
	style, err := styleOf()
	if err != nil {
		return err
	}
	script, err := scriptOf()
	if err != nil {
		return err
	}
	licence, err := readText(assets, "page/OFL.txt")
	if err != nil {
		return err
	}
	text, err := readText(assets, "page/index.html")
	if err != nil {
		return err
	}
	tmpl, err := template.New("index.html").Parse(text)
	if err != nil {
		return err
	}
	fields := pageFields{
		Title:   "repolapse arcade: " + d.Name,
		Policy:  policyOf(style, script),
		Style:   template.CSS(style),
		Script:  template.JS(script),
		Data:    template.HTML(encoded),
		Licence: template.HTML(licenceComment(licence)),
		View:    view,
	}
	var page bytes.Buffer
	if err := tmpl.Execute(&page, fields); err != nil {
		return err
	}
	_, err = w.Write(page.Bytes())
	return err
}

// pageMark is the line near the start of every page by which IsPage knows it.
const pageMark = `<meta name="generator" content="repolapse arcade">`

// IsPage tells whether r starts as a page that WritePage wrote.
func IsPage(r io.Reader) bool {
	start, err := io.ReadAll(io.LimitReader(r, 512))
	return err == nil && bytes.Contains(start, []byte(pageMark))
}

// encodeData writes the data as JSON, compresses it with gzip and writes it in base64.
// The header of the gzip has no time and no name, so that the bytes are the same every time.
func encodeData(d *Data) (string, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return "", err
	}
	var packed bytes.Buffer
	zw, err := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if err != nil {
		return "", err
	}
	if _, err := zw.Write(raw); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(packed.Bytes()), nil
}

// styleOf is the style of the page with the font in it, as data addresses.
func styleOf() (string, error) {
	css, err := readText(assets, "page/style.css")
	if err != nil {
		return "", err
	}
	var out strings.Builder
	out.WriteString(css)
	for _, f := range fontFaces {
		font, err := fs.ReadFile(assets, "page/"+f.file)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&out, "@font-face{font-family:\"Jersey 15\";font-style:normal;font-weight:400;font-display:swap;"+
			"src:url(data:font/woff2;base64,%s) format(\"woff2\");unicode-range:%s}\n", base64.StdEncoding.EncodeToString(font), f.ranges)
	}
	return out.String(), nil
}

// scriptOf joins the scripts of the page.
func scriptOf() (string, error) {
	var out strings.Builder
	for _, name := range scripts {
		src, err := readText(assets, "page/"+name)
		if err != nil {
			return "", err
		}
		if strings.Contains(strings.ToLower(src), "</script") {
			return "", fmt.Errorf("arcade: %s holds a closing script tag", name)
		}
		out.WriteString(src)
		out.WriteByte('\n')
	}
	return out.String(), nil
}

// lineFeeds makes every line end a line feed. A browser reads a line end of any kind in a script or
// a style as one, and takes the hash of the policy of that: a file with other line ends, as a checkout
// on Windows may have, would not match.
func lineFeeds(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// policyOf is the content security policy of the page: nothing is allowed but the one script and the
// one style, by their hashes, and the font, as data. There is no connect-src and no img-src.
func policyOf(style, script string) string {
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return "default-src 'none'; script-src " + hash(script) + "; style-src " + hash(style) + "; font-src data:"
}

// licenceComment is the licence of the font, in a comment of the page.
func licenceComment(licence string) string {
	licence = strings.ReplaceAll(licence, "-->", "--&gt;")
	return "<!--\nThis page holds the font Jersey 15, under the SIL Open Font License:\n\n" + strings.TrimSpace(licence) + "\n-->"
}
