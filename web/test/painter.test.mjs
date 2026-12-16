import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

import {
  Painter, shapeFor, drawnAsRectangles, chooseGrid, cellSize,
  MIN_COLS, MIN_ROWS, MAX_COLS, MAX_ROWS, MIN_FONT,
} from '../painter.js';

const here = dirname(fileURLToPath(import.meta.url));

// A canvas that records what is drawn on it. Every character is 10 units wide
// for a font of 16 units, which makes cells of 10 by 20.
function fakeCanvas() {
  const calls = [];
  const ctx = {
    calls,
    fillStyle: '',
    font: '',
    textBaseline: '',
    textAlign: '',
    measureText(text) {
      const size = parseFloat(this.font);
      const wide = text.codePointAt(0) > 0x2e80;
      return { width: size * 0.625 * (wide ? 2 : 1) };
    },
    fillRect(x, y, w, h) { calls.push({ op: 'rect', x, y, w, h, fill: this.fillStyle }); },
    fillText(text, x, y) { calls.push({ op: 'text', text, x, y, fill: this.fillStyle }); },
  };
  return { width: 0, height: 0, getContext: () => ctx, ctx, calls };
}

// A grid of cols x rows cells, all blank, with some cells set.
function grid(cols, rows, cells = {}) {
  const runes = new Uint8Array(4 * cols * rows);
  const fg = new Uint8Array(3 * cols * rows).fill(255);
  const bg = new Uint8Array(3 * cols * rows);
  const view = new Uint32Array(runes.buffer);
  view.fill(0x20);
  for (const [at, c] of Object.entries(cells)) {
    const [x, y] = at.split(',').map(Number);
    const i = y * cols + x;
    view[i] = typeof c.rune === 'string' ? c.rune.codePointAt(0) : c.rune;
    if (c.fg) fg.set(c.fg, 3 * i);
    if (c.bg) bg.set(c.bg, 3 * i);
  }
  return { runes, fg, bg };
}

function painter(cols, rows) {
  const canvas = fakeCanvas();
  const p = new Painter(canvas, { devicePixelRatio: 1 });
  p.setGrid(cols, rows, 16);
  return { p, canvas, ctx: canvas.ctx };
}

test('every block and line character the drawing uses can be drawn as rectangles', () => {
  const used = JSON.parse(readFileSync(join(here, 'used-runes.json'), 'utf8'));
  assert.ok(used.length > 20, 'the list is not empty');
  const drawn = new Set(drawnAsRectangles());
  const missing = used.filter((u) => !drawn.has(parseInt(u.slice(2), 16)));
  assert.deepEqual(missing, []);
});

test('block shapes have the right size and stay in the cell', () => {
  const area = (code) => shapeFor(code).rects.reduce((a, [x0, y0, x1, y1]) => a + (x1 - x0) * (y1 - y0), 0);
  assert.equal(area(0x2588), 1); // █
  assert.equal(area(0x2580), 0.5); // ▀
  assert.equal(area(0x2584), 0.5); // ▄
  assert.equal(area(0x258c), 0.5); // ▌
  assert.equal(area(0x2590), 0.5); // ▐
  assert.equal(area(0x2581), 1 / 8); // ▁
  assert.equal(area(0x2587), 7 / 8); // ▇
  assert.equal(area(0x2596), 0.25); // ▖
  assert.equal(area(0x2599), 0.75); // ▙
  assert.equal(area(0x259f), 0.75); // ▟
  for (let code = 0x2580; code <= 0x259f; code++) {
    const s = shapeFor(code);
    assert.ok(s, `U+${code.toString(16)} has a shape`);
    for (const [x0, y0, x1, y1] of s.rects) {
      assert.ok(x0 >= 0 && y0 >= 0 && x1 <= 1 && y1 <= 1 && x1 > x0 && y1 > y0, `U+${code.toString(16)} inside the cell`);
    }
  }
});

test('the left and right halves meet in the middle, and the top and bottom too', () => {
  assert.deepEqual(shapeFor(0x258c).rects, [[0, 0, 0.5, 1]]);
  assert.deepEqual(shapeFor(0x2590).rects, [[0.5, 0, 1, 1]]);
  assert.deepEqual(shapeFor(0x2580).rects, [[0, 0, 1, 0.5]]);
  assert.deepEqual(shapeFor(0x2584).rects, [[0, 0.5, 1, 1]]);
});

test('box lines reach the edges of the cell, so that lines join', () => {
  const span = (code, axis) => {
    const rects = shapeFor(code).rects;
    return [Math.min(...rects.map((r) => r[axis])), Math.max(...rects.map((r) => r[axis + 2]))];
  };
  assert.deepEqual(span(0x2500, 0), [0, 1]); // ─ from the left edge to the right edge
  assert.deepEqual(span(0x2502, 1), [0, 1]); // │ from the top edge to the bottom edge
  assert.deepEqual(span(0x2577, 1), [0.5 - 1 / 16, 1]); // ╷ from the middle down
  const cross = shapeFor(0x253c).rects; // ┼
  assert.equal(cross.length, 4);
  assert.equal(shapeFor(0x2550).rects.length, 4); // ═ is two lines, each in two halves
  assert.equal(shapeFor(0x256c).rects.length, 8); // ╬
});

test('neighbouring blocks are painted with no gap and no overlap, at any cell size', () => {
  for (const size of [9, 13, 16, 17, 23]) {
    const canvas = fakeCanvas();
    const p = new Painter(canvas, { devicePixelRatio: 1 });
    p.setGrid(3, 1, size);
    const { runes, fg, bg } = grid(3, 1, { '0,0': { rune: 0x2588 }, '1,0': { rune: 0x2588 }, '2,0': { rune: 0x2588 } });
    canvas.calls.length = 0;
    p.paint(runes, fg, bg);
    const blocks = canvas.calls.filter((c) => c.op === 'rect' && c.fill === 'rgb(255,255,255)');
    assert.equal(blocks.length, 3);
    assert.equal(blocks[0].x + blocks[0].w, blocks[1].x, `size ${size}`);
    assert.equal(blocks[1].x + blocks[1].w, blocks[2].x, `size ${size}`);
    assert.equal(blocks[0].h, p.ch);
    assert.equal(blocks[0].w, p.cw);
  }
});

test('half blocks of the same cell tile it exactly, at any cell size', () => {
  for (const size of [9, 13, 16, 17, 23]) {
    const { p, ctx } = painter(1, 1);
    p.setGrid(1, 1, size);
    const top = grid(1, 1, { '0,0': { rune: 0x2580, fg: [1, 2, 3] } });
    const low = grid(1, 1, { '0,0': { rune: 0x2584, fg: [4, 5, 6] } });
    ctx.calls.length = 0;
    p.paint(top.runes, top.fg, top.bg);
    p.paint(low.runes, low.fg, low.bg);
    const a = ctx.calls.find((c) => c.fill === 'rgb(1,2,3)');
    const b = ctx.calls.find((c) => c.fill === 'rgb(4,5,6)');
    assert.equal(a.y + a.h, b.y, `size ${size}`);
    assert.equal(a.h + b.h, p.ch, `size ${size}`);
  }
});

test('a shade characters mixes the colour into the background', () => {
  const { p, ctx } = painter(1, 1);
  const { runes, fg, bg } = grid(1, 1, { '0,0': { rune: 0x2592, fg: [200, 100, 0], bg: [0, 0, 100] } });
  ctx.calls.length = 0;
  p.paint(runes, fg, bg);
  assert.ok(ctx.calls.some((c) => c.op === 'rect' && c.fill === 'rgb(100,50,50)'));
});

test('backgrounds of one colour in a row are one rectangle', () => {
  const { p, ctx } = painter(10, 2);
  const { runes, fg, bg } = grid(10, 2, { '4,0': { rune: ' ', bg: [9, 9, 9] } });
  ctx.calls.length = 0;
  p.paint(runes, fg, bg);
  const rects = ctx.calls.filter((c) => c.op === 'rect');
  // Row 0: three runs (0-3, 4, 5-9), row 1: one run.
  assert.equal(rects.length, 4);
  assert.equal(rects[0].w, 4 * p.cw);
  assert.equal(rects[2].w, 5 * p.cw);
});

test('a letter is drawn centred in its cell, whatever the font', () => {
  const { p, ctx } = painter(3, 1);
  const { runes, fg, bg } = grid(3, 1, { '1,0': { rune: 'x', fg: [10, 20, 30] } });
  ctx.calls.length = 0;
  p.paint(runes, fg, bg);
  const t = ctx.calls.find((c) => c.op === 'text');
  assert.equal(t.text, 'x');
  assert.equal(t.fill, 'rgb(10,20,30)');
  const w = ctx.measureText('x').width;
  assert.equal(t.x, p.cw + (p.cw - w) / 2);
});

test('a wide character takes two cells and the second cell is not drawn', () => {
  const { p, ctx } = painter(4, 1);
  const g = grid(4, 1, { '1,0': { rune: '漢' } });
  new Uint32Array(g.runes.buffer)[2] = 0; // the second half
  ctx.calls.length = 0;
  p.paint(g.runes, g.fg, g.bg);
  const texts = ctx.calls.filter((c) => c.op === 'text');
  assert.equal(texts.length, 1);
  assert.equal(texts[0].x, p.cw + (2 * p.cw - ctx.measureText('漢').width) / 2);
});

test('spaces and empty cells draw nothing but their background', () => {
  const { p, ctx } = painter(5, 2);
  const { runes, fg, bg } = grid(5, 2);
  ctx.calls.length = 0;
  p.paint(runes, fg, bg);
  assert.equal(ctx.calls.filter((c) => c.op === 'text').length, 0);
});

test('the canvas is sized in whole device pixels', () => {
  const canvas = fakeCanvas();
  const p = new Painter(canvas, { devicePixelRatio: 2 });
  p.setGrid(80, 24, 15);
  assert.equal(canvas.width, 80 * p.cw);
  assert.equal(canvas.height, 24 * p.ch);
  assert.ok(Number.isInteger(p.cw) && Number.isInteger(p.ch));
  assert.equal(p.cssWidth, canvas.width / 2);
});

test('chooseGrid: a big window gives at most 200x60, with a bigger font', () => {
  const g = chooseGrid(3840, 2160, 0.625);
  assert.ok(g.cols <= MAX_COLS && g.rows <= MAX_ROWS, JSON.stringify(g));
  assert.ok(g.fontSize > 16);
  assert.equal(g.tooSmall, false);
});

test('chooseGrid: a normal window keeps the font and fills with cells', () => {
  const g = chooseGrid(1280, 800, 0.625);
  assert.equal(g.fontSize, 16);
  assert.ok(g.cols >= MIN_COLS && g.rows >= MIN_ROWS);
  const { cw, ch } = cellSize(16, 0.625);
  assert.equal(g.cols, Math.floor(1280 / cw));
  assert.equal(g.rows, Math.floor(800 / ch));
});

test('chooseGrid: a small window gets a smaller font, down to a minimum', () => {
  const g = chooseGrid(640, 400, 0.625);
  assert.ok(g.fontSize < 16 && g.fontSize >= MIN_FONT, JSON.stringify(g));
  assert.ok(g.cols >= MIN_COLS && g.rows >= MIN_ROWS);
  const tiny = chooseGrid(200, 100, 0.625);
  assert.equal(tiny.fontSize, MIN_FONT);
  assert.equal(tiny.tooSmall, true);
  assert.ok(tiny.cols >= 1 && tiny.rows >= 1);
});

test('chooseGrid never returns a size below one cell, or a NaN', () => {
  for (const [w, h] of [[0, 0], [1, 1], [10, 5000], [5000, 10]]) {
    const g = chooseGrid(w, h, 0.6);
    assert.ok(g.cols >= 1 && g.rows >= 1 && Number.isFinite(g.fontSize), `${w}x${h}`);
  }
});
