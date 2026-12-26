package raster

import (
	"strings"
	"testing"
)

func TestLayoutNamedSizes(t *testing.T) {
	tests := []struct {
		name         string
		w, h         int
		cols, rows   int
		cellW, cellH int
	}{
		{"1080p", 1920, 1080, 160, 45, 12, 24},
		{"720p", 1280, 720, 160, 45, 8, 16},
		{"square", 1080, 1080, 90, 45, 12, 24},
		{"vertical", 1080, 1920, 90, 80, 12, 24},
		{"gif default", 800, 448, 100, 28, 8, 16},
		{"smallest", 640, 384, 80, 24, 8, 16},
		{"4K", 3840, 2160, 160, 45, 24, 48},
	}
	for _, tc := range tests {
		l, err := NewLayout(tc.w, tc.h)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if l.Cols != tc.cols || l.Rows != tc.rows || l.CellW != tc.cellW || l.CellH != tc.cellH {
			t.Errorf("%s: %dx%d cells of %dx%d, want %dx%d of %dx%d", tc.name, l.Cols, l.Rows, l.CellW, l.CellH, tc.cols, tc.rows, tc.cellW, tc.cellH)
		}
	}
}

func TestLayoutCentresTheGrid(t *testing.T) {
	l, err := NewLayout(1000, 600)
	if err != nil {
		t.Fatal(err)
	}
	// 600/45 = 13: 12 is below the least, 16.
	if l.CellH != 16 || l.CellW != 8 || l.Cols != 125 || l.Rows != 37 || l.MarginX != 0 || l.MarginY != 4 {
		t.Fatalf("%+v", l)
	}
	for _, size := range [][2]int{{1000, 600}, {1281, 721}, {641, 385}, {3839, 1111}, {1920, 1081}} {
		l, err := NewLayout(size[0], size[1])
		if err != nil {
			t.Errorf("%v: %v", size, err)
			continue
		}
		right := l.Width - l.MarginX - l.Cols*l.CellW
		bottom := l.Height - l.MarginY - l.Rows*l.CellH
		if l.MarginX < 0 || l.MarginY < 0 || right < l.MarginX || right > l.MarginX+1 || bottom < l.MarginY || bottom > l.MarginY+1 {
			t.Errorf("%v: margins left %d right %d top %d bottom %d", size, l.MarginX, right, l.MarginY, bottom)
		}
		if l.CellH%2 != 0 || l.CellW*2 != l.CellH || l.CellH < 16 {
			t.Errorf("%v: cell %dx%d", size, l.CellW, l.CellH)
		}
	}
}

func TestLayoutLimits(t *testing.T) {
	tests := []struct {
		w, h int
		want string
	}{
		{639, 384, "at least 80x24 cells"},
		{640, 383, "at least 80x24 cells"},
		{100, 100, "640x384"},
		{3841, 1080, "at most 3840"},
		{1920, 3841, "at most 3840"},
		{0, 1080, "at least 1 pixel"},
		{1920, -5, "at least 1 pixel"},
	}
	for _, tc := range tests {
		_, err := NewLayout(tc.w, tc.h)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%dx%d: error %v, want one with %q", tc.w, tc.h, err, tc.want)
		}
	}
	if _, err := NewLayout(3840, 3840); err != nil {
		t.Errorf("3840x3840: %v", err)
	}
	if _, err := NewLayout(640, 384); err != nil {
		t.Errorf("640x384: %v", err)
	}
}
