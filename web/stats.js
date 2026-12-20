// Counts how the player is used, and nothing else.
//
// What is sent, once when a replay starts and once when the page is left:
//   - the style on show, whether the player is in a frame, whether the file came from a link;
//   - the seconds the replay was playing, whether it reached the end, and how many times the
//     visitor moved in the replay, used full screen or changed a switch.
// What is never sent: the address or the name of the file, anything from inside it, the address
// of the page, the referrer. No cookie is set and nothing is stored: the identifier of a visit is
// a random number made when the page opens and forgotten when it closes.
//
// Nothing is sent from any other site than the published one, when the browser says "do not
// track" (or Global Privacy Control), or when there is no measurement key.

export const ENDPOINT = 'https://www.google-analytics.com/mp/collect';

/** Whether this page may count at all. */
export function mayCount(env) {
  if (!env.key || !env.id) return false;
  if (env.hostname !== env.site) return false;
  if (env.doNotTrack === '1' || env.doNotTrack === 'yes' || env.gpc === true) return false;
  return true;
}

/** Keeps the numbers of one visit and says what to send. */
export class Stats {
  constructor({ send, random }) {
    this.send = send;
    this.visit = random();
    this.playedMs = 0;
    this.last = null;
    this.reset();
    this.base = null;
    this.left = false;
  }

  reset() {
    this.moves = 0;
    this.fullscreens = 0;
    this.changes = 0;
    this.finished = 0;
  }

  started(base) {
    this.base = base;
    this.send(this.visit, 'player_start', { ...base });
  }

  /** Called on every picture: adds the time the replay was playing (never more than a quarter second at once). */
  tick(now, playing) {
    if (this.last !== null && playing) this.playedMs += Math.min(Math.max(now - this.last, 0), 250);
    this.last = now;
  }

  moved() { this.moves += 1; }
  fullscreen() { this.fullscreens += 1; }
  changed() { this.changes += 1; }
  reachedEnd() { this.finished += 1; }

  /** The visit is over (the page is hidden or closed). Sent once. */
  end(style) {
    if (this.left || !this.base) return;
    this.left = true;
    this.send(this.visit, 'player_end', {
      ...this.base,
      style: style || this.base.style,
      engagement_time_msec: Math.round(this.playedMs),
      reached_end: this.finished > 0 ? 1 : 0,
      moves: this.moves,
      fullscreens: this.fullscreens,
      changes: this.changes,
    });
  }
}

/** The request that sends one event to Google Analytics (Measurement Protocol). */
export function request(env, visit, name, params) {
  const url = `${ENDPOINT}?measurement_id=${encodeURIComponent(env.id)}&api_secret=${encodeURIComponent(env.key)}`;
  const body = JSON.stringify({ client_id: visit, events: [{ name, params: { session_id: visit, ...params } }] });
  return { url, init: { method: 'POST', body, mode: 'no-cors', keepalive: true, credentials: 'omit', referrerPolicy: 'no-referrer' } };
}
