// Loads the scripts of the page that do not touch the document, as the page runs them: in one
// context, one after the other.
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));

// A document with canvases that draw nothing, so that the simulation and the mine can run in Node.
const quiet = new Proxy(function () {}, { get: (_, key) => (key === 'canvas' ? undefined : quiet), apply: () => quiet, set: () => true });
const document = {
  createElement: () => ({
    width: 0, height: 0,
    getContext() {
      return new Proxy({}, { get: (_, key) => (key === 'createImageData' ? (w, h) => ({ data: new Uint8ClampedArray(w * h * 4) }) : () => quiet), set: () => true });
    },
  }),
};

export function load() {
  const context = vm.createContext({ document, console, Math, Date, Number, Float32Array, Int32Array, Uint8Array, Map, Set, URLSearchParams });
  for (const name of ['base.js', 'settings.js', 'authors.js', 'sediments.js']) {
    vm.runInContext(fs.readFileSync(path.join(here, '..', name), 'utf8'), context, { filename: name });
  }
  const get = (expression) => vm.runInContext(expression, context);
  return {
    SedimentSim: get('SedimentSim'),
    SedimentsView: get('SedimentsView'),
    AuthorsView: get('AuthorsView'),
    tint: get('tint'),
    toGrey: get('toGrey'),
    zoomTop: get('zoomTop'),
    StepClock: get('StepClock'),
    chooseKeywords: get('chooseKeywords'),
    settings: get('({ defaultsOf, readSettings, writeSettings, sameSettings, authorChoices, optionsMessage, EndNotice, PANEL_NAMES, SCENERY_NAMES, PART_NAMES, SPEED_CHOICES, LENGTH_CHOICES })'),
    compareTexts: get('compareTexts'),
    createRandom: get('createRandom'),
    constants: get('({ SHOT_DOWN, SHOT_FLAT, SHOT_ARC, WALKER_SPEED, VIEW_WIDTH, STEPS_PER_SECOND, LAG_SPEED, LAG_SECONDS })'),
  };
}

// A made-up history of the sediments: groups of files, people, and for each interval the files
// that change (a file is changed again after a while, and now and then deleted).
export function makeData({ intervals = 120, seconds = 40, groups = 4, filesPerGroup = 30, people = 3, perInterval = 6, burstEvery = 0, burst = 0, highlight = -1, rarePerson = -1 } = {}) {
  const paths = [];
  const group = [];
  for (let g = 0; g < groups; g++) {
    for (let f = 0; f < filesPerGroup; f++) {
      paths.push(`folder${g}/file${f}.txt`);
      group.push(g);
    }
  }
  const changes = [];
  let seed = 7;
  const next = (n) => {
    seed = (Math.imul(seed, 1103515245) + 12345) >>> 0;
    return (seed >>> 8) % n;
  };
  const exists = new Set(paths.keys());
  for (let b = 0; b < intervals; b++) {
    const wanted = perInterval + (burstEvery && b % burstEvery === 0 ? burst : 0);
    const seen = new Map();
    for (let k = 0; k < wanted; k++) {
      const id = next(paths.length);
      const remove = exists.has(id) && next(12) === 0 && b > 5;
      let who = next(people);
      if (rarePerson >= 0 && who === rarePerson && next(8) !== 0) who = (who + 1) % people;
      seen.set(id, [remove ? -id - 1 : id, who]);
      if (remove) exists.delete(id);
      else exists.add(id);
    }
    changes.push([...seen.keys()].sort((a, c) => a - c).flatMap((id) => seen.get(id)));
  }
  const weight = (list) => (list.length ? Math.round((1 + 0.3 * Math.log2(1 + list.length / 4)) * 10000) : 270);
  return {
    name: 'demo', highlight, autoSeconds: seconds, hidden: [], commits: intervals, first: 1_500_000_000, size: 86400 * 3, seconds,
    people: Array.from({ length: people }, (_, i) => `Person ${i}`),
    counts: changes.map((list) => (list.length ? 1 : 0)),
    captions: changes.map(() => [-1, '']),
    sediments: {
      groups: Array.from({ length: groups }, (_, g) => `folder${g}`), paths, group, initial: [], each: 1, peak: paths.length,
      changes, weights: changes.map(weight), candidates: [[10, 1, 0, 'parser', 5]],
    },
    authors: makeAuthors(intervals, people),
    exists,
  };
}

// The files that exist at the end of the history, from the changes.
export function finalFiles(data) {
  const live = new Set(data.sediments.initial);
  for (const list of data.sediments.changes) {
    for (let i = 0; i < list.length; i += 2) {
      if (list[i] < 0) live.delete(-list[i] - 1);
      else live.add(list[i]);
    }
  }
  return live;
}

// A summary of the state of a simulation, to compare two of them.
export function snapshot(sim) {
  const files = [];
  for (let i = 0; i < sim.pathCount; i++) {
    if (sim.alive[i]) files.push([i, sim.groupOf[i], sim.column[i], sim.row[i], Math.round(sim.drawX[i] * 1000), Math.round(sim.drawY[i] * 1000)]);
  }
  const walkers = [...sim.walkers.values()].map((w) => [w.person, Math.round(w.x * 1000), Math.round(w.angle * 1000), w.queue.length]);
  return JSON.stringify({ files, walkers, interval: sim.interval, particles: sim.particles.length, steps: sim.steps });
}

// The data of the authors view for a made-up history: a shaft for each of the first three people.
function makeAuthors(intervals, people) {
  const lanes = [];
  const cells = Array.from({ length: intervals }, () => []);
  for (let k = 0; k < Math.min(3, people); k++) {
    const work = [];
    for (let b = k; b < intervals; b += 2 + k) {
      work.push(b, 1 + (b % 3));
      cells[b].push([k, 2 + (b % 3), 0, 1 + (b % 3), 1, 1]);
    }
    lanes.push({ spans: [[0, intervals - 1, k, work.length / 2]], digs: [0, intervals - 1], work });
  }
  return {
    people, shown: lanes.length, lanes, cells, pauses: [[0, 20, 40, 60]], tunnels: [[30, 0, 1, 4]], keywords: [[10, 0, 0, 'parser', 5]],
    others: cells.map(() => []), kinds: ['code', 'tests', 'documents', 'configuration', 'images and binaries'],
  };
}

// The whole page, main.js and capture.js too, in a context with a document that draws nothing: the elements are
// made when asked for, a canvas keeps its size, and a frame of the loop is run by the test, which holds the queue.
// It gives what a test of the capture needs.
export function loadPage() {
  const loop = { queue: [], cancelled: 0 };
  const noop = () => quiet;
  const element = (id) => {
    const own = {
      id, dataset: { view: 'authors' }, style: {}, hidden: false, width: 300, height: 150, clientWidth: 960, clientHeight: 540, textContent: '', value: '0',
      getContext: () => new Proxy({}, { get: (_, key) => (key === 'measureText' ? (s) => ({ width: String(s).length * 6 }) : key === 'createImageData' ? (w, h) => ({ data: new Uint8ClampedArray(w * h * 4) }) : key === 'getParameter' ? () => 'Test Renderer' : noop), set: () => true }),
      querySelectorAll: () => [],
      querySelector: () => null,
    };
    return new Proxy(own, { get: (target, key) => (key in target ? target[key] : noop), set: (target, key, value) => ((target[key] = value), true) });
  };
  const elements = new Map();
  const doc = {
    getElementById: (id) => {
      if (id === 'arcade-data') return null; // the page does not start by itself
      if (!elements.has(id)) elements.set(id, element(id));
      return elements.get(id);
    },
    createElement: () => element('made'),
    createTextNode: () => element('text'),
    querySelectorAll: () => [],
    fonts: undefined,
    addEventListener: noop,
    fullscreenEnabled: false,
  };
  class OffscreenCanvas {
    constructor(width, height) {
      this.width = width;
      this.height = height;
    }

    getContext() {
      return new Proxy({}, { get: (_, key) => (key === 'drawImage' ? (...args) => { this.drew = (this.drew || 0) + 1; this.last = args; } : noop), set: () => true });
    }

    async convertToBlob({ type }) {
      return { type, async arrayBuffer() { return new Uint8Array([1, 2, 3]).buffer; } };
    }
  }
  class FileReader {
    constructor() {
      this.listeners = [];
    }

    addEventListener(name, callback) {
      this.listeners.push(callback);
    }

    readAsDataURL() {
      this.result = 'data:image/png;base64,AQID';
      queueMicrotask(() => this.listeners.forEach((callback) => callback()));
    }
  }
  const win = {
    devicePixelRatio: 1, matchMedia: () => ({ matches: false }), addEventListener: noop, location: { hash: '', pathname: '/', search: '' },
    history: { replaceState: noop },
  };
  const context = vm.createContext({
    document: doc, window: win, console, Math, Date, Number, Float32Array, Int32Array, Uint8Array, Uint8ClampedArray, Map, Set, URLSearchParams, btoa,
    OffscreenCanvas, FileReader, requestAnimationFrame: (callback) => loop.queue.push(callback), cancelAnimationFrame: () => loop.cancelled++,
    ResizeObserver: class { observe() {} }, IntersectionObserver: class { observe() {} },
  });
  for (const name of ['base.js', 'settings.js', 'authors.js', 'sediments.js', 'light.js', 'main.js', 'capture.js']) {
    vm.runInContext(fs.readFileSync(path.join(here, '..', name), 'utf8'), context, { filename: name });
  }
  const get = (expression) => vm.runInContext(expression, context);
  return {
    loop,
    win,
    // A page for a made-up history, and its capture, with the loop started as the page starts it.
    make(data, view = 'authors') {
      doc.getElementById('app').dataset.view = view;
      const page = get('(data) => new Page(data)')(data);
      get('(page) => { page.show(page.settings.view); page.resize(); startLoop(page); }')(page);
      return { page, capture: get('createCapture')(page) };
    },
    // Runs the frames that the loop has asked for, at 60 a second, and says how many ran.
    runLoop(frames, start = 0) {
      let ran = 0;
      for (let i = 0; i < frames && loop.queue.length; i++) {
        loop.queue.shift()(start + i * (1000 / 60));
        ran++;
      }
      return ran;
    },
  };
}
