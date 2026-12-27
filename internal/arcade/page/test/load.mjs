// Loads the scripts of the page that do not touch the document, as the page runs them: in one
// context, one after the other.
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));

export function load() {
  const context = vm.createContext({ console, Math, Float32Array, Int32Array, Uint8Array, Map, Set });
  for (const name of ['base.js', 'sediments.js']) {
    vm.runInContext(fs.readFileSync(path.join(here, '..', name), 'utf8'), context, { filename: name });
  }
  const get = (expression) => vm.runInContext(expression, context);
  return {
    SedimentSim: get('SedimentSim'),
    SedimentsView: get('SedimentsView'),
    StepClock: get('StepClock'),
    createRandom: get('createRandom'),
    constants: get('({ SHOT_DOWN, SHOT_FLAT, SHOT_ARC, WALKER_SPEED, VIEW_WIDTH, STEPS_PER_SECOND, LAG_SPEED, LAG_SECONDS })'),
  };
}

// A made-up history of the sediments: groups of files, people, and for each interval the files
// that change (a file is changed again after a while, and now and then deleted).
export function makeData({ intervals = 120, seconds = 40, groups = 4, filesPerGroup = 30, people = 3, perInterval = 6, burstEvery = 0, burst = 0 } = {}) {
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
      seen.set(id, [remove ? -id - 1 : id, next(people)]);
      if (remove) exists.delete(id);
      else exists.add(id);
    }
    changes.push([...seen.keys()].sort((a, c) => a - c).flatMap((id) => seen.get(id)));
  }
  const weight = (list) => (list.length ? Math.round((1 + 0.3 * Math.log2(1 + list.length / 4)) * 10000) : 270);
  return {
    name: 'demo', commits: intervals, first: 1_500_000_000, size: 86400 * 3, seconds,
    people: Array.from({ length: people }, (_, i) => `Person ${i}`),
    counts: changes.map((list) => (list.length ? 1 : 0)),
    captions: changes.map(() => [-1, '']),
    sediments: {
      groups: Array.from({ length: groups }, (_, g) => `folder${g}`), paths, group, initial: [], each: 1, peak: paths.length,
      changes, weights: changes.map(weight), keywords: [[10, 1, 0, 'parser', 5]],
    },
    authors: { people, shown: people, lanes: [], cells: [], pauses: [], tunnels: [], keywords: [], others: [], kinds: [] },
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
