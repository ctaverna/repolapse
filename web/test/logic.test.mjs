import test from 'node:test';
import assert from 'node:assert/strict';

import {
  parseParams, checkSrc, stepAt, startOf, formatTime, Clock, readLimited, enabledIn, listOf, addressOf,
  describePacing, keepPlace,
} from '../logic.js';

test('parseParams reads the address, with defaults and limits', () => {
  assert.deepEqual(parseParams(''), { src: '', duration: null, pace: null, hasStart: false, fps: 24, style: '', scenery: '', hud: '', t: 0, loop: false, embed: false, options: false, controls: false, font: 0, exclude: [], only: [], highlight: '', warnings: [] });
  const p = parseParams('?src=https%3A%2F%2Fexample.org%2Fa.json.gz&duration=30&fps=24&t=5.5&loop=1&embed=1');
  assert.deepEqual(p, { src: 'https://example.org/a.json.gz', duration: 30, pace: null, hasStart: true, fps: 24, style: '', scenery: '', hud: '', t: 5.5, loop: true, embed: true, options: false, controls: false, font: 0, exclude: [], only: [], highlight: '', warnings: [] });
  assert.equal(parseParams('?embed=1&options=1').options, true);
  assert.equal(parseParams('?options=yes').options, false);
  assert.equal(parseParams('?embed=1&controls=1').controls, true);
  assert.equal(parseParams('?controls=yes').controls, false);
  assert.equal(parseParams('?font=12').font, 12);
  assert.equal(parseParams('?font=3').font, 0);
  // Out of range or not a number: the default.
  assert.equal(parseParams('?fps=0').fps, 24);
  assert.equal(parseParams('?fps=1000').fps, 24);
  assert.equal(parseParams('?fps=abc').fps, 24);
  // The default length is the program's, so an invalid one is null.
  assert.equal(parseParams('?duration=-3').duration, null);
  assert.equal(parseParams('?duration=100000').duration, null);
  assert.equal(parseParams('?duration=0.05').duration, null);
  assert.equal(parseParams('?duration=abc').duration, null);
  assert.equal(parseParams('?duration=').duration, null);
  assert.equal(parseParams('?t=-1').t, 0);
  assert.equal(parseParams('?fps=12.4').fps, 12);
  assert.equal(parseParams('?scenery=trees,%20traffic').scenery, 'trees, traffic');
  assert.equal(parseParams('?hud=none').hud, 'none');
  assert.equal(parseParams('?hud=%3Cscript%3E').hud, '');
  assert.equal(parseParams('?scenery=' + 'a'.repeat(81)).scenery, '');
});

test('parseParams reads the filters and the highlight', () => {
  const p = parseParams('?exclude=vendor,*.pb.go&only=src%2Fcmd&highlight=Ada%20Lovelace');
  assert.deepEqual(p.exclude, ['vendor', '*.pb.go']);
  assert.deepEqual(p.only, ['src/cmd']);
  assert.equal(p.highlight, 'Ada Lovelace');
  assert.deepEqual(p.warnings, []);
  // Percent-encoded spaces and letters outside ASCII, in patterns and names.
  const q = parseParams('?only=%C3%9Cber%20uns,docs%2F%C3%A7a%20va&highlight=Zo%C3%AB%20%C3%9Cnal');
  assert.deepEqual(q.only, ['Über uns', 'docs/ça va']);
  assert.equal(q.highlight, 'Zoë Ünal');
  // An encoded comma is a comma: it splits, so it is never part of a pattern.
  assert.deepEqual(parseParams('?exclude=a%2Cb').exclude, ['a', 'b']);
  // Brackets, stars and backslashes are patterns, not markup, and go through as they are.
  assert.deepEqual(parseParams('?exclude=%5Bab%5D*%5C%3F').exclude, ['[ab]*\\?']);
  // Nothing given, nothing to say.
  for (const search of ['', '?exclude=', '?only=&highlight=', '?highlight=']) {
    const e = parseParams(search);
    assert.deepEqual([e.exclude, e.only, e.highlight, e.warnings], [[], [], '', []], search);
  }
  // An empty item between commas stays: the program refuses an empty pattern, with a message.
  assert.deepEqual(parseParams('?exclude=a,,b').exclude, ['a', '', 'b']);
  // Text that looks like markup is only text.
  const x = parseParams('?exclude=%3Cscript%3Ealert(1)%3C%2Fscript%3E&highlight=%3Cimg%20src%3Dx%3E');
  assert.deepEqual(x.exclude, ['<script>alert(1)</script>']);
  assert.equal(x.highlight, '<img src=x>');
});

test('parseParams ignores a filter or a name over the limits, with a warning', () => {
  const items = (n, text = 'p') => Array.from({ length: n }, (_, i) => `${text}${i}`).join(',');
  assert.equal(parseParams(`?exclude=${items(20)}`).exclude.length, 20);
  assert.deepEqual(parseParams(`?exclude=${items(21)}`).exclude, []);
  assert.deepEqual(parseParams(`?only=${items(21)}`).only, []);
  assert.deepEqual(parseParams(`?only=${items(21)}`).warnings, ['The only list was ignored: it has more than 20 patterns.']);
  // The other list and the highlight stay.
  const mixed = parseParams(`?exclude=${items(21)}&only=src&highlight=Ada`);
  assert.deepEqual([mixed.exclude, mixed.only, mixed.highlight], [[], ['src'], 'Ada']);
  assert.equal(mixed.warnings.length, 1);
  // 100 characters, not bytes: 100 letters outside ASCII are accepted, 101 are not.
  assert.equal(parseParams('?only=' + 'é'.repeat(100)).only.length, 1);
  assert.deepEqual(parseParams('?only=' + 'é'.repeat(101)).only, []);
  assert.equal(parseParams('?only=' + 'a'.repeat(100)).only.length, 1);
  assert.deepEqual(parseParams('?exclude=ok,' + 'a'.repeat(101)).exclude, []);
  assert.match(parseParams('?exclude=' + 'a'.repeat(101)).warnings[0], /^The exclude list was ignored: a pattern is longer than 100 characters\.$/);
  assert.equal(parseParams('?highlight=' + 'a'.repeat(100)).highlight, 'a'.repeat(100));
  assert.equal(parseParams('?highlight=' + 'é'.repeat(100)).highlight, 'é'.repeat(100));
  const long = parseParams('?highlight=' + 'a'.repeat(101));
  assert.equal(long.highlight, '');
  assert.deepEqual(long.warnings, ['The highlight was ignored: the name is longer than 100 characters.']);
  // Control characters in a name.
  for (const bad of ['%00', '%0A', '%1B', '%7F', '%C2%85']) {
    const c = parseParams(`?highlight=Ada${bad}`);
    assert.equal(c.highlight, '', bad);
    assert.deepEqual(c.warnings, ['The highlight was ignored: the name has control characters.'], bad);
  }
  // The warning never holds what was given.
  assert.ok(!parseParams('?highlight=' + 'x'.repeat(101)).warnings[0].includes('xxx'));
});

test('checkSrc accepts https and relative addresses, nothing else', () => {
  const base = 'https://example.org/play/index.html';
  assert.equal(checkSrc('https://raw.githubusercontent.com/o/r/main/a.json.gz', base).url, 'https://raw.githubusercontent.com/o/r/main/a.json.gz');
  assert.equal(checkSrc('data/a.json', base).url, 'https://example.org/play/data/a.json');
  assert.equal(checkSrc('/data/a.json', base).url, 'https://example.org/data/a.json');
  for (const bad of [
    '', 'http://example.org/a.json', 'javascript:alert(1)', 'data:text/plain,hi', 'file:///etc/passwd',
    'ftp://example.org/a', 'blob:https://example.org/x', 'https://u:p@example.org/a',
    'https://example.org/a b', 'https://example.org/a\nb', 'https://',
  ]) {
    assert.ok(checkSrc(bad, base).error, `${JSON.stringify(bad)} is refused`);
  }
  // Without a scheme it takes the one of the page: https here, so it is https.
  assert.equal(checkSrc('//example.org/a.json', base).url, 'https://example.org/a.json');
  assert.ok(checkSrc('//example.org/a.json', 'http://127.0.0.1:8000/').error);
  // A page served by http while testing may load a file next to it.
  assert.ok(checkSrc('a.json', 'http://127.0.0.1:8000/index.html').url);
  assert.ok(checkSrc('https://example.org/a.json', 'http://127.0.0.1:8000/index.html').url);
});

test('stepAt: the step for a time, from 1, never past the end', () => {
  assert.equal(stepAt(0, 12, 100), 1);
  assert.equal(stepAt(83, 12, 100), 1);
  assert.equal(stepAt(84, 12, 100), 2);
  assert.equal(stepAt(1000, 12, 100), 13);
  assert.equal(stepAt(1e9, 12, 100), 100);
  assert.equal(stepAt(-500, 12, 100), 1);
  assert.equal(stepAt(0, 12, 1), 1);
});

test('startOf is the inverse of stepAt', () => {
  for (const fps of [1, 12, 24, 30]) {
    for (let step = 1; step <= 200; step++) {
      assert.equal(stepAt(startOf(step, fps) + 0.001, fps, 1000), step, `fps ${fps} step ${step}`);
    }
  }
});

test('formatTime', () => {
  assert.equal(formatTime(0), '0:00');
  assert.equal(formatTime(9.9), '0:09');
  assert.equal(formatTime(60), '1:00');
  assert.equal(formatTime(3725), '62:05');
  assert.equal(formatTime(-4), '0:00');
});

test('Clock: runs, pauses, seeks, and stands still while paused', () => {
  let t = 1000;
  const c = new Clock(() => t);
  assert.equal(c.elapsed(), 0);
  assert.equal(c.running, false);
  c.play();
  t += 500;
  assert.equal(c.elapsed(), 500);
  c.pause();
  t += 10000; // a tab in the background, a long pause
  assert.equal(c.elapsed(), 500);
  c.play();
  t += 250;
  assert.equal(c.elapsed(), 750);
  c.seek(2000);
  assert.equal(c.elapsed(), 2000);
  t += 100;
  assert.equal(c.elapsed(), 2100);
  c.pause();
  c.seek(-5);
  assert.equal(c.elapsed(), 0);
  c.pause(); // twice is fine
  c.play();
  c.play();
  t += 10;
  assert.equal(c.elapsed(), 10);
});

function fakeResponse(chunks, length) {
  let i = 0;
  return {
    headers: { get: (k) => (k.toLowerCase() === 'content-length' && length !== undefined ? String(length) : null) },
    body: {
      getReader: () => ({
        read: async () => (i < chunks.length ? { done: false, value: chunks[i++] } : { done: true }),
        cancel: async () => {},
      }),
    },
  };
}

test('readLimited joins chunks and reports progress', async () => {
  const seen = [];
  const out = await readLimited(fakeResponse([new Uint8Array([1, 2]), new Uint8Array([3])], 3), 100, (d, t) => seen.push([d, t]));
  assert.deepEqual([...out], [1, 2, 3]);
  assert.deepEqual(seen, [[2, 3], [3, 3]]);
});

test('readLimited stops at the limit, with the length announced or not', async () => {
  await assert.rejects(readLimited(fakeResponse([new Uint8Array(5)], 500), 10), { code: 'too-large' });
  await assert.rejects(readLimited(fakeResponse([new Uint8Array(6), new Uint8Array(6)]), 10), { code: 'too-large' });
});

const switches = [
  { group: 'scenery', id: 'trees', label: 'Trees', default: true },
  { group: 'scenery', id: 'weather', label: 'Weather', default: true },
  { group: 'scenery', id: 'traffic', label: 'Traffic', default: true },
  { group: 'hud', id: 'board', label: 'Authors', default: true },
  { group: 'hud', id: 'summary', label: 'Summary', default: false },
];

test('the switches follow the defaults and the address', () => {
  assert.deepEqual([...enabledIn(switches, 'scenery', '')], ['trees', 'weather', 'traffic']);
  assert.deepEqual([...enabledIn(switches, 'hud', '')], ['board']);
  assert.deepEqual([...enabledIn(switches, 'hud', 'all')], ['board', 'summary']);
  assert.deepEqual([...enabledIn(switches, 'scenery', 'none')], []);
  assert.deepEqual([...enabledIn(switches, 'scenery', 'Trees, traffic')], ['trees', 'traffic']);
  assert.deepEqual([...enabledIn(switches, 'scenery', 'rain')], []);
});

test('the lists for the program and for the address', () => {
  const all = new Set(['trees', 'weather', 'traffic']);
  assert.equal(listOf(switches, 'scenery', all), 'all');
  assert.equal(listOf(switches, 'scenery', new Set()), 'none');
  assert.equal(listOf(switches, 'scenery', new Set(['traffic', 'trees'])), 'trees,traffic');
  // The address keeps only what differs from the default.
  assert.equal(addressOf(switches, 'scenery', all), '');
  assert.equal(addressOf(switches, 'scenery', new Set(['trees'])), 'trees');
  assert.equal(addressOf(switches, 'hud', new Set(['board'])), '');
  assert.equal(addressOf(switches, 'hud', new Set()), 'none');
  assert.equal(addressOf(switches, 'hud', new Set(['board', 'summary'])), 'all');
});

test('the style in the address is a plain word', () => {
  assert.equal(parseParams('?style=skyline').style, 'skyline');
  assert.equal(parseParams('?style=../x').style, '');
});

test('parseParams reads the length: a number, auto, or nothing', () => {
  assert.equal(parseParams('?duration=0.1').duration, 0.1);
  assert.equal(parseParams('?duration=600').duration, 600);
  assert.equal(parseParams('?duration=auto').duration, 'auto');
  assert.equal(parseParams('?duration=%20AUTO%20').duration, 'auto');
  assert.equal(parseParams('?duration=automatic').duration, null);
  assert.equal(parseParams('?duration=NaN').duration, null);
  assert.equal(parseParams('?duration=Infinity').duration, null);
  // A length that is not valid is left out with no message, as before.
  assert.deepEqual(parseParams('?duration=-3').warnings, []);
});

test('parseParams reads the pace, and says when it is unknown', () => {
  for (const pace of ['commits', 'time', 'auto']) assert.equal(parseParams(`?pace=${pace}`).pace, pace);
  assert.equal(parseParams('?pace=%20Time%20').pace, 'time');
  assert.equal(parseParams('?pace=AUTO').pace, 'auto');
  assert.equal(parseParams('').pace, null);
  assert.equal(parseParams('?pace=').pace, null);
  assert.deepEqual(parseParams('?pace=').warnings, []);
  const bad = parseParams('?pace=weekly');
  assert.equal(bad.pace, null);
  assert.equal(bad.warnings.length, 1);
  assert.match(bad.warnings[0], /pace was ignored/);
  // Markup is only ever text: it is not kept, and the message does not repeat it.
  const markup = parseParams('?pace=%3Cimg%20src%3Dx%3E');
  assert.equal(markup.pace, null);
  assert.doesNotMatch(markup.warnings.join(), /</);
});

test('parseParams tells whether the address has a start time', () => {
  assert.equal(parseParams('').hasStart, false);
  assert.equal(parseParams('?t=12').hasStart, true);
  assert.equal(parseParams('?t=0').hasStart, true);
  assert.equal(parseParams('?duration=30&pace=time').hasStart, false);
  assert.equal(parseParams('?t=12&duration=30&pace=time').hasStart, true);
  // The start itself is as before.
  assert.equal(parseParams('?t=12').t, 12);
  assert.equal(parseParams('?t=-1').t, 0);
});

test('describePacing says which part came from auto', () => {
  const info = (seconds, pace, autoDuration, autoPace) => ({ seconds, pace, autoDuration, autoPace });
  assert.deepEqual(describePacing(info(49, 'time', true, true)), {
    line: '49 s, by date (both chosen automatically)',
    description: 'Length 49 seconds, chosen automatically. Pace by date, chosen automatically.',
  });
  assert.deepEqual(describePacing(info(30, 'commits', false, false)), {
    line: '30 s, by commit',
    description: 'Length 30 seconds. Pace by commit.',
  });
  assert.deepEqual(describePacing(info(49, 'commits', true, false)), {
    line: '49 s (chosen automatically), by commit',
    description: 'Length 49 seconds, chosen automatically. Pace by commit.',
  });
  assert.deepEqual(describePacing(info(1, 'time', false, true)), {
    line: '1 s, by date (chosen automatically)',
    description: 'Length 1 second. Pace by date, chosen automatically.',
  });
  assert.equal(describePacing(info(0.1234, 'time', false, false)).line, '0.1 s, by date');
});

test('keepPlace keeps the share of the frames, and the place in the held picture', () => {
  // 100 frames and a held picture of 36 steps become 200 frames.
  assert.equal(keepPlace(1, 100, 200, 236), 2);
  assert.equal(keepPlace(50, 100, 200, 236), 100);
  assert.equal(keepPlace(100, 100, 200, 236), 200);
  assert.equal(keepPlace(101, 100, 200, 236), 201);
  assert.equal(keepPlace(136, 100, 200, 236), 236);
  // Shorter: never below 1, never past the end.
  assert.equal(keepPlace(1, 200, 100, 136), 1);
  assert.equal(keepPlace(3, 200, 10, 46), 1);
  assert.equal(keepPlace(200, 200, 100, 136), 100);
  assert.equal(keepPlace(230, 200, 100, 136), 130);
  assert.equal(keepPlace(500, 200, 100, 136), 136);
});
