import test from 'node:test';
import assert from 'node:assert/strict';
import { load, makeData, finalFiles, snapshot } from './load.mjs';

const { SedimentsView, SedimentSim, AuthorsView, StepClock, constants, tint, toGrey } = load();
const { SHOT_DOWN, SHOT_FLAT, SHOT_ARC, WALKER_SPEED, VIEW_WIDTH, STEPS_PER_SECOND } = constants;

// Plays a view to its end and then until nothing flies and nothing waits. Gives the steps made.
function playToTheEnd(view, limit = 60 * 60 * 5) {
  view.play();
  let steps = 0;
  while (!view.finished && steps < limit) {
    view.step();
    steps++;
  }
  return steps;
}

test('at the end every file is in its shaft with nothing pending', () => {
  const data = makeData({ intervals: 150, groups: 5, filesPerGroup: 40, people: 4, perInterval: 8 });
  const view = new SedimentsView(data);
  const steps = playToTheEnd(view);
  assert.ok(view.finished, `the show did not end in ${steps} steps`);
  const sim = view.sim;
  const want = finalFiles(data);
  const have = new Set();
  for (let i = 0; i < sim.pathCount; i++) if (sim.alive[i]) have.add(i);
  assert.deepEqual([...have].sort((a, b) => a - b), [...want].sort((a, b) => a - b));
  for (const i of have) {
    const g = sim.groupOf[i];
    assert.ok(sim.targetWidth[g] > 0, `file ${i} is in a shaft that is closed`);
    assert.ok(sim.restX(i) >= sim.targetX[g] && sim.restX(i) < sim.targetX[g] + sim.targetWidth[g], `file ${i} is out of its shaft`);
    assert.equal(sim.pending[i], 0, `a change of ${i} is still pending`);
    assert.equal(sim.flight[i], 0);
  }
  assert.equal(sim.incoming.reduce((a, b) => a + b, 0), 0);
  // A shaft with no file is closed: there is no empty shaft.
  for (let g = 0; g < sim.groupCount; g++) {
    const files = [...have].filter((i) => sim.groupOf[i] === g).length;
    assert.equal(files === 0, sim.targetWidth[g] === 0, `shaft ${g} has ${files} files and width ${sim.targetWidth[g]}`);
  }
  // No block is on another: a column holds each row once.
  const places = new Set();
  for (const i of have) {
    const key = `${sim.groupOf[i]}/${sim.column[i]}/${sim.row[i]}`;
    assert.ok(!places.has(key), `two blocks at ${key}`);
    places.add(key);
  }
});

test('at the end the number of files and their median age are those of the last commit, played or jumped to', () => {
  for (const perInterval of [12, 30, 45]) {
    const data = makeData({ intervals: 60, groups: 4, filesPerGroup: 60, people: 3, perInterval });
    const view = new SedimentsView(data);
    playToTheEnd(view);
    assert.ok(view.finished);
    const sim = view.sim;
    const want = finalFiles(data).size;
    const ages = [];
    for (let i = 0; i < sim.pathCount; i++) if (sim.alive[i]) ages.push(sim.interval - sim.lastChange[i]);
    ages.sort((a, b) => a - b);
    assert.equal(sim.fileCount, want, `played: ${sim.fileCount} files, the last commit has ${want}`);
    assert.equal(sim.medianDays, ages[ages.length >> 1] * sim.days);
    const jumped = new SedimentsView(data);
    jumped.seek(jumped.intervals - 1);
    assert.equal(jumped.sim.fileCount, want, `jumped: ${jumped.sim.fileCount} files, the last commit has ${want}`);
  }
});

test('the same steps give the same state, whatever the length of the frames', () => {
  const data = makeData({ intervals: 80, perInterval: 10 });
  const total = 60 * 25;
  const a = new SedimentsView(data);
  const b = new SedimentsView(data);
  a.play();
  b.play();
  // The same 25 seconds of time, in frames of 1/60, and in frames of 1/144, 1/30 and 7/60 of a second.
  const framesA = new StepClock();
  const framesB = new StepClock();
  let stepsA = 0;
  let stepsB = 0;
  const lengths = [1 / 144, 1 / 30, 7 / 60, 1 / 144, 1 / 144];
  let time = 0;
  for (let frame = 0; time < 25; frame++) {
    const lengthB = lengths[frame % lengths.length];
    for (let i = framesA.pay(1 / 60, 1); i > 0; i--, stepsA++) a.step();
    time += 1 / 60;
    while (stepsB < stepsA) {
      for (let i = framesB.pay(lengthB, 1); i > 0; i--, stepsB++) b.step();
    }
  }
  while (stepsA < stepsB) {
    a.step();
    stepsA++;
  }
  assert.equal(stepsA, stepsB);
  assert.ok(stepsA > total - 5);
  assert.equal(snapshot(a.sim), snapshot(b.sim));
});

test('two runs of the same steps are the same, particles included', () => {
  const data = makeData({ intervals: 60 });
  const run = () => {
    const view = new SedimentsView(data);
    view.play();
    for (let i = 0; i < 60 * 12; i++) view.step();
    return snapshot(view.sim);
  };
  assert.equal(run(), run());
});

test('the step clock never skips a step and keeps a stall short', () => {
  const clock = new StepClock();
  let steps = 0;
  for (let i = 0; i < 600; i++) steps += clock.pay(1 / 60, 1);
  assert.ok(Math.abs(steps - 600) <= 1);
  // Slow frames (20 a second) are paid in full: three steps each.
  const slow = new StepClock();
  let slowSteps = 0;
  for (let i = 0; i < 100; i++) slowSteps += slow.pay(1 / 20, 1);
  assert.ok(Math.abs(slowSteps - 300) <= 1);
  // A stall of a minute: at most eight steps in the frame, and a debt of at most one second.
  const stalled = new StepClock();
  assert.equal(stalled.pay(60, 1), 8);
  let owed = 0;
  while (stalled.pay(0, 1) > 0) owed += 1;
  assert.ok(owed <= 8, `${owed} frames to pay a stall`);
  // The speed changes how many steps are made.
  const fast = new StepClock();
  let fastSteps = 0;
  for (let i = 0; i < 60; i++) fastSteps += fast.pay(1 / 60, 4);
  assert.ok(Math.abs(fastSteps - 240) <= 1);
});

test('a jump puts every file in the right shaft with the right heat', () => {
  const data = makeData({ intervals: 150, groups: 5, filesPerGroup: 40, perInterval: 9 });
  const played = new SedimentsView(data);
  played.play();
  while (played.sim.interval < 90) played.step();
  // A cannon may still hold changes of the last intervals: let it finish before the comparison.
  played.pause();
  for (let i = 0; i < 60 * 30 && !played.sim.settled; i++) played.step();
  const jumped = new SedimentsView(data);
  jumped.seek(played.sim.interval);
  const state = (sim) => {
    const out = [];
    for (let i = 0; i < sim.pathCount; i++) if (sim.alive[i]) out.push([i, sim.groupOf[i], Math.round(sim.heat(i) * 1000)]);
    return JSON.stringify(out);
  };
  assert.equal(state(jumped.sim), state(played.sim));
  assert.equal(jumped.sim.pending.reduce((a, b) => a + b, 0), 0);
  assert.ok(jumped.sim.settled);
  // Back to the start, and forward again.
  jumped.seek(10);
  assert.equal(jumped.sim.interval, 10);
  jumped.seek(149);
  assert.deepEqual([...finalFiles(data)].sort((a, b) => a - b), [...Array(jumped.sim.pathCount).keys()].filter((i) => jumped.sim.alive[i]));
});

test('the three shots', () => {
  const data = makeData({ groups: 6, filesPerGroup: 20 });
  const sim = new SedimentSim(data);
  sim.seek(30, false);
  const open = [...Array(sim.groupCount).keys()].filter((g) => sim.targetWidth[g] > 0);
  assert.ok(open.length >= 5);
  const g = open[2];
  const left = sim.targetX[g];
  const right = left + sim.targetWidth[g];
  const walker = (x) => ({ x });
  // Over the shaft: straight down.
  assert.equal(sim.shotKind(walker((left + right) / 2), g), SHOT_DOWN);
  // A shaft next to it, less than 60 pixels from its edge: a flat shot.
  assert.equal(sim.shotKind(walker(left - 40), g), SHOT_FLAT);
  assert.equal(sim.shotKind(walker(right + 55), g), SHOT_FLAT);
  // Far, or with another shaft in between: an arc over the walkway.
  assert.equal(sim.shotKind(walker(left - 260), g), SHOT_ARC);
  const near = open[0];
  assert.equal(sim.shotKind(walker(sim.targetX[near] + 2), g), SHOT_ARC);
  // The arc is higher with the distance.
  assert.ok(sim.arcHeight(600) > sim.arcHeight(100));
  // In a real show all three are fired.
  const view = new SedimentsView(makeData({ intervals: 100, groups: 6, filesPerGroup: 30, perInterval: 14 }));
  view.play();
  const kinds = new Set();
  for (let i = 0; i < 60 * 40 && !view.finished; i++) {
    view.step();
    for (let f = 0; f < view.sim.pathCount; f++) if (view.sim.flight[f] > 0 && !view.sim.riseHeat[f]) kinds.add(view.sim.fileShot[f]);
  }
  assert.deepEqual([...kinds].sort(), [SHOT_ARC, SHOT_FLAT, SHOT_DOWN].sort());
});

test('a person never crosses the picture in less than three seconds at speed 1x', () => {
  assert.ok(VIEW_WIDTH / WALKER_SPEED > 3);
  const view = new SedimentsView(makeData({ intervals: 100, groups: 6, perInterval: 12, people: 5 }));
  view.play();
  let fastest = 0;
  const before = new Map();
  for (let i = 0; i < 60 * 30; i++) {
    for (const w of view.sim.walkers.values()) before.set(w.person, w.x);
    view.step();
    for (const w of view.sim.walkers.values()) {
      if (before.has(w.person)) fastest = Math.max(fastest, Math.abs(w.x - before.get(w.person)) * STEPS_PER_SECOND);
    }
  }
  assert.ok(fastest > 10, 'nobody walked');
  assert.ok(fastest <= WALKER_SPEED + 0.001, `a person walked ${fastest} pixels a second`);
});

test('no change is lost, and the show lasts at most 10% more than its length', () => {
  // Hundreds of changes in an interval, again and again: more than the cannons fire in time.
  const data = makeData({ intervals: 120, seconds: 30, groups: 6, filesPerGroup: 400, people: 2, perInterval: 4, burstEvery: 4, burst: 900 });
  const view = new SedimentsView(data);
  view.play();
  let introSteps = 0;
  while (view.intro < 1) {
    view.step();
    introSteps++;
  }
  let steps = 0;
  let lagged = false;
  while (!view.done && steps < 60 * 120) {
    view.step();
    steps++;
    lagged = lagged || view.sim.lateness() > constants.LAG_SECONDS;
  }
  assert.ok(view.done, 'the history did not end');
  const seconds = steps / STEPS_PER_SECOND;
  assert.ok(lagged, 'the test did not make the cannons late');
  assert.ok(seconds >= 30 * 0.99, `the show took ${seconds} seconds, less than its length`);
  assert.ok(seconds <= 30 * 1.1, `the show took ${seconds} seconds, more than 10% over its length`);
  assert.ok(introSteps < 120);
  // Nothing is lost: when the cannons are done every file of the history is there.
  for (let i = 0; i < 60 * 60 && !view.finished; i++) view.step();
  assert.ok(view.finished);
  const have = [...Array(view.sim.pathCount).keys()].filter((i) => view.sim.alive[i]);
  assert.deepEqual(have, [...finalFiles(data)].sort((a, b) => a - b));
});

test('without delay the show lasts its length', () => {
  const data = makeData({ intervals: 100, seconds: 25, perInterval: 3 });
  const view = new SedimentsView(data);
  view.play();
  while (view.intro < 1) view.step();
  let steps = 0;
  while (!view.done && steps < 60 * 100) {
    view.step();
    steps++;
  }
  assert.ok(Math.abs(steps / 60 - 25) < 0.5, `${steps / 60} seconds for 25`);
});

test('a history with no file, and one file, run to the end', () => {
  for (const options of [{ filesPerGroup: 1, groups: 1, perInterval: 1, intervals: 3 }, { filesPerGroup: 1, groups: 2, perInterval: 0, intervals: 5 }]) {
    const view = new SedimentsView(makeData(options));
    const steps = playToTheEnd(view);
    assert.ok(view.finished, `no end after ${steps} steps`);
  }
});

// What a jump must leave, whatever was played before: the files with their shaft and heat, the layout and the people.
function placeState(sim) {
  const files = [];
  for (let i = 0; i < sim.pathCount; i++) if (sim.alive[i]) files.push([i, sim.groupOf[i], Math.round(sim.heat(i) * 1000)]);
  const shafts = [...Array(sim.groupCount).keys()].map((g) => [g, sim.targetWidth[g] ? sim.targetX[g] : 0, sim.targetWidth[g], sim.blocksIn(g)]);
  const walkers = [...sim.walkers.values()].map((w) => [w.person, Math.round(w.x)]).sort((a, b) => a[0] - b[0]);
  return JSON.stringify({ interval: sim.interval, files, shafts, size: sim.blockSize, walkers, pending: sim.pending.reduce((a, b) => a + b, 0) });
}

test('a jump gives the same state for the same place, whatever was played before', () => {
  const data = makeData({ intervals: 160, groups: 6, filesPerGroup: 50, people: 9, perInterval: 10 });
  const place = 97.4;
  const fresh = new SedimentsView(data);
  fresh.seek(place);
  const want = placeState(fresh.sim);
  const histories = {
    'played to 60': (v) => { v.play(); while (v.position < 60) v.step(); },
    'played to the end': (v) => { v.play(); while (!v.done) v.step(); },
    'jumped far ahead': (v) => v.seek(150),
    'jumped back and forth': (v) => { v.seek(30); v.seek(140); v.seek(5); },
    'played past, paused in a flight': (v) => { v.play(); while (v.position < 99) v.step(); v.pause(); },
  };
  for (const [what, before] of Object.entries(histories)) {
    const view = new SedimentsView(data);
    before(view);
    view.seek(place);
    assert.equal(placeState(view.sim), want, what);
    assert.equal(view.position, place);
    assert.equal(view.playing, false);
  }
  // The same through the address and Home: a position in seconds, and the start.
  const view = new SedimentsView(data);
  view.play();
  while (view.position < 80) view.step();
  view.seek(view.positionAt(view.secondsAt(place)));
  assert.equal(placeState(view.sim), want);
  assert.ok(Math.abs(view.secondsAt(view.positionAt(12.5)) - 12.5) < 1e-9);
  view.seek(0);
  const home = new SedimentsView(data);
  home.seek(0);
  assert.equal(placeState(view.sim), placeState(home.sim));
});

test('the authors view: a jump leaves the same state whatever was played before', () => {
  const data = makeData({ intervals: 100, people: 4 });
  const state = (v) => JSON.stringify([v.position, Math.round(v.camera * 1000), v.look, v.overview, v.overviewGoal, v.intro, v.particles.length, v.playing]);
  const fresh = new AuthorsView(data);
  fresh.seek(42.5);
  for (const before of [(v) => { v.play(); for (let i = 0; i < 60 * 14; i++) v.step(); }, (v) => v.seek(90), (v) => { v.seek(99); v.toggleOverview(); for (let i = 0; i < 300; i++) v.step(); }]) {
    const view = new AuthorsView(data);
    before(view);
    view.seek(42.5);
    assert.equal(state(view), state(fresh));
  }
  assert.ok(Math.abs(fresh.secondsAt(fresh.positionAt(7)) - 7) < 1e-9);
});

test('the highlighted person always has a place on the walkway while they work', () => {
  const data = makeData({ intervals: 150, groups: 6, filesPerGroup: 40, people: 12, perInterval: 14, highlight: 11, rarePerson: 11 });
  const view = new SedimentsView(data);
  view.play();
  let worked = 0;
  while (!view.done) {
    const before = view.sim.interval;
    view.step();
    const after = view.sim.interval;
    for (let b = before + 1; b <= after; b++) {
      if (data.sediments.changes[b].some((v, i) => i % 2 === 1 && v === 11 && data.sediments.changes[b][i - 1] >= 0)) {
        worked++;
        assert.ok(view.sim.walkers.has(11), `person 11 works in interval ${b} and has no place`);
      }
    }
  }
  assert.ok(worked >= 3, 'the highlighted person did not work');
  // The others are never more than six, and the grey miner, but the highlighted person may be the seventh.
  assert.ok(view.sim.walkers.size <= 8);
  // Without the highlight the same person may be left to the grey miner.
  const plain = new SedimentsView(makeData({ intervals: 150, groups: 6, filesPerGroup: 40, people: 12, perInterval: 14, highlight: -1, rarePerson: 11 }));
  plain.play();
  let missing = 0;
  while (!plain.done) {
    plain.step();
    if (plain.sim.interval >= 0 && plain.sim.walkers.size >= 6 && !plain.sim.walkers.has(11)) missing++;
  }
  assert.ok(missing > 0, 'the test does not show a person left out without the highlight');
});

test('the highlight keeps one person in colour and turns the others grey, with the same brightness', () => {
  const view = new SedimentsView(makeData({ highlight: 1 }));
  assert.equal(view.isGrey(1), false);
  assert.equal(view.isGrey(0), true);
  assert.equal(view.isGrey(-1), true);
  assert.equal(new SedimentsView(makeData({})).isGrey(0), false);
  const colour = [255, 90, 78];
  assert.deepEqual([...tint(1, 1, colour)], colour);
  const grey = tint(1, 0, colour);
  assert.ok(grey[0] === grey[1] && grey[1] === grey[2]);
  assert.ok(Math.abs(grey[0] - (0.3 * 255 + 0.59 * 90 + 0.11 * 78)) < 1e-9);
  assert.deepEqual([...tint(-1, 0, colour)], colour);
  assert.ok(toGrey([10, 10, 10]).every((v) => Math.abs(v - 10) < 1e-9));
});
