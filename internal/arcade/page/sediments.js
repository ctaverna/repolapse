// The sediments view: each file is a block that stands in the shaft of its folders.
// A change sends the block to the top, hot; the others sink and cool. The people
// stand on a walkway above the shafts and fire the changes from their cannons.
//
// SedimentSim is the simulation and does not touch the document (so Node can run it in
// the tests). SedimentsView is the show: the position in the history, and the drawing.

'use strict';

const HEAT_COLORS = ['#fff6c8', '#ffd257', '#ff9a3c', '#f8603a', '#d63a58', '#a3327c', '#6f3390', '#4a3a9a', '#34509c', '#2f6690', '#3a6f7e', '#4a6b6c', '#55625f', '#5d5a55', '#514a48', '#443e40'].map(rgb);

// The legend of the ages: the colour (a position in HEAT_COLORS) and the text.
const AGE_LEGEND = [[0, 'just changed'], [3, '3 months'], [5.5, '1 year'], [8, '3 years'], [11, '8 years'], [14, 'over 15 years']];
// The days that go with the colours of the legend, in a history of more than four years.
const AGE_DAYS = [[3, 90], [5.5, 365], [8, 1095], [11, 2920]];
const SCALED_HISTORY_DAYS = 1500; // below this, the ages are scaled down
const FULL_AGE_DAYS = 5475; // 15 years

const SHAFT_AREA = 930; // the width the shafts share
const WALKWAY = 112; // the row of the walkway
const SHAFT_TOP = 119;
const FLOOR = 486;
const COLUMN_MAX_HEIGHT = 326;
const SHAFT_GAP = 11;
const MAX_BLOCK = 24;
const MIN_BLOCK = 3;
const MAX_WALKERS = 6; // with more than 7 authors
const FEW_AUTHORS = 7;
const WALKER_SPACING = 40;
const WALKER_SPEED = 110; // pixels a second at most (R5.4: 960 pixels take more than 3 seconds)
const LAYOUT_EVERY = 4.5; // seconds between two layouts when nothing forces one
const PARTICLE_LIMIT = 400;
const LAG_SECONDS = 2; // the history slows down when a person is this late
const LAG_SPEED = 0.35;
const LAG_BUDGET = 0.1; // the slowing down costs at most this share of the length (R3.6)
const OTHERS = 'others';

// The kinds of shot: straight down into the shaft under the cannon, a flat shot into
// a shaft next to it, and an arc over the walkway to any other.
const SHOT_ARC = 0;
const SHOT_FLAT = 1;
const SHOT_DOWN = 2;

// ---- the keywords -------------------------------------------------------------------------

// The keywords of the sediments view are chosen in the page, among the candidates that the program wrote, by the
// length on show: about 1.7 for each second, and spaced in the time of the show. The program wrote the
// candidates in the order in which they are taken, best first.
const KEYWORDS_PER_SECOND = 1.7;
const KEYWORD_NEAR = 0.8; // at most three within this many seconds
const KEYWORD_MAX_NEAR = 3;
const KEYWORD_SHAFT_SECONDS = 1.3; // none for the same shaft within this
const KEYWORD_REPEAT_SECONDS = 5; // and the same text within this

// Compares two texts as the program does, by code points (the order of their bytes in UTF-8).
function compareTexts(a, b) {
  const x = [...a];
  const y = [...b];
  for (let i = 0; i < Math.min(x.length, y.length); i++) {
    const d = x[i].codePointAt(0) - y[i].codePointAt(0);
    if (d) return d;
  }
  return x.length - y.length;
}

// The keywords to fire for a length: [interval, group, person, text] in order of time. The weights are those of the
// intervals, as in the data, and seconds the length at speed 1x. The rules are those that the program had when it
// chose them: a budget, at most three within 0.8 seconds, none for the same shaft within 1.3 seconds and
// none with the same text within 5.
function chooseKeywords(candidates, weights, seconds) {
  const total = weights.reduce((sum, w) => sum + w, 0);
  const at = [];
  let elapsed = 0;
  for (const w of weights) {
    at.push((elapsed * seconds) / total);
    elapsed += w;
  }
  const budget = KEYWORDS_PER_SECOND * seconds;
  const kept = [];
  const keptAt = [];
  for (const c of candidates) {
    if (kept.length >= budget) break;
    const t = at[c[0]];
    let near = 0;
    let sameGroup = false;
    let sameText = false;
    for (let i = 0; i < kept.length; i++) {
      const d = Math.abs(keptAt[i] - t);
      if (d < KEYWORD_NEAR) near++;
      sameGroup = sameGroup || (kept[i][1] === c[1] && d < KEYWORD_SHAFT_SECONDS);
      sameText = sameText || (kept[i][3] === c[3] && d < KEYWORD_REPEAT_SECONDS);
    }
    if (near < KEYWORD_MAX_NEAR && !sameGroup && !sameText) {
      kept.push(c);
      keptAt.push(t);
    }
  }
  return kept.sort((a, b) => a[0] - b[0] || a[1] - b[1] || a[2] - b[2] || compareTexts(a[3], b[3]));
}

// ---- the simulation -----------------------------------------------------------------

class SedimentSim {
  constructor(data, keywords = []) {
    this.data = data;
    this.people = data.people;
    const s = data.sediments;
    this.groups = s.groups;
    this.paths = s.paths;
    this.groupOf = s.group;
    this.changes = s.changes;
    this.intervals = data.counts.length;
    this.pathCount = s.paths.length;
    this.groupCount = s.groups.length;
    this.each = s.each;
    this.days = data.size / 86400; // days in an interval
    this.few = data.people.length <= FEW_AUTHORS;
    this.highlight = data.highlight; // the person who stays in colour, or -1

    // In a history shorter than about four years every age is scaled down.
    const spanDays = this.intervals * this.days;
    this.ageScale = spanDays < SCALED_HISTORY_DAYS ? spanDays / FULL_AGE_DAYS : 1;
    this.ages = this.ageScale === 1 ? AGE_LEGEND : [
      [0, AGE_LEGEND[0][1]],
      ...AGE_DAYS.map(([color, days]) => [color, ageText(days * this.ageScale)]),
      [14, 'over ' + ageText(5000 * this.ageScale)],
    ];

    this.setKeywords(keywords);

    // For each file: the interval of its last change and its author, where it is drawn, its place in
    // a stack, its flight, and the change that is waiting for a cannon.
    const n = this.pathCount;
    for (const name of ['lastChange', 'drawX', 'drawY', 'fall', 'flight', 'flightRate', 'riseHeat', 'originX', 'originY', 'pendingInterval']) this[name] = new Float32Array(n);
    for (const name of ['author', 'column', 'row', 'pending', 'fileShot']) this[name] = new Int32Array(n);
    this.alive = new Uint8Array(n);
    // For each group: where its shaft is drawn and where it should be, when it was last
    // changed, how many changes are on their way to it, and its stacks.
    const g = this.groupCount;
    this.shaftX = new Float32Array(g);
    this.shaftWidth = new Float32Array(g);
    this.targetX = new Float32Array(g);
    this.targetWidth = new Float32Array(g);
    this.touched = new Float32Array(g);
    this.incoming = new Int32Array(g);
    this.steps = 0;
    this.reset();
  }

  get clock() {
    return this.steps * STEP_SECONDS;
  }

  // The words to fire, by interval: [interval, group, person, text], as chooseKeywords gives them. What is fired
  // already is not changed; the next intervals use these.
  setKeywords(keywords) {
    this.keywordsAt = new Map();
    for (const k of keywords) {
      if (!this.keywordsAt.has(k[0])) this.keywordsAt.set(k[0], []);
      this.keywordsAt.get(k[0]).push(k);
    }
  }

  // The state before the first interval. The random numbers start again (R8.2).
  reset() {
    this.random = createRandom(2);
    this.interval = -1;
    this.particles = [];
    this.alive.fill(0);
    this.flight.fill(0);
    this.fall.fill(0);
    this.pending.fill(0);
    this.incoming.fill(0);
    this.stacks = Array.from({ length: this.groupCount }, () => null);
    this.shaftWidth.fill(0);
    this.targetWidth.fill(0);
    this.touched.fill(-1e9);
    this.blockSize = 16;
    this.drawnBlockSize = 16;
    this.moving = 0;
    this.walkers = new Map();
    this.words = [];
    this.wordQueue = [];
    this.animate = false;
    for (const i of this.data.sediments.initial) {
      this.lastChange[i] = -90 / this.days;
      this.author[i] = -1;
      this.push(i);
    }
    this.layOut(false);
    this.settle();
  }

  // Puts everything where it belongs, with no movement.
  settle() {
    for (let k = 0; k < this.groupCount; k++) {
      this.shaftX[k] = this.targetX[k];
      this.shaftWidth[k] = this.targetWidth[k];
    }
    this.drawnBlockSize = this.blockSize;
    for (let i = 0; i < this.pathCount; i++) if (this.alive[i]) this.snap(i);
    this.moving = 0;
    this.placePeople(9);
  }

  // The column of a file, and the place where its block rests.
  restX(i) {
    return this.targetX[this.groupOf[i]] + this.column[i] * this.blockSize;
  }

  restY(i) {
    return FLOOR - (this.row[i] + 1) * this.blockSize;
  }

  snap(i) {
    this.drawX[i] = this.restX(i);
    this.drawY[i] = this.restY(i);
    this.flight[i] = 0;
    this.fall[i] = 0;
  }

  // Puts a file at the top of the least full column of its shaft, opening the shaft if it is closed.
  push(i) {
    const g = this.groupOf[i];
    if (!this.stacks[g]) {
      this.stacks[g] = [[], []];
      this.needsLayout = true;
    }
    const columns = this.stacks[g];
    let fewest = 1e9;
    let chosen = 0;
    const start = (hash2(i, this.interval) * columns.length) | 0;
    for (let j = 0; j < columns.length; j++) {
      const c = (j + start) % columns.length;
      if (columns[c].length < fewest) {
        fewest = columns[c].length;
        chosen = c;
      }
    }
    this.column[i] = chosen;
    this.row[i] = columns[chosen].length;
    columns[chosen].push(i);
    this.alive[i] = 1;
  }

  // Takes a file out of its column, and the blocks above it come down.
  pull(i) {
    const column = this.stacks[this.groupOf[i]][this.column[i]];
    column.splice(this.row[i], 1);
    for (let r = this.row[i]; r < column.length; r++) this.row[column[r]] = r;
    this.alive[i] = 0;
  }

  blocksIn(g) {
    return this.stacks[g] ? this.stacks[g].reduce((sum, column) => sum + column.length, 0) : 0;
  }

  // How hot a block is: from the days since its change to a place in HEAT_COLORS.
  heatOfDays(days) {
    const d = days / this.ageScale;
    const h = d < 20 ? d / 20
      : d < 90 ? 1 + ((d - 20) / 70) * 2
      : d < 365 ? 3 + ((d - 90) / 275) * 2.5
      : d < 1095 ? 5.5 + ((d - 365) / 730) * 2.5
      : d < 2920 ? 8 + ((d - 1095) / 1825) * 3
      : 11 + ((d - 2920) / 2555) * 3;
    return clamp(h, 0, 15);
  }

  heat(i) {
    return this.heatOfDays(Math.max(0, this.interval - this.lastChange[i]) * this.days);
  }

  // ---- the layout of the shafts -------------------------------------------------------------

  // Decides the size of the blocks and the width of each shaft, so that all fit: only
  // the groups that hold files have a shaft, the wider the more files, and the narrower
  // the longer they have been still. The stacks are rebuilt when a shaft changes its number of columns.
  layOut(animated) {
    const open = [];
    for (let k = 0; k < this.groupCount; k++) {
      const n = this.blocksIn(k) + this.incoming[k];
      if (!n) {
        this.stacks[k] = null;
        this.targetWidth[k] = 0;
        continue;
      }
      const cold = this.heatOfDays((this.interval - this.touched[k]) * this.days);
      open.push({ group: k, files: n, weight: n ** 0.62 * (cold > 8 ? 0.55 : cold > 6 ? 0.75 : 1) });
    }
    this.needsLayout = false;
    if (!open.length) return;

    const widthOf = (z) => (columns) => columns.reduce((sum, c) => sum + c * z + SHAFT_GAP, 0);
    let done = false;
    for (let z = MAX_BLOCK; z >= MIN_BLOCK && !done; z--) {
      const least = Math.ceil(30 / z);
      let share = 12;
      const columnsFor = () => open.map((q) => Math.max(least, Math.ceil((q.files * 1.08 * z) / COLUMN_MAX_HEIGHT), Math.round(share * q.weight)));
      let columns = columnsFor();
      while (widthOf(z)(columns) > SHAFT_AREA && share > 0.02) {
        share *= 0.96;
        columns = columnsFor();
      }
      if (widthOf(z)(columns) <= SHAFT_AREA || z === MIN_BLOCK) {
        open.forEach((q, j) => {
          q.columns = Math.min(columns[j], Math.max(least, Math.ceil(q.files / 3)));
          // A shaft that is nearly right keeps the columns it has, so that the stacks do not move.
          const old = this.stacks[q.group] ? this.stacks[q.group].length : 0;
          if (animated && old >= least && old < q.columns && old >= q.columns * 0.75 &&
              (q.files * 1.08 * z) / COLUMN_MAX_HEIGHT <= old && this.stacks[q.group].every((s) => s.length * z <= COLUMN_MAX_HEIGHT)) {
            q.columns = old;
          }
        });
        this.blockSize = z;
        done = true;
      }
    }

    let x = ((VIEW_WIDTH - open.reduce((sum, q) => sum + q.columns * this.blockSize + SHAFT_GAP, 0) + SHAFT_GAP) / 2) | 0;
    for (const q of open) {
      const old = this.stacks[q.group] || (this.stacks[q.group] = []);
      this.targetX[q.group] = x;
      this.targetWidth[q.group] = q.columns * this.blockSize;
      x += q.columns * this.blockSize + SHAFT_GAP;
      if (!this.shaftWidth[q.group]) this.shaftX[q.group] = this.targetX[q.group] + this.targetWidth[q.group] / 2;
      if (old.length !== q.columns || old.some((s) => s.length * this.blockSize > COLUMN_MAX_HEIGHT)) this.restack(q.group, q.columns);
    }
    this.layoutTime = this.clock;
    this.moving = animated ? 0.5 : 0;
  }

  // Puts the files of a shaft in a number of columns: the oldest at the bottom, the columns even.
  restack(group, columns) {
    const old = this.stacks[group];
    const result = old.slice(0, columns);
    const spare = old.slice(columns).flat();
    while (result.length < columns) result.push([]);
    const most = Math.ceil(this.blocksIn(group) / columns);
    for (const column of result) while (column.length > most) spare.push(column.pop());
    const byAge = (a, b) => this.lastChange[a] - this.lastChange[b] || a - b;
    spare.sort(byAge);
    for (const i of spare) {
      let shortest = 0;
      for (let j = 1; j < result.length; j++) if (result[j].length < result[shortest].length) shortest = j;
      result[shortest].push(i);
    }
    result.forEach((column, j) => {
      column.sort(byAge);
      column.forEach((i, r) => {
        this.column[i] = j;
        this.row[i] = r;
      });
    });
    this.stacks[group] = result;
  }

  // Whether the layout has to be made again: a shaft was born or is full, one is empty, or the
  // blocks were left alone for long.
  layoutNeeded() {
    if (this.needsLayout) return true;
    for (let k = 0; k < this.groupCount; k++) {
      const stacks = this.stacks[k];
      if (!stacks) continue;
      let n = this.incoming[k];
      for (const column of stacks) {
        n += column.length;
        if (column.length * this.blockSize > COLUMN_MAX_HEIGHT + 14) return true;
      }
      if (!n) return true;
    }
    return this.clock - this.layoutTime > LAYOUT_EVERY || this.layoutTime > this.clock;
  }

  // ---- the people ---------------------------------------------------------------------

  walkerName(person) {
    return person < 0 ? OTHERS : this.people[person];
  }

  // The walker of a person: they come in when they have work. With many authors only six
  // stand on the walkway, and a person who is idle makes room for one who works; the others
  // are one grey miner.
  walker(person, group) {
    let w = this.walkers.get(person);
    if (!w) {
      // The highlighted person always has a place: the cap does not hold for them (R7.3).
      if (!this.few && this.walkers.size >= MAX_WALKERS && person >= 0 && person !== this.highlight) {
        let idlest = null;
        for (const q of this.walkers.values()) {
          if (q.person >= 0 && q.person !== this.highlight && !q.queue.length && (!idlest || q.lastWork < idlest.lastWork)) idlest = q;
        }
        if (idlest && idlest.lastWork < this.interval - 1 && (this.clock - idlest.arrived > 1.1 || !this.animate)) this.walkers.delete(idlest.person);
        else return this.walker(-1, group);
      }
      if (!this.few && person === this.highlight && this.walkers.size >= MAX_WALKERS) this.makeRoom();
      w = {
        person, x: clamp((this.targetX[group] || VIEW_WIDTH / 2) + this.targetWidth[group] / 2, 40, VIEW_WIDTH - 40),
        arrived: this.clock, lastWork: this.interval, threwAt: -9, facing: 0, alpha: 0, angle: 1.57,
        recent: new Map(), recentAt: this.interval, home: group, homeSince: -9, cooldown: 0, queue: [],
        width: this.walkerName(person).length * 6 + 16,
      };
      this.walkers.set(person, w);
    }
    // The work done lately fades: it halves in about ten intervals.
    if (w.recentAt !== this.interval) {
      const k = 0.93 ** (this.interval - w.recentAt);
      for (const [g, v] of w.recent) w.recent.set(g, v * k);
      w.recentAt = this.interval;
    }
    w.recent.set(group, (w.recent.get(group) || 0) + 1);
    w.lastWork = this.interval;
    return w;
  }

  // Sends away the walker who has been idle the longest, to give a place to the highlighted person. A
  // walker with changes to fire stays: the place is then taken over the cap, for a while.
  makeRoom() {
    let idlest = null;
    for (const q of this.walkers.values()) {
      if (q.person !== this.highlight && !q.queue.length && (!idlest || q.lastWork < idlest.lastWork)) idlest = q;
    }
    if (idlest) this.walkers.delete(idlest.person);
  }

  // The point over a shaft where a file is dropped from.
  dropColumn(i) {
    const g = this.groupOf[i];
    return clamp(this.targetX[g] + this.targetWidth[g] * (0.08 + 0.84 * hash2(i, 17)), 12, VIEW_WIDTH - 12);
  }

  // How a person shoots at a shaft: down into the shaft under the cannon (SHOT_DOWN), flat into
  // a shaft next to it, less than 60 pixels away or 200 with no other shaft in between (SHOT_FLAT),
  // or in an arc over the walkway to any other (SHOT_ARC).
  shotKind(walker, group) {
    const left = this.targetX[group];
    const right = left + this.targetWidth[group];
    if (walker.x > left - 3 && walker.x < right + 3) return SHOT_DOWN;
    const edge = walker.x < left ? left - walker.x : walker.x - right;
    if (edge < 60) return SHOT_FLAT;
    if (edge > 200) return SHOT_ARC;
    for (let k = 0; k < this.groupCount; k++) {
      if (k === group || !this.targetWidth[k]) continue;
      const between = walker.x < left
        ? this.targetX[k] > walker.x && this.targetX[k] < left
        : this.targetX[k] + this.targetWidth[k] < walker.x && this.targetX[k] >= right;
      if (between) return SHOT_ARC;
    }
    return SHOT_FLAT;
  }

  // The door of a shaft: where a flat shot comes in, at the near edge.
  door(group, x) {
    const left = this.shaftX[group];
    const width = this.shaftWidth[group];
    const inset = Math.min(9, width * 0.25);
    return x < left ? left + inset : left + width - inset;
  }

  // The angle of the barrel to hit a shaft.
  aimAt(walker, group) {
    const kind = this.shotKind(walker, group);
    const toCentre = this.targetX[group] + this.targetWidth[group] / 2 - walker.x;
    if (kind === SHOT_DOWN) return Math.atan2(-105, clamp(toCentre, -90, 90));
    if (kind === SHOT_FLAT) return Math.atan2(WALKWAY - 7 - SHAFT_TOP - 3, this.door(group, walker.x) - walker.x);
    return Math.atan2(4 * this.arcHeight(toCentre), toCentre);
  }

  // The angle of the barrel for a shot at a distance, which is that of the arc.
  arcHeight(distance) {
    return 24 + Math.min(46, Math.abs(distance) * 0.085);
  }

  // The mouth of the cannon.
  muzzle(walker) {
    return [walker.x + Math.cos(walker.angle) * 13, WALKWAY - 7 - Math.sin(walker.angle) * 13];
  }

  // Each person stands over the folder they work on most, and fires the changes at the
  // others, one folder at a time. No two people are less than 40 pixels apart.
  placePeople(dt) {
    if (!this.few) {
      for (const w of this.walkers.values()) {
        if (this.interval - w.lastWork > 9 && !w.queue.length && this.walkers.size > 1) this.walkers.delete(w.person);
      }
    }
    const list = [...this.walkers.values()];
    if (list.length) {
      this.chooseHomes(list, dt);
      this.spaceOut(list);
      for (const w of list) {
        this.walk(w, dt);
        this.aimAndFire(w, dt);
      }
    }
    this.releaseKeywords();
  }

  chooseHomes(list, dt) {
    for (const w of list) {
      let best = 0;
      let home = w.home;
      for (const [g, v] of w.recent) {
        if (this.targetWidth[g] && v > best) {
          best = v;
          home = g;
        }
      }
      // The home changes when another folder has 1.5 times the recent work.
      if (home !== w.home && (dt > 1 || !this.targetWidth[w.home] || (this.clock - w.homeSince > 3 && best > 1.5 * (w.recent.get(w.home) || 0)))) {
        w.home = home;
        w.homeSince = this.clock;
      }
      w.want = this.targetWidth[w.home] ? this.targetX[w.home] + this.targetWidth[w.home] / 2 : w.x;
    }
  }

  // Where each person should stand, in order, and 40 pixels from the next.
  spaceOut(list) {
    list.sort((a, b) => a.want - b.want || a.person - b.person);
    let edge = 8;
    for (const w of list) {
      w.goal = Math.max(edge + WALKER_SPACING / 2, w.want + 6);
      edge = w.goal + WALKER_SPACING / 2;
    }
    edge = VIEW_WIDTH - 4;
    for (let i = list.length - 1; i >= 0; i--) {
      list[i].goal = Math.min(list[i].goal, edge - WALKER_SPACING / 2);
      edge = list[i].goal - WALKER_SPACING / 2;
    }
  }

  walk(w, dt) {
    w.alpha = Math.min(1, w.alpha + dt * 5);
    const d = w.goal - w.x;
    w.x += Math.sign(d) * Math.min(Math.abs(d), Math.min(WALKER_SPEED, Math.abs(d) * 4 + 8) * dt);
    w.walking = Math.abs(d) > 4;
    // The person stands behind the barrel, on the side away from the target.
    const c = Math.cos(w.angle);
    if (c < -0.35) w.side = 1;
    else if (c > 0.35 || w.side === undefined) w.side = -1;
    w.offset = lerp(w.offset ?? -15, w.side * 15, 1 - Math.exp(-dt * 14));
    w.facing = w.walking ? (d < 0 ? 1 : 0) : w.side > 0 ? 1 : 0;
  }

  // The barrel turns to the nearest folder in its sense of rotation, and fires the queue of that folder.
  aimAndFire(w, dt) {
    w.queue = w.queue.filter((o) => this.pending[o.file] === o.pending && this.pendingInterval[o.file] === o.interval);
    if (!w.queue.length) {
      w.target = undefined;
      w.angle += wrapAngle((Math.cos(w.angle) < -0.05 ? 1.99 : 1.15) - w.angle) * (1 - Math.exp(-dt * 2.5));
      return;
    }
    const folders = new Map();
    for (const o of w.queue) {
      const g = this.groupOf[o.file];
      folders.set(g, (folders.get(g) || 0) + 1);
    }
    if (!folders.has(w.target)) {
      let bestCost = 9;
      for (const g of folders.keys()) {
        const turn = wrapAngle(this.aimAt(w, g) - w.angle);
        const cost = Math.abs(turn) + (turn * (w.sense || 1) < 0 ? 0.5 : 0);
        if (cost < bestCost) {
          bestCost = cost;
          w.target = g;
        }
      }
      w.sense = wrapAngle(this.aimAt(w, w.target) - w.angle) < 0 ? -1 : 1;
    }
    // The more it is late, the faster the barrel turns and fires (R5.6).
    const hurry = 1 + clamp(this.clock - w.queue[0].time - 0.7, 0, 1.6) * 1.6;
    const kind = this.shotKind(w, w.target);
    const turn = wrapAngle(this.aimAt(w, w.target) - w.angle);
    const turned = Math.min(Math.abs(turn), (5 + 5 * Math.min(1, folders.size / 5)) * hurry * dt);
    w.angle += Math.sign(turn) * turned;
    if (Math.abs(turn) - turned > 0.07) return;

    // Single shots for a few files, a burst for many.
    w.cooldown += dt * hurry * clamp(w.queue.length * 1.7, 9, 150);
    let shots = Math.floor(w.cooldown);
    if (shots < 1) return;
    w.cooldown -= shots;
    const [mx, my] = this.muzzle(w);
    const left = [];
    let fired = false;
    for (const o of w.queue) {
      if (shots > 0 && this.groupOf[o.file] === w.target) {
        shots--;
        this.release(o.file, true, mx, my, kind);
        fired = true;
      } else {
        left.push(o);
      }
    }
    w.queue = left;
    if (shots > 0) w.cooldown = 0;
    if (fired) {
      w.threwAt = this.clock;
      if (this.particles.length < PARTICLE_LIMIT - 20) {
        for (let q = 0; q < 2; q++) {
          this.particles.push({
            x: mx, y: my, vx: Math.cos(w.angle) * 60 + (this.random() - 0.5) * 50,
            vy: -Math.sin(w.angle) * 60 - this.random() * 30, life: 0.22, color: [255, 214, 140],
          });
        }
      }
    }
  }

  // The keywords go from the person who has the changes, with them, and fall slowly.
  releaseKeywords() {
    for (const q of this.wordQueue) {
      const w = this.walkers.get(q.person);
      const width = q.text.length * 7 + 10;
      if (!this.targetWidth[q.group]) continue;
      const x = this.targetX[q.group] + this.targetWidth[q.group] / 2;
      if (w && w.target !== q.group && this.clock - q.time < 1) continue;
      if (this.words.some((o) => this.clock - o.time < 0.5 && Math.abs(o.x - x) < (o.width + width) / 2)) continue;
      q.released = true;
      const [ux, uy] = w ? this.muzzle(w) : [x, WALKWAY];
      this.words.push({ ...q, x, fromX: ux, fromY: uy, width, kind: w ? this.shotKind(w, q.group) : SHOT_DOWN, time: this.clock });
    }
    this.wordQueue = this.wordQueue.filter((q) => !q.released && this.clock - q.time < 4);
    this.words = this.words.filter((q) => this.clock - q.time < 3.2);
  }

  // ---- changes ---------------------------------------------------------------------

  // A change stops waiting: it leaves the hand, or the bottom of its stack, and takes its place at the top.
  release(i, animated, x, y, kind) {
    const author = this.pending[i] - 1;
    const interval = this.pendingInterval[i];
    this.forget(i);
    const wasThere = this.alive[i];
    const days = wasThere ? (interval - this.lastChange[i]) * this.days : 0;
    const heat = wasThere ? this.heatOfDays(days) : 0;
    if (wasThere) {
      this.originX[i] = this.drawX[i];
      this.originY[i] = this.drawY[i];
      this.pull(i);
    }
    this.push(i);
    this.lastChange[i] = interval;
    this.author[i] = author;
    if (!animated) {
      this.flight[i] = 0;
      return;
    }
    this.flight[i] = 1;
    if (wasThere && heat > 4) {
      // A cold file rises from the bottom, warming, to the top.
      const g = this.groupOf[i];
      this.originX[i] = (this.originX[i] - this.shaftX[g]) / Math.max(1, this.shaftWidth[g]);
      this.flightRate[i] = heat > 6 ? 1 : 0.75;
      this.riseHeat[i] = heat;
    } else {
      const distance = Math.abs(this.restX(i) + this.blockSize / 2 - x);
      this.riseHeat[i] = 0;
      this.originX[i] = x - this.blockSize / 2;
      this.originY[i] = y - this.blockSize / 2;
      this.fall[i] = 0.42 + distance * 0.00062;
      this.flightRate[i] = this.fall[i] + 0.34;
      this.fileShot[i] = kind;
      if (kind === SHOT_DOWN) {
        this.fall[i] = 0;
        this.flightRate[i] = 0.5;
      } else if (kind === SHOT_FLAT) {
        this.fall[i] = 0.08 + Math.abs(this.door(this.groupOf[i], x) - x) * 0.0013;
        this.flightRate[i] = this.fall[i] + 0.42;
      }
    }
  }

  // A change is no longer waiting.
  forget(i) {
    this.pending[i] = 0;
    if (!this.alive[i]) this.incoming[this.groupOf[i]]--;
  }

  // The changes of the next interval. When animated they wait for a cannon; when not, the blocks go in at once.
  advance(animated) {
    this.animate = animated;
    const b = ++this.interval;
    const list = this.changes[b];
    const fresh = [];
    for (let j = 0; j < list.length; j += 2) {
      const v = list[j];
      const person = list[j + 1];
      const i = v < 0 ? -v - 1 : v;
      const g = this.groupOf[i];
      this.touched[g] = b;
      if (v < 0) {
        this.remove(i, animated);
        continue;
      }
      if (!this.pending[i] && !this.alive[i]) this.incoming[g]++;
      this.pending[i] = person + 1;
      this.pendingInterval[i] = b;
      if (animated) {
        if (!this.stacks[g]) this.needsLayout = true;
        fresh.push(i, person);
      } else {
        this.walker(person, g);
        this.release(i, false);
      }
    }
    if (this.layoutNeeded()) this.layOut(animated);
    for (let j = 0; j < fresh.length; j += 2) {
      const w = this.walker(fresh[j + 1], this.groupOf[fresh[j]]);
      w.queue.push({ file: fresh[j], pending: this.pending[fresh[j]], interval: b, time: this.clock });
    }
    if (animated) {
      for (const k of this.keywordsAt.get(b) || []) this.wordQueue.push({ person: k[2], group: k[1], text: k[3], time: this.clock });
    }
  }

  // A deleted file crumbles.
  remove(i, animated) {
    if (this.pending[i]) this.forget(i);
    if (!this.alive[i]) return;
    if (animated && this.particles.length < PARTICLE_LIMIT) {
      const color = HEAT_COLORS[this.heat(i) | 0];
      for (let q = 0; q < 4; q++) {
        this.particles.push({
          x: this.drawX[i] + hash2(i, q) * this.blockSize, y: this.drawY[i], vx: (hash2(i, q + 5) - 0.5) * 120,
          vy: -40 - hash2(i, q + 9) * 110, life: 0.4 + hash2(i, q + 3) * 0.4, color,
        });
      }
    }
    this.flight[i] = 0;
    this.pull(i);
  }

  // The seconds that the person who is the most late is behind. The history slows down for it (R5.6).
  lateness() {
    let late = 0;
    for (const w of this.walkers.values()) if (w.queue.length) late = Math.max(late, this.clock - w.queue[0].time);
    return late;
  }

  // Goes to an interval from the start, whatever was played before: the same place gives the same
  // state, apart from the order of the blocks (R8.4).
  jump(interval) {
    this.reset();
    this.seek(interval, false);
  }

  // Goes to an interval. A step forward of a few intervals is animated; a jump back, or far
  // forward, puts every file in its shaft with its heat at once (R8.4).
  seek(interval, animated) {
    interval = Math.min(this.intervals - 1, interval | 0);
    if (interval < this.interval) {
      this.reset();
      animated = false;
    }
    if (interval - this.interval > 40) animated = false;
    if (interval === this.interval) return;
    if (!animated) {
      for (let i = 0; i < this.pathCount; i++) if (this.pending[i]) this.release(i, false);
      for (const w of this.walkers.values()) w.queue = [];
      this.wordQueue = [];
      this.words = [];
      this.random = createRandom(2);
    }
    while (this.interval < interval) this.advance(animated);
    if (!animated) {
      this.layOut(false);
      this.settle();
      for (const w of this.walkers.values()) w.alpha = 1;
    }
    this.countFiles();
  }

  // The number of files and their median age, for the text; counted: all had landed.
  countFiles() {
    this.counted = this.settled;
    const ages = [];
    for (let i = 0; i < this.pathCount; i++) if (this.alive[i]) ages.push(this.interval - this.lastChange[i]);
    ages.sort((a, b) => a - b);
    this.fileCount = ages.length;
    this.medianDays = (ages[ages.length >> 1] || 0) * this.days;
  }

  // Whether nothing waits and nothing flies: all the changes are in their shafts.
  get settled() {
    for (let i = 0; i < this.pathCount; i++) if (this.pending[i] || (this.alive[i] && this.flight[i] > 0)) return false;
    return true;
  }

  // One step of 1/60 of a second.
  step() {
    this.steps++;
    const dt = STEP_SECONDS;
    this.placePeople(dt);
    const k = 1 - Math.exp(-dt * 11);
    this.moving -= dt;
    for (let g = 0; g < this.groupCount; g++) {
      this.shaftX[g] = lerp(this.shaftX[g], this.targetWidth[g] ? this.targetX[g] : this.shaftX[g] + this.shaftWidth[g] / 2, k);
      this.shaftWidth[g] = lerp(this.shaftWidth[g], this.targetWidth[g], k);
      if (this.shaftWidth[g] < 1 && !this.targetWidth[g]) this.shaftWidth[g] = 0;
    }
    this.drawnBlockSize = this.moving > 0
      ? Math.round(lerp(this.drawnBlockSize, this.blockSize, 0.3) + Math.sign(this.blockSize - this.drawnBlockSize) * 0.4)
      : this.blockSize;
    for (let i = 0; i < this.pathCount; i++) if (this.alive[i]) this.moveBlock(i, dt, k);
    for (const p of this.particles) {
      p.vy += 300 * dt;
      p.x += p.vx * dt;
      p.y += p.vy * dt;
      p.life -= dt;
    }
    this.particles = this.particles.filter((p) => p.life > 0 && p.y < FLOOR);
  }

  moveBlock(i, dt, k) {
    const y = this.restY(i);
    const x = this.restX(i);
    if (this.flight[i] > 0) {
      this.flight[i] -= dt / this.flightRate[i];
      if (this.flight[i] > 0) {
        [this.drawX[i], this.drawY[i]] = this.flightPoint(i, 1 - this.flight[i]);
        return;
      }
      this.snap(i);
      if (this.particles.length < PARTICLE_LIMIT) {
        for (let q = 0; q < 2; q++) {
          this.particles.push({ x: x + this.blockSize / 2, y, vx: (this.random() - 0.5) * 90, vy: -30 - this.random() * 50, life: 0.25, color: HEAT_COLORS[1] });
        }
      }
      return;
    }
    if (this.moving > 0) {
      this.drawX[i] = lerp(this.drawX[i], x, k);
      this.drawY[i] = lerp(this.drawY[i], y, k);
      this.fall[i] = 0;
      return;
    }
    this.drawX[i] = Math.abs(x - this.drawX[i]) < 1 ? x : lerp(this.drawX[i], x, k);
    if (this.drawY[i] < y - 0.01) {
      this.fall[i] += 1500 * dt;
      this.drawY[i] = Math.min(y, this.drawY[i] + this.fall[i] * dt);
      if (this.drawY[i] >= y) this.fall[i] = 0;
    } else {
      this.drawY[i] = y;
    }
  }

  // Where a flying block is, from 0 (leaving the hand) to 1 (in its place): an arc over the
  // walkway and down into the shaft, a flat shot, or straight down. A cold file rises from the
  // bottom, warming, and is put on the top.
  flightPoint(i, p) {
    const x = this.restX(i);
    const y = this.restY(i);
    const z = this.drawnBlockSize;
    if (this.riseHeat[i]) {
      const g = this.groupOf[i];
      const startX = clamp(this.shaftX[g] + this.originX[i] * this.shaftWidth[g], this.shaftX[g], this.shaftX[g] + Math.max(0, this.shaftWidth[g] - z));
      const top = this.riseHeat[i] > 6 ? SHAFT_TOP + 26 + hash2(i, 4) * 26 : Math.max(SHAFT_TOP + 26, Math.min(y, this.originY[i]) - 46);
      if (p < 0.62) return [startX, lerp(this.originY[i], top, ease(p / 0.62))];
      const q = (p - 0.62) / 0.38;
      return [lerp(startX, x, ease(Math.min(1, q * 1.5))), lerp(top, y, q * q)];
    }
    if (this.fileShot[i] === SHOT_DOWN) return [lerp(this.originX[i], x, Math.min(1, p * 1.25)), lerp(this.originY[i], y, p * p * 0.55 + p * 0.45)];
    const lead = this.fall[i] / this.flightRate[i];
    const entry = SHAFT_TOP - z / 2;
    if (this.fileShot[i] === SHOT_FLAT) {
      const doorX = this.door(this.groupOf[i], this.originX[i] + z / 2) - z / 2;
      if (p < lead) {
        const q = p / lead;
        return [lerp(this.originX[i], doorX, q), lerp(this.originY[i], entry + 3, q)];
      }
      const q = (p - lead) / (1 - lead);
      return [lerp(doorX, x, 1 - (1 - q) ** 1.8), lerp(entry + 3, y, q * q * 0.6 + q * 0.4)];
    }
    if (p < lead) {
      const q = p / lead;
      return [lerp(this.originX[i], x, q), lerp(this.originY[i], entry, q) - this.arcHeight(x - this.originX[i]) * 4 * q * (1 - q)];
    }
    const q = (p - lead) / (1 - lead);
    return [x, lerp(entry, y, q * q * 0.6 + q * 0.4)];
  }
}

// ---- the show -----------------------------------------------------------------------

const SEDIMENTS_INTRO_SECONDS = 1.2;

class SedimentsView {
  constructor(data) {
    this.kind = 'sediments';
    this.data = data;
    this.seconds = data.seconds;
    this.keywords = chooseKeywords(data.sediments.candidates, data.sediments.weights, this.seconds);
    this.sim = new SedimentSim(data, this.keywords);
    this.intervals = this.sim.intervals;
    this.sprites = new Map();
    this.timeIntervals();
    this.reset();
  }

  // The seconds that each interval lasts at speed 1x, from the weights of the data and the length.
  timeIntervals() {
    const weights = this.data.sediments.weights;
    const total = weights.reduce((sum, w) => sum + w, 0);
    this.durations = weights.map((w) => (w / total) * this.seconds);
    this.lagBudget = LAG_BUDGET * this.seconds; // the seconds of history that may be lost to the slowing down
  }

  // The highlighted person, or -1.
  get highlight() {
    return this.sim.highlight;
  }

  // Takes the length and the highlight of the settings, and goes on from the same place, playing or paused. A
  // new length gives new times and new words for the intervals to come; a new highlight puts the blocks and the
  // people in their places again, as a jump does.
  configure({ seconds, highlight }) {
    if (seconds !== this.seconds) {
      this.seconds = seconds;
      this.keywords = chooseKeywords(this.data.sediments.candidates, this.data.sediments.weights, seconds);
      this.sim.setKeywords(this.keywords);
      this.timeIntervals();
    }
    if (highlight !== this.sim.highlight) {
      this.sim.highlight = highlight;
      if (this.sim.interval >= 0) this.sim.jump(this.position);
    }
  }

  reset() {
    this.sim.reset();
    this.position = 0;
    this.playing = false;
    this.intro = 0;
    this.lagLost = 0;
    this.sim.countFiles();
  }

  get steps() {
    return this.sim.steps;
  }

  get clock() {
    return this.sim.clock;
  }

  get done() {
    return this.position >= this.intervals - 1;
  }

  // Whether the show is over: the last interval is shown and every change is in its shaft.
  get finished() {
    return this.done && this.sim.settled;
  }

  // Whether anything is moving, so that the page draws. When it is not, the page still draws for a few seconds after
  // the show stops, for what is on its way (the walkers, the words and the settling blocks).
  get busy() {
    return this.playing || !this.sim.settled;
  }

  seek(position) {
    this.position = clamp(position, 0, this.intervals - 1);
    this.playing = false;
    this.intro = 1;
    this.sim.jump(this.position);
  }

  play() {
    if (this.done) this.reset();
    this.playing = true;
  }

  pause() {
    this.playing = false;
  }

  // The seconds of the show at which a position falls, at speed 1x, and the position at a time.
  secondsAt(position) {
    let seconds = 0;
    const whole = Math.min(this.intervals - 1, Math.floor(position));
    for (let b = 0; b < whole; b++) seconds += this.durations[b];
    return seconds + (position - whole) * this.durations[whole];
  }

  positionAt(seconds) {
    let left = Math.max(0, seconds);
    for (let b = 0; b < this.intervals; b++) {
      if (left < this.durations[b]) return b + left / this.durations[b];
      left -= this.durations[b];
    }
    return this.intervals - 1;
  }

  // What is under a point of the picture (in art pixels): the lines of the information box and the
  // frame to draw round it: the path, how long the file was still, who changed it last and when.
  describeAt(x, y) {
    const { sim } = this;
    const z = sim.drawnBlockSize;
    for (let i = 0; i < sim.pathCount; i++) {
      if (!sim.alive[i] || x < sim.drawX[i] || x >= sim.drawX[i] + z || y < sim.drawY[i] || y >= sim.drawY[i] + z) continue;
      const days = Math.max(0, sim.interval - sim.lastChange[i]) * sim.days;
      const color = mixColors(HEAT_COLORS[sim.heat(i) | 0], WHITE, 0.35);
      const lines = [{ text: sim.paths[i], heading: true }];
      if (sim.author[i] < 0) {
        lines.push({ text: 'Not changed since before this history', color });
      } else {
        lines.push({ text: days < sim.days ? 'Changed just now' : 'Still for ' + ageText(days), color });
        const when = formatDate(this.data.first + sim.lastChange[i] * this.data.size, this.data.size < 4e5);
        lines.push({ text: `Last change: ${when} · ${sim.people[sim.author[i]]}` });
      }
      return { lines, frame: { x: sim.drawX[i], y: sim.drawY[i], w: z, h: z } };
    }
    return null;
  }

  // One step of 1/60 of a second: the history goes on, slower when the cannons are late, and then the world moves.
  step() {
    if (this.playing) {
      if (this.intro < 1) {
        this.intro += STEP_SECONDS / SEDIMENTS_INTRO_SECONDS;
      } else {
        // The history waits for the cannons that are late, until that has cost a tenth of the length.
        const slow = this.sim.lateness() > LAG_SECONDS && this.lagLost < this.lagBudget;
        if (slow) this.lagLost += STEP_SECONDS * (1 - LAG_SPEED);
        this.advancePosition(STEP_SECONDS * (slow ? LAG_SPEED : 1));
      }
      if (this.done) this.playing = false;
    }
    this.sim.step();
    if (this.done && !this.sim.counted && this.sim.settled) this.sim.countFiles(); // R4.1
  }

  // Moves the position by an amount of time: each interval lasts its own time.
  advancePosition(seconds) {
    let left = seconds;
    let t = this.position;
    while (left > 0 && t < this.intervals - 1) {
      const b = t | 0;
      const rest = (b + 1 - t) * this.durations[b];
      if (rest > left) {
        t += left / this.durations[b];
        left = 0;
      } else {
        t = b + 1;
        left -= rest;
      }
    }
    this.position = Math.min(t, this.intervals - 1);
    this.sim.seek(this.position, true);
  }

  // ---- drawing -------------------------------------------------------------------------

  // Whether a person is shown in grey, because another one is highlighted (R7.2).
  isGrey(person) {
    return this.sim.highlight >= 0 && person !== this.sim.highlight;
  }

  // The sprite of a block, by heat and variant: the picture and the glow of the hot ones.
  tile(heat, variant, grey = false) {
    const z = this.sim.drawnBlockSize;
    const id = z * 1000 + heat * 8 + variant + (grey ? 1e6 : 0);
    let tile = this.sprites.get(id);
    if (tile) return tile;
    const body = makeCanvas(z, z);
    const glow = makeCanvas(z, z);
    const color = grey ? toGrey(HEAT_COLORS[heat]) : HEAT_COLORS[heat];
    for (let j = 0; j < z; j++) {
      for (let i = 0; i < z; i++) {
        const bottomEdge = i === z - 1 || j === z - 1;
        const topEdge = i === 0 || j === 0;
        let k = 0.78 + (hash2(i + variant * 31, j + heat * 7) - 0.5) * (heat > 8 ? 0.34 : 0.16) + DITHER[(j & 3) * 4 + (i & 3)] * 0.12;
        if (topEdge) k = 1.22;
        if (bottomEdge) k = 0.4;
        body.ctx.fillStyle = css(scaleColor(color, k));
        body.ctx.fillRect(i, j, 1, 1);
        if (heat < 8 && !bottomEdge) {
          glow.ctx.fillStyle = css(scaleColor(color, (topEdge ? 0.75 : 0.5) * (1 - heat / 8) ** 1.4));
          glow.ctx.fillRect(i, j, 1, 1);
        }
      }
    }
    if (heat > 9 && variant === 1 && z > 6) {
      body.ctx.fillStyle = css(scaleColor(color, 1.75));
      const middle = z / 2 - 0.5;
      for (let q = 0; q < 9; q += 0.2) {
        const s = (q * (z / 2 - 1.4)) / 9;
        body.ctx.fillRect(Math.round(middle + Math.cos(q) * s), Math.round(middle + Math.sin(q) * s), 1, 1);
      }
    }
    if (heat > 8 && variant === 2) {
      body.ctx.fillStyle = css(scaleColor(color, 0.35));
      for (let q = 1; q < z - 1; q++) body.ctx.fillRect(q, (z / 2 + Math.sin(q * 1.7 + heat) * z * 0.2) | 0, 1, 1);
    }
    tile = [body.canvas, glow.canvas];
    this.sprites.set(id, tile);
    return tile;
  }

  // The cave behind the shafts: rock, stalactites, the walkway and the floor.
  background() {
    if (this.back) return this.back;
    const { canvas, ctx } = makeCanvas(VIEW_WIDTH, VIEW_HEIGHT);
    const colors = ['#141128', '#1d1836', '#282046', '#352a58'].map(rgb);
    const image = ctx.createImageData(VIEW_WIDTH, VIEW_HEIGHT);
    for (let y = 0; y < VIEW_HEIGHT; y++) {
      for (let x = 0; x < VIEW_WIDTH; x++) {
        const [edge, ax, ay, id] = voronoi(x + (noise1(y / 7, 1) - 0.5) * 5, y, 58, 40, 31);
        let v = 1.1 + (ax + ay) * 1.1 + (id - 0.5) * 1.2 + dither(x, y) * 0.9 - (y / VIEW_HEIGHT) * 0.5;
        if (edge < 0.05) v -= 1;
        const o = (y * VIEW_WIDTH + x) * 4;
        const c = colors[clamp(Math.round(v), 0, 3)];
        image.data[o] = c[0];
        image.data[o + 1] = c[1];
        image.data[o + 2] = c[2];
        image.data[o + 3] = 255;
      }
    }
    ctx.putImageData(image, 0, 0);
    for (let i = 0; i < 30; i++) {
      const x = (hash2(i, 201) * VIEW_WIDTH) | 0;
      const length = (6 + hash2(i, 202) ** 2 * 26) | 0;
      for (let y = 0; y < length; y++) {
        const w = ((1 - y / length) ** 1.4 * (5 + length * 0.1)) | 0;
        fillRect(ctx, '#0d0a1c', x - w, y, w * 2 + 1, 1);
        fillRect(ctx, '#4b3d74', x - w, y, 1, 1);
      }
    }
    for (let y = FLOOR; y < VIEW_HEIGHT; y++) {
      for (let i = 0; i < VIEW_WIDTH; i += 2) {
        const v = clamp(Math.round(2.4 + (noise2(i / 14, y / 7, 5) - 0.5) * 4 + DITHER[(y & 3) * 4 + ((i >> 1) & 3)] * 0.8 - (y - FLOOR) / 22), 0, 4);
        fillRect(ctx, css(STRATA[1][v]), i, y, 2, 1);
      }
    }
    fillRect(ctx, '#2a1a16', 0, WALKWAY + 5, VIEW_WIDTH, 2);
    fillRect(ctx, '#7a4e2c', 0, WALKWAY, VIEW_WIDTH, 5);
    fillRect(ctx, '#c08a4c', 0, WALKWAY, VIEW_WIDTH, 1);
    for (let i = 0; i < VIEW_WIDTH; i += 23) fillRect(ctx, '#4e3020', i + hash2(i, 8) * 6, WALKWAY + 1, 1, 4);
    this.back = canvas;
    return canvas;
  }

  // The frame of a shaft, and its mouth on the walkway.
  drawShaft(A, k) {
    const x = this.sim.shaftX[k] | 0;
    const w = this.sim.shaftWidth[k] | 0;
    if (w < 4) return;
    fillRect(A, 'rgba(6,5,16,.55)', x - 1, SHAFT_TOP, w + 2, FLOOR - SHAFT_TOP);
    for (const side of [x - 4, x + w + 1]) {
      fillRect(A, '#2a1a16', side - 1, SHAFT_TOP, 5, FLOOR - SHAFT_TOP);
      fillRect(A, '#6a4428', side, SHAFT_TOP, 3, FLOOR - SHAFT_TOP);
      fillRect(A, '#a8743e', side, SHAFT_TOP, 1, FLOOR - SHAFT_TOP);
      for (let y = 140; y < FLOOR; y += 44) fillRect(A, '#8d97ad', side, y, 3, 2);
    }
    fillRect(A, '#0b0914', x, WALKWAY, w, 8);
    fillRect(A, '#a8743e', x, WALKWAY, w, 1);
    fillRect(A, '#4e3020', x, WALKWAY + 1, w, 1);
    fillRect(A, '#e0a860', x - 4, WALKWAY - 1, 4, 8);
    fillRect(A, '#e0a860', x + w, WALKWAY - 1, 4, 8);
  }

  // Draws the show in the three layers, and gives the lights. show says whether a part is drawn: here only the
  // particles (chips and sparks, dust). The state of the show does not depend on it.
  draw(surface, show = () => true) {
    const { albedo: A, emissive: E, occlusion: O } = surface;
    const sim = this.sim;
    const lights = [];
    const z = sim.drawnBlockSize;
    A.drawImage(this.background(), 0, 0);
    E.fillStyle = '#000';
    E.fillRect(0, 0, VIEW_WIDTH, VIEW_HEIGHT);
    O.setTransform(0.25, 0, 0, 0.25, 0, 0);
    O.fillStyle = '#000';
    O.fillRect(0, 0, VIEW_WIDTH, VIEW_HEIGHT);
    O.fillStyle = '#fff';
    O.fillRect(0, FLOOR, VIEW_WIDTH, 60);

    for (let k = 0; k < sim.groupCount; k++) this.drawShaft(A, k);
    const flying = [];
    for (let i = 0; i < sim.pathCount; i++) {
      if (!sim.alive[i]) continue;
      if (sim.flight[i] > 0) {
        if (sim.flight[i] < 1) flying.push(i);
        continue;
      }
      const heat = sim.heat(i);
      const [body, glow] = this.tile(heat | 0, (hash2(i, 3) * 5) | 0, this.isGrey(sim.author[i]));
      const x = Math.round(sim.drawX[i]);
      const y = Math.round(sim.drawY[i]);
      A.drawImage(body, x, y);
      if (heat < 8) E.drawImage(glow, x, y);
    }
    this.drawStackLights(O, lights);
    for (const w of sim.walkers.values()) this.drawWalker(A, E, lights, w);
    for (const i of flying) this.drawFlying(A, E, lights, i, z);
    if (show('particles')) {
      for (const p of sim.particles) {
        fillRect(A, css(p.color), p.x, p.y, 2, 2);
        fillRect(E, css(p.color, Math.min(1, p.life * 2)), p.x, p.y, 2, 2);
      }
      for (let i = 0; i < 40; i++) {
        const x = (hash2(i, 90) * VIEW_WIDTH + Math.sin(this.clock * 0.4 + i) * 14) % VIEW_WIDTH;
        const y = (((hash2(i, 91) * VIEW_HEIGHT - this.clock * (7 + hash2(i, 92) * 12)) % VIEW_HEIGHT) + VIEW_HEIGHT) % VIEW_HEIGHT;
        fillRect(E, css([255, 170, 90], 0.12 + 0.12 * Math.sin(this.clock * 1.3 + i)), x, y, 1, 1);
      }
    }
    lights.sort((a, b) => b.intensity * b.radius - a.intensity * a.radius);
    return { lights, camera: 99999, ambient: 0.36 };
  }

  // The tall stacks cast shadows, and every shaft glows with the colour of its top.
  drawStackLights(O, lights) {
    const { sim } = this;
    O.fillStyle = '#fff';
    for (let k = 0; k < sim.groupCount; k++) {
      const stacks = sim.stacks[k];
      const width = sim.shaftWidth[k];
      if (!stacks || width < 4) continue;
      const x = sim.shaftX[k];
      const height = (sim.blocksIn(k) / stacks.length) * sim.drawnBlockSize;
      if (height > 16) O.fillRect(x + 3, FLOOR - height + 14, width - 6, height);
      let heat = 0;
      let tops = 0;
      let greys = 0;
      for (const column of stacks) {
        const top = column[column.length - 1];
        if (top != null) {
          heat += sim.heat(top);
          tops++;
          if (this.isGrey(sim.author[top])) greys++;
        }
      }
      if (!tops) continue;
      const hot = HEAT_COLORS[(heat / tops) | 0];
      const color = greys * 2 > tops ? toGrey(hot) : hot; // grey when most of the tops are grey
      const strength = clamp(1 - heat / tops / 12, 0.12, 1);
      const count = Math.ceil(width / 110);
      for (let j = 0; j < count; j++) {
        lights.push({ x: x + (width * (j + 0.5)) / count, y: FLOOR - height - 16, radius: 70 + width * 0.5, intensity: strength * 1.15, color });
      }
    }
  }

  // A person on the walkway, with the cannon.
  drawWalker(A, E, lights, w) {
    const clock = this.clock;
    const idle = !w.queue.length && clock - w.threwAt > 0.8 && (this.playing || this.sim.interval - w.lastWork > 3);
    const sinceShot = clock - w.threwAt;
    const x = Math.round(w.x);
    const bob = w.walking ? (Math.abs(Math.sin(clock * 14 + w.person)) * 3) | 0 : 0;
    const y = WALKWAY - bob;
    const grey = w.person < 0 || this.isGrey(w.person);
    const color = w.person < 0 ? GREY : grey ? toGrey(personColor(w.person)) : personColor(w.person);
    const offset = Math.round(w.offset ?? -15);
    A.globalAlpha = w.alpha;
    A.drawImage(w.person < 0 ? greyMinerSprite() : minerSprite(w.person, w.facing, grey), x + offset - 7, y - 15);
    this.drawCannon(A, E, w, x, sinceShot, color);
    A.globalAlpha = 1;
    if (!idle) fillRect(E, '#fff2b0', x + offset + (w.facing ? -5 : 3), y - 12, 2, 1);
    lights.push({ x, y: y - 12, radius: idle ? 46 : 88, intensity: idle ? 0.4 : 0.95, color: [255, 236, 190] });
  }

  drawCannon(A, E, w, x, sinceShot, color) {
    const recoil = sinceShot < 0.12 ? (1 - sinceShot / 0.12) * 4 : 0;
    const cos = Math.cos(w.angle);
    const sin = Math.sin(w.angle);
    const baseY = WALKWAY - 7;
    fillRect(A, css(color), x + Math.round((w.offset ?? -15) * 0.45) - 2, WALKWAY - 8, 5, 2);
    for (let q = -4; q <= 13; q++) {
      const cx = x + cos * (q - recoil);
      const cy = baseY - sin * (q - recoil);
      const half = q > 11 ? 4 : q < -2 ? 2 : 3;
      for (let k = -half; k <= half; k++) {
        const px = cx - sin * k * 0.8;
        const py = cy - cos * k * 0.8;
        const shade = Math.abs(k) === half ? '#12121f' : q >= 4 && q <= 6 ? css(color) : k * (cos > 0 ? 1 : -1) < 0 ? '#5d6780' : '#9aa6c0';
        fillRect(A, shade, px, py, 1.6, 1.6);
      }
    }
    for (const side of [-5, 5]) {
      for (let j = -3; j <= 3; j++) {
        const half = Math.round(Math.sqrt(12 - j * j));
        fillRect(A, '#3b2418', x + side - half, WALKWAY - 3 + j, half * 2 + 1, 1);
      }
      fillRect(A, '#c08a4c', x + side - 1, WALKWAY - 4, 3, 3);
      fillRect(A, '#3b2418', x + side, WALKWAY - 3, 1, 1);
    }
    fillRect(A, '#7a4e2c', x - 5, WALKWAY - 5, 11, 2);
    if (sinceShot < 0.09) {
      const [mx, my] = this.sim.muzzle(w);
      fillDiamond(E, mx + cos * 4, my - sin * 4, 5, [255, 220, 140]);
      fillDiamond(A, mx + cos * 3, my - sin * 3, 3, [255, 244, 200]);
    }
  }

  // A block that is flying: a cold file that rises looks like a block, a shot like a crystal with a tail.
  drawFlying(A, E, lights, i, z) {
    const { sim } = this;
    if (sim.riseHeat[i]) {
      const p = 1 - sim.flight[i];
      const q = Math.min(1, p / 0.62);
      const heat = sim.riseHeat[i] * (1 - q);
      const grey = this.isGrey(sim.author[i]);
      const [body, glow] = this.tile(heat | 0, (hash2(i, 3) * 5) | 0, grey);
      const x = Math.round(sim.drawX[i]);
      const y = Math.round(sim.drawY[i]);
      const color = grey ? toGrey(HEAT_COLORS[heat | 0]) : HEAT_COLORS[heat | 0];
      if (p < 0.62) {
        for (let j = 1; j < 7; j++) {
          if (y + z + j * 5 <= FLOOR) fillRect(E, css(color, 0.34 - j * 0.045), x + j * 0.7, y + z + j * 5 - 5, z - j * 1.4, 5);
        }
      }
      A.drawImage(body, x, y);
      if (heat < 8) E.drawImage(glow, x, y);
      const edge = css(color, 0.35 + 0.4 * q);
      fillRect(E, edge, x - 1, y - 1, z + 2, 1);
      fillRect(E, edge, x - 1, y, 1, z);
      fillRect(E, edge, x + z, y, 1, z);
      if (lights.length < 58) lights.push({ x: x + z / 2, y: y + z / 2, radius: 50 + 50 * q, intensity: 0.35 + 0.6 * q, color });
      return;
    }
    const shot = sim.author[i] < 0 ? [200, 200, 210] : personColor(sim.author[i]);
    const color = this.isGrey(sim.author[i]) ? toGrey(shot) : shot;
    const p = 1 - sim.flight[i];
    const size = clamp(z * 0.45, 3, 6);
    for (let q = 4; q > 0; q--) {
      const [x, y] = sim.flightPoint(i, Math.max(0, p - q * 0.035));
      fillDiamond(E, x + z / 2, y + z / 2, size * (1 - q * 0.16), scaleColor(color, 0.55 - q * 0.1));
      if (q < 3) fillDiamond(A, x + z / 2, y + z / 2, size * (1 - q * 0.16), scaleColor(color, 0.8 - q * 0.2));
    }
    const x = sim.drawX[i] + z / 2;
    const y = sim.drawY[i] + z / 2;
    fillDiamond(A, x, y, size, color);
    fillDiamond(E, x, y, size, scaleColor(color, 0.75));
    fillRect(A, '#fff', x - 1, y - size / 2, 2, 2);
    if (lights.length < 58) lights.push({ x, y, radius: 58, intensity: 0.6, color });
  }
}
