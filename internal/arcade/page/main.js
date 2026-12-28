// The page: it reads the data, makes the two views, runs the loop of steps, draws the
// text over the picture and answers the controls.

'use strict';

// The words of a person who is not highlighted are grey and this much as bright, so that those of
// the highlighted person stand out at a glance (R7.2).
const DIMMED = 0.38;
const REDRAW_FRAMES = 3; // after a change by hand, the picture is drawn this many frames
// The picture is drawn at most every 30 ms (30 times a second, on a screen of 60 Hz or more): the steps of the world
// stay 60 a second, and each picture shows the last of them. When the show is not playing, it is still drawn for this many steps, so that
// what is on its way (blocks that settle, people who walk, words that fall) comes to rest, and then not at all.
const DRAW_SECONDS = 0.03;
// The widest the picture with the light effects is: the art is 960 pixels wide, so more only costs time.
const MAX_PICTURE_WIDTH = 1440;
const SETTLE_STEPS = 4 * STEPS_PER_SECOND;
// The pictures of the text are at most this many screen pixels for one CSS pixel.
const MAX_TEXT_RATIO = 2;

const TEXT_CACHE_LIMIT = 4000; // texts that are kept: past this the lists start again

// ---- the text ------------------------------------------------------------------------

// Draws text on the layer over the picture, at the resolution of the screen. Sizes are
// those of the art pixels; the coordinates are those of the screen, in CSS pixels.
class TextPainter {
  constructor(canvas) {
    this.canvas = canvas;
    this.ctx = canvas.getContext('2d');
    this.scale = 1; // screen pixels for one art pixel
    this.fits = new Map(); // the texts that were shortened, by font, width and text
    this.widths = new Map(); // the widths of the texts, by font and text
  }

  // Makes ready for a picture of this width, in CSS pixels, with so many screen pixels for each. Gives its height.
  begin(width, pixelRatio) {
    const ratio = Math.min(MAX_TEXT_RATIO, pixelRatio);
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
    return this.measureScreen(s) / this.scale;
  }

  // The width of a text in screen pixels, in the font that is set. The width of a text does not change, so it is kept.
  measureScreen(s) {
    const key = this.ctx.font + '|' + s;
    let width = this.widths.get(key);
    if (width === undefined) {
      if (this.widths.size > TEXT_CACHE_LIMIT) this.widths.clear();
      width = this.ctx.measureText(s).width;
      this.widths.set(key, width);
    }
    return width;
  }

  // Shortens a text to a width in screen pixels, with an ellipsis. The same text at the same width in the same font is
  // shortened the same way, so the result is kept: a frame then asks the browser to measure nothing.
  fit(s, maxWidth) {
    const key = this.ctx.font + '|' + maxWidth + '|' + s;
    let shown = this.fits.get(key);
    if (shown !== undefined) return shown;
    shown = s;
    if (this.measureScreen(s) > maxWidth) {
      while (shown.length > 2 && this.measureScreen(shown + '…') > maxWidth) shown = shown.slice(0, -1);
      shown += '…';
    }
    if (this.fits.size > TEXT_CACHE_LIMIT) this.fits.clear();
    this.fits.set(key, shown);
    return shown;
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

// The commits up to and with an interval: the sums are made once for the data.
const commitSums = new WeakMap();
function commitsUntil(data, interval) {
  let sums = commitSums.get(data);
  if (!sums) {
    sums = new Float64Array(data.counts.length);
    let total = 0;
    data.counts.forEach((count, b) => (sums[b] = total += count));
    commitSums.set(data, sums);
  }
  return sums[interval];
}

// The date of an interval, and the commits so far.
function drawDateAndCount(painter, data, view) {
  const u = painter.scale;
  const interval = Math.min(data.counts.length - 1, view.position | 0);
  const when = data.first + interval * data.size;
  painter.text(formatDate(when, data.size < 4e5), 14 * u, 20 * u, 19, '#fff3d6', 'left', 12, true);
  const commits = commitsUntil(data, interval);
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
  painter.fillRect(css(tint(view.highlight, person, personColor(person))), 0, height - 30 * u, 4 * u, 30 * u);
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

function drawAuthorsText(painter, view, data, show = () => true) {
  const { mine } = view;
  const position = view.position;
  const camera = view.camera + view.look;

  if (view.overview <= 0) {
    drawYearMarks(painter, mine, position, camera);
    if (show('words')) drawKeywords(painter, view, data, camera);
    if (show('names') && (view.intro >= 1 || position > 0)) drawShaftNames(painter, view, data, camera);
    if (position < 4 && !view.look) {
      if (show('header')) drawTitleCard(painter, data, 120, clamp(4 - position, 0, 1));
    } else {
      if (show('header')) drawDateAndCount(painter, data, view);
      if (show('legend')) drawLegend(painter, mine, data);
      if (show('ticker')) drawCaption(painter, data, view);
    }
    if (show('map')) drawMinimap(painter, view, camera);
  }
  if (view.overview > 0.75) drawWholeSection(painter, view, data, show);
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
    const dim = view.highlight >= 0 && person !== view.highlight ? DIMMED : 1;
    ctx.globalAlpha = clamp(age * 1.2, 0, 1) * lerp(1, 0.5, fade) * dim;
    const pale = tint(view.highlight, person, [255, 243, 206]);
    painter.text(shown, x * u, (y - Math.max(0, 1 - age) * 5) * u, size, css(mixColors(pale, tint(view.highlight, person, [170, 164, 214]), fade)), 'center', 9);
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
function drawWholeSection(painter, view, data, show) {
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
  if (show('names')) mine.lanes.forEach((lane, k) => lane.spans.forEach((s) => spans.push([s, k])));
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
  const words = show('words') ? [...data.authors.keywords].sort((a, b) => b[4] - a[4]) : [];
  for (const [interval, lane, person, text] of words) {
    const y = v.top + ((interval + 1.4) / mine.intervals) * v.rows;
    const width = mine.slot[lane][1] - mine.slot[lane][0];
    painter.setFont(9.5, 8);
    const shown = painter.fit(text, Math.max(60, width) * u);
    const w = painter.measure(shown);
    const x = (mine.slot[lane][0] + mine.slot[lane][1]) / 2;
    if (interval > position || w < 12 || placed.some((p) => Math.abs(p[1] - y) < 12 && Math.abs(p[0] - x) < ((p[3] || p[2]) + w) / 2 + 3)) continue;
    placed.push([x, y, width, w]);
    painter.text(shown, x * u, y * u, 9.5, mine.highlight >= 0 && person !== mine.highlight ? '#a9a9b6' : '#cfc8f2', 'center', 8);
  }
}

// ---- the text of the sediments view ---------------------------------------------------------

function drawSedimentsText(painter, view, data, show = () => true) {
  const { sim } = view;
  const u = painter.scale;
  const ctx = painter.ctx;
  const clock = view.clock;
  if (show('names')) drawShaftLabels(painter, sim);
  if (show('names') && (view.intro >= 1 || view.position > 0)) drawWalkerNames(painter, view, sim);
  if (show('words')) drawFallingWords(painter, view, sim, clock);
  if (show('header')) {
    if (view.position < 4) drawTitleCard(painter, data, 190, clamp(4 - view.position, 0, 1));
    else drawDateAndCount(painter, data, view);
  }
  if (view.position >= 4 * (view.intervals / 400) || view.position >= 4) {
    if (show('legend')) drawAgeLegend(painter, sim);
    if (show('header')) {
      const each = sim.each;
      painter.text(
        `${each > 1 ? 'about ' : ''}${formatNumber((sim.fileCount || 0) * each)} files · median age ${ageText(sim.medianDays || 0)}` + (each > 1 ? ` · 1 block = ${each} files` : ''),
        14 * u, 59 * u, 12, '#c9b8ff', 'left', 9,
      );
    }
  }
  if (show('ticker')) drawCaption(painter, data, view);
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
    const free = (row) => !(row && x - w.labelWidth / 2 < 245) && !rows.some((o) => o[2] === row && Math.abs(o[0] - x) < (o[1] + w.labelWidth) / 2 - 6);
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

// ---- the page ------------------------------------------------------------------------

// When the page is framed, tells the page that holds it. The message holds no more than the choices and the name of the
// repository, and the page that sends it is the one that was made from them, so any origin may read it.
function tellHost(message) {
  try {
    if (window.parent && window.parent !== window) window.parent.postMessage(message, '*');
  } catch (error) {
    // nothing to do: the host cannot be told
  }
}

const cloneSettings = (settings) => ({ ...settings, hidden: [...settings.hidden] });

// The words of the overview button, for the screen reader and the tooltip: they name the action, not the view.
const SECTION_LABELS = ['Full overview', 'Return to replay'];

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
    this.defaults = defaultsOf(data, document.getElementById('app').dataset.view);
    this.settings = cloneSettings(this.defaults);
    this.speed = 1;
    // Whether a part is drawn: the text and the pictures ask this and nothing else (R4.4).
    this.shows = (name) => !this.settings.hidden.includes(name);
    this.stepClock = new StepClock();
    this.pointer = null; // where the pointer is on the stage, in CSS pixels, or null
    this.hover = null; // the frame round what is under the pointer, in art pixels
    this.dirty = REDRAW_FRAMES;
    this.last = 0;
    this.visible = true;
    this.stopped = false;
    this.capture = null; // the size of the file made, or null
    this.picture = document.getElementById('picture');
    this.plain = document.getElementById('plain');
    this.plain.width = VIEW_WIDTH;
    this.plain.height = VIEW_HEIGHT;
    this.text = new TextPainter(document.getElementById('text'));
    this.stage = document.getElementById('stage');
    this.tip = document.getElementById('tip');
    this.controls = {
      play: document.getElementById('play'),
      position: document.getElementById('position'),
      section: document.getElementById('section'),
      speed: document.getElementById('speed'),
    };
    this.shownControls = {}; // what the controls say now: they are written only when it changes
    this.sinceDraw = 0; // seconds since the picture was drawn
    this.settle = SETTLE_STEPS; // steps that the picture is still drawn for, with the show not playing
    this.wasPlaying = false;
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
    this.setLights();
    this.startPlaying = !window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    this.end = new EndNotice();
  }

  // The view of a kind, made when first wanted.
  viewOf(kind) {
    if (!this.views[kind]) this.views[kind] = kind === 'sediments' ? new SedimentsView(this.data) : new AuthorsView(this.data);
    return this.views[kind];
  }

  // Whether the picture is drawn with the light effects: the setting is on, and the browser can.
  get lightsOn() {
    return !!this.light && this.shows('lights');
  }

  // Shows the picture of the lights or the plain one: a canvas that has a WebGL context cannot give a 2D one, so
  // there are two, and the page shows one of them.
  setLights() {
    const on = this.lightsOn;
    this.picture.hidden = !on;
    this.plain.hidden = on;
  }

  // The one way to change a setting: the panel, the buttons of the bar, the address and the keys all come here. The
  // place and the play or pause are kept. The state of the show does not depend on the parts (R4.4).
  apply(next) {
    this.settings = cloneSettings(next);
    this.speed = next.speed;
    if (!this.view || next.view !== this.view.kind) this.show(next.view);
    else this.view.configure(next);
    this.setLights();
    this.dirty = REDRAW_FRAMES;
    this.panel?.sync();
    tellHost(optionsMessage(this.settings, this.defaults, this.data));
  }

  // Shows a view, at the place of the one that was shown. A first view starts at the beginning.
  show(kind) {
    const before = this.view;
    const view = this.viewOf(kind);
    view.configure(this.settings);
    const position = before ? Math.min(before.position, view.intervals - 1) : 0;
    const playing = before ? before.playing : this.startPlaying;
    this.view = view;
    this.end.reset();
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
    const { lights, camera, ambient } = view.draw(this.surface, this.shows);
    if (this.lightsOn) this.light.frame(this.canvases, lights, camera, ambient, view.clock % 600);
    else drawPlain(this.plain, this.canvases);
    this.drawText();
    this.updateTip();
  }

  // The box that tells what is under the pointer: the lines are text, and the box stays in the picture (R2.10).
  updateTip() {
    const tip = this.tip;
    const width = this.stage.clientWidth;
    const found = this.pointer && width ? this.view.describeAt(this.pointer.x / (width / VIEW_WIDTH), this.pointer.y / (width / VIEW_WIDTH)) : null;
    this.hover = found ? found.frame : null;
    if (!found) {
      if (!tip.hidden) tip.hidden = true;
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

  // In a capture, the file's size, a pixel for each.
  stageWidth() {
    return this.capture ? this.capture.width : this.stage.clientWidth;
  }

  pixelRatio() {
    return this.capture ? 1 : window.devicePixelRatio || 1;
  }

  drawText() {
    const view = this.view;
    const width = this.stageWidth();
    if (!width) return;
    this.text.begin(width, this.pixelRatio());
    if (view.kind === 'sediments') drawSedimentsText(this.text, view, this.data, this.shows);
    else drawAuthorsText(this.text, view, this.data, this.shows);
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
    this.shownControls = {};
  }

  // Keeps the controls in step with the view.
  syncControls() {
    const view = this.view;
    const { play, position, section, speed } = this.controls;
    const shown = this.shownControls;
    // A control is written only when what it says changes: a write makes the browser work out the style again.
    const write = (name, element, property, value) => {
      if (shown[name] === value) return;
      shown[name] = value;
      element[property] = value;
    };
    // The icons are in the page and the style picks one, so that the buttons are never rebuilt while they are pressed.
    const label = (name, element, text, attributes = {}) => {
      const key = text + JSON.stringify(attributes);
      if (shown[name] === key) return;
      shown[name] = key;
      element.setAttribute('aria-label', text);
      element.title = text;
      for (const [attribute, value] of Object.entries(attributes)) element.setAttribute(attribute, value);
    };
    label('play', play, view.playing ? 'Pause' : 'Play', { 'data-playing': String(Boolean(view.playing)) });
    write('position', position, 'value', String(view.position));
    label('section', section, SECTION_LABELS[view.overviewGoal ? 1 : 0], { 'aria-pressed': String(Boolean(view.overviewGoal)) });
    write('speed', speed, 'textContent', `Speed ${this.speed}×`);
  }

  // The size of the picture follows that of the stage, up to a limit in a window. A capture has the size of its file.
  resize() {
    const width = this.stageWidth();
    const ratio = Math.min(2, this.pixelRatio());
    if (this.light) {
      this.picture.width = clamp(width * ratio, VIEW_WIDTH, this.capture ? width : MAX_PICTURE_WIDTH);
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

// A choice of the person: it applies at once and is written in the address (R1.4, R5.2).
function choose(page, change) {
  page.apply({ ...page.settings, ...change });
  writeAddress(page);
}

// The address is written with replaceState, which adds nothing to the history. When the browser refuses, the choice
// has been made all the same (R5.3).
function writeAddress(page) {
  try {
    const text = writeSettings(page.settings, page.defaults, page.data);
    window.history.replaceState(null, '', window.location.pathname + window.location.search + (text ? '#' + text : ''));
  } catch (error) {
    // nothing to do: the address stays as it is
  }
}

function connectControls(page) {
  const $ = (id) => document.getElementById(id);
  document.querySelectorAll('#views button').forEach((b) => {
    b.onclick = () => choose(page, { view: b.dataset.view });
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
    choose(page, { speed: SPEED_CHOICES[(SPEED_CHOICES.indexOf(page.speed) + 1) % SPEED_CHOICES.length] });
  };
  $('section').onclick = () => {
    if (page.view.toggleOverview) page.view.toggleOverview();
    page.dirty = REDRAW_FRAMES;
  };
  $('fullscreen').hidden = !document.fullscreenEnabled;
  $('fullscreen').onclick = toggleFullScreen;
  const inPanel = (event) => event.target instanceof Element && event.target.closest('#panel');
  page.stage.onpointermove = (event) => {
    if (inPanel(event)) {
      page.pointer = null;
      page.updateTip();
      return;
    }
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
    if (inPanel(event)) return;
    const box = page.stage.getBoundingClientRect();
    const row = (event.clientY - box.top) / (page.stage.clientWidth / VIEW_WIDTH);
    if (page.view.goToDepth && page.view.goToDepth(row)) page.dirty = REDRAW_FRAMES;
  };
  new ResizeObserver(() => page.resize()).observe(page.stage);
  new IntersectionObserver((entries) => {
    const visible = entries[entries.length - 1].isIntersecting;
    if (visible && !page.visible) {
      page.last = null; // the next frame has no time to pay
      page.dirty = Math.max(page.dirty, REDRAW_FRAMES);
    }
    page.visible = visible;
  }).observe(page.stage);
}

// ---- the panel ---------------------------------------------------------------------------

const LENGTH_LABEL = (n) => `${n} seconds`;

// The panel of the settings, over the picture at the lower right. It is plain HTML in the page: the radios, the lists
// and the boxes are the ones of the browser, so the keyboard and the readers of the screen work with them (R1.5).
class Panel {
  constructor(page) {
    this.page = page;
    this.root = document.getElementById('panel');
    this.gear = document.getElementById('gear');
    this.length = document.getElementById('length');
    this.highlight = document.getElementById('highlight');
    this.note = document.getElementById('lights-note');
    this.lightsBox = this.root.querySelector('input[data-part="lights"]');
    const { data } = page;

    // The people that can be highlighted.
    const nobody = document.createElement('option');
    nobody.value = '-1';
    nobody.textContent = 'Nobody';
    this.highlight.replaceChildren(nobody, ...authorChoices(data).map(({ person, name }) => {
      const option = document.createElement('option');
      option.value = String(person);
      option.textContent = name;
      return option;
    }));

    this.gear.onclick = () => (this.isOpen ? this.close(true) : this.open());
    this.root.querySelectorAll('input[name="view"]').forEach((input) => {
      input.onchange = () => input.checked && choose(page, { view: input.value });
    });
    this.root.querySelectorAll('input[name="speed"]').forEach((input) => {
      input.onchange = () => input.checked && choose(page, { speed: Number(input.value) });
    });
    this.length.onchange = () => choose(page, { seconds: Number(this.length.value) });
    this.highlight.onchange = () => choose(page, { highlight: Number(this.highlight.value) });
    this.root.querySelectorAll('input[data-part]').forEach((input) => {
      input.onchange = () => {
        const hidden = page.settings.hidden.filter((name) => name !== input.dataset.part);
        if (!input.checked) hidden.push(input.dataset.part);
        choose(page, { hidden: PART_NAMES.filter((name) => hidden.includes(name)) });
      };
    });
    document.getElementById('reset').onclick = () => {
      // Every setting but the view goes back to the default of the page.
      page.apply({ ...page.defaults, view: page.settings.view });
      writeAddress(page);
    };
    // Escape closes it and gives the focus back to the button. A click anywhere else closes it too.
    document.addEventListener('keydown', (event) => {
      if (event.key === 'Escape' && this.isOpen) {
        event.preventDefault();
        this.close(true);
      }
    });
    document.addEventListener('pointerdown', (event) => {
      if (this.isOpen && event.target instanceof Node && !this.root.contains(event.target) && !this.gear.contains(event.target)) this.close(false);
    });
  }

  get isOpen() {
    return !this.root.hidden;
  }

  open() {
    this.root.hidden = false;
    this.gear.setAttribute('aria-expanded', 'true');
    this.sync();
    const first = this.root.querySelector('input[name="view"]:checked') || this.root.querySelector('input, select, button');
    if (first) first.focus();
  }

  close(focus) {
    this.root.hidden = true;
    this.gear.setAttribute('aria-expanded', 'false');
    if (focus) this.gear.focus();
  }

  // Puts the controls as the settings are. The lengths: automatic, the fixed ones, and the one the page was made
  // with or the address gave when it is not among them.
  sync() {
    const { settings, defaults, data } = this.page;
    const auto = data.autoSeconds;
    const lengths = [{ seconds: auto, label: `Automatic (${auto} s)` }];
    const add = (n) => {
      if (!lengths.some((l) => l.seconds === n)) lengths.push({ seconds: n, label: LENGTH_LABEL(n) });
    };
    LENGTH_CHOICES.forEach(add);
    add(defaults.seconds);
    add(settings.seconds);
    this.length.replaceChildren(...lengths.map((l) => {
      const option = document.createElement('option');
      option.value = String(l.seconds);
      option.textContent = l.label;
      return option;
    }));
    this.length.value = String(settings.seconds);
    this.highlight.value = String(settings.highlight);
    if (this.highlight.value !== String(settings.highlight)) this.highlight.value = '-1';
    this.root.querySelectorAll('input[name="view"]').forEach((i) => (i.checked = i.value === settings.view));
    this.root.querySelectorAll('input[name="speed"]').forEach((i) => (i.checked = Number(i.value) === settings.speed));
    this.root.querySelectorAll('input[data-part]').forEach((i) => (i.checked = !settings.hidden.includes(i.dataset.part)));
    // A part that the view does not have is left out.
    const authors = settings.view === 'authors';
    this.root.querySelectorAll('[data-only="authors"]').forEach((e) => (e.hidden = !authors));
    // Without WebGL 2 the lights are off, and the switch says why.
    const noLights = !this.page.light;
    this.lightsBox.disabled = noLights;
    if (noLights) this.lightsBox.checked = false;
    this.note.hidden = !noLights;
    this.note.textContent = noLights ? 'The lights need WebGL 2, which this browser does not have.' : '';
  }
}

// The keys: space plays and pauses, left and right move one second, Home goes to the start and f is full screen (R2.5).
// A list or a field of the panel keeps its own keys.
function connectKeys(page) {
  document.addEventListener('keydown', (event) => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    const target = event.target;
    if (target instanceof Element && target.closest('#panel')) return;
    const onField = target instanceof HTMLInputElement || target instanceof HTMLSelectElement || target instanceof HTMLTextAreaElement;
    const onButton = target instanceof HTMLButtonElement;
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

// The address: #style=, #duration=, #speed=, #highlight=, #hud= and #scenery= for the settings, and #t=SECONDS to start
// there, paused. A value of any other kind is ignored (R5.1). It is read at the start and when it changes.
function applyAddress(page) {
  const { settings, t } = readSettings(window.location.hash.slice(1), page.defaults, page.data);
  page.apply(settings);
  if (t !== null) {
    page.jumpTo(page.view.positionAt(t));
    page.view.pause();
  }
}

// Whether the picture must be drawn: something was asked for, or the show moves, or it has just stopped moving.
function needsDrawing(page) {
  const view = page.view;
  if (view.playing !== page.wasPlaying) {
    page.wasPlaying = view.playing;
    page.settle = SETTLE_STEPS;
    page.dirty = Math.max(page.dirty, REDRAW_FRAMES);
  }
  return page.dirty > 0 || view.busy || page.settle > 0;
}

// The loop: the time of each frame is paid in steps (60 a second, whatever the screen), and the picture shows the last
// one. A picture is drawn every 30 ms at most, and not at all when nothing moves (paused, finished) or the page is
// not seen, so that a page that is left open costs nothing.
function startLoop(page) {
  const frame = (now) => {
    if (page.stopped) return;
    requestAnimationFrame(frame);
    const elapsed = page.last === null ? 0 : Math.min(1, (now - page.last) / 1000);
    page.last = now;
    if (!page.visible || document.hidden) return;
    const steps = page.run(elapsed);
    page.sinceDraw += elapsed;
    page.settle -= steps;
    if (needsDrawing(page) && (page.dirty > 0 || page.sinceDraw >= DRAW_SECONDS)) {
      page.dirty = Math.max(0, page.dirty - 1);
      page.sinceDraw = 0;
      page.render();
      page.syncControls();
    }
    if (page.end.update(page.view.finished)) tellHost({ type: 'repolapse-ended', name: page.data.name });
  };
  // The time of a page that was not seen is not paid: it goes on from where it was.
  const forget = () => {
    page.last = null; // the next frame has no time to pay
    page.dirty = Math.max(page.dirty, REDRAW_FRAMES);
  };
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden) forget();
  });
  requestAnimationFrame((now) => {
    if (page.stopped) return;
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
    show: (kind) => choose(page, { view: kind }),
    apply: (change) => choose(page, change),
    settings: () => JSON.parse(JSON.stringify(page.settings)),
    seek: (position) => page.view.seek(position),
    secondsAt: () => page.view.secondsAt(page.view.position),
    play: () => page.view.play(),
    pause: () => page.view.pause(),
    draw: () => page.render(),
    depth: () => (page.view.camera || 0) + (page.view.look || 0),
    capture: createCapture(page),
  };
}

// A page in a frame of another page (?embed=1) leaves out what the page around it already shows: the style
// puts the choice of the view away, and the panel keeps it.
function markEmbedded() {
  if (new URLSearchParams(window.location.search).get('embed') === '1') document.body.classList.add('embed');
}

async function start() {
  markEmbedded();
  const message = document.getElementById('how');
  try {
    const data = await readData();
    const page = new Page(data);
    if (document.fonts) await Promise.race([document.fonts.load('16px "Jersey 15"').catch(() => {}), new Promise((r) => setTimeout(r, 1500))]);
    connectControls(page);
    connectKeys(page);
    page.panel = new Panel(page);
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
