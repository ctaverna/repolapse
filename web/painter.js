// The painter turns the grid of the program (a rune and two colours for every
// character cell) into a picture on a canvas.
//
// Block and line characters are drawn as rectangles, in whole device pixels,
// so that neighbouring cells meet exactly whatever the font. Every other
// character is drawn with the font, centred in its own cell (or in its two
// cells, for a wide character), so a font of another width cannot move the
// text.

export const MIN_COLS = 80;
export const MIN_ROWS = 24;
export const MAX_COLS = 200;
export const MAX_ROWS = 60;
export const MIN_FONT = 8;
export const MAX_FONT = 40;

// Line height as a multiple of the font size, and the font stack.
export const LINE_HEIGHT = 1.25;
export const FONT_STACK =
  'ui-monospace, "SF Mono", SFMono-Regular, Menlo, Consolas, "DejaVu Sans Mono", "Liberation Mono", monospace';

// ---- characters drawn as rectangles ----------------------------------------

// A shape is a list of rectangles [x0, y0, x1, y1], as fractions of the cell,
// painted in the foreground colour, and an alpha: below 1 the foreground is
// mixed into the background (the shade characters).
const SHAPES = new Map();

function shape(code, rects, alpha = 1) {
  SHAPES.set(code, { rects, alpha });
}

// Upper half, lower eighths, full block, left eighths, right half.
shape(0x2580, [[0, 0, 1, 1 / 2]]);
for (let i = 1; i <= 8; i++) shape(0x2580 + i, [[0, 1 - i / 8, 1, 1]]); // ▁ … █
for (let i = 1; i <= 7; i++) shape(0x2588 + i, [[0, 0, 1 - i / 8, 1]]); // ▉ … ▏
shape(0x2590, [[1 / 2, 0, 1, 1]]); // ▐
shape(0x2591, [[0, 0, 1, 1]], 0.25); // ░
shape(0x2592, [[0, 0, 1, 1]], 0.5); // ▒
shape(0x2593, [[0, 0, 1, 1]], 0.75); // ▓
shape(0x2594, [[0, 0, 1, 1 / 8]]); // ▔
shape(0x2595, [[7 / 8, 0, 1, 1]]); // ▕

// Quadrants: upper left, upper right, lower left, lower right.
const UL = [0, 0, 1 / 2, 1 / 2];
const UR = [1 / 2, 0, 1, 1 / 2];
const LL = [0, 1 / 2, 1 / 2, 1];
const LR = [1 / 2, 1 / 2, 1, 1];
shape(0x2596, [LL]); // ▖
shape(0x2597, [LR]); // ▗
shape(0x2598, [UL]); // ▘
shape(0x2599, [UL, LL, LR]); // ▙
shape(0x259a, [UL, LR]); // ▚
shape(0x259b, [UL, UR, LL]); // ▛
shape(0x259c, [UL, UR, LR]); // ▜
shape(0x259d, [UR]); // ▝
shape(0x259e, [UR, LL]); // ▞
shape(0x259f, [UR, LL, LR]); // ▟

// Box drawing: light and double lines, from the arms each character has.
// Arms are [up, down, left, right]: 0 none, 1 light, 2 double.
const BOX = {
  0x2500: [0, 0, 1, 1], // ─
  0x2502: [1, 1, 0, 0], // │
  0x250c: [0, 1, 0, 1], // ┌
  0x2510: [0, 1, 1, 0], // ┐
  0x2514: [1, 0, 0, 1], // └
  0x2518: [1, 0, 1, 0], // ┘
  0x251c: [1, 1, 0, 1], // ├
  0x2524: [1, 1, 1, 0], // ┤
  0x252c: [0, 1, 1, 1], // ┬
  0x2534: [1, 0, 1, 1], // ┴
  0x253c: [1, 1, 1, 1], // ┼
  0x2550: [0, 0, 2, 2], // ═
  0x2551: [2, 2, 0, 0], // ║
  0x2554: [0, 2, 0, 2], // ╔
  0x2557: [0, 2, 2, 0], // ╗
  0x255a: [2, 0, 0, 2], // ╚
  0x255d: [2, 0, 2, 0], // ╝
  0x256c: [2, 2, 2, 2], // ╬
  0x2574: [0, 0, 1, 0], // ╴
  0x2575: [1, 0, 0, 0], // ╵
  0x2576: [0, 0, 0, 1], // ╶
  0x2577: [0, 1, 0, 0], // ╷
};

// Thickness of a line as a fraction of the cell width and height.
const LIGHT = 1 / 8;
const GAP = 1 / 8; // the space between the two lines of a double line

function arm(kind, dir) {
  // The rectangles of one arm, from the middle of the cell to its edge.
  const horizontal = dir === 'left' || dir === 'right';
  const thick = kind === 2 ? LIGHT * 2 + GAP : LIGHT;
  const lines = kind === 2 ? [-(GAP + LIGHT) / 2, (GAP + LIGHT) / 2] : [0];
  const out = [];
  for (const off of lines) {
    if (horizontal) {
      const y = 0.5 + off;
      out.push(
        dir === 'left'
          ? [0, y - LIGHT / 2, 0.5 + thick / 2, y + LIGHT / 2]
          : [0.5 - thick / 2, y - LIGHT / 2, 1, y + LIGHT / 2],
      );
    } else {
      const x = 0.5 + off;
      out.push(
        dir === 'up'
          ? [x - LIGHT / 2, 0, x + LIGHT / 2, 0.5 + thick / 2]
          : [x - LIGHT / 2, 0.5 - thick / 2, x + LIGHT / 2, 1],
      );
    }
  }
  return out;
}

for (const [code, [up, down, left, right]] of Object.entries(BOX)) {
  const rects = [];
  if (up) rects.push(...arm(up, 'up'));
  if (down) rects.push(...arm(down, 'down'));
  if (left) rects.push(...arm(left, 'left'));
  if (right) rects.push(...arm(right, 'right'));
  shape(Number(code), rects);
}

/** The shape of a character drawn as rectangles, or null for a font glyph. */
export function shapeFor(code) {
  return SHAPES.get(code) ?? null;
}

/** Every character that is drawn as rectangles. */
export function drawnAsRectangles() {
  return [...SHAPES.keys()];
}

// ---- how big the grid is -----------------------------------------------------

/**
 * Cell size, in CSS pixels, for a font size, given the width of one character
 * as a fraction of the font size.
 */
export function cellSize(fontSize, widthRatio) {
  return { cw: Math.max(1, Math.round(fontSize * widthRatio)), ch: Math.max(1, Math.round(fontSize * LINE_HEIGHT)) };
}

/**
 * Chooses the font size and the number of columns and rows for a window.
 * The grid is between 80x24 and 200x60 cells: the font is made smaller when
 * the window cannot hold 80x24, and larger when it could hold more than
 * 200x60. When even the smallest font does not give 80x24, tooSmall says the
 * picture will be smaller than the program was drawn for.
 */
export function chooseGrid(width, height, widthRatio, baseFont = 16) {
  const fit = (fs) => {
    const { cw, ch } = cellSize(fs, widthRatio);
    return { cols: Math.floor(width / cw), rows: Math.floor(height / ch) };
  };
  let fs = baseFont;
  let g = fit(fs);
  while ((g.cols < MIN_COLS || g.rows < MIN_ROWS) && fs > MIN_FONT) {
    fs -= 1;
    g = fit(fs);
  }
  while (g.cols > MAX_COLS || g.rows > MAX_ROWS) {
    if (fs >= MAX_FONT) break;
    fs += 1;
    const next = fit(fs);
    if (next.cols < MIN_COLS || next.rows < MIN_ROWS) break;
    g = next;
  }
  const tooSmall = g.cols < MIN_COLS || g.rows < MIN_ROWS;
  return {
    cols: Math.max(1, Math.min(g.cols, MAX_COLS)),
    rows: Math.max(1, Math.min(g.rows, MAX_ROWS)),
    fontSize: fs,
    tooSmall,
  };
}

// ---- painting --------------------------------------------------------------

function css(r, g, b) {
  return `rgb(${r},${g},${b})`;
}

/**
 * Paints grids on a canvas. Sizes are in CSS pixels; the canvas is sized in
 * device pixels, and every cell is a whole number of them.
 */
export class Painter {
  constructor(canvas, { devicePixelRatio = 1, family = FONT_STACK } = {}) {
    this.canvas = canvas;
    this.ctx = canvas.getContext('2d', { alpha: false });
    this.dpr = devicePixelRatio;
    this.family = family;
    this.widthCache = new Map();
    this.cols = 0;
    this.rows = 0;
  }

  /** The width of a character as a fraction of the font size. */
  measureWidthRatio() {
    const size = 100;
    this.ctx.font = `${size}px ${this.family}`;
    return this.ctx.measureText('M').width / size;
  }

  /** Sets the grid: its size in cells and the font size in CSS pixels. */
  setGrid(cols, rows, fontSize) {
    this.cols = cols;
    this.rows = rows;
    this.fontPx = Math.max(1, Math.round(fontSize * this.dpr));
    this.ctx.font = `${this.fontPx}px ${this.family}`;
    const ratio = this.ctx.measureText('M').width / this.fontPx;
    // A cell is a whole number of device pixels.
    this.cw = Math.max(1, Math.round(this.fontPx * ratio));
    this.ch = Math.max(1, Math.round(this.fontPx * LINE_HEIGHT));
    this.canvas.width = this.cols * this.cw;
    this.canvas.height = this.rows * this.ch;
    this.widthCache.clear();
    // Resizing a canvas clears it and resets its state.
    this.ctx.font = `${this.fontPx}px ${this.family}`;
    this.ctx.textBaseline = 'alphabetic';
    this.ctx.textAlign = 'left';
    this.fill = null;
    // The size the canvas has on the page, in CSS pixels.
    this.cssWidth = this.canvas.width / this.dpr;
    this.cssHeight = this.canvas.height / this.dpr;
  }

  setFill(colour) {
    if (colour !== this.fill) {
      this.ctx.fillStyle = colour;
      this.fill = colour;
    }
  }

  glyphWidth(ch) {
    let w = this.widthCache.get(ch);
    if (w === undefined) {
      w = this.ctx.measureText(ch).width;
      this.widthCache.set(ch, w);
    }
    return w;
  }

  /**
   * Paints one picture. runes holds a 32-bit code per cell (little endian,
   * 0 for the second half of a wide character); fg and bg hold three bytes
   * per cell.
   */
  paint(runes, fg, bg) {
    const { cols, rows, cw, ch } = this;
    const codes = new Uint32Array(runes.buffer, runes.byteOffset, cols * rows);

    // Backgrounds first, a row at a time, in runs of one colour.
    for (let y = 0; y < rows; y++) {
      let x = 0;
      while (x < cols) {
        const i = y * cols + x;
        const r = bg[3 * i];
        const g = bg[3 * i + 1];
        const b = bg[3 * i + 2];
        let end = x + 1;
        while (end < cols) {
          const j = y * cols + end;
          if (bg[3 * j] !== r || bg[3 * j + 1] !== g || bg[3 * j + 2] !== b) break;
          end++;
        }
        this.setFill(css(r, g, b));
        this.ctx.fillRect(x * cw, y * ch, (end - x) * cw, ch);
        x = end;
      }
    }

    // Then what stands on them.
    for (let y = 0; y < rows; y++) {
      for (let x = 0; x < cols; x++) {
        const i = y * cols + x;
        const code = codes[i];
        if (code === 0 || code === 0x20) continue;
        const s = shapeFor(code);
        if (s) this.paintShape(s, x, y, fg, bg, i);
        else this.paintGlyph(code, x, y, fg, i, x + 1 < cols && codes[i + 1] === 0 ? 2 : 1);
      }
    }
  }

  paintShape(s, x, y, fg, bg, i) {
    let r = fg[3 * i];
    let g = fg[3 * i + 1];
    let b = fg[3 * i + 2];
    if (s.alpha < 1) {
      const a = s.alpha;
      r = Math.round(bg[3 * i] + (r - bg[3 * i]) * a);
      g = Math.round(bg[3 * i + 1] + (g - bg[3 * i + 1]) * a);
      b = Math.round(bg[3 * i + 2] + (b - bg[3 * i + 2]) * a);
    }
    this.setFill(css(r, g, b));
    const left = x * this.cw;
    const top = y * this.ch;
    for (const [x0, y0, x1, y1] of s.rects) {
      // Whole device pixels, and the edges of the cell exactly on the cell.
      const px0 = left + Math.round(x0 * this.cw);
      const px1 = left + Math.round(x1 * this.cw);
      const py0 = top + Math.round(y0 * this.ch);
      const py1 = top + Math.round(y1 * this.ch);
      this.ctx.fillRect(px0, py0, Math.max(1, px1 - px0), Math.max(1, py1 - py0));
    }
  }

  paintGlyph(code, x, y, fg, i, span) {
    const text = String.fromCodePoint(code);
    this.setFill(css(fg[3 * i], fg[3 * i + 1], fg[3 * i + 2]));
    const w = this.glyphWidth(text);
    const slot = this.cw * span;
    const px = x * this.cw + (slot - w) / 2;
    const py = y * this.ch + Math.round(this.ch * 0.8);
    this.ctx.fillText(text, px, py);
  }
}
