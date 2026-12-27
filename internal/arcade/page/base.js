// What the two views share: sizes, the generator of noise and of random
// numbers, colours, and the small pictures (sprites).
//
// The page is made of classic scripts that run one after the other, so what
// one defines the next can use. Nothing here touches the document when the
// script is loaded: a function that needs a canvas makes it when it is called,
// so Node can load this file and the simulation of the sediments for the tests.

'use strict';

// The picture is 960 x 540 art pixels, scaled to the window (R2.3).
const VIEW_WIDTH = 960;
const VIEW_HEIGHT = 540;
// The world advances in steps of 1/60 of a second, whatever the rate of the screen (R8.2).
const STEPS_PER_SECOND = 60;
const STEP_SECONDS = 1 / STEPS_PER_SECOND;
const FONT_FAMILY = '"Jersey 15", ui-monospace, monospace';
// Jersey 15 is drawn a little small for its size, so its sizes are scaled up.
const FONT_SCALE = 1.22;

// ---- numbers -------------------------------------------------------------------

const clamp = (v, low, high) => (v < low ? low : v > high ? high : v);
const lerp = (a, b, t) => a + (b - a) * t;
const ease = (t) => t * t * (3 - 2 * t);
// The direction of a turn, as an angle between -PI and PI.
const wrapAngle = (a) => Math.atan2(Math.sin(a), Math.cos(a));

// A number from two integers, the same on every machine: between 0 and 1.
function hash2(a, b = 0) {
  let h = (Math.imul(a | 0, 374761393) + Math.imul(b | 0, 668265263)) | 0;
  h = Math.imul(h ^ (h >>> 13), 1274126177);
  return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
}

// Smooth noise along a line, and on a plane.
function noise1(x, seed = 0) {
  const i = Math.floor(x);
  const f = x - i;
  const u = f * f * (3 - 2 * f);
  return hash2(i, seed) * (1 - u) + hash2(i + 1, seed) * u;
}

function noise2(x, y, seed = 0) {
  const i = Math.floor(y);
  const f = y - i;
  const u = f * f * (3 - 2 * f);
  return noise1(x, seed + i * 57) * (1 - u) + noise1(x, seed + (i + 1) * 57) * u;
}

// The generator of random numbers of the particles: a small one (mulberry32)
// with a seed, so that the same steps give the same state (R8.2).
function createRandom(seed) {
  let state = seed >>> 0;
  return function random() {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// The cells of a Voronoi diagram, for the look of rock and soil: the distance
// between the two nearest points, the offset to the nearest, and its number.
function voronoi(x, y, cellWidth, cellHeight, seed) {
  const gx = x / cellWidth;
  const gy = y / cellHeight;
  const ix = Math.floor(gx);
  const iy = Math.floor(gy);
  let nearest = 9;
  let second = 9;
  let dx = 0;
  let dy = 0;
  let id = 0;
  for (let j = -1; j < 2; j++) {
    for (let i = -1; i < 2; i++) {
      const cx = ix + i;
      const cy = iy + j;
      const h = hash2(cx + seed * 131, cy);
      const px = cx + 0.15 + h * 0.7 - gx;
      const py = cy + 0.15 + ((h * 97) % 1) * 0.7 - gy;
      const d = px * px + py * py;
      if (d < nearest) {
        second = nearest;
        nearest = d;
        dx = px;
        dy = py;
        id = h;
      } else if (d < second) {
        second = d;
      }
    }
  }
  return [Math.sqrt(second) - Math.sqrt(nearest), dx, dy, id];
}

// A 4 x 4 ordered dither, from -0.47 to 0.47.
const DITHER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5].map((v) => v / 16 - 0.47);
const dither = (x, y) => DITHER[(y & 3) * 4 + (x & 3)];

// ---- colours -------------------------------------------------------------------

// A colour is [red, green, blue], each from 0 to 255.
const rgb = (hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
const css = (c, alpha = 1) => `rgba(${c[0] | 0},${c[1] | 0},${c[2] | 0},${alpha})`;
const scaleColor = (c, k) => c.map((v) => clamp(v * k, 0, 255));
const mixColors = (a, b, t) => a.map((v, i) => lerp(v, b[i], t));
const WHITE = [255, 255, 255];
// The same brightness, with no colour: for what is not highlighted (R7.2).
const toGrey = (c) => {
  const y = 0.3 * c[0] + 0.59 * c[1] + 0.11 * c[2];
  return [y, y, y];
};
// A colour as it shows when one person is highlighted: the person's own, or grey for the others.
// A negative highlight is no highlight. A person of -1 is nobody in particular, and grey.
const tint = (highlight, person, color) => (highlight < 0 || person === highlight ? color : toGrey(color));

function hslToRgb(h, s, l) {
  const f = (n) => {
    const k = (n + h * 12) % 12;
    return 255 * (l - s * Math.min(l, 1 - l) * Math.max(-1, Math.min(k - 3, 9 - k, 1)));
  };
  return [f(0), f(8), f(4)];
}

// The colours of the rock, for each year (the strata): five shades, dark to light.
const STRATA = [
  ['#1f1414', '#38211c', '#573226', '#7a4a32', '#a87048'],
  ['#1b1326', '#2f1f3d', '#4b2f57', '#6d4672', '#9c6c94'],
  ['#0d1c26', '#15303a', '#1f4a50', '#30696a', '#55998f'],
  ['#11162b', '#1d2745', '#2e3c66', '#465a8a', '#728aba'],
  ['#26110f', '#451d18', '#6b2f22', '#944a2f', '#c87a48'],
  ['#141c14', '#233021', '#384a2d', '#55693b', '#869a56'],
].map((shades) => shades.map(rgb));

// The colours of the people, and of the types of file (the first five). Past the
// twelfth person, colours are made from the number.
const PALETTE = ['#ff5a4e', '#35c8ff', '#ffc23d', '#7bea5c', '#c77dff', '#ff7ac0', '#3fe6c0', '#ff8f3f', '#8b9dff', '#d8f05a', '#ff9e9e', '#5fb0a8'].map(rgb);
const GREY = [150, 150, 170];
const extraColors = new Map();
function personColor(n) {
  if (n < PALETTE.length) return PALETTE[n];
  if (!extraColors.has(n)) extraColors.set(n, hslToRgb(hash2(n, 9), 0.42, 0.68));
  return extraColors.get(n);
}

// ---- canvases and sprites ------------------------------------------------------

function makeCanvas(width, height, options) {
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d', options);
  ctx.imageSmoothingEnabled = false;
  return { canvas, ctx };
}

// A filled rectangle with the corner rounded down to a whole pixel.
function fillRect(ctx, color, x, y, w, h) {
  ctx.fillStyle = color;
  ctx.fillRect(x | 0, y | 0, w, h);
}

// A small diamond, for a crystal or a block that flies.
function fillDiamond(ctx, x, y, size, color) {
  ctx.fillStyle = css(color);
  const s = Math.max(1, Math.round(size));
  for (let j = -s; j <= s; j++) {
    const w = s - Math.abs(j);
    ctx.fillRect((x | 0) - w, (y | 0) + j, w * 2 + 1, 1);
  }
}

// The miner, in 13 x 13 pixels: h hat, H light on the hat, y lamp, k boots and
// hair, s skin, S shadow on the skin, w beard, r b shirt and trousers.
const MINER = [
  '    hhhhh    ',
  '   hHHhhhh   ',
  '  hHhhhhhhyy ',
  '  kkkkkkkkk  ',
  '   ssssks    ',
  '   sssssS    ',
  '    wwwS     ',
  '   rrbbrr    ',
  '  rrrbbrrss  ',
  '  sRbbbbRs   ',
  '   bbbbbb    ',
  '   bb  bb    ',
  '  kkk  kkk   ',
];

const minerSprites = new Map();
// The miner of a person, facing right, or left when flipped. A person is a number.
function minerSprite(person, flipped, grey = false) {
  const id = person * 4 + (flipped ? 1 : 0) + (grey ? 2 : 0);
  if (minerSprites.has(id)) return minerSprites.get(id);
  const { canvas, ctx } = makeCanvas(15, 15);
  const base = grey ? toGrey(personColor(person)) : personColor(person);
  const colors = {
    h: css(base), H: css(mixColors(base, WHITE, 0.5)), y: '#fffbd0', k: '#171522', s: grey ? '#b9b9b9' : '#f2bd92', S: grey ? '#8a8a8a' : '#c98662',
    w: hash2(person, 5) < 0.5 ? '#e8e2d8' : grey ? '#6a6a6a' : '#7a4a30', r: css(scaleColor(base, 0.62)), R: css(scaleColor(base, 0.42)), b: grey ? '#555a66' : '#3d5590',
  };
  const paint = (offsetX, offsetY, colorOf) => {
    MINER.forEach((row, j) => {
      [...row].forEach((k, i) => {
        if (k === ' ') return;
        ctx.fillStyle = colorOf(k);
        ctx.fillRect((flipped ? 12 - i : i) + 1 + offsetX, j + 1 + offsetY, 1, 1);
      });
    });
  };
  for (const [dx, dy] of [[1, 0], [-1, 0], [0, 1], [0, -1]]) paint(dx, dy, () => '#0c0a16'); // the outline
  paint(0, 0, (k) => colors[k]);
  minerSprites.set(id, canvas);
  return canvas;
}

// The grey miner of the other authors.
let greyMiner = null;
function greyMinerSprite() {
  if (!greyMiner) {
    const { canvas, ctx } = makeCanvas(15, 15);
    ctx.filter = 'grayscale(1)';
    ctx.drawImage(minerSprite(0, false), 0, 0);
    greyMiner = canvas;
  }
  return greyMiner;
}

// ---- text ----------------------------------------------------------------------

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];

const formatNumber = (n) => n.toLocaleString('en');

// The date of a point in time, in UTC, as the page shows it: with the day
// when the intervals are shorter than five days.
function formatDate(seconds, withDay) {
  const d = new Date(seconds * 1000);
  if (!Number.isFinite(d.getTime())) return '?';
  return (withDay ? d.getUTCDate() + ' ' : '') + MONTHS[d.getUTCMonth()] + ' ' + d.getUTCFullYear();
}

// A time as "3 days", "5 months" or "2.5 years".
function ageText(days) {
  if (days < 45) return Math.max(1, Math.round(days)) + (days < 1.5 ? ' day' : ' days');
  if (days < 700) return Math.round(days / 30.4) + ' months';
  return (days / 365.25).toFixed(1).replace(/\.0$/, '') + ' years';
}

const plural = (n, one, many) => (n === 1 ? one : many);

// ---- the steps -------------------------------------------------------------------------

// Turns the time of the frames into whole steps (R8.2, R8.3). The time of each frame, times the
// speed, is added to a debt, and the steps are those that the debt pays: at most eight in a frame,
// and a debt of at most a second is kept, so that after a stall the show goes on from where it was
// and does not run for minutes to catch up. A step is never skipped: what is not paid yet is paid later.
class StepClock {
  constructor(maxPerFrame = 8, maxDebt = STEPS_PER_SECOND) {
    this.maxPerFrame = maxPerFrame;
    this.maxDebt = maxDebt;
    this.debt = 0;
  }

  // The number of steps to make for a frame that lasted this long, at this speed.
  pay(elapsedSeconds, speed) {
    this.debt = Math.min(this.maxDebt, this.debt + elapsedSeconds * STEPS_PER_SECOND * speed);
    const steps = Math.min(this.maxPerFrame, Math.floor(this.debt));
    this.debt -= steps;
    return steps;
  }
}
