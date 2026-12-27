// The way from the dig to the whole section: the picture is never empty.
import test from 'node:test';
import assert from 'node:assert/strict';
import { load } from './load.mjs';

const { zoomTop } = load();
const HEIGHT = 540;

test('what is in view at the bottom of the dig stays in view until the whole section', () => {
  const rows = 420;
  const sectionTop = 60;
  for (const mine of [400, 420, 1200, 3000, 6600]) {
    const full = rows / mine;
    for (const camera of [0, mine / 2, mine - 300]) {
      for (let i = 0; i <= 100; i++) {
        const grow = i / 100;
        const scale = Math.exp(Math.log(full) * grow);
        const y = zoomTop(-camera, sectionTop, scale, full, grow) + (camera + 200) * scale;
        assert.ok(y >= 0 && y <= HEIGHT, `mine ${mine}, camera ${camera}, grow ${grow}: the depth is at ${y}`);
      }
      assert.ok(Math.abs(zoomTop(-camera, sectionTop, 1, full, 0) + camera) < 1e-9);
      assert.ok(Math.abs(zoomTop(-camera, sectionTop, full, full, 1) - sectionTop) < 1e-9);
    }
  }
});
