// What the page tells the page that holds it in a frame: the message of the options and the one of the end, which is
// sent once for each time the show is finished (R5).
import test from 'node:test';
import assert from 'node:assert/strict';
import { load, makeData } from './load.mjs';

const { settings, SedimentsView } = load();
const { defaultsOf, optionsMessage, EndNotice } = settings;

const plain = (x) => JSON.parse(JSON.stringify(x));

test('the options message holds the choices and the address', () => {
  const data = makeData({ intervals: 40, seconds: 30, people: 3 });
  data.autoSeconds = 50;
  const defaults = defaultsOf(data, 'authors');
  assert.deepEqual(plain(optionsMessage(defaults, defaults, data)), {
    type: 'repolapse-options', style: 'authors', duration: 30, speed: 1, highlight: '', hud: 'all', scenery: 'all', hash: '',
  });
  const next = { view: 'sediments', seconds: 120, speed: 2, highlight: 1, hidden: ['map', 'particles'] };
  assert.deepEqual(plain(optionsMessage(next, defaults, data)), {
    type: 'repolapse-options', style: 'sediments', duration: 120, speed: 2, highlight: 'Person 1', hud: 'header,names,words,legend,ticker',
    scenery: 'lights', hash: 'style=sediments&duration=120&speed=2&highlight=Person%201&hud=header,names,words,legend,ticker&scenery=lights',
  });
});

test('the end is told once, and again after the show was not finished', () => {
  const notice = new EndNotice();
  assert.equal(notice.update(false), false);
  assert.equal(notice.update(true), true);
  assert.equal(notice.update(true), false);
  assert.equal(notice.update(true), false);
  // The reader goes back: the show is not finished, and its end is told again.
  assert.equal(notice.update(false), false);
  assert.equal(notice.update(true), true);
  // Another view: told again, even if the show is finished at once.
  notice.reset();
  assert.equal(notice.update(true), true);
});

test('the end is told when a real show finishes, and when it is played again', () => {
  const data = makeData({ intervals: 20, seconds: 10, people: 3 });
  const view = new SedimentsView(data);
  view.configure(defaultsOf(data, 'sediments'));
  const notice = new EndNotice();
  let told = 0;
  const watch = () => {
    if (notice.update(view.finished)) told++;
  };
  view.play();
  for (let i = 0; i < 20000 && !view.finished; i++) {
    view.step();
    watch();
  }
  assert.ok(view.finished);
  watch();
  assert.equal(told, 1);
  view.seek(0);
  view.play();
  watch();
  assert.ok(!view.finished);
  for (let i = 0; i < 20000 && !view.finished; i++) {
    view.step();
    watch();
  }
  assert.equal(told, 2);
});
