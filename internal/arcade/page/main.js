// The page: it reads the data, makes the two views, runs the loop of steps, draws the
// text over the picture and answers the controls.

'use strict';

const SPEEDS = [0.5, 1, 2, 4];
// The words of a person who is not highlighted are grey and this much as bright, so that those of
// the highlighted person stand out at a glance (R7.2).
const DIMMED = 0.38;
const REDRAW_FRAMES = 30; // after a change by hand, the picture is drawn this many frames

// ---- the text ------------------------------------------------------------------------

// Draws text on the layer over the picture, at the resolution of the screen. Sizes are
// those of the art pixels; the coordinates are those of the screen, in CSS pixels.
class TextPainter {
  constructor(canvas) {
    this.canvas = canvas;
    this.ctx = canvas.getContext('2d');
    this.scale = 1; // screen pixels for one art pixel
  }

  // Makes ready for a picture of this width, in CSS pixels. Gives its height.
  begin(width) {
    const ratio = window.devicePixelRatio || 1;
    const height = (width * 9) / 16;
    if (this.canvas.width !== Math.floor(width * ratio)) {
      this.canvas.width = Math.floor(width * ratio);
      this.canvas.height = Math.floor(height * ratio);
    }
    this.scale = width / VIEW_WIDTH;
    this.width = width;
    this.height = height;
    this.ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    this.ctx.clearRect(0, 0, width, height);
    this.ctx.textBaseline = 'middle';
    return height;
  }

  fontSize(size, minimum = 10) {
    return Math.max(minimum, size * this.scale) * FONT_SCALE;
  }

  setFont(size, minimum, bold) {
    this.ctx.font = `${bold ? '600 ' : ''}${this.fontSize(size, minimum)}px ${FONT_FAMILY}`;
  }

  // One line of text with a dark outline.
  text(s, x, y, size, color, align = 'left', minimum, bold) {
    const ctx = this.ctx;
    this.setFont(size, minimum, bold);
    ctx.textAlign = align;
    ctx.lineJoin = 'round';
    ctx.lineWidth = Math.max(2.5, 3.5 * this.scale);
    ctx.strokeStyle = 'rgba(6,6,18,.82)';
    ctx.strokeText(s, x, y);
    ctx.fillStyle = color;
    ctx.fillText(s, x, y);
  }

  // The width of a text in art pixels, in the font that is set.
  measure(s) {
    return this.ctx.measureText(s).width / this.scale;
  }

  // Shortens a text to a width in screen pixels, with an ellipsis.
  fit(s, maxWidth) {
    const ctx = this.ctx;
    if (ctx.measureText(s).width <= maxWidth) return s;
    while (s.length > 2 && ctx.measureText(s + '…').width > maxWidth) s = s.slice(0, -1);
    return s + '…';
  }

  fillRect(color, x, y, w, h) {
    this.ctx.fillStyle = color;
    this.ctx.fillRect(x, y, w, h);
  }
}

// The name of the repository, with its years taken off the end: "redis (2009-2021)" is "redis".
const titleOf = (name) => name.replace(/[\s(_-]*\d{4}.*$/, '');

const subtitleOf = (data) =>
  `${formatNumber(data.commits)} ${plural(data.commits, 'commit', 'commits')} · ${formatNumber(data.people.length)} ${plural(data.people.length, 'author', 'authors')}`;

// The date of an interval, and the commits so far.
function drawDateAndCount(painter, data, view) {
  const u = painter.scale;
  const interval = Math.min(data.counts.length - 1, view.position | 0);
  const when = data.first + interval * data.size;
  painter.text(formatDate(when, data.size < 4e5), 14 * u, 20 * u, 19, '#fff3d6', 'left', 12, true);
  let commits = 0;
  for (let b = 0; b <= interval; b++) commits += data.counts[b];
  painter.text(`${formatNumber(commits)} ${plural(commits, 'commit', 'commits')}`, 14 * u, 41 * u, 13, '#ffc36a', 'left', 10);
}

// The bar at the foot: who made the largest commit of the last interval that has a subject, and its subject.
function drawCaption(painter, data, view) {
  const u = painter.scale;
  let b = Math.min(data.counts.length - 1, view.position | 0);
  while (b > 0 && !data.captions[b][1]) b--;
  const [person, subject] = data.captions[b];
  if (!subject || person < 0 || view.look) return;
  const { width, height } = painter;
  painter.fillRect('rgba(8,8,22,.72)', 0, height - 30 * u, width, 30 * u);
  painter.fillRect(css(tint(data.highlight, person, personColor(person))), 0, height - 30 * u, 4 * u, 30 * u);
  painter.setFont(13, 10);
  painter.text(painter.fit(data.people[person] + ': ' + subject, 880 * u), 14 * u, height - 15 * u, 13, '#e9e6ff', 'left', 10);
}

function drawTitleCard(painter, data, y, fade) {
  const u = painter.scale;
  painter.ctx.globalAlpha = fade;
  painter.text(titleOf(data.name), 480 * u, y * u, 64, '#fff3d6', 'center', 26, true);
  painter.text(subtitleOf(data), 480 * u, (y + 46) * u, 18, '#ffc9a0', 'center', 11);
  painter.ctx.globalAlpha = 1;
}

// ---- the text of the authors view -----------------------------------------------------

const DAY_SECONDS = 86400;

// How many commits of each type there are in the whole history, the most first.
function kindsByChanges(mine) {
  if (!mine.kindOrder) {
    const totals = new Map();
    for (const list of mine.data.authors.cells) {
      for (const cell of list) for (let i = 2; i < cell.length; i += 2) totals.set(cell[i], (totals.get(cell[i]) || 0) + cell[i + 1]);
    }
    mine.kindOrder = [...totals].sort((a, b) => b[1] - a[1]).map((q) => q[0]);
  }
  return mine.kindOrder;
}

function drawAuthorsText(painter, view, data) {
  const { mine } = view;
  const position = view.position;
  const camera = view.camera + view.look;

  if (view.overview <= 0) {
    drawYearMarks(painter, mine, position, camera);
    drawKeywords(painter, view, data, camera);
    if (view.intro >= 1 || position > 0) drawShaftNames(painter, view, data, camera);
    if (position < 4 && !view.look) drawTitleCard(painter, data, 120, clamp(4 - position, 0, 1));
    else {
      drawDateAndCount(painter, data, view);
      drawLegend(painter, mine, data);
      drawCaption(painter, data, view);
    }
    drawMinimap(painter, view, camera);
  }
  if (view.overview > 0.75) drawWholeSection(painter, view, data);
}

// The years, or the months, as dashed lines across the rock.
function drawYearMarks(painter, mine, position, camera) {
  const u = painter.scale;
  const { height } = painter;
  for (const [label, interval] of mine.marks) {
    const y = (interval * ROWS_PER_INTERVAL - camera) * u;
    if (y > 76 * u && y < height - 20 && interval <= position + 18) {
      painter.ctx.fillStyle = 'rgba(255,226,170,.16)';
      for (let x = 0; x < 900 * u; x += 9 * u) painter.ctx.fillRect(x, y, 4 * u, Math.max(1, u));
      painter.text(String(label), 8 * u, y - 12 * u, 20, 'rgba(255,228,176,.8)', 'left', 12, true);
    }
  }
}

// The words in the shafts, at their depth, fading as the dig goes on.
function drawKeywords(painter, view, data, camera) {
  const { mine } = view;
  const u = painter.scale;
  const ctx = painter.ctx;
  const used = [];
  const front = view.position * ROWS_PER_INTERVAL;
  for (const [interval, lane, person, text, score] of data.authors.keywords) {
    const depth = (interval + 1.4) * ROWS_PER_INTERVAL;
    if (depth > front - 20) continue;
    const y0 = depth - camera;
    if (y0 < -20 || y0 > VIEW_HEIGHT - 34) continue;
    const age = (front - 20 - depth) / ROWS_PER_INTERVAL;
    const size = score > 6 ? 16 : 13;
    const slot = mine.slot[lane][1] - mine.slot[lane][0];
    painter.setFont(size, 9);
    const shown = painter.fit(text, Math.max(118, slot * 1.5) * u);
    const w = painter.measure(shown);
    const x = clamp(mine.centerX[lane][Math.min(mine.height, depth | 0)], w / 2 + 6, 900 - w / 2);
    let y = y0;
    for (const o of used) if (Math.abs(o[0] - x) < (o[2] + w) / 2 + 4 && Math.abs(o[1] - y) < 14) y = o[1] + 15;
    if (y > front - camera - 12) continue;
    used.push([x, y, w]);
    const fade = clamp(age / 34, 0, 1);
    const dim = data.highlight >= 0 && person !== data.highlight ? DIMMED : 1;
    ctx.globalAlpha = clamp(age * 1.2, 0, 1) * lerp(1, 0.5, fade) * dim;
    const pale = tint(data.highlight, person, [255, 243, 206]);
    painter.text(shown, x * u, (y - Math.max(0, 1 - age) * 5) * u, size, css(mixColors(pale, tint(data.highlight, person, [170, 164, 214]), fade)), 'center', 9);
    ctx.globalAlpha = 1;
  }
}

// The name of the person at the top of each dig that is open.
function drawShaftNames(painter, view, data, camera) {
  const { mine } = view;
  const u = painter.scale;
  const { height } = painter;
  const interval = Math.min(mine.intervals - 1, view.position | 0);
  for (let k = 0; k < mine.laneCount; k++) {
    const y = (view.position * ROWS_PER_INTERVAL - camera + 20 + (k & 1) * 16) * u;
    if (!mine.open[k][interval] || y > height - 46 * u) continue;
    const name = mine.nameAt(k, interval);
    if (!name) continue;
    const dominant = view.crew(k)[0];
    const span = mine.spanAt(k, interval);
    painter.setFont(11, 8.5);
    const width = (mine.slot[k][1] - mine.slot[k][0]) * 1.4 * u;
    const grey = mine.highlight >= 0 && !(span && span[2] === mine.highlight);
    const color = dominant && !grey ? css(mixColors(personColor(dominant[0]), WHITE, 0.45)) : '#7f86a0';
    painter.text(painter.fit(name, width), ((mine.slot[k][0] + mine.slot[k][1]) / 2) * u, y, 11, color, 'center', 8.5);
  }
}

// What the colours of the crystals are.
function drawLegend(painter, mine, data) {
  const u = painter.scale;
  kindsByChanges(mine).forEach((kind, i) => {
    const y = (20 + i * 17) * u;
    painter.fillRect('rgba(6,6,18,.8)', 887 * u, y - 5 * u, 10 * u, 10 * u);
    painter.fillRect(css(personColor(kind)), 888.5 * u, y - 3.5 * u, 7 * u, 7 * u);
    painter.text(data.authors.kinds[kind], 881 * u, y, 13, '#f2ecff', 'right', 9);
  });
}

// A thin picture of the whole mine at the side, with the part that is in view.
function drawMinimap(painter, view, camera) {
  const { mine } = view;
  const u = painter.scale;
  const ctx = painter.ctx;
  const v = mine.overview();
  const x = 912 * u;
  const w = 38 * u;
  const top = 14 * u;
  const h = (VIEW_HEIGHT - 62) * u;
  ctx.imageSmoothingEnabled = true;
  painter.fillRect('rgba(6,6,18,.85)', x - 2, top - 2, w + 4, h + 4);
  ctx.drawImage(v.albedo, MINE_LEFT, v.top, MINE_RIGHT - MINE_LEFT, v.rows, x, top, w, h);
  const reached = top + (view.position / mine.intervals) * h;
  painter.fillRect('rgba(6,6,18,.86)', x, reached, w, top + h - reached);
  ctx.strokeStyle = '#ffe2a8';
  ctx.lineWidth = 1.5;
  const from = top + clamp(camera / mine.height, 0, 1) * h;
  const to = top + clamp((camera + VIEW_HEIGHT) / mine.height, 0, 1) * h;
  ctx.strokeRect(x - 2, from, w + 4, Math.max(3, Math.min(reached, to) - from));
}

// The whole section: the years along the side, the names of the people in their shafts and the words.
function drawWholeSection(painter, view, data) {
  const { mine } = view;
  const u = painter.scale;
  const v = mine.overview();
  const position = view.position;
  for (const [label, interval] of mine.marks) {
    const y = (v.top + (interval / mine.intervals) * v.rows) * u;
    painter.fillRect('rgba(255,226,170,.35)', 898 * u, y, 8 * u, 1);
    painter.text(String(label), 910 * u, y, 14, '#ffe4b0', 'left', 9);
  }
  const spans = [];
  mine.lanes.forEach((lane, k) => lane.spans.forEach((s) => spans.push([s, k])));
  spans.sort((a, b) => b[0][3] - a[0][3]);
  const placed = [];
  for (const [span, k] of spans) {
    const width = mine.slot[k][1] - mine.slot[k][0];
    const y = v.top + (Math.max(0, span[0]) / mine.intervals) * v.rows + 8;
    const x = (mine.slot[k][0] + mine.slot[k][1]) / 2;
    const crowd = mine.laneCount < 9 ? 0.45 : 0.62;
    if (span[0] > position || placed.some((p) => Math.abs(p[1] - y) < 11 && Math.abs(p[0] - x) < (p[2] + width) * crowd)) continue;
    placed.push([x, y, width]);
    painter.setFont(11, 8);
    const name = span[2] >= 0 ? data.people[span[2]] : OTHER_AUTHORS;
    const grey = mine.highlight >= 0 && span[2] !== mine.highlight;
    painter.text(painter.fit(name, width * 1.12 * u), x * u, y * u, 12, grey ? '#cfcfd6' : '#fff3d6', 'center', 8.5, true);
  }
  const words = [...data.authors.keywords].sort((a, b) => b[4] - a[4]);
  for (const [interval, lane, person, text] of words) {
    const y = v.top + ((interval + 1.4) / mine.intervals) * v.rows;
    const width = mine.slot[lane][1] - mine.slot[lane][0];
    painter.setFont(9.5, 8);
    const shown = painter.fit(text, Math.max(60, width) * u);
    const w = painter.measure(shown);
    const x = (mine.slot[lane][0] + mine.slot[lane][1]) / 2;
    if (interval > position || w < 12 || placed.some((p) => Math.abs(p[1] - y) < 12 && Math.abs(p[0] - x) < ((p[3] || p[2]) + w) / 2 + 3)) continue;
    placed.push([x, y, width, w]);
    painter.text(shown, x * u, y * u, 9.5, data.highlight >= 0 && person !== data.highlight ? '#a9a9b6' : '#cfc8f2', 'center', 8);
  }
}

// ---- the text of the sediments view ---------------------------------------------------------

function drawSedimentsText(painter, view, data) {
  const { sim } = view;
  const u = painter.scale;
  const ctx = painter.ctx;
  const clock = view.clock;
  drawShaftLabels(painter, sim);
  if (view.intro >= 1 || view.position > 0) drawWalkerNames(painter, view, sim);
  drawFallingWords(painter, view, sim, clock);
  if (view.position < 4) drawTitleCard(painter, data, 190, clamp(4 - view.position, 0, 1));
  else drawDateAndCount(painter, data, view);
  if (view.position >= 4 * (view.intervals / 400) || view.position >= 4) {
    drawAgeLegend(painter, sim);
    const each = sim.each;
    painter.text(
      `${each > 1 ? 'about ' : ''}${formatNumber((sim.fileCount || 0) * each)} files · median age ${ageText(sim.medianDays || 0)}` + (each > 1 ? ` · 1 block = ${each} files` : ''),
      14 * u, 59 * u, 12, '#c9b8ff', 'left', 9,
    );
    drawRisingNote(painter, sim, clock);
  }
  drawCaption(painter, data, view);
  ctx.globalAlpha = 1;
}

// The name of each shaft under it, on two rows so that they do not meet.
function drawShaftLabels(painter, sim) {
  const u = painter.scale;
  const ctx = painter.ctx;
  const shown = [];
  for (let k = 0; k < sim.groupCount; k++) if (sim.shaftWidth[k] >= 16 && sim.stacks[k]) shown.push([k, sim.shaftX[k] + sim.shaftWidth[k] / 2]);
  shown.forEach(([k, centre], j) => {
    const width = sim.shaftWidth[k];
    const before = shown[j - 2] ? shown[j - 2][1] : -centre;
    const after = shown[j + 2] ? shown[j + 2][1] : 2 * VIEW_WIDTH - centre;
    const room = Math.min(centre - before, after - centre, 2 * centre, 2 * (VIEW_WIDTH - centre), width + 110) - 8;
    painter.setFont(11, 8.5);
    ctx.globalAlpha = clamp((width - 16) / 14, 0, 1);
    painter.text(painter.fit(sim.groups[k], room * u), centre * u, (495 + (j & 1) * 11) * u, 11, '#d9c8ea', 'center', 8.5);
    ctx.globalAlpha = 1;
  });
}

// The names of the people on the walkway: those who work first, each on the row it kept.
function drawWalkerNames(painter, view, sim) {
  const u = painter.scale;
  const ctx = painter.ctx;
  const working = (w) => w.queue.length || view.clock - w.threwAt < 0.8 || (!view.playing && sim.interval - w.lastWork <= 4);
  const list = [...sim.walkers.values()].sort((a, b) => !!working(b) - !!working(a) || a.person - b.person);
  const rows = [];
  for (const w of list) {
    painter.setFont(12, 9);
    const shown = painter.fit(sim.walkerName(w.person), Math.min(200, (VIEW_WIDTH - 20) / list.length - 6) * u);
    w.labelWidth = painter.measure(shown) + 12;
    const x = clamp(w.x - 6, w.labelWidth / 2, VIEW_WIDTH - w.labelWidth / 2);
    const free = (row) => !(row && x - w.labelWidth / 2 < 215) && !rows.some((o) => o[2] === row && Math.abs(o[0] - x) < (o[1] + w.labelWidth) / 2 - 6);
    let row = [w.labelRow || 0, 0, 1].find(free);
    w.labelFade = clamp((w.labelFade ?? 1) + (row === undefined ? -0.34 : 0.2), 0, 1);
    if (row === undefined) row = w.labelRow || 0;
    else {
      w.labelRow = row;
      rows.push([x, w.labelWidth, row]);
    }
    if (w.labelFade <= 0) continue;
    ctx.globalAlpha = w.alpha * w.labelFade * (working(w) ? 1 : 0.5);
    const color = w.person < 0 || view.isGrey(w.person) ? '#b9b6cc' : css(mixColors(personColor(w.person), WHITE, 0.35));
    painter.text(shown, x * u, (WALKWAY - 33 - row * 13) * u, 12, color, 'center', 9);
    ctx.globalAlpha = 1;
  }
}

// The keywords that are fired with the changes, and fall slowly down the shaft.
function drawFallingWords(painter, view, sim, clock) {
  const u = painter.scale;
  const ctx = painter.ctx;
  for (const q of sim.words) {
    const p = (clock - q.time) / 3.2;
    const a = Math.min(1, p / 0.17);
    const width = sim.targetWidth[q.group];
    if (width) q.x = lerp(q.x, sim.targetX[q.group] + width / 2, 0.2);
    painter.setFont(15, 9.5);
    const w = painter.measure(q.text);
    const x = clamp(lerp(q.fromX, q.x, a), w / 2 + 5, VIEW_WIDTH - w / 2 - 5);
    const y = a < 1
      ? lerp(q.fromY, WALKWAY + 16, a) - (q.kind ? 0 : sim.arcHeight(q.x - q.fromX) * 4 * a * (1 - a))
      : WALKWAY + 16 + ((p - 0.17) / 0.83) * 225;
    const dim = view.isGrey(q.person) ? DIMMED : 1;
    ctx.globalAlpha = clamp((p - 0.1) * 11, 0, 1) * clamp((1 - p) * 1.5, 0, 1) ** 1.3 * dim;
    const base = view.isGrey(q.person) ? toGrey(personColor(q.person)) : personColor(q.person);
    painter.text(q.text, x * u, y * u, 15, css(mixColors(base, [255, 250, 225], 0.62)), 'center', 9.5);
    ctx.globalAlpha = 1;
  }
}

// What the colours of the blocks mean, from the oldest to the newest at the right.
function drawAgeLegend(painter, sim) {
  const u = painter.scale;
  let x = 946;
  for (const [color, label] of [...sim.ages].reverse()) {
    painter.setFont(11, 9);
    painter.fillRect('rgba(6,6,18,.8)', (x - 1.5) * u, (16 - 5) * u, 10 * u, 10 * u);
    painter.fillRect(css(HEAT_COLORS[color | 0]), x * u, (16 - 3.5) * u, 7 * u, 7 * u);
    painter.text(label, (x - 5) * u, 16 * u, 11, '#f2ecff', 'right', 9);
    x -= painter.measure(label) + 22;
  }
}

// A file that was still for a long time and was changed again: a note at the top.
function drawRisingNote(painter, sim, clock) {
  const note = sim.note;
  if (!note || clock - note.time >= 2.2) return;
  const u = painter.scale;
  const ctx = painter.ctx;
  ctx.globalAlpha = clamp((2.2 - (clock - note.time)) * 3, 0, 1);
  painter.setFont(17, 11, true);
  const path = sim.paths[note.file].split('/').slice(-2).join('/');
  painter.text(painter.fit(path, 430 * u), 600 * u, 38 * u, 17, '#fff0b8', 'center', 11, true);
  painter.text(`comes back after ${ageText(note.days)}`, 600 * u, 57 * u, 13, '#ff9a5c', 'center', 9);
  ctx.globalAlpha = 1;
}

// ---- the page ------------------------------------------------------------------------

const SECTION_LABELS = ['See the whole section', 'Back to the mine'];

const HOW = {
  authors: (data) => {
    const days = Math.max(14, (10 * data.size) / DAY_SECONDS);
    const stop = days < 15 ? 'two weeks' : days < 60 ? Math.round(days / 7) + ' weeks' : Math.round(days / 30) + ' months';
    return [
      'One shaft = one person.',
      ` Wide means many commits in those days, only the ladder a short pause, solid rock no commits for more than ${stop}. ` +
        'The words come from the commit messages of that time. Crystals have the colour of the type of file.',
    ];
  },
  sediments: () => [
    'One block = one file.',
    ' Each stands in the shaft of its folders, and the people on the walkway fire the changes at it: a block that arrives lies on top, white hot. ' +
      'A block that is left alone sinks, cools and becomes a fossil; if someone takes it up again, it rises from the bottom. ' +
      'The words that fall come from the commit messages. Shafts open and widen only when they are needed.',
  ],
};

class Page {
  constructor(data) {
    this.data = data;
    this.views = {};
    this.view = null;
    this.speed = 1;
    this.stepClock = new StepClock();
    this.pointer = null; // where the pointer is on the stage, in CSS pixels, or null
    this.hover = null; // the frame round what is under the pointer, in art pixels
    this.dirty = REDRAW_FRAMES;
    this.last = 0;
    this.visible = true;
    this.picture = document.getElementById('picture');
    this.text = new TextPainter(document.getElementById('text'));
    this.stage = document.getElementById('stage');
    const layer = () => makeCanvas(VIEW_WIDTH, VIEW_HEIGHT, { alpha: false });
    const albedo = layer();
    const emissive = layer();
    const occlusion = makeCanvas(VIEW_WIDTH / 4, VIEW_HEIGHT / 4, { alpha: false });
    this.canvases = { albedo: albedo.canvas, emissive: emissive.canvas, occlusion: occlusion.canvas };
    this.surface = { albedo: albedo.ctx, emissive: emissive.ctx, occlusion: occlusion.ctx };
    try {
      this.light = new LightPipeline(this.picture);
    } catch (error) {
      this.light = null; // no WebGL 2: the same picture, with no light effects
    }
    this.startPlaying = !window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  }

  // The view of a kind, made when first wanted.
  viewOf(kind) {
    if (!this.views[kind]) this.views[kind] = kind === 'sediments' ? new SedimentsView(this.data) : new AuthorsView(this.data);
    return this.views[kind];
  }

  // Shows a view, at the place of the one that was shown. A first view starts at the beginning.
  show(kind) {
    const before = this.view;
    const view = this.viewOf(kind);
    const position = before ? Math.min(before.position, view.intervals - 1) : 0;
    const playing = before ? before.playing : this.startPlaying;
    this.view = view;
    if (position > 0 || before) view.seek(position);
    if (playing) view.play();
    this.describe();
    this.dirty = REDRAW_FRAMES;
  }

  // One step of the world.
  step() {
    this.view.step();
  }

  // Makes the steps that the time of a frame pays for.
  run(elapsedSeconds) {
    const steps = this.stepClock.pay(elapsedSeconds, this.speed);
    for (let i = 0; i < steps; i++) this.step();
    return steps;
  }

  // Draws the picture and its text.
  render() {
    const view = this.view;
    const { lights, camera, ambient } = view.draw(this.surface);
    if (this.light) this.light.frame(this.canvases, lights, camera, ambient, view.clock % 600);
    else drawPlain(this.picture, this.canvases);
    this.drawText();
    this.updateTip();
  }

  // The box that tells what is under the pointer: the lines are text, and the box stays in the picture (R2.10).
  updateTip() {
    const tip = document.getElementById('tip');
    const width = this.stage.clientWidth;
    const found = this.pointer && width ? this.view.describeAt(this.pointer.x / (width / VIEW_WIDTH), this.pointer.y / (width / VIEW_WIDTH)) : null;
    this.hover = found ? found.frame : null;
    if (!found) {
      tip.hidden = true;
      return;
    }
    tip.replaceChildren(
      ...found.lines.map((line) => {
        const row = document.createElement('div');
        row.textContent = line.text;
        if (line.heading) row.className = 'heading';
        if (line.color) row.style.color = css(line.color);
        return row;
      }),
    );
    tip.hidden = false;
    const height = this.stage.clientHeight;
    tip.style.left = clamp(this.pointer.x + 14, 4, Math.max(4, width - tip.offsetWidth - 6)) + 'px';
    tip.style.top = clamp(this.pointer.y + 14, 4, Math.max(4, height - tip.offsetHeight - 6)) + 'px';
  }

  // Goes to a position, and goes on playing when it was playing.
  jumpTo(position) {
    const view = this.view;
    const was = view.playing;
    view.seek(position);
    if (was && !view.done) view.play();
    this.dirty = REDRAW_FRAMES;
  }

  // Moves by seconds of the show at speed 1x.
  skip(seconds) {
    const view = this.view;
    this.jumpTo(view.positionAt(view.secondsAt(view.position) + seconds));
  }

  drawText() {
    const view = this.view;
    if (!this.stage.clientWidth) return;
    this.text.begin(this.stage.clientWidth);
    if (view.kind === 'sediments') drawSedimentsText(this.text, view, this.data);
    else drawAuthorsText(this.text, view, this.data);
    if (this.hover) {
      const ctx = this.text.ctx;
      const u = this.text.scale;
      ctx.strokeStyle = 'rgba(255,240,200,.9)';
      ctx.lineWidth = 1.5;
      ctx.strokeRect(this.hover.x * u, this.hover.y * u, this.hover.w * u, this.hover.h * u);
    }
  }

  // The texts that go with the view: how to read it, and the numbers of authors.
  describe() {
    const kind = this.view.kind;
    const how = document.getElementById('how');
    const [bold, rest] = HOW[kind](this.data);
    const strong = document.createElement('strong');
    strong.textContent = bold;
    how.replaceChildren(strong, document.createTextNode(rest));
    const extra = document.getElementById('extra');
    const { people, shown } = this.data.authors;
    extra.textContent = kind === 'authors' ? `Authors: ${formatNumber(people)}. With a shaft of their own: ${formatNumber(shown)}.` : '';
    document.getElementById('section').hidden = kind === 'sediments';
    document.querySelectorAll('#views button').forEach((b) => b.setAttribute('aria-pressed', String(b.dataset.view === kind)));
    const slider = document.getElementById('position');
    slider.max = String(this.view.intervals - 1);
  }

  // Keeps the controls in step with the view.
  syncControls() {
    const view = this.view;
    document.getElementById('play').textContent = view.playing ? 'Pause' : 'Play';
    const slider = document.getElementById('position');
    slider.value = String(view.position);
    document.getElementById('section').textContent = SECTION_LABELS[view.overviewGoal ? 1 : 0];
    document.getElementById('speed').textContent = `Speed ${this.speed}×`;
  }

  // The size of the picture follows that of the stage, up to the size of the screen.
  resize() {
    const width = this.stage.clientWidth;
    const ratio = Math.min(2, window.devicePixelRatio || 1);
    if (this.light) {
      this.picture.width = clamp(width * ratio, VIEW_WIDTH, 1920);
      this.picture.height = (this.picture.width * 9) / 16;
    }
    this.dirty = REDRAW_FRAMES;
  }

  // The state, as a plain object, for the tests (R8.5).
  state() {
    const view = this.view;
    const base = {
      view: view.kind, steps: view.steps, position: view.position, last: view.intervals - 1, playing: view.playing, speed: this.speed,
      finished: view.finished,
    };
    if (view.kind === 'sediments') {
      const sim = view.sim;
      const files = [];
      for (let i = 0; i < sim.pathCount; i++) if (sim.alive[i]) files.push([i, sim.groupOf[i], sim.heat(i) | 0]);
      return { ...base, interval: sim.interval, files, pending: sim.pending.reduce((n, p) => n + (p ? 1 : 0), 0), settled: sim.settled };
    }
    return { ...base, camera: view.camera, overview: view.overview, particles: view.particles.length };
  }
}

// ---- the start ---------------------------------------------------------------------------

// The data: JSON, compressed with gzip, as base64, in an element that is not run.
async function readData() {
  const text = document.getElementById('arcade-data').textContent.trim();
  const bytes = Uint8Array.from(atob(text), (c) => c.charCodeAt(0));
  const stream = new Blob([bytes]).stream().pipeThrough(new DecompressionStream('gzip'));
  return JSON.parse(await new Response(stream).text());
}

function connectControls(page) {
  const $ = (id) => document.getElementById(id);
  document.querySelectorAll('#views button').forEach((b) => {
    b.onclick = () => page.show(b.dataset.view);
  });
  $('play').onclick = () => {
    if (page.view.playing) page.view.pause();
    else page.view.play();
    page.dirty = REDRAW_FRAMES;
  };
  $('position').oninput = (event) => {
    page.view.seek(Number(event.target.value));
    page.dirty = REDRAW_FRAMES;
  };
  $('speed').onclick = () => {
    page.speed = SPEEDS[(SPEEDS.indexOf(page.speed) + 1) % SPEEDS.length];
  };
  $('section').onclick = () => {
    if (page.view.toggleOverview) page.view.toggleOverview();
    page.dirty = REDRAW_FRAMES;
  };
  $('fullscreen').hidden = !document.fullscreenEnabled;
  $('fullscreen').onclick = toggleFullScreen;
  page.stage.onpointermove = (event) => {
    const box = page.stage.getBoundingClientRect();
    page.pointer = { x: event.clientX - box.left, y: event.clientY - box.top };
    page.updateTip();
    if (!page.view.busy && !page.view.playing) page.dirty = 1;
  };
  page.stage.onpointerleave = () => {
    page.pointer = null;
    page.updateTip();
    page.dirty = 1;
  };
  // A click on the whole section goes to that depth.
  page.stage.onpointerup = (event) => {
    const box = page.stage.getBoundingClientRect();
    const row = (event.clientY - box.top) / (page.stage.clientWidth / VIEW_WIDTH);
    if (page.view.goToDepth && page.view.goToDepth(row)) page.dirty = REDRAW_FRAMES;
  };
  new ResizeObserver(() => page.resize()).observe(page.stage);
  new IntersectionObserver((entries) => {
    page.visible = entries[0].isIntersecting;
  }).observe(page.stage);
}

// The keys: space plays and pauses, left and right move one second, Home goes to the start and f is full screen (R2.5).
function connectKeys(page) {
  document.addEventListener('keydown', (event) => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const onField = event.target instanceof HTMLInputElement;
    const onButton = event.target instanceof HTMLButtonElement;
    let handled = true;
    if (event.key === ' ' && !onField && !onButton) {
      if (page.view.playing) page.view.pause();
      else page.view.play();
    } else if (event.key === 'ArrowLeft' && !onField) page.skip(-1);
    else if (event.key === 'ArrowRight' && !onField) page.skip(1);
    else if (event.key === 'Home' && !onField) page.jumpTo(0);
    else if ((event.key === 'f' || event.key === 'F') && !onField) toggleFullScreen();
    else handled = false;
    if (handled) {
      event.preventDefault();
      page.dirty = REDRAW_FRAMES;
    }
  });
}

function toggleFullScreen() {
  if (document.fullscreenElement) document.exitFullscreen();
  else document.getElementById('app').requestFullscreen().catch(() => {});
}

// The address: #style=authors|sediments, and #t=SECONDS to start there, paused. A value of any other kind is ignored (R2.6).
function readAddress() {
  const params = new URLSearchParams(window.location.hash.slice(1));
  const style = params.get('style');
  const t = params.get('t');
  return {
    style: style === 'authors' || style === 'sediments' ? style : null,
    seconds: t !== null && /^\d{1,9}(\.\d{1,6})?$/.test(t) ? Number(t) : null,
  };
}

function applyAddress(page) {
  const { style, seconds } = readAddress();
  if (style && style !== page.view.kind) page.show(style);
  if (seconds !== null) {
    page.jumpTo(page.view.positionAt(seconds));
    page.view.pause();
  }
}

// The loop: the time of each frame is paid in steps, and the picture shows the last one.
function startLoop(page) {
  const frame = (now) => {
    requestAnimationFrame(frame);
    const elapsed = Math.min(1, (now - page.last) / 1000);
    page.last = now;
    if (!page.visible) return;
    const steps = page.run(elapsed);
    if (steps > 0 || page.dirty > 0 || page.view.busy) {
      page.dirty = Math.max(0, page.dirty - 1);
      page.render();
      page.syncControls();
    }
  };
  requestAnimationFrame((now) => {
    page.last = now;
    requestAnimationFrame(frame);
  });
}

// What a test can use: make steps, read the state, go to a place, draw.
function exposeTestInterface(page) {
  window.arcade = {
    steps(n) {
      for (let i = 0; i < n; i++) page.step();
      return page.state();
    },
    state: () => page.state(),
    show: (kind) => page.show(kind),
    seek: (position) => page.view.seek(position),
    secondsAt: () => page.view.secondsAt(page.view.position),
    play: () => page.view.play(),
    pause: () => page.view.pause(),
    draw: () => page.render(),
  };
}

async function start() {
  const message = document.getElementById('how');
  try {
    const data = await readData();
    const page = new Page(data);
    if (document.fonts) await Promise.race([document.fonts.load('16px "Jersey 15"').catch(() => {}), new Promise((r) => setTimeout(r, 1500))]);
    connectControls(page);
    connectKeys(page);
    const { style } = readAddress();
    page.show(style || (document.getElementById('app').dataset.view === 'sediments' ? 'sediments' : 'authors'));
    applyAddress(page);
    window.addEventListener('hashchange', () => applyAddress(page));
    exposeTestInterface(page);
    page.resize();
    startLoop(page);
  } catch (error) {
    message.textContent = 'This page could not read its data.';
  }
}

if (typeof document !== 'undefined' && document.getElementById('arcade-data')) start();
