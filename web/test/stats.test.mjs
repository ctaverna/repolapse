import test from 'node:test';
import assert from 'node:assert/strict';

import { Stats, mayCount, request, ENDPOINT } from '../stats.js';

const env = { id: 'G-X', key: 'k', site: 'example.org', hostname: 'example.org', doNotTrack: null, gpc: false };

test('mayCount: only on the published site, with a key, and when nobody said no', () => {
  assert.equal(mayCount(env), true);
  assert.equal(mayCount({ ...env, hostname: '127.0.0.1' }), false);
  assert.equal(mayCount({ ...env, hostname: 'evil.example' }), false);
  assert.equal(mayCount({ ...env, key: '' }), false);
  assert.equal(mayCount({ ...env, id: '' }), false);
  assert.equal(mayCount({ ...env, doNotTrack: '1' }), false);
  assert.equal(mayCount({ ...env, gpc: true }), false);
});

function make() {
  const sent = [];
  const stats = new Stats({ random: () => 'visit-1', send: (v, n, p) => sent.push({ v, n, p }) });
  return { sent, stats };
}

test('a visit sends a start and, once, an end with the time it was playing', () => {
  const { sent, stats } = make();
  stats.started({ style: 'petri', embed: 0, from_link: 1 });
  stats.tick(1000, true);
  stats.tick(1100, true);
  stats.tick(1200, false); // paused: not counted
  stats.tick(1300, true);
  stats.tick(5000, true); // a long gap (tab hidden): at most a quarter second
  stats.moved(); stats.moved(); stats.fullscreen(); stats.changed(); stats.reachedEnd();
  stats.end('treemap');
  stats.end('treemap'); // only once
  assert.equal(sent.length, 2);
  assert.deepEqual(sent[0], { v: 'visit-1', n: 'player_start', p: { style: 'petri', embed: 0, from_link: 1 } });
  assert.equal(sent[1].n, 'player_end');
  assert.deepEqual(sent[1].p, {
    style: 'treemap', embed: 0, from_link: 1, engagement_time_msec: 100 + 100 + 250,
    reached_end: 1, moves: 2, fullscreens: 1, changes: 1,
  });
});

test('nothing is sent at the end when no replay started', () => {
  const { sent, stats } = make();
  stats.end('skyline');
  assert.equal(sent.length, 0);
});

test('the request holds no address, no cookie and no referrer', () => {
  const { url, init } = request(env, 'v', 'player_start', { style: 'skyline' });
  assert.ok(url.startsWith(`${ENDPOINT}?measurement_id=G-X&api_secret=k`));
  assert.equal(init.credentials, 'omit');
  assert.equal(init.referrerPolicy, 'no-referrer');
  const body = JSON.parse(init.body);
  assert.deepEqual(Object.keys(body).sort(), ['client_id', 'events']);
  assert.deepEqual(body.events[0].params, { session_id: 'v', style: 'skyline' });
});
