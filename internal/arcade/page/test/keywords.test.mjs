import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { load } from './load.mjs';

const loaded = load();
const { compareTexts } = loaded;
// What the page makes in its own context is cloned, so that it compares with what this one makes.
const chooseKeywords = (...args) => JSON.parse(JSON.stringify(loaded.chooseKeywords(...args)));
const here = dirname(fileURLToPath(import.meta.url));
const read = (name) => JSON.parse(readFileSync(join(here, 'testdata', name), 'utf8'));

// Before the choice of the keywords of the sediments moved from the program to the page, the program chose them for
// three invented histories and three lengths. Those words are the expected values: the page must choose the same
// words, in the same order.
test('the page chooses the words that the program chose, for three histories and three lengths', () => {
  const candidates = read('candidates.json').histories;
  const expected = read('keywords-expected.json').histories;
  assert.equal(candidates.length, 3);
  for (const [i, history] of candidates.entries()) {
    const want = expected[i];
    assert.equal(want.name, history.name);
    for (const [length, rows] of Object.entries(want.expected)) {
      const seconds = length === 'auto' ? history.autoSeconds : Number(length);
      assert.equal(seconds, want.seconds[length], `${history.name}: the length ${length}`);
      const got = chooseKeywords(history.candidates, history.weights, seconds);
      assert.ok(rows.length > 10, `${history.name} ${length}: only ${rows.length} expected words`);
      assert.deepEqual(got, rows, `${history.name}, ${length}`);
    }
  }
});

test('the rules: a budget, spaced in time, no repeated shaft or text close together', () => {
  const weights = Array(100).fill(1000);
  // 100 intervals in 100 seconds: an interval is a second.
  const rows = [];
  for (let k = 0; k < 400; k++) rows.push([k % 100, k % 7, k % 3, 'word' + k]);
  const chosen = chooseKeywords(rows, weights, 100);
  assert.ok(chosen.length <= 170, `${chosen.length} words for 100 seconds`);
  for (const [i, a] of chosen.entries()) {
    for (const b of chosen.slice(i + 1)) {
      const d = Math.abs(a[0] - b[0]);
      assert.ok(!(a[1] === b[1] && d < 1.3), 'two words of one shaft within 1.3 seconds');
      assert.ok(!(a[3] === b[3] && d < 5), 'one text twice within 5 seconds');
    }
    assert.ok(chosen.filter((b) => Math.abs(b[0] - a[0]) < 0.8).length <= 3, 'more than three within 0.8 seconds');
  }
  // In order of time, then shaft, person and text.
  for (let i = 1; i < chosen.length; i++) assert.ok(chosen[i - 1][0] <= chosen[i][0]);
  // A longer length takes more words, and a shorter one fewer, from the same candidates.
  assert.ok(chooseKeywords(rows, weights, 300).length > chosen.length);
  assert.ok(chooseKeywords(rows, weights, 10).length < chosen.length);
  assert.deepEqual(chooseKeywords([], weights, 60), []);
});

test('texts are compared by code points, as the program compares bytes', () => {
  const sorted = ['\u{1F600}', '\uFF21', 'b', 'a', 'ab', ''].sort(compareTexts);
  assert.deepEqual(sorted, ['', 'a', 'ab', 'b', '\uFF21', '\u{1F600}']);
  // The order of UTF-16 would put the emoji before the full-width letter.
  assert.ok('\u{1F600}' < '\uFF21' && compareTexts('\u{1F600}', '\uFF21') > 0);
});
