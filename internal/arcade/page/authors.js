// The authors view: a mine in which time goes down. Each shaft is a person;
// the rock is drawn in chunks, a few rows a frame, before it is needed.

'use strict';

const ROWS_PER_INTERVAL = 10; // rows of rock for each interval
const CHUNK_ROWS = 256;
const MINE_LEFT = 22; // the shafts are laid out between these two columns
const MINE_RIGHT = 898;
const LADDER_WIDTH = 12; // a shaft is at least as wide as its ladder
const MAX_SHAFT_WIDTH = 230;
const SHAFT_SPACING = 13;
const OTHER_AUTHORS = 'other authors';
const MAX_MARKS = 600; // the most marks of years or months on the side
const CACHED_CHUNKS = 40;

const WOOD = ['#2a1a16', '#4e3020', '#7a4e2c', '#a8743e'];
const MONTH_MARKS_UNDER = 9e7; // seconds: a history shorter than about three years is marked by months

// Where the top of the mine is, on the picture, while the camera goes from the dig to the whole section. It follows
// the scale, so that a depth that is in view at both ends stays in view on the way: with a curve of its own, the camera
// would leave a deep mine and show nothing for a moment.
function zoomTop(from, to, scale, fullScale, grow) {
  if (Math.abs(1 - fullScale) < 1e-6) return lerp(from, to, grow);
  return lerp(from, to, (1 - scale) / (1 - fullScale));
}

// ---- the mine: the rock and what is in it ------------------------------------------

class Mine {
  constructor(data) {
    this.data = data;
    this.people = data.people;
    this.highlight = data.highlight; // the person who stays in colour, or -1
    this.lanes = data.authors.lanes;
    this.intervals = data.counts.length;
    this.laneCount = this.lanes.length;
    this.height = this.intervals * ROWS_PER_INTERVAL;
    this.chunks = new Map();
    this.job = null;
    this.overviewImage = null;

    this.buildCalendar();
    this.buildActivity();
    const strength = this.buildStrength();
    this.layOutShafts(strength);
    this.buildProfiles(strength);
    this.buildTunnels();
    this.buildCrystals();
    this.buildLanterns();
  }

  // Highlights another person (or nobody, with -1). The colours of the rock, the crystals and the whole section
  // depend on it, so they are made again, when they are next wanted.
  setHighlight(person) {
    if (person === this.highlight) return;
    this.highlight = person;
    this.buildCrystals();
    this.chunks.clear();
    this.job = null;
    this.overviewImage = null;
  }

  // A colour, or grey when it belongs to a person who is not the highlighted one.
  shade(person, color) {
    return tint(this.highlight, person, color);
  }

  secondsAt(interval) {
    return this.data.first + Math.min(this.intervals - 1, interval) * this.data.size;
  }

  // The marks on the side: the years, or the months for a short history. Each is a
  // label and the interval at which it falls.
  buildCalendar() {
    const { intervals } = this;
    const { first, size } = this.data;
    const start = new Date(this.secondsAt(0) * 1000);
    const byMonth = intervals * size < MONTH_MARKS_UNDER;
    const startYear = Number.isFinite(start.getTime()) ? start.getUTCFullYear() : 1970;
    this.firstYear = byMonth || !Number.isFinite(start.getTime()) ? 0 : startYear;
    this.marks = [];
    for (let step = 1; step < MAX_MARKS; step++) {
      const when = byMonth ? Date.UTC(startYear, start.getUTCMonth() + step, 1) : Date.UTC(startYear + step, 0, 1);
      const interval = (when / 1000 - first) / size;
      if (!Number.isFinite(interval) || interval >= intervals) break;
      if (byMonth) {
        const d = new Date(when);
        const month = d.getUTCMonth();
        const withYear = month === 0 || step === 1;
        this.marks.push([MONTHS[month].slice(0, 3) + (withYear ? ' ' + (d.getUTCFullYear() % 100) : ''), interval]);
      } else {
        this.marks.push([startYear + step, interval]);
      }
    }
    this.cumulative = [];
    let total = 0;
    for (const n of this.data.counts) this.cumulative.push((total += n));
  }

  // For each lane: where the dig is open, the commits of each interval and the crystals.
  buildActivity() {
    const { intervals } = this;
    this.open = [];
    this.commits = [];
    this.cells = [];
    this.lanes.forEach((lane) => {
      const open = new Uint8Array(intervals);
      for (let i = 0; i < lane.digs.length; i += 2) open.fill(1, lane.digs[i], lane.digs[i + 1] + 1);
      const commits = new Float32Array(intervals);
      for (let i = 0; i < lane.work.length; i += 2) commits[lane.work[i]] = lane.work[i + 1];
      this.open.push(open);
      this.commits.push(commits);
      this.cells.push(new Array(intervals));
    });
    this.data.authors.cells.forEach((list, interval) => {
      for (const cell of list) this.cells[cell[0]][interval] = cell;
    });
    this.pauses = this.data.authors.pauses.map(([lane, from, to, days]) => ({ lane, from, to, days }));
  }

  // The span of a lane that holds an interval: [from, to, person, commits], or null.
  spanAt(lane, interval) {
    return this.lanes[lane].spans.find((s) => interval >= s[0] && interval <= s[1]) || null;
  }

  nameAt(lane, interval) {
    const span = this.spanAt(lane, interval);
    if (!span) return '';
    return span[2] >= 0 ? this.people[span[2]] : OTHER_AUTHORS;
  }

  // How strong the digging is in each interval of each lane, from 0 (stopped) up: the
  // commits nearby, in time, and the square root of them.
  buildStrength() {
    const { intervals } = this;
    const daysPerInterval = 86400 / this.data.size;
    const reach = Math.min(intervals, Math.max(2, 1.6 * daysPerInterval));
    return this.lanes.map((lane, k) => {
      const commits = this.commits[k];
      const strength = new Float32Array(intervals);
      for (let b = 0; b < intervals; b++) {
        if (!this.open[k][b]) continue;
        let sum = 0;
        for (let d = -Math.floor(reach); d <= reach; d++) sum += (commits[b + d] || 0) * (1 - Math.abs(d) / (reach + 1));
        strength[b] = Math.sqrt(sum);
      }
      return strength;
    });
  }

  // The width of the shafts, with one factor for the whole picture: the largest that
  // fits. Each shaft has a slot of the picture, and the rest of the room is shared.
  layOutShafts(strength) {
    const peak = strength.map((s) => Math.max(...s));
    const slotWidth = (factor, p) => Math.max(LADDER_WIDTH + 8, Math.min(MAX_SHAFT_WIDTH, LADDER_WIDTH + factor * p));
    const needed = (factor) => peak.reduce((sum, p) => sum + slotWidth(factor, p) + SHAFT_SPACING, 0);
    let factor = 60;
    while (needed(factor) > MINE_RIGHT - MINE_LEFT && factor > 0.02) factor *= 0.98;
    this.widthFactor = factor;
    const slack = Math.max(0, (MINE_RIGHT - MINE_LEFT - needed(factor)) / this.laneCount);
    let x = MINE_LEFT;
    this.slot = peak.map((p) => {
      const width = slotWidth(factor, p) + SHAFT_SPACING + slack;
      const slot = [x, x + width];
      x += width;
      return slot;
    });
    this.strength = strength;
  }

  // The centre and the half width of each shaft, row by row.
  buildProfiles(strength) {
    const { intervals, height } = this;
    this.centerX = [];
    this.halfWidth = [];
    this.lanes.forEach((lane, k) => {
      const center = new Float32Array(height + 1);
      const half = new Float32Array(height + 1);
      const middle = (this.slot[k][0] + this.slot[k][1]) / 2;
      const open = this.open[k];
      const widthAt = (b) => {
        b = clamp(b, 0, intervals - 1);
        return open[b] ? Math.min(MAX_SHAFT_WIDTH, LADDER_WIDTH + this.widthFactor * strength[k][b]) : 0;
      };
      // For each interval, the first closed interval from there on.
      const closesAt = new Int32Array(intervals);
      let next = intervals + 99;
      for (let b = intervals - 1; b >= 0; b--) {
        if (!open[b]) next = b;
        closesAt[b] = next;
      }
      let run = 0;
      for (let y = 0; y <= height; y++) {
        const b = Math.min(intervals - 1, (y / ROWS_PER_INTERVAL) | 0);
        const fraction = y / ROWS_PER_INTERVAL - b;
        center[y] = middle + (noise1(y / 70, k) - 0.5) * 9 + (noise1(y / 21, k + 40) - 0.5) * 3;
        if (!open[b]) {
          run = 0;
          continue;
        }
        run++;
        const width = lerp(widthAt(b), widthAt(b + 1) || widthAt(b), ease(fraction));
        const roughness = Math.min(1, (width - LADDER_WIDTH) / 26 + 0.12);
        const taper = Math.min(1, (b <= 2 ? 20 : run) / 16, (closesAt[b] * ROWS_PER_INTERVAL - y) / 12);
        const edge = (noise1(y / 19, k + 7) - 0.5) * 6 * roughness + (noise1(y / 5, k + 9) - 0.5) * 1.6 * roughness;
        half[y] = Math.max(0, (width / 2 + edge) * Math.sqrt(Math.max(0, taper)));
      }
      this.centerX.push(center);
      this.halfWidth.push(half);
    });
  }

  // The tunnels between two shafts.
  buildTunnels() {
    this.tunnels = this.data.authors.tunnels.map(([interval, from, to, files]) => {
      const y = Math.min(this.height - 1, clamp(interval * ROWS_PER_INTERVAL, 14, this.height - 14));
      return {
        y, from, to, files,
        x0: this.centerX[from][y],
        x1: this.centerX[to][y],
        height: 9 + Math.min(5, Math.log2(files)),
      };
    });
  }

  // The middle line of a tunnel at a column.
  tunnelCenter(tunnel, x) {
    return tunnel.y + Math.sin(x * 0.035 + tunnel.y) * 3 + (noise1(x / 17, tunnel.y) - 0.5) * 4;
  }

  // The crystals in the walls: one for each change, in the colour of the type of
  // file, and the veins that glow where there is much work.
  buildCrystals() {
    this.crystals = [];
    this.veins = [];
    for (let k = 0; k < this.laneCount; k++) {
      for (let b = 0; b < this.intervals; b++) {
        const cell = this.cells[k][b];
        if (!cell) continue;
        const span = this.spanAt(k, b);
        const person = span ? span[2] : -1;
        let count = 0;
        for (let i = 2; i < cell.length; i += 2) {
          const kind = cell[i];
          const changes = cell[i + 1];
          const wanted = Math.min(6, Math.ceil(Math.log2(changes + 1) * 0.9));
          for (let g = 0; g < wanted; g++, count++) {
            const seed = b * 31 + count * 7;
            const y = clamp(((b + hash2(seed, k)) * ROWS_PER_INTERVAL) | 0, 0, this.height - 1);
            const half = this.halfWidth[k][y];
            if (half < 4) continue;
            const place = hash2(seed + 1, k);
            const size = clamp((1.5 + (Math.log2(changes + 1) / 1.8) * (0.5 + hash2(seed + 2, k) * 0.8)) | 0, 1, 7);
            const center = this.centerX[k][y];
            const side = place < 0.42 ? 0 : place < 0.84 ? 1 : 2; // the left wall, the right wall, inside
            const x = side === 0 ? center - half + 1 : side === 1 ? center + half - 1 : center + (hash2(seed + 3, k) - 0.5) * half * 1.3;
            this.crystals.push({ y, lane: k, kind, size, side, x, person });
          }
        }
        if (cell[1] >= 8 && (b + k) % 4 === 0) {
          this.veins.push({
            x: this.centerX[k][b * ROWS_PER_INTERVAL], y: b * ROWS_PER_INTERVAL,
            color: this.shade(person, personColor(cell[2])), strength: Math.min(1, 0.25 + Math.log2(cell[1]) / 11),
          });
        }
      }
    }
    this.crystals.sort((a, b) => a.y - b.y);
  }

  // The timbers and the lanterns in the shafts, every hundred rows or so; a lantern is lit
  // when there was work nearby.
  buildLanterns() {
    this.beams = [];
    this.lanterns = [];
    for (let k = 0; k < this.laneCount; k++) {
      for (let y = 70 + ((k * 37) % 90); y < this.height - 20; y += 96 + ((k * 13) % 20)) {
        const half = this.halfWidth[k][y];
        if (half < 7) continue;
        this.beams.push({ lane: k, y });
        const b = (y / ROWS_PER_INTERVAL) | 0;
        let work = 0;
        for (let i = -6; i <= 6; i++) work += this.commits[k][b + i] || 0;
        const shift = half > 16 ? (k & 1 ? 0.45 : -0.45) * half : 0;
        this.lanterns.push({ x: (this.centerX[k][y] + shift) | 0, y: y + 9, lit: work > 0 });
      }
    }
  }

  // The colours of the rock at a place: they change with each year.
  palette(x, y) {
    const v = y + (noise1(x / 46, 3) - 0.5) * 34 + (noise1(x / 11, 4) - 0.5) * 7;
    let year = 0;
    for (const [, interval] of this.marks) {
      if (v > interval * ROWS_PER_INTERVAL) year++;
      else break;
    }
    return STRATA[(year + this.firstYear * 5) % 6];
  }

  // ---- the chunks ----------------------------------------------------------------

  // The chunk of 256 rows, built at once if it is not there yet.
  chunk(index) {
    let chunk = this.chunks.get(index);
    if (chunk) return chunk;
    if (!this.job || this.job.index !== index) this.job = { index, steps: this.buildChunk(index) };
    while (!this.job.steps.next().done);
    this.job = null;
    return this.chunks.get(index);
  }

  // A few rows of a chunk that will be needed soon.
  prepare(index) {
    if (this.chunks.has(index)) return;
    if (!this.job || this.job.index !== index) this.job = { index, steps: this.buildChunk(index) };
    if (this.job.steps.next().done) this.job = null;
  }

  // Makes a chunk, and yields every eight rows so that a frame is not held up.
  *buildChunk(index) {
    const top = index * CHUNK_ROWS;
    const rock = makeCanvas(VIEW_WIDTH, CHUNK_ROWS);
    const dug = makeCanvas(VIEW_WIDTH, CHUNK_ROWS);
    const glow = makeCanvas(VIEW_WIDTH, CHUNK_ROWS);
    const mask = makeCanvas(VIEW_WIDTH / 4, CHUNK_ROWS / 4);
    const rockImage = rock.ctx.createImageData(VIEW_WIDTH, CHUNK_ROWS);
    const dugImage = dug.ctx.createImageData(VIEW_WIDTH, CHUNK_ROWS);
    const maskImage = mask.ctx.createImageData(VIEW_WIDTH / 4, CHUNK_ROWS / 4);
    const tunnels = this.tunnels.filter((t) => t.y > top - 40 && t.y < top + CHUNK_ROWS + 40);
    const put = (image, o, color, k) => {
      image.data[o] = color[0] * k;
      image.data[o + 1] = color[1] * k;
      image.data[o + 2] = color[2] * k;
      image.data[o + 3] = 255;
    };

    for (let y = 0; y < CHUNK_ROWS; y++) {
      if (y && y % 8 === 0) yield;
      const row = top + y;
      let palette = null;
      for (let x = 0; x < VIEW_WIDTH; x++) {
        if (!palette || !(x & 1)) palette = this.palette(x, row);
        const o = (y * VIEW_WIDTH + x) * 4;
        const dith = dither(x, y);
        const depth = this.depthInside(x, row, tunnels);

        const [edge, ax, ay, id] = voronoi(x + (noise1(row / 5, 1) - 0.5) * 3, row, 21, 14, 1);
        let v = 2 + (ax + ay) * 1.5 + (id - 0.5) * 1.5 + (noise2(x / 38, row / 26, 5) - 0.5) * 1.8 + dith * 0.9;
        if (edge < 0.1) v -= 1.7;
        else if (edge < 0.17 && ax + ay > 0) v += 0.8;
        put(rockImage, o, palette[clamp(Math.round(v), 0, 4)], row < 9 ? 0.9 : 1);

        if (depth > -2.2) {
          if (depth <= 0) put(dugImage, o, palette[0], 0.7);
          else if (depth < 1.6) put(dugImage, o, palette[4], 1.12);
          else if (depth < 3.4) put(dugImage, o, palette[3], 0.9);
          else {
            const [e2, bx, by, id2] = voronoi(x, row, 33, 23, 8);
            let w = 1.4 + (bx + by) * 1.1 + (id2 - 0.5) * 1.2 + dith - (Math.min(depth, 26) / 26) * 0.8;
            if (e2 < 0.07) w -= 1.2;
            put(dugImage, o, mixColors(palette[clamp(Math.round(w), 0, 3)], [22, 26, 52], 0.42), 0.72);
          }
          if (depth > 0 && !(x & 3) && !(y & 3)) maskImage.data[((y >> 2) * (VIEW_WIDTH / 4) + (x >> 2)) * 4 + 3] = 255;
        }
      }
    }
    rock.ctx.putImageData(rockImage, 0, 0);
    dug.ctx.putImageData(dugImage, 0, 0);
    mask.ctx.putImageData(maskImage, 0, 0);
    this.decorate(rock.ctx, dug.ctx, glow.ctx, top);

    this.chunks.set(index, { rock: rock.canvas, dug: dug.canvas, glow: glow.canvas, mask: mask.canvas });
    if (this.chunks.size > CACHED_CHUNKS) {
      let farthest = index;
      for (const key of this.chunks.keys()) if (Math.abs(key - index) > Math.abs(farthest - index)) farthest = key;
      this.chunks.delete(farthest);
    }
  }

  // How far inside a shaft or a tunnel a point is: positive inside, and the more the
  // farther from the edge.
  depthInside(x, row, tunnels) {
    let depth = -99;
    if (row >= this.height) return depth;
    for (let k = 0; k < this.laneCount; k++) {
      const half = this.halfWidth[k][row];
      if (half > 0) depth = Math.max(depth, half - Math.abs(x - this.centerX[k][row]));
    }
    for (const t of tunnels) {
      if (x > t.x0 && x < t.x1) depth = Math.max(depth, t.height - Math.abs(row - this.tunnelCenter(t, x)));
    }
    return depth;
  }

  // What is put on the rock of a chunk: fossils, rails, ladders, planks, timbers,
  // lanterns and crystals.
  decorate(rock, dug, glow, top) {
    const near = (y, margin = 70) => y > top - margin && y < top + CHUNK_ROWS + margin;
    const paint = (ctx, color, x, y, w, h) => {
      ctx.fillStyle = color;
      ctx.fillRect(x | 0, (y | 0) - top, w, h);
    };
    this.drawFossils(rock, paint, near);
    this.drawRails(dug, glow, paint, near);
    this.drawLadders(dug, paint, top);
    this.drawPauses(dug, paint, near, top);
    this.drawBeams(dug, paint, near);
    this.drawLanterns(dug, glow, paint, near);
    this.drawCrystals(dug, glow, paint, near);
  }

  // Shells and bones in the rock, away from the shafts.
  drawFossils(rock, paint, near) {
    for (let i = 0; i < this.height / 150; i++) {
      const y = (i * 150 + hash2(i, 77) * 120) | 0;
      const x = (30 + hash2(i, 78) * 860) | 0;
      if (!near(y)) continue;
      const row = Math.min(this.height, y);
      let free = true;
      for (let k = 0; k < this.laneCount; k++) {
        if (Math.abs(x - this.centerX[k][row]) < this.halfWidth[k][row] + 15) free = false;
      }
      if (!free) continue;
      const p = this.palette(x, y);
      if (i % 3) {
        for (let a = 0; a < 17; a += 0.16) {
          const r = 0.5 + a * 0.52;
          paint(rock, css(p[a % 1.2 < 0.3 ? 2 : 4]), x + Math.cos(a) * r, y + Math.sin(a) * r, 2, 1);
        }
      } else {
        for (let j = 0; j < 7; j++) {
          paint(rock, css(p[4]), x + j * 4, y + Math.sin(j * 0.7) * 3, 3, 2);
          paint(rock, css(p[3]), x + j * 4 + 1, y + Math.sin(j * 0.7) * 3 + 2, 1, 5 - Math.abs(j - 3));
        }
        paint(rock, css(p[4]), x - 7, y - 3, 7, 6);
        paint(rock, css(p[0]), x - 5, y - 1, 2, 2);
      }
    }
  }

  // The rails and the supports of the tunnels.
  drawRails(dug, glow, paint, near) {
    for (const t of this.tunnels) {
      if (!near(t.y)) continue;
      for (let x = t.x0 | 0; x < t.x1; x++) {
        const y = this.tunnelCenter(t, x) + t.height - 3;
        paint(dug, '#1a1420', x, y + 2, 1, 2);
        if (x % 7 < 4) paint(dug, WOOD[1], x, y + 1, 1, 2);
        paint(dug, '#8d97ad', x, y, 1, 1);
      }
      for (let x = ((t.x0 / 34) | 0) * 34 + 17; x < t.x1; x += 34) {
        if (x < t.x0 + 4) continue;
        const y = this.tunnelCenter(t, x);
        paint(dug, WOOD[2], x, y - t.height + 2, 3, t.height * 2 - 5);
        paint(dug, WOOD[3], x, y - t.height + 2, 1, t.height * 2 - 5);
        paint(dug, WOOD[2], x - 5, y - t.height + 1, 13, 2);
      }
    }
  }

  // The ladders in the shafts, and the rope in the wide ones.
  drawLadders(dug, paint, top) {
    for (let k = 0; k < this.laneCount; k++) {
      for (let y = top; y < top + CHUNK_ROWS && y < this.height; y++) {
        const half = this.halfWidth[k][y];
        if (half < 4.5) continue;
        const sideOf = (z) => {
          z = clamp(z, 0, this.height);
          return this.centerX[k][z] + (k & 1 ? -1 : 1) * Math.max(0, (this.halfWidth[k][z] || half) - 11) * 0.5;
        };
        let x = 0;
        for (let i = -12; i <= 12; i += 4) x += sideOf(y + i) / 7;
        x = Math.round(clamp(x, this.centerX[k][y] - half + 5, this.centerX[k][y] + half - 5));
        paint(dug, WOOD[1], x - 3, y, 1, 1);
        paint(dug, WOOD[1], x + 3, y, 1, 1);
        if (y % 5 === 0) paint(dug, WOOD[3], x - 3, y, 7, 1);
        if (half > 17) {
          const rope = (this.slot[k][0] + this.slot[k][1]) >> 1;
          paint(dug, '#0b0d18', rope, y, 1, 1);
          if (y % 9 < 2) paint(dug, '#5d6884', rope, y, 1, 1);
        }
      }
    }
  }

  // In a pause the dig is closed: planks across the shaft, and a dashed trail down the rock.
  drawPauses(dug, paint, near, top) {
    for (const p of this.pauses) {
      const from = p.from * ROWS_PER_INTERVAL;
      const to = p.to * ROWS_PER_INTERVAL;
      const centerAt = (y) => this.centerX[p.lane][Math.min(this.height, y)];
      const first = Math.max(from + 12, top - 10 - ((top - 10 - from - 12) % 12));
      for (let y = first; y < Math.min(to - 6, top + CHUNK_ROWS); y += 12) {
        const x = centerAt(y);
        paint(dug, '#0b0a16', x - 1, y, 4, 6);
        paint(dug, css(mixColors(this.palette(x | 0, y), [255, 226, 170], 0.3)), x, y, 2, 5);
      }
      const y = from - 14;
      if (!near(y)) continue;
      for (let i = -13; i <= 13; i++) {
        paint(dug, WOOD[2], centerAt(y) + i, y + i * 0.35, 1, 4);
        paint(dug, WOOD[3], centerAt(y) + i, y + i * 0.35, 1, 1);
        paint(dug, WOOD[1], centerAt(y) + i, y - i * 0.35 + 1, 1, 4);
        paint(dug, WOOD[3], centerAt(y) + i, y - i * 0.35 + 1, 1, 1);
      }
    }
  }

  // The timbers across the shafts.
  drawBeams(dug, paint, near) {
    for (const { lane, y } of this.beams) {
      if (!near(y)) continue;
      const half = this.halfWidth[lane][y];
      const left = (this.centerX[lane][y] - half) | 0;
      const width = (half * 2) | 0;
      paint(dug, WOOD[0], left - 1, y + 5, width + 2, 1);
      paint(dug, WOOD[2], left - 2, y, width + 4, 5);
      paint(dug, WOOD[3], left - 2, y, width + 4, 1);
      paint(dug, WOOD[1], left - 2, y + 4, width + 4, 1);
      for (let x = left + 2; x < left + width - 6; x += 9) paint(dug, WOOD[1], x + hash2(x, y) * 4, y + 2, 4, 1);
      for (let i = 0; i < Math.min(7, half / 2); i++) {
        paint(dug, WOOD[2], left + i, y + 5 + 7 - i, 2, 2);
        paint(dug, WOOD[2], left + width - i - 2, y + 5 + 7 - i, 2, 2);
      }
    }
  }

  drawLanterns(dug, glow, paint, near) {
    for (const l of this.lanterns) {
      if (!near(l.y)) continue;
      paint(dug, '#0e1020', l.x, l.y - 4, 1, 3);
      paint(dug, '#3a3f52', l.x - 2, l.y - 1, 5, 1);
      paint(dug, l.lit ? '#ffd27a' : '#23283a', l.x - 2, l.y, 5, 5);
      paint(dug, '#3a3f52', l.x - 2, l.y + 5, 5, 1);
      if (l.lit) {
        paint(glow, '#ffb84d', l.x - 2, l.y, 5, 5);
        paint(glow, '#fff0c0', l.x - 1, l.y + 1, 3, 3);
      }
    }
  }

  // The crystals: on the wall, as a row of facets, or inside the rock, as a diamond.
  drawCrystals(dug, glow, paint, near) {
    for (const g of this.crystals) {
      if (!near(g.y, 14)) continue;
      const base = this.shade(g.person, personColor(g.kind));
      const light = css(mixColors(base, WHITE, 0.55));
      const dark = css(scaleColor(base, 0.5));
      const color = css(base);
      const x = g.x | 0;
      const y = g.y | 0;
      const z = g.size;
      if (g.side < 2) {
        const direction = g.side ? -1 : 1;
        const length = z * 2 + 1;
        for (let i = -1; i < length; i++) {
          const w = Math.max(1, Math.round(z * (1 - i / length)));
          paint(dug, dark, x + i * direction, y + (w >> 1), 1, 1);
          paint(dug, color, x + i * direction, y - (w >> 1), 1, w);
          if (w > 1) paint(dug, light, x + i * direction, y - (w >> 1), 1, 1);
          paint(glow, css(base, 0.5), x + i * direction, y - (w >> 1), 1, w);
        }
        paint(glow, css(mixColors(base, WHITE, 0.4), 0.9), x + direction, y, 1, 1);
      } else {
        for (let i = -z; i <= z; i++) {
          const w = z - Math.abs(i);
          paint(dug, i < 0 ? color : dark, x - w / 2, y + i, w + 1, 1);
          paint(glow, css(base, 0.38), x - w / 2, y + i, w + 1, 1);
          if (i < 0) paint(dug, light, x - w / 2, y + i, 1, 1);
        }
      }
    }
  }

  // ---- the whole section ---------------------------------------------------------

  // A picture of the whole mine, from the surface to the bottom, made once. It holds the
  // shafts in the colours of the work that was done in them.
  overview() {
    if (this.overviewImage) return this.overviewImage;
    const picture = makeCanvas(VIEW_WIDTH, VIEW_HEIGHT);
    const glow = makeCanvas(VIEW_WIDTH, VIEW_HEIGHT);
    const top = 44;
    const rows = 470;
    const image = picture.ctx.createImageData(VIEW_WIDTH, VIEW_HEIGHT);
    const glowImage = glow.ctx.createImageData(VIEW_WIDTH, VIEW_HEIGHT);
    const put = (target, o, color, k) => {
      target.data[o] = color[0] * k;
      target.data[o + 1] = color[1] * k;
      target.data[o + 2] = color[2] * k;
      target.data[o + 3] = 255;
    };
    const busiest = Math.max(...this.commits.map((c) => Math.log2(1 + Math.max(...c))));

    for (let y = 0; y < VIEW_HEIGHT; y++) {
      const depth = clamp((y - top) / rows, 0, 0.99999) * this.height;
      const interval = depth / ROWS_PER_INTERVAL;
      const shafts = y >= top && y < top + rows ? this.overviewShafts(depth, interval, busiest) : [];
      for (let x = 0; x < VIEW_WIDTH; x++) {
        const o = (y * VIEW_WIDTH + x) * 4;
        const dith = dither(x, y);
        put(glowImage, o, [0, 0, 0], 0);
        if (y < top) {
          put(image, o, mixColors([10, 12, 30], [62, 44, 88], y / top + dith * 0.12), 1);
          continue;
        }
        if (y >= top + rows) {
          put(image, o, STRATA[0][0], 0.5);
          continue;
        }
        const palette = this.palette(x, depth);
        const [edge, vx, vy, id] = voronoi(x, y, 15, 9, 4);
        let v = 1.6 + (vx + vy) * 1.2 + (id - 0.5) * 1.1 + dith * 0.9;
        if (edge < 0.1) v -= 1;
        put(image, o, palette[clamp(Math.round(v), 0, 3)], 0.62);
        for (const shaft of shafts) {
          const d = shaft.half - Math.abs(x - shaft.center);
          if (d < -2) continue;
          if (d <= 0) {
            put(image, o, palette[0], 0.35);
            continue;
          }
          if (d < 1.3) {
            put(image, o, palette[4], 0.8);
            continue;
          }
          put(image, o, [13, 14, 28], 1);
          if (shaft.total) this.overviewCrystal(image, glowImage, put, shaft, x, y, o);
        }
      }
    }
    picture.ctx.putImageData(image, 0, 0);
    glow.ctx.putImageData(glowImage, 0, 0);
    this.drawOverviewDetails(picture.ctx, top, rows);
    this.overviewImage = { albedo: picture.canvas, glow: glow.canvas, top, rows };
    return this.overviewImage;
  }

  // The shafts at a depth, for the picture of the whole section: where they are, how wide,
  // and the colours of the work done around that depth.
  overviewShafts(depth, interval, busiest) {
    const shafts = [];
    for (let k = 0; k < this.laneCount; k++) {
      let half = 0;
      let center = 0;
      const start = Math.max(0, depth | 0);
      for (let j = -20; j <= 20; j += 2) {
        const z = clamp(start + j, 0, this.height);
        half += this.halfWidth[k][z] / 21;
        center += this.centerX[k][z] / 21;
      }
      if (this.halfWidth[k][start] < 2 && half < 4) continue;
      half = Math.max(2.6, half);
      const colors = new Map();
      let intensity = 0;
      for (let j = -4; j <= 4; j++) {
        const cell = this.cells[k][Math.floor(interval) + j];
        if (!cell) continue;
        const weight = 1 - Math.abs(j) / 5;
        intensity = Math.max(intensity, Math.log2(1 + cell[1]) * weight);
        for (let i = 2; i < cell.length; i += 2) colors.set(cell[i], (colors.get(cell[i]) || 0) + Math.sqrt(cell[i + 1]) * weight);
      }
      const list = [...colors].sort((a, b) => a[0] - b[0]);
      const span = this.spanAt(k, Math.min(this.intervals - 1, Math.floor(interval)));
      shafts.push({ person: span ? span[2] : -1, center, half, list, total: list.reduce((sum, v) => sum + v[1], 0), intensity: intensity / busiest });
    }
    return shafts;
  }

  overviewCrystal(image, glowImage, put, shaft, x, y, o) {
    const { list, total, intensity } = shaft;
    let u = ((x - shaft.center + shaft.half) / (2 * shaft.half)) * total + (noise2(x / 5, y / 9, 3) - 0.5) * total * 0.12;
    let kind = list[list.length - 1][0];
    for (const [k, weight] of list) {
      u -= weight;
      if (u < 0) {
        kind = k;
        break;
      }
    }
    const q = hash2(x >> 1, y >> 1);
    if (q < 0.12 + intensity * 1.05) {
      const z = (0.45 + q * 0.6) * (0.45 + intensity * 0.75);
      const color = this.shade(shaft.person, personColor(kind));
      put(image, o, color, z);
      put(glowImage, o, color, z * 0.42 * intensity);
    }
  }

  // The grass, the posts at the mouths of the shafts, the trails of the pauses.
  drawOverviewDetails(ctx, top, rows) {
    ctx.fillStyle = '#4f8f4a';
    for (let x = 0; x < VIEW_WIDTH; x++) ctx.fillRect(x, top - 1 - ((hash2(x) * 3) | 0), 1, 3);
    for (let k = 0; k < this.laneCount; k++) {
      if (this.halfWidth[k][2] <= 2) continue;
      const x = this.centerX[k][2] | 0;
      ctx.fillStyle = '#8a6238';
      ctx.fillRect(x - 6, top - 14, 1, 14);
      ctx.fillRect(x + 6, top - 14, 1, 14);
      ctx.fillRect(x - 7, top - 15, 15, 2);
    }
    ctx.fillStyle = 'rgba(255,226,170,.42)';
    for (const p of this.pauses) {
      for (let y = top + (p.from / this.intervals) * rows + 3; y < top + (p.to / this.intervals) * rows - 3; y += 6) {
        ctx.fillRect(this.centerX[p.lane][Math.min(this.height, (((y - top) / rows) * this.height) | 0)] | 0, y | 0, 1, 3);
      }
    }
  }
}

// ---- the view: position, camera and what is drawn -------------------------------

const INTRO_SECONDS = 2.2; // the title stays this long before the digging starts
const OVERVIEW_IN_SECONDS = 2.8;
const OVERVIEW_OUT_SECONDS = 0.7;
const END_PAUSE_SECONDS = 1.2; // after the last interval, before the whole section is shown
const CAMERA_DEPTH = 375; // the front of the dig is this far from the top of the picture
const MAX_PARTICLES = 500;

class AuthorsView {
  constructor(data) {
    this.kind = 'authors';
    this.data = data;
    this.mine = new Mine(data);
    this.intervals = this.mine.intervals;
    this.seconds = data.seconds;
    this.rate = this.intervals / this.seconds; // intervals a second at speed 1x
    this.sky = null;
    this.geometry = { top: 0, scale: 1 }; // where the mine is on the picture, for the text
    this.reset();
  }

  // The state at the start: nothing dug. The random numbers start again (R8.2).
  reset() {
    this.steps = 0;
    this.random = createRandom(1);
    this.position = 0;
    this.playing = false;
    this.intro = 0;
    this.camera = -CAMERA_DEPTH;
    this.look = 0; // how far the camera was moved by hand from the front
    this.overview = 0; // 0: in the mine, 1: the whole section
    this.overviewGoal = 0;
    this.endSteps = -1;
    this.particles = [];
  }

  get clock() {
    return this.steps * STEP_SECONDS;
  }

  get finished() {
    return this.position >= this.intervals - 1 && this.overview >= 1;
  }

  get done() {
    return this.position >= this.intervals - 1;
  }

  // Goes to a place in the history at once: the title is skipped.
  seek(position) {
    this.random = createRandom(1);
    this.position = clamp(position, 0, this.intervals - 1);
    this.playing = false;
    this.intro = 1;
    this.camera = this.position * ROWS_PER_INTERVAL - CAMERA_DEPTH;
    this.look = 0;
    this.overview = this.overviewGoal = 0;
    this.endSteps = -1;
    this.particles = [];
  }

  play() {
    if (this.done) this.reset();
    this.playing = true;
    this.overviewGoal = 0;
    this.look = 0;
  }

  pause() {
    this.playing = false;
  }

  // Shows the whole section, or goes back to the front of the dig.
  toggleOverview() {
    this.overviewGoal = this.overviewGoal ? 0 : 1;
    if (this.overviewGoal) this.playing = false;
  }

  // The part of the history that the click on the whole section points at, put in view.
  goToDepth(screenRow) {
    if (this.overview < 1) return false;
    const rows = (screenRow - this.geometry.top) / this.geometry.scale / ROWS_PER_INTERVAL;
    if (rows < 0 || rows > this.position) return false;
    this.look = clamp(rows * ROWS_PER_INTERVAL - 250 - this.camera, -CAMERA_DEPTH - this.camera, 0);
    this.playing = false;
    this.overviewGoal = 0;
    return true;
  }

  // The row of the front of the dig of a lane.
  front(lane, position = this.position) {
    return clamp(position * ROWS_PER_INTERVAL + (position > 1 ? Math.sin(lane * 2.1) * 6 : 0), 0, this.mine.height);
  }

  // One step of 1/60 of a second.
  step() {
    this.steps++;
    const dt = STEP_SECONDS;
    if (this.playing && !this.overviewGoal) {
      if (this.intro < 1) {
        this.intro += dt / INTRO_SECONDS;
      } else {
        this.position = Math.min(this.intervals - 1, this.position + dt * this.rate);
        if (this.position >= this.intervals - 1) {
          this.playing = false;
          this.endSteps = this.steps;
        }
      }
      this.camera = lerp(this.camera, this.position * ROWS_PER_INTERVAL - CAMERA_DEPTH, Math.min(1, dt * 6));
      this.mine.prepare(Math.max(0, Math.floor((this.camera + VIEW_HEIGHT) / CHUNK_ROWS) + 1));
    }
    // At the end the whole section is shown.
    if (this.endSteps >= 0 && !this.playing && this.steps - this.endSteps >= END_PAUSE_SECONDS * STEPS_PER_SECOND) {
      this.endSteps = -1;
      if (this.done) this.overviewGoal = 1;
    }
    if (this.overviewGoal) this.overview = Math.min(1, this.overview + dt / OVERVIEW_IN_SECONDS);
    else if (this.overview > 0) this.overview = Math.max(0, this.overview - dt / OVERVIEW_OUT_SECONDS);
    this.stepMiners();
    this.stepParticles(dt);
  }

  // Who digs at the front of a lane: the people, and how much of the work is each.
  crew(lane) {
    const b = this.position | 0;
    const types = new Map();
    for (let j = 0; j < 4; j++) {
      const cell = this.mine.cells[lane][b - j];
      if (!cell) continue;
      for (let i = 2; i < cell.length; i += 2) types.set(cell[i], (types.get(cell[i]) || 0) + cell[i + 1] / (j + 1));
    }
    return [...types].sort((a, b) => b[1] - a[1]);
  }

  // The miners of a lane: [person, weight, types of file]. In a lane of other authors
  // they are those that worked in this interval.
  miners(lane) {
    const types = this.crew(lane);
    const b = this.position | 0;
    const span = this.mine.spanAt(lane, Math.min(this.intervals - 1, b));
    if (types.length && span && span[2] >= 0) return [[span[2], types.reduce((sum, q) => sum + q[1], 0), types]];
    if (!types.length) return [];
    const total = types.reduce((sum, q) => sum + q[1], 0);
    return (this.data.authors.others[b] || []).map((person) => [person, total / 4, types]);
  }

  // How the miners of a lane stand and swing, from the time: which of them is there,
  // where, and at which part of the swing.
  minerPoses(lane) {
    const { mine } = this;
    const front = this.front(lane);
    const b = Math.min(mine.height - 1, Math.max(3, (front - 1) | 0));
    const half = mine.halfWidth[lane][b];
    if (half < 4) return { half, poses: [] };
    const center = mine.centerX[lane][b];
    const crew = this.miners(lane).slice(0, clamp(((half * 2) / 15) | 0, 1, 5));
    const poses = crew.map(([person, weight, types], i) => {
      const x = center + (i - (crew.length - 1) / 2) * Math.min(17, (half * 2) / crew.length);
      const flipped = (i + lane) & 1;
      const speed = 1.6 + hash2(person, lane) * 0.7;
      const phase = (this.clock * speed + hash2(lane, i)) % 1;
      return { person, weight, types, x, flipped, phase };
    });
    return { half, center, poses };
  }

  // The sparks that fly from the pick, when it strikes.
  stepMiners() {
    if (!this.playing) return;
    const cm = Math.round(this.camera + this.look);
    for (let k = 0; k < this.mine.laneCount; k++) {
      const row = this.front(k) - cm;
      if (row < -20 || row > VIEW_HEIGHT + 20) continue;
      const { poses } = this.minerPoses(k);
      for (const pose of poses) {
        if (pose.phase <= 0.9 || this.random() >= 0.5) continue;
        const direction = pose.flipped ? -1 : 1;
        const sparks = Math.min(7, 2 + Math.log2(pose.weight + 1));
        for (let j = 0; j < sparks; j++) {
          const types = pose.types;
          const kind = types.length ? types[(this.random() * types.length) | 0][0] : pose.person;
          const color = this.random() < 0.65 ? tint(this.mine.highlight, pose.person, personColor(kind)) : [255, 226, 150];
          this.particles.push({
            x: pose.x + direction * 10, y: (this.front(k) | 0) - 2,
            vx: (this.random() - 0.5) * 95, vy: -30 - this.random() * 95, life: 0.5 + this.random() * 0.6, color,
          });
        }
      }
    }
    if (this.particles.length > MAX_PARTICLES) this.particles = this.particles.slice(-MAX_PARTICLES);
  }

  stepParticles(dt) {
    const floor = this.position * ROWS_PER_INTERVAL - 1;
    for (const p of this.particles) {
      p.vy += 260 * dt;
      p.x += p.vx * dt;
      p.y += p.vy * dt;
      p.life -= dt;
      if (p.y > floor) {
        p.y = floor;
        p.vy *= -0.35;
        p.vx *= 0.6;
      }
    }
    this.particles = this.particles.filter((p) => p.life > 0);
  }

  // The highlighted person, or -1.
  get highlight() {
    return this.mine.highlight;
  }

  // Takes the length and the highlight of the settings. The place is kept: only the speed of the dig and the colours change.
  configure({ seconds, highlight }) {
    this.seconds = seconds;
    this.rate = this.intervals / seconds;
    this.mine.setHighlight(highlight);
  }

  // The seconds of the show at which a position falls, at speed 1x, and the position at a time.
  secondsAt(position) {
    return position / this.rate;
  }

  positionAt(seconds) {
    return clamp(seconds * this.rate, 0, this.intervals - 1);
  }

  // What is under a point of the picture (in art pixels): the lines of the information box, as
  // text and a colour, and the frame to draw round it. A dig tells whose it is, when and how
  // many commits; a pause tells how long it lasted. Gives null when there is nothing.
  describeAt(x, y) {
    const { mine } = this;
    const { top, scale } = this.geometry;
    const row = (y - top) / scale;
    const b = Math.floor(row / ROWS_PER_INTERVAL);
    if ((this.overview > 0 && this.overview < 1) || b < 0 || b > this.position || b >= this.intervals) return null;
    const date = (interval) => formatDate(mine.secondsAt(interval), this.data.size < 4e5);
    const frame = (lane, interval) => {
      const at = interval * ROWS_PER_INTERVAL;
      const r = mine.halfWidth[lane][at] + 4;
      const e = Math.max(3, ROWS_PER_INTERVAL * scale * 0.8);
      return { x: mine.centerX[lane][at] - r, y: top + (interval + 0.5) * ROWS_PER_INTERVAL * scale - e, w: r * 2, h: e * 2 };
    };
    for (const p of mine.pauses) {
      if (b >= p.from && b < p.to && p.to <= this.position && Math.abs(x - mine.centerX[p.lane][b * ROWS_PER_INTERVAL]) < 14) {
        return {
          lines: [
            { text: mine.nameAt(p.lane, b), heading: true },
            { text: `Dig stopped: ${formatNumber(p.days)} ${plural(p.days, 'day', 'days')} with no commit` },
            { text: date(p.from) + ' – ' + date(p.to) },
          ],
          frame: frame(p.lane, b),
        };
      }
    }
    const depth = clamp(row | 0, 0, mine.height);
    for (let k = 0; k < mine.laneCount; k++) {
      if (!(mine.halfWidth[k][depth] > 2 && Math.abs(x - mine.centerX[k][depth]) < mine.halfWidth[k][depth] + 4)) continue;
      const span = mine.spanAt(k, b);
      if (!span) return null;
      const lines = [{ text: mine.nameAt(k, b), heading: true }];
      if (span[3]) lines.push({ text: `${date(span[0])} – ${date(span[1])}: ${formatNumber(span[3])} ${plural(span[3], 'commit', 'commits')}` });
      lines.push({ text: date(b) });
      let found = b;
      for (const d of this.overview > 0 ? [0, 1, -1, 2, -2, 3, -3] : [0, 1, -1, 2, -2]) {
        if (mine.cells[k][b + d] && b + d <= this.position) {
          found = b + d;
          break;
        }
      }
      const cell = mine.cells[k][found];
      if (cell && found <= this.position) {
        for (let i = 2; i < cell.length; i += 2) {
          const n = cell[i + 1];
          lines.push({
            text: `◆ ${this.data.authors.kinds[cell[i]]} · ${formatNumber(n)} ${plural(n, 'change', 'changes')}`,
            color: mine.shade(span[2], mixColors(personColor(cell[i]), WHITE, 0.2)),
          });
        }
      } else {
        lines.push({ text: 'No activity in this period' });
      }
      return { lines, frame: frame(k, found) };
    }
    return null;
  }

  // Whether anything is moving, so that the page draws.
  get busy() {
    return this.playing || this.overview !== this.overviewGoal || this.particles.length > 0;
  }

  // ---- drawing ----------------------------------------------------------------------

  // Draws what is seen, in the three layers, and gives the lights and the numbers the
  // light effects need. show says whether a part is drawn: here only the particles (sparks, dust and
  // sparkles) are asked for. The state of the view does not depend on it.
  draw(surface, show = () => true) {
    const particles = show('particles');
    const lights = [];
    const { mine } = this;
    const cm = Math.round(this.camera + this.look);
    let ambient = 0;
    if (this.overview <= 0) {
      this.drawDive(surface, cm, lights, particles);
      this.geometry = { top: -cm, scale: 1 };
    } else {
      const v = mine.overview();
      const grow = ease(clamp(this.overview / 0.7, 0, 1));
      const fullScale = v.rows / mine.height;
      const scale = Math.exp(Math.log(fullScale) * grow);
      const top = zoomTop(-cm, v.top, scale, fullScale, grow);
      ambient = clamp(this.overview / 0.6, 0, 1);
      this.geometry = { top: v.top, scale: fullScale };
      if (this.overview < 1) {
        if (grow < 0.02) this.drawDive(surface, cm, lights, particles);
        else this.drawZoomingOut(surface, v, top, scale);
      }
      const fade = clamp((this.overview - 0.45) / 0.5, 0, 1);
      if (fade > 0) this.drawOverview(surface, v, fade);
    }
    lights.sort((a, b) => b.intensity * b.radius - a.intensity * a.radius);
    // Past the end of the picture, so that the light effects take it for deep rock.
    return { lights, camera: this.overview > 0 ? 90999 : cm, ambient };
  }

  // The picture while the camera goes from the dig to the whole section.
  drawZoomingOut(surface, v, top, scale) {
    const { albedo: A, emissive: E, occlusion: O } = surface;
    const { mine } = this;
    A.fillStyle = '#090a18';
    A.fillRect(0, 0, VIEW_WIDTH, VIEW_HEIGHT);
    E.fillStyle = '#000';
    E.fillRect(0, 0, VIEW_WIDTH, VIEW_HEIGHT);
    A.imageSmoothingEnabled = E.imageSmoothingEnabled = true;
    for (let c = 0; c * CHUNK_ROWS < mine.height; c++) {
      const y = top + c * CHUNK_ROWS * scale;
      const h = CHUNK_ROWS * scale + 0.6;
      if (y > VIEW_HEIGHT || y + h < 0) continue;
      if (!mine.chunks.has(c)) {
        // Not made yet: the part of the picture of the whole section that is there.
        const end = Math.min(1, ((c + 1) * CHUNK_ROWS) / mine.height);
        const begin = (c * CHUNK_ROWS) / mine.height;
        for (const [ctx, image] of [[A, v.albedo], [E, v.glow]]) {
          ctx.drawImage(image, 0, v.top + begin * v.rows, VIEW_WIDTH, (end - begin) * v.rows, 0, y, VIEW_WIDTH, (end - begin) * mine.height * scale + 0.6);
        }
        continue;
      }
      const chunk = mine.chunk(c);
      A.drawImage(chunk.rock, 0, y, VIEW_WIDTH, h);
      if (c * CHUNK_ROWS < this.position * ROWS_PER_INTERVAL) {
        A.drawImage(chunk.dug, 0, y, VIEW_WIDTH, h);
        E.drawImage(chunk.glow, 0, y, VIEW_WIDTH, h);
      }
    }
    A.imageSmoothingEnabled = E.imageSmoothingEnabled = false;
    O.fillStyle = '#fff';
    O.fillRect(0, 0, VIEW_WIDTH, VIEW_HEIGHT);
  }

  // The whole section, faded in over the picture: what is not dug yet is dark.
  drawOverview(surface, v, fade) {
    const { albedo: A, emissive: E } = surface;
    A.globalAlpha = E.globalAlpha = fade;
    A.drawImage(v.albedo, 0, 0);
    E.drawImage(v.glow, 0, 0);
    const y = v.top + (this.position / this.intervals) * v.rows;
    if (this.position < this.intervals - 1) {
      A.globalAlpha = fade * 0.72;
      fillRect(A, '#05060d', 0, y, VIEW_WIDTH, v.top + v.rows - y);
      E.globalAlpha = fade;
      fillRect(E, '#000', 0, y, VIEW_WIDTH, VIEW_HEIGHT);
    }
    A.globalAlpha = E.globalAlpha = 1;
  }

  // The mine at the front of the dig: sky, rock, carts, lights, miners and sparks.
  drawDive(surface, cm, lights, particles) {
    const { albedo: A, emissive: E, occlusion: O } = surface;
    const { mine } = this;
    A.fillStyle = '#05060d';
    A.fillRect(0, 0, VIEW_WIDTH, VIEW_HEIGHT);
    E.fillStyle = '#000';
    E.fillRect(0, 0, VIEW_WIDTH, VIEW_HEIGHT);
    O.setTransform(0.25, 0, 0, 0.25, 0, 0);
    O.fillStyle = '#000';
    O.fillRect(0, 0, VIEW_WIDTH, VIEW_HEIGHT);
    if (cm < 0) this.drawSky(surface, cm);

    const reached = this.position * ROWS_PER_INTERVAL;
    const first = Math.max(0, Math.floor(cm / CHUNK_ROWS));
    const last = Math.floor((cm + VIEW_HEIGHT) / CHUNK_ROWS);
    O.fillStyle = '#fff';
    O.fillRect(0, Math.max(0, -cm), VIEW_WIDTH, VIEW_HEIGHT);
    for (let c = first; c <= last; c++) A.drawImage(mine.chunk(c).rock, 0, c * CHUNK_ROWS - cm);

    // The dug part of each shaft, only down to the front of its dig.
    for (const ctx of [A, E, O]) {
      ctx.save();
      ctx.beginPath();
      for (let k = 0; k < mine.laneCount; k++) {
        const [left, right] = mine.slot[k];
        ctx.rect(k ? left : 0, -10 - cm, (k === mine.laneCount - 1 ? VIEW_WIDTH : right) - (k ? left : 0), this.front(k) + 10);
      }
      ctx.clip();
    }
    for (let c = first; c <= last; c++) {
      if (c * CHUNK_ROWS > reached + 20) break;
      const chunk = mine.chunk(c);
      const y = c * CHUNK_ROWS - cm;
      A.drawImage(chunk.dug, 0, y);
      E.drawImage(chunk.glow, 0, y);
      O.drawImage(chunk.mask, 0, y, VIEW_WIDTH, CHUNK_ROWS);
    }
    this.drawCarts(surface, cm, lights, reached);
    for (const ctx of [A, E, O]) ctx.restore();
    if (cm < 8) this.drawGrass(A, -cm | 0);

    const flicker = 0.92 + 0.08 * Math.sin(this.clock * 13) * Math.sin(this.clock * 7.3);
    for (const l of mine.lanterns) {
      if (l.lit && l.y < reached && l.y > cm - 110 && l.y < cm + VIEW_HEIGHT + 110) {
        lights.push({ x: l.x, y: l.y + 2 - cm, radius: 118, intensity: 0.95 * flicker, color: [255, 176, 92] });
      }
    }
    for (const v of mine.veins) {
      if (v.y < reached - 6 && v.y > cm - 60 && v.y < cm + VIEW_HEIGHT + 60) {
        lights.push({ x: v.x, y: v.y - cm, radius: 78, intensity: v.strength * 0.75, color: v.color });
      }
    }
    this.drawMiners(surface, cm, lights);
    if (!particles) return;
    for (const p of this.particles) {
      fillRect(A, css(p.color), p.x, p.y - cm, 2, 2);
      fillRect(E, css(p.color, Math.min(1, p.life * 2)), p.x, p.y - cm, 2, 2);
    }
    this.drawDust(E, cm, reached);
    this.drawSparkles(E, cm, reached);
  }

  // The little carts that run in the tunnels, with a light each.
  drawCarts(surface, cm, lights, reached) {
    const { albedo: A, emissive: E } = surface;
    const { mine } = this;
    for (const t of mine.tunnels) {
      if (t.y > reached - 14 || t.y < cm - 20 || t.y > cm + VIEW_HEIGHT + 20) continue;
      const run = t.x1 - t.x0 - 16;
      if (run < 20) continue;
      const along = (this.clock * (14 + hash2(t.y) * 12) + hash2(t.y, 2) * 400) % (2 * run);
      const x = t.x0 + 8 + (along < run ? along : 2 * run - along);
      const y = mine.tunnelCenter(t, x) + t.height - 4 - cm;
      const cell = mine.cells[t.from][(t.y / ROWS_PER_INTERVAL) | 0] || mine.cells[t.to][(t.y / ROWS_PER_INTERVAL) | 0] || [0, 0, 0];
      const color = personColor(cell[2]);
      fillRect(A, '#141020', x - 6, y - 7, 13, 6);
      fillRect(A, '#6d7690', x - 5, y - 7, 11, 5);
      fillRect(A, '#a9b3c9', x - 5, y - 7, 11, 1);
      fillRect(A, '#0c0a16', x - 4, y - 2, 3, 3);
      fillRect(A, '#0c0a16', x + 2, y - 2, 3, 3);
      for (let i = 0; i < 4; i++) {
        fillRect(A, css(i & 1 ? color : mixColors(color, WHITE, 0.4)), x - 4 + i * 2.4, y - 9 - (i % 2), 2, 2);
        fillRect(E, css(color, 0.6), x - 4 + i * 2.4, y - 9 - (i % 2), 2, 2);
      }
      lights.push({ x, y: y - 8, radius: 62, intensity: 0.6, color });
    }
  }

  // The miners at the front of each dig, with their picks, and the rubble.
  drawMiners(surface, cm, lights) {
    const { albedo: A, emissive: E } = surface;
    const { mine } = this;
    for (let k = 0; k < mine.laneCount; k++) {
      const y = (this.front(k) - cm) | 0;
      if (y < -20 || y > VIEW_HEIGHT + 20) continue;
      const { half, center, poses } = this.minerPoses(k);
      if (half < 4) continue;
      const rowAt = Math.min(mine.height - 1, Math.max(3, (this.front(k) - 1) | 0));
      for (let i = 0; i < half * 1.5; i++) {
        const x = center - half + hash2(i, k) * half * 2;
        fillRect(A, css(scaleColor(mine.palette(x, rowAt)[2 + (i & 1)], 0.95)), x, y - 1 - hash2(i, k + 3) * 2, 2 + hash2(i, 5) * 2, 3);
      }
      for (const pose of poses) this.drawMiner(A, E, lights, pose, y);
      if (poses.length) lights.push({ x: center, y: y - 10, radius: 66, intensity: 0.55, color: mine.shade(poses[0].person, personColor(poses[0].person)) });
    }
  }

  drawMiner(A, E, lights, pose, y) {
    const { x, flipped, phase } = pose;
    const direction = flipped ? -1 : 1;
    const angle = phase < 0.7 ? -2.1 + phase * 0.5 : lerp(-1.75, 0.75, (phase - 0.7) / 0.3);
    const bob = phase > 0.85 ? 1 : 0;
    const grey = this.mine.highlight >= 0 && pose.person !== this.mine.highlight;
    A.drawImage(minerSprite(pose.person, flipped, grey), (x - 7) | 0, y - 15 + bob);
    const px = x + direction * 3;
    const py = y - 5 + bob;
    for (let q = 0; q < 10; q++) fillRect(A, '#a8743e', px + Math.cos(angle) * q * direction, py + Math.sin(angle) * q, 1, 1);
    for (let q = -3; q <= 3; q++) {
      const along = 10 - Math.abs(q) * 0.4;
      fillRect(A, q > 0 ? '#e6edf8' : '#9aa6bf', px + (Math.cos(angle) * along - Math.sin(angle) * q) * direction, py + Math.sin(angle) * along + Math.cos(angle) * q, 2, 1);
    }
    fillRect(E, '#fff2b0', x + (flipped ? -5 : 3), y - 12 + bob, 2, 1);
    lights.push({ x: x + direction * 9, y: y - 13, radius: 96, intensity: 0.95, color: [255, 236, 190] });
  }

  // Specks of dust that drift in the light.
  drawDust(E, cm, reached) {
    for (let i = 0; i < 46; i++) {
      const x = (hash2(i, 90) * VIEW_WIDTH + Math.sin(this.clock * 0.3 + i) * 16) % VIEW_WIDTH;
      const wy = (((hash2(i, 91) * VIEW_HEIGHT - this.clock * (4 + hash2(i, 92) * 8) - cm) % VIEW_HEIGHT) + VIEW_HEIGHT) % VIEW_HEIGHT;
      if (wy + cm > 0 && wy + cm < reached) fillRect(E, css([255, 220, 170], 0.1 + 0.12 * Math.sin(this.clock + i)), x, wy, 1, 1);
    }
  }

  // A crystal glints now and then.
  drawSparkles(E, cm, reached) {
    const { crystals } = this.mine;
    for (let i = 0; i < crystals.length; i += 5) {
      const g = crystals[i];
      if (g.y < cm || g.y > cm + VIEW_HEIGHT || g.y > reached - 3) continue;
      if (Math.sin(this.clock * 1.7 + i * 1.3) > 0.965) {
        const x = g.x | 0;
        const y = (g.y - cm) | 0;
        fillRect(E, '#fff', x - 2, y, 5, 1);
        fillRect(E, '#fff', x, y - 2, 1, 5);
      }
    }
  }

  // ---- the surface ---------------------------------------------------------------------

  // The sky, the moon, the mountains, the pines, and the head frame of each shaft.
  drawSky(surface, cm) {
    const { albedo: A, emissive: E } = surface;
    const { mine } = this;
    if (!this.sky) this.sky = this.makeSky();
    const ground = -cm | 0;
    A.drawImage(this.sky.picture, 0, ((ground - 375) * 0.25) | 0);
    const moonY = 78 + (((ground - 375) * 0.3) | 0);
    for (let i = -24; i <= 24; i++) {
      const w = Math.sqrt(576 - i * i) | 0;
      fillRect(A, '#ffe9c4', 690 - w, moonY + i, w * 2, 1);
      fillRect(E, '#8a6a50', 690 - w, moonY + i, w * 2, 1);
    }
    fillRect(A, '#ecc69c', 680, moonY - 8, 8, 5);
    fillRect(A, '#ecc69c', 698, moonY + 5, 6, 4);
    fillRect(A, '#ecc69c', 686, moonY + 12, 4, 3);
    this.sky.mountains.forEach((m, i) => A.drawImage(m, 0, ((ground - 375) * (0.45 + i * 0.17)) | 0));
    for (let i = 0; i < 46; i++) {
      const x = (hash2(i, 50) * VIEW_WIDTH) | 0;
      let blocked = false;
      for (let k = 0; k < mine.laneCount; k++) if (Math.abs(x - mine.centerX[k][2]) < mine.halfWidth[k][2] + 22) blocked = true;
      if (blocked) continue;
      const h = (26 + hash2(i, 51) * 42) | 0;
      fillRect(A, '#1b1430', x - 1, ground - 10, 3, 10);
      for (let y = 0; y < h; y++) {
        const w = ((((y % 11) / 11) * 0.55 + 0.45) * (y / h) * h * 0.27) | 0;
        fillRect(A, '#14203a', x - w, ground - 8 - h + y, w * 2 + 1, 1);
        fillRect(A, '#28435a', x + w - 1 - (w >> 1), ground - 8 - h + y, 1 + (w >> 1), 1);
      }
    }
    for (let k = 0; k < mine.laneCount; k++) {
      if (mine.halfWidth[k][2] < 3) continue;
      this.drawHeadFrame(A, E, mine.centerX[k][2] | 0, Math.max(9, mine.halfWidth[k][2] + 3) | 0, ground);
    }
  }

  // The tower over the mouth of a shaft, with a wheel that turns and a light.
  drawHeadFrame(A, E, x, w, ground) {
    for (let y = 0; y < 52; y++) {
      const d = (w * (1 - y / 90)) | 0;
      fillRect(A, '#6b4128', x - d, ground - y, 2, 1);
      fillRect(A, '#a06a3c', x + d, ground - y, 2, 1);
      if (y % 13 === 0) fillRect(A, '#7d4f2e', x - d, ground - y, d * 2, 2);
      const u = ((y % 26) / 26) * 2 * d;
      fillRect(A, '#4e3020', x - d + u, ground - y, 2, 1);
    }
    fillRect(A, '#3a2438', x - w * 0.6 - 4, ground - 56, w * 1.2 + 9, 5);
    fillRect(A, '#b0503e', x - w * 0.6 - 6, ground - 59, w * 1.2 + 13, 3);
    const radius = 7;
    for (let a = 0; a < 20; a++) {
      fillRect(A, '#c6cede', x + Math.cos((a / 20) * 6.283) * radius, ground - 46 + Math.sin((a / 20) * 6.283) * radius, 1, 1);
    }
    for (let a = 0; a < 3; a++) {
      for (let q = 0; q < radius; q++) {
        fillRect(A, '#7f8aa6', x + Math.cos(this.position * 0.9 + a * 2.1) * q, ground - 46 + Math.sin(this.position * 0.9 + a * 2.1) * q, 1, 1);
      }
    }
    fillRect(A, '#ffd98a', x - 1, ground - 63, 3, 3);
    fillRect(E, '#ffd98a', x - 1, ground - 63, 3, 3);
  }

  // The grass between the head frames.
  drawGrass(A, ground) {
    const { mine } = this;
    for (let x = 0; x < VIEW_WIDTH; x++) {
      let over = false;
      for (let k = 0; k < mine.laneCount; k++) if (Math.abs(x - mine.centerX[k][3]) < mine.halfWidth[k][3]) over = true;
      if (over) continue;
      const tall = (hash2(x, 60) * 5) | 0;
      fillRect(A, '#2f6b4a', x, ground - 1, 1, 6 + ((hash2(x, 61) * 5) | 0));
      fillRect(A, x % 3 ? '#5fae58' : '#a4d267', x, ground - 2 - (tall > 3 ? tall - 2 : 0), 1, 3);
    }
  }

  // The sky and the mountains are made once.
  makeSky() {
    const { canvas, ctx } = makeCanvas(VIEW_WIDTH, VIEW_HEIGHT);
    const image = ctx.createImageData(VIEW_WIDTH, VIEW_HEIGHT);
    const gradient = ['#0b1030', '#1d1b4b', '#46296b', '#8a3f78', '#d9646a', '#ffab6b'].map(rgb);
    for (let y = 0; y < VIEW_HEIGHT; y++) {
      for (let x = 0; x < VIEW_WIDTH; x++) {
        const v = clamp((y / 370) ** 1.25 * 5 + dither(x, y) * 0.55, 0, 4.99);
        const k = Math.floor(v);
        const color = mixColors(gradient[k], gradient[k + 1], Math.floor((v - k) * 4) / 4);
        const o = (y * VIEW_WIDTH + x) * 4;
        image.data[o] = color[0];
        image.data[o + 1] = color[1];
        image.data[o + 2] = color[2];
        image.data[o + 3] = 255;
      }
    }
    ctx.putImageData(image, 0, 0);
    for (let i = 0; i < 150; i++) {
      const big = hash2(i, 4) > 0.9;
      fillRect(ctx, css([255, 240, 255], 0.25 + hash2(i, 3) * 0.7), hash2(i, 1) * VIEW_WIDTH, hash2(i, 2) ** 1.6 * 230, big ? 2 : 1, big ? 2 : 1);
    }
    const ridge = (base, amplitude, scale, dark, light, seed) => {
      const layer = makeCanvas(VIEW_WIDTH, VIEW_HEIGHT);
      for (let i = 0; i < VIEW_WIDTH; i++) {
        const h = (base - amplitude * (Math.abs(noise1(i / scale, seed) - 0.5) * 2 * 0.6 + noise1(i / (scale / 3), seed + 1) * 0.3 + noise1(i / 9, seed + 2) * 0.07)) | 0;
        fillRect(layer.ctx, dark, i, h, 1, VIEW_HEIGHT - h);
        const w = (3 + noise1(i / 6, seed) * 13) | 0;
        if ((i + w) % 3) fillRect(layer.ctx, light, i, h, 1, w);
      }
      return layer.canvas;
    };
    return {
      picture: canvas,
      mountains: [
        ridge(330, 210, 150, '#5b3a78', '#b7688c', 11),
        ridge(350, 150, 95, '#3a2a60', '#74477e', 21),
        ridge(362, 85, 60, '#221c44', '#3f2f62', 31),
      ],
    };
  }
}
