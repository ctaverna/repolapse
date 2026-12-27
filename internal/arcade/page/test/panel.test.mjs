// The settings of the page: reading and writing the address, the length and the highlight that a view takes, and
// that the parts that are drawn change nothing in the state of the show (R2.2, R4.4, R5).
import test from 'node:test';
import assert from 'node:assert/strict';
import { load, makeData, snapshot } from './load.mjs';

const { SedimentsView, AuthorsView, settings, chooseKeywords } = load();
const { defaultsOf, readSettings, writeSettings, sameSettings, authorChoices, PART_NAMES } = settings;

// Results of the vm are of another realm: a copy makes them comparable.
const plain = (x) => JSON.parse(JSON.stringify(x));

// Candidates of keywords, enough for the length to matter.
function withCandidates(data) {
  const out = [];
  for (let b = 0; b < data.sediments.changes.length; b += 1) {
    for (let k = 0; k < 4; k++) out.push([b, (b + k) % data.sediments.groups.length, (b + k) % data.people.length, `word${b % 17}x${k}`, 1 + ((b * 7 + k) % 9)]);
  }
  data.sediments.candidates = out;
  data.autoSeconds = 80;
  return data;
}

const demo = () => withCandidates(makeData({ intervals: 150, seconds: 60, groups: 5, filesPerGroup: 30, people: 5, perInterval: 6 }));

test('the defaults are what the page was made with, and an empty address changes nothing', () => {
  const data = demo();
  const defaults = defaultsOf(data, 'sediments');
  assert.deepEqual(plain(defaults), { view: 'sediments', seconds: 60, speed: 1, highlight: -1, hidden: [] });
  for (const hash of ['', '#', 'nothing=here', 'style=']) {
    const { settings: s, t } = readSettings(hash, defaults, data);
    assert.ok(sameSettings(s, defaults), hash);
    assert.equal(t, null);
  }
  const hidden = makeData();
  hidden.hidden = ['map', 'lights'];
  assert.deepEqual(plain(defaultsOf(hidden, 'authors').hidden), ['map', 'lights']);
});

test('what is written is read back, and a setting equal to the default is not written', () => {
  const data = demo();
  const defaults = defaultsOf(data, 'authors');
  assert.equal(writeSettings(defaults, defaults, data), '');
  const next = { view: 'sediments', seconds: 300, speed: 4, highlight: 2, hidden: ['header', 'map', 'particles'] };
  const text = writeSettings(next, defaults, data);
  assert.equal(text, 'style=sediments&duration=300&speed=4&highlight=Person%202&hud=names,words,legend,ticker&scenery=lights');
  assert.ok(sameSettings(readSettings(text, defaults, data).settings, next));
  // Automatic, nobody and all the parts have words of their own.
  const auto = { ...defaults, seconds: 80, highlight: -1, hidden: ['lights', 'particles', 'header', 'names', 'words', 'legend', 'ticker', 'map'] };
  const written = writeSettings(auto, { ...defaults, highlight: 1 }, data);
  assert.equal(written, 'duration=auto&highlight=&hud=none&scenery=none');
  assert.ok(sameSettings(readSettings(written, { ...defaults, highlight: 1 }, data).settings, auto));
  // The place is not a setting.
  assert.ok(!/(^|&)t=/.test(text));
});

test('the address: each value on its own, any case, and the rest ignored', () => {
  const data = demo();
  const defaults = defaultsOf(data, 'authors');
  const read = (hash) => plain(readSettings(hash, defaults, data));
  assert.equal(read('duration=AUTO').settings.seconds, 80);
  assert.equal(read('duration=10').settings.seconds, 10);
  assert.equal(read('duration=600').settings.seconds, 600);
  assert.equal(read('duration=45.5').settings.seconds, 45.5);
  for (const bad of ['9', '601', '-30', '1e2', '0x20', 'NaN', 'Infinity', '', ' 30', '30 ', '99999', '30;', '3'.repeat(300)]) {
    assert.equal(read('duration=' + encodeURIComponent(bad)).settings.seconds, 60, bad);
  }
  assert.equal(read('speed=0.5').settings.speed, 0.5);
  for (const bad of ['3', '0', '8', 'fast', '1e0', '']) assert.equal(read('speed=' + bad).settings.speed, 1, bad);
  assert.equal(read('highlight=person%202').settings.highlight, 2);
  assert.equal(read('highlight=%20PERSON%202%20').settings.highlight, 2);
  assert.equal(read('highlight=').settings.highlight, -1);
  assert.equal(read('highlight=Nobody%20Here').settings.highlight, -1 + 0); // not a name of the list: the default
  assert.deepEqual(read('hud=header,words&scenery=lights').settings.hidden, ['names', 'legend', 'ticker', 'map', 'particles']);
  assert.deepEqual(read('hud=ALL').settings.hidden, []);
  assert.deepEqual(read('hud=none').settings.hidden, ['header', 'names', 'words', 'legend', 'ticker', 'map']);
  // A list with a name that is not one is ignored as a whole.
  assert.deepEqual(read('hud=header,board').settings.hidden, []);
  assert.deepEqual(read('scenery=fog').settings.hidden, []);
  assert.equal(read('t=12.5').t, 12.5);
  assert.equal(read('t=-1').t, null);
  // t keeps its old limits: nine digits and six decimals. duration and speed keep three decimals.
  assert.equal(read('t=123456789.123456').t, 123456789.123456);
  assert.equal(read('t=1234567890').t, null);
  assert.equal(read('t=1.1234567').t, null);
  assert.equal(read('duration=45.1234').settings.seconds, 60);
  assert.equal(read('speed=1.0001').settings.speed, 1);
});

test('an address with hostile values changes nothing and raises nothing', () => {
  const data = demo();
  const defaults = defaultsOf(data, 'sediments');
  const long = 'x'.repeat(5000);
  const hostile = [
    long, `style=${long}`, `duration=${long}`, `highlight=${long}`, `hud=${long}`, `a=${long}&style=authors`,
    'style=authors&style=sediments&style=authors', 'speed=2&speed=4', 'duration=30&duration=60',
    'highlight=%3Cscript%3Ealert(1)%3C%2Fscript%3E', 'hud=%3Cimg%20src=x%3E', 'style=%00', 'style=%E0%A4%A', '%', '%%%', '&&&===&', '=', '==',
    '__proto__=1&constructor=2&toString=3&hasOwnProperty=4', 'highlight=__proto__', 'highlight=constructor', 'hud=__proto__', 'hud=constructor,toString',
    'style=Authors', 'style=%20authors', 'hud=%2C%2C%2C', 'scenery=%2Clights%2C%2C',
    'highlight=' + encodeURIComponent('Person 1\u0000'), 'highlight=' + encodeURIComponent('person\u202e1'),
  ];
  for (const hash of hostile) {
    let got;
    assert.doesNotThrow(() => (got = readSettings(hash, defaults, data)), hash.slice(0, 40));
    // What is read is always of the allowed kinds.
    const s = got.settings;
    assert.ok(['authors', 'sediments'].includes(s.view));
    assert.ok(s.seconds >= 10 && s.seconds <= 600);
    assert.ok([0.5, 1, 2, 4].includes(s.speed));
    assert.ok(Number.isInteger(s.highlight) && s.highlight >= -1 && s.highlight < data.people.length);
    assert.ok(s.hidden.every((n) => PART_NAMES.includes(n)));
  }
  // A value that is too long, or repeated, or not understood leaves the default or the first.
  assert.ok(sameSettings(readSettings(`style=${long}&duration=${long}`, defaults, data).settings, defaults));
  assert.equal(readSettings('style=authors&style=sediments', defaults, data).settings.view, 'authors');
  assert.ok(sameSettings(readSettings('hud=%3Cimg%20src=x%3E&highlight=__proto__', defaults, data).settings, defaults));
  assert.ok(sameSettings(readSettings(null, defaults, data).settings, defaults));
  assert.ok(sameSettings(readSettings(undefined, defaults, data).settings, defaults));
});

test('the authors that can be chosen have a shaft, or are the one of --highlight', () => {
  const data = demo();
  assert.deepEqual(plain(authorChoices(data)).map((a) => a.name), ['Person 0', 'Person 1', 'Person 2']);
  data.highlight = 4;
  assert.deepEqual(plain(authorChoices(data)).map((a) => a.name), ['Person 0', 'Person 1', 'Person 2', 'Person 4']);
  // A person with no shaft cannot be named in the address.
  assert.equal(readSettings('highlight=person%203', defaultsOf(data, 'authors'), data).settings.highlight, data.highlight);
});

// R2.2: a length chosen in the page gives the replay of a page made with that length.
for (const seconds of [30, 300]) {
  test(`the sediments, taken to ${seconds} seconds, are those of a page made with that length`, () => {
    const made = new SedimentsView({ ...demo(), seconds });
    const chosen = new SedimentsView(demo());
    chosen.configure({ seconds, highlight: -1 });
    assert.deepEqual(plain(chosen.keywords), plain(made.keywords));
    assert.deepEqual(plain(chosen.durations), plain(made.durations));
    made.play();
    chosen.play();
    for (let i = 0; i < 3000; i++) {
      made.step();
      chosen.step();
      if (i % 500 === 0) assert.equal(snapshot(chosen.sim), snapshot(made.sim), `at step ${i}`);
    }
    assert.equal(snapshot(chosen.sim), snapshot(made.sim));
    assert.equal(chosen.position, made.position);
  });

  test(`the authors, taken to ${seconds} seconds, are those of a page made with that length`, () => {
    const made = new AuthorsView({ ...demo(), seconds });
    const chosen = new AuthorsView(demo());
    chosen.configure({ seconds, highlight: -1 });
    made.play();
    chosen.play();
    for (let i = 0; i < 600; i++) {
      made.step();
      chosen.step();
    }
    assert.equal(chosen.position, made.position);
    assert.equal(chosen.camera, made.camera);
    assert.equal(chosen.steps, made.steps);
    assert.equal(chosen.particles.length, made.particles.length);
    assert.equal(chosen.secondsAt(40), made.secondsAt(40));
  });
}

test('the length and a highlight chosen in the page change nothing of what the authors view is made of', () => {
  const data = demo();
  const before = JSON.stringify(data.authors);
  const view = new AuthorsView(data);
  const mine = view.mine;
  const shape = () => JSON.stringify({ lanes: mine.lanes, slot: mine.slot, open: mine.open.map((o) => [...o].join('')), marks: mine.marks, keywords: data.authors.keywords });
  const was = shape();
  view.configure({ seconds: 300, highlight: 2 });
  view.configure({ seconds: 30, highlight: -1 });
  view.configure({ seconds: 120, highlight: 1 });
  assert.equal(shape(), was);
  assert.equal(JSON.stringify(data.authors), before);
});

test('a highlight chosen and taken away gives the colours of the start (a page made with --highlight)', () => {
  const data = demo();
  data.highlight = 1;
  const view = new AuthorsView(data);
  const colours = () => JSON.stringify([0, 1, 2, 3].map((p) => view.mine.shade(p, [200, 100, 50])));
  const start = colours();
  view.configure({ seconds: view.seconds, highlight: -1 });
  assert.notEqual(colours(), start);
  assert.deepEqual(plain(view.mine.shade(0, [200, 100, 50])), [200, 100, 50]);
  view.configure({ seconds: view.seconds, highlight: 1 });
  assert.equal(colours(), start);
  const sediments = new SedimentsView(data);
  const grey = () => JSON.stringify([0, 1, 2, 3].map((p) => sediments.isGrey(p)));
  const first = grey();
  sediments.configure({ seconds: sediments.seconds, highlight: -1 });
  assert.equal(sediments.isGrey(0), false);
  sediments.configure({ seconds: sediments.seconds, highlight: 1 });
  assert.equal(grey(), first);
});

test('the parts that are off change nothing in the state of the show (R4.4)', () => {
  const run = (kind, hidden) => {
    const data = demo();
    const view = kind === 'sediments' ? new SedimentsView(data) : new AuthorsView(data);
    const surface = { albedo: document0(), emissive: document0(), occlusion: document0() };
    const show = (name) => !hidden.includes(name);
    view.play();
    const states = [];
    for (let i = 0; i < 500; i++) {
      view.step();
      if (i % 100 === 0) {
        view.draw(surface, show);
        states.push(kind === 'sediments' ? snapshot(view.sim) : JSON.stringify([view.position, view.camera, view.overview, view.particles.length, view.steps]));
      }
    }
    return states;
  };
  for (const kind of ['authors', 'sediments']) {
    assert.deepEqual(run(kind, ['particles']), run(kind, []), kind);
    assert.deepEqual(run(kind, PART_NAMES), run(kind, []), kind);
  }
});

// A canvas context that draws nothing, made as the page does.
function document0() {
  return new Proxy({}, { get: (_, key) => (key === 'createImageData' ? (w, h) => ({ data: new Uint8ClampedArray(w * h * 4) }) : () => document0Quiet), set: () => true });
}
const document0Quiet = new Proxy(function () {}, { get: (_, key) => (key === 'canvas' ? undefined : document0Quiet), apply: () => document0Quiet, set: () => true });
