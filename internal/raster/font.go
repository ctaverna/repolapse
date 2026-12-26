package raster

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/image/font/opentype"
)

// MaxFontFile is the largest font file that is read, in bytes. The fonts of
// Chinese, Japanese and Korean are about 10 to 20 MB; collections that hold
// several are larger.
const MaxFontFile = 64 << 20

// Font is a font read from a file, for the characters the built-in font does
// not have.
type Font struct {
	font *opentype.Font
}

// LoadFont reads a TrueType or OpenType font, or the first font of a
// collection (.ttf, .otf, .ttc). A file that cannot be read, is larger than
// MaxFontFile, or is not a font, is an error; a damaged font never panics.
func LoadFont(path string) (*Font, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	// One byte more than the limit says that the file is larger, whatever
	// kind of file it is.
	data, err := io.ReadAll(io.LimitReader(f, MaxFontFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFontFile {
		return nil, fmt.Errorf("the file is larger than %d MB", MaxFontFile>>20)
	}
	return ParseFont(data)
}

// ParseFont reads a font from the bytes of a file.
func ParseFont(data []byte) (ft *Font, err error) {
	defer func() {
		if r := recover(); r != nil {
			ft, err = nil, fmt.Errorf("not a usable font (%v)", r)
		}
	}()
	if len(data) == 0 {
		return nil, errors.New("the file is empty")
	}
	coll, err := opentype.ParseCollection(data)
	if err != nil {
		return nil, fmt.Errorf("not a TrueType or OpenType font: %w", err)
	}
	if coll.NumFonts() < 1 {
		return nil, errors.New("the collection has no font")
	}
	f, err := coll.Font(0)
	if err != nil {
		return nil, fmt.Errorf("not a usable font: %w", err)
	}
	// A font is tried on a layout, so that what only fails when it is drawn
	// shows now, before anything is read.
	if _, err := newTypeface(f, Layout{CellW: 8, CellH: 16}); err != nil {
		return nil, fmt.Errorf("not a usable font: %w", err)
	}
	return &Font{font: f}, nil
}
