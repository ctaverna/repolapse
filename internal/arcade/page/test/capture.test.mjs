// What a capture asks of the page: the loop stops for good, only the steps asked for are made, drawing changes nothing in
// the state of the show, and a picture is reached without starting the show again (R3.1, R4.3, R7.1, R8.5).
import test from 'node:test';
import assert from 'node:assert/strict';
import { loadPage, makeData } from './load.mjs';

const demo = () => {
  const data = makeData({ intervals: 60, seconds: 20, groups: 5, filesPerGroup: 30, people: 4, perInterval: 6 });
  data.autoSeconds = 20;
  return data;
};
const views = ['authors', 'sediments'];

// Results of the vm are of another realm: a copy makes them comparable.
const plain = (x) => JSON.parse(JSON.stringify(x));

test('the page stands still between two frames: the loop is stopped for good', async () => {
  for (const view of views) {
    const env = loadPage();
    const { page, capture } = env.make(demo(), view);
    // Before the capture the loop runs.
    assert.ok(env.runLoop(2) > 0);
    assert.ok(page.view.steps > 0, 'the loop made no steps before the capture');
    await capture.begin(640, 360);
    assert.equal(page.view.steps, 0, `${view}: a new view starts at step 0`);
    // The frame that was asked for before the capture does not ask for another, and does not make a step.
    const queued = env.loop.queue.length;
    env.runLoop(queued + 3, 5000);
    assert.equal(env.loop.queue.length, 0, `${view}: the loop asked for a frame after the capture began`);
    assert.equal(page.view.steps, 0, `${view}: a step was made by the loop`);
    // Two frames with no steps are the same state.
    const a = JSON.stringify(plain(page.state()));
    await capture.frame(0, 'png');
    await capture.frame(0, 'png');
    assert.equal(JSON.stringify(plain(page.state())), a, view);
  }
});

test('a capture starts at the start of the show, playing, whatever the setting of reduced motion', async () => {
  for (const view of views) {
    const env = loadPage();
    const { page, capture } = env.make(demo(), view);
    page.startPlaying = false; // reduced motion
    await capture.begin(640, 360);
    assert.equal(page.view.playing, true, view);
    assert.equal(page.view.position, 0, view);
    assert.equal(page.pointer, null);
  }
});

test('the same state after the same steps, with and without drawing, at any rate of frames', async () => {
  for (const view of views) {
    const a = loadPage().make(demo(), view);
    const b = loadPage().make(demo(), view);
    await a.capture.begin(1920, 1080);
    await b.capture.begin(1920, 1080);
    const states = [];
    for (let i = 0; i < 6; i++) {
      await a.capture.frame(5, 'png'); // five steps and a drawing, six times
      for (let k = 0; k < 5; k++) b.page.step(); // the same steps, drawn only at the end
      if (i % 3 === 2) {
        await b.capture.frame(0, 'png');
        states.push(JSON.stringify(plain(b.page.state())));
        assert.equal(JSON.stringify(plain(a.page.state())), states.at(-1), `${view}: after ${(i + 1) * 5} steps`);
      }
    }
    assert.equal(a.page.view.steps, 30);
  }
});

test('the size of the file is the size of the stage, with one pixel for each', async () => {
  const { page, capture } = loadPage().make(demo(), 'authors');
  assert.equal(page.stageWidth(), 960);
  await capture.begin(1920, 1080);
  assert.equal(page.stageWidth(), 1920);
  assert.equal(page.pixelRatio(), 1);
  page.win;
  // The picture of the lights is the width of the file, and from 960 for a smaller file.
  assert.equal(page.picture.width, 1920);
  await capture.frame(1, 'png');
  assert.equal(page.text.canvas.width, 1920);
  assert.equal(page.text.canvas.height, 1080);
  await capture.begin(576, 324);
  assert.equal(page.picture.width, 960);
  await capture.frame(1, 'png');
  assert.equal(page.text.canvas.width, 576);
  assert.equal(page.text.canvas.height, 324);
});

test('a window has the size of the stage and the ratio of the screen, up to the limits of a window', () => {
  const env = loadPage();
  const { page } = env.make(demo(), 'authors');
  env.win.devicePixelRatio = 2;
  assert.equal(page.pixelRatio(), 2);
  assert.equal(page.stageWidth(), 960);
  page.resize();
  assert.equal(page.picture.width, 1440);
  env.win.devicePixelRatio = 3;
  page.drawText();
  assert.equal(page.text.canvas.width, 1920); // two pixels for each at most
});

test('goTo reaches the interval without drawing, and the end of the show when there is no interval', async () => {
  for (const view of views) {
    const env = loadPage();
    const { page, capture } = env.make(demo(), view);
    await capture.begin(640, 360);
    const drawn = [];
    const render = page.render.bind(page);
    page.render = () => (drawn.push(1), render());
    const r = plain(capture.goTo(30));
    assert.equal(r.reached, true, view);
    assert.ok(page.view.position >= 30 && page.view.position < 32, `${view}: ${page.view.position}`);
    assert.equal(drawn.length, 0, `${view}: frames were drawn on the way`);
    // Three seconds of the show were played before the interval, not the whole way from the start.
    assert.ok(r.steps < 60 * 6, `${view}: ${r.steps} steps`);
    assert.equal(page.view.playing, true, view);
  }
});

test('goTo to the end ends the show, and never plays it again', async () => {
  for (const view of views) {
    const env = loadPage();
    const { page, capture } = env.make(demo(), view);
    await capture.begin(640, 360);
    let late = 0;
    const play = page.view.play.bind(page.view);
    page.view.play = () => {
      if (page.view.done) late++;
      play();
    };
    const r = plain(capture.goTo(null));
    assert.equal(r.reached, true, view);
    assert.equal(page.view.finished, true, view);
    assert.equal(late, 0, `${view}: play was called after the last interval`);
  }
});

test('goTo to the last interval itself, and past it', async () => {
  for (const [place, expect] of [[59, 59], [1e9, 59]]) {
    const { page, capture } = loadPage().make(demo(), 'sediments');
    await capture.begin(640, 360);
    assert.equal(plain(capture.goTo(place)).reached, true);
    assert.ok(page.view.position >= expect && page.view.done);
  }
});

test('goTo to the start of the show is not a seek', async () => {
  for (const view of views) {
    const { page, capture } = loadPage().make(demo(), view);
    await capture.begin(640, 360);
    const r = plain(capture.goTo(0));
    assert.equal(r.reached, true);
    assert.equal(page.view.position, 0);
  }
});

test('before a picture the text is drawn a few times with no step, so that what moves in it settles', async () => {
  for (const view of views) {
    const { page, capture } = loadPage().make(demo(), view);
    await capture.begin(640, 360);
    let drawn = 0;
    let stepsAtFirst = -1;
    const drawText = page.drawText.bind(page);
    page.drawText = () => {
      if (drawn++ === 0) stepsAtFirst = page.view.steps;
      drawText();
    };
    const made = plain(capture.goTo(30));
    assert.ok(drawn >= 5, `${view}: the text was drawn ${drawn} times`);
    // No step came between the drawings: the state of the show is the one of the last step.
    assert.equal(page.view.steps, stepsAtFirst, view);
    assert.equal(stepsAtFirst, made.steps, view);
    // What a name with no room does in a drawing is settled: it is shown or it is not.
    if (view === 'sediments') {
      for (const walker of page.view.sim.walkers.values()) assert.ok(walker.labelFade === 0 || walker.labelFade === 1, `a name is half faded: ${walker.labelFade}`);
    }
  }
});

// Whether the text has reached its rest: a word in the air has gone, a name on the walkway is whole or gone (R3.5).
const atRest = (view) =>
  !view.sim || (view.sim.words.every((q) => view.sim.clock - q.time >= 3.2) && [...view.sim.walkers.values()].every((w) => !(w.labelFade % 1)));

test('the last picture of a file has no text half faded: the frames go on until it is at rest', async () => {
  const data = demo();
  // Words fired in the last intervals, still in the air when the blocks have landed.
  data.sediments.candidates = [[57, 1, 0, 'parser', 9], [58, 2, 1, 'lexer', 9], [59, 3, 2, 'tokens', 9]];
  for (const view of views) {
    // A video or a GIF: the frame that says the show has ended.
    const a = loadPage().make(data, view);
    await a.capture.begin(640, 360);
    let frame;
    for (let i = 0; i < 3000 && !(frame = await a.capture.frame(2, 'png')).finished; i++);
    assert.ok(frame.finished && a.page.view.finished, view);
    assert.ok(atRest(a.page.view), `${view}: the last frame has text half faded`);
    // A picture of the end.
    const b = loadPage().make(data, view);
    await b.capture.begin(640, 360);
    b.capture.goTo();
    assert.ok(b.page.view.finished && atRest(b.page.view), `${view}: the picture of the end has text half faded`);
  }
});
