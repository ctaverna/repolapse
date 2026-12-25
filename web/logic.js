// The parts of the player that are arithmetic and rules, with no page in them,
// so they can be tested on their own.

export const MAX_FILE_BYTES = 64 * 1024 * 1024;
export const DEFAULT_FPS = 24;
export const MAX_DURATION = 600;
export const MAX_FPS = 60;
// The limits of the filters and of the name to highlight, in characters.
export const MAX_PATTERNS = 20;
export const MAX_PATTERN_LENGTH = 100;
export const MAX_NAME_LENGTH = 100;

const characters = (text) => [...text].length;

function number(value, fallback, min, max, integer) {
  if (value === null || value === '') return fallback;
  const n = Number(value);
  if (!Number.isFinite(n) || n < min || n > max) return fallback;
  return integer ? Math.round(n) : n;
}

// The length: 'auto', a number of seconds within the limits, or null when the
// address has none or it is not valid. The default is the program's, not held here.
function durationOf(value) {
  if (value === null) return null;
  if (value.trim().toLowerCase() === 'auto') return 'auto';
  return number(value, null, 0.1, MAX_DURATION, false);
}

// The pace the program takes. An unknown one is left out, with a warning.
export const PACES = ['commits', 'time', 'auto'];
function paceOf(value, warnings) {
  const text = (value || '').trim().toLowerCase();
  if (text === '') return null;
  if (PACES.includes(text)) return text;
  warnings.push('The pace was ignored: use commits, time or auto.');
  return null;
}

// A list such as "trees,traffic": letters, commas and spaces only. The program
// checks the names; this keeps odd text from going further.
function list(value) {
  return value && value.length <= 80 && /^[a-z, ]*$/i.test(value) ? value : '';
}

// A list of patterns, such as "vendor,*.pb.go": split on commas, so a comma can
// not be part of a pattern. Only the limits are checked here; the program checks
// the patterns. Over a limit the whole list is ignored, with a warning.
function patterns(name, value, warnings) {
  if (!value) return [];
  const items = value.split(',');
  if (items.length > MAX_PATTERNS) {
    warnings.push(`The ${name} list was ignored: it has more than ${MAX_PATTERNS} patterns.`);
    return [];
  }
  if (items.some((item) => characters(item) > MAX_PATTERN_LENGTH)) {
    warnings.push(`The ${name} list was ignored: a pattern is longer than ${MAX_PATTERN_LENGTH} characters.`);
    return [];
  }
  return items;
}

// A name: text with no control characters, of a limited length.
function nameOf(name, value, warnings) {
  if (!value) return '';
  if (characters(value) > MAX_NAME_LENGTH) {
    warnings.push(`The ${name} was ignored: the name is longer than ${MAX_NAME_LENGTH} characters.`);
    return '';
  }
  if (/[\u0000-\u001f\u007f-\u009f]/.test(value)) {
    warnings.push(`The ${name} was ignored: the name has control characters.`);
    return '';
  }
  return value;
}

/**
 * Reads the address of the page: what to load and how to play it. exclude and
 * only are lists of patterns, highlight a name; warnings are short messages,
 * in plain text, about a parameter that was ignored.
 */
export function parseParams(search) {
  const q = new URLSearchParams(search);
  const warnings = [];
  return {
    src: q.get('src') || '',
    // The length and the pace are null when the address has none: the program
    // holds the defaults. hasStart tells that the address has a start time `t`,
    // for which the program keeps the length and the pace of the older links.
    duration: durationOf(q.get('duration')),
    pace: paceOf(q.get('pace'), warnings),
    hasStart: q.has('t'),
    fps: number(q.get('fps'), DEFAULT_FPS, 1, MAX_FPS, true),
    style: /^[a-z]{1,20}$/.test(q.get('style') || '') ? q.get('style') : '',
    scenery: list(q.get('scenery')),
    hud: list(q.get('hud')),
    t: number(q.get('t'), 0, 0, 1e6, false),
    loop: q.get('loop') === '1',
    embed: q.get('embed') === '1',
    options: q.get('options') === '1',
    controls: q.get('controls') === '1',
    font: number(q.get('font'), 0, 8, 40, true),
    exclude: patterns('exclude', q.get('exclude'), warnings),
    only: patterns('only', q.get('only'), warnings),
    highlight: nameOf('highlight', q.get('highlight'), warnings),
    warnings,
  };
}

const plural = (n, word) => `${n} ${word}${n === 1 ? '' : 's'}`;

/**
 * What the length and the pace are, in words, for the control bar and the
 * panel. info is what the program says (seconds, pace, autoDuration, autoPace).
 * Returns {line, description}: the line for the panel, and the sentence for the
 * tooltip and for screen readers. Only a part that came from auto says so.
 */
export function describePacing(info) {
  const seconds = Number(info.seconds.toFixed(1));
  const way = info.pace === 'time' ? 'by date' : 'by commit';
  let line = `${seconds} s, ${way}`;
  if (info.autoDuration && info.autoPace) line += ' (both chosen automatically)';
  else if (info.autoDuration) line = `${seconds} s (chosen automatically), ${way}`;
  else if (info.autoPace) line += ' (chosen automatically)';
  const auto = ', chosen automatically';
  const description = `Length ${plural(seconds, 'second')}${info.autoDuration ? auto : ''}. ` +
    `Pace ${way}${info.autoPace ? auto : ''}.`;
  return { line, description };
}

/**
 * The step to go to when the replay changes length: the same share of the
 * frames, or the same place in the held picture. Steps count from 1.
 */
export function keepPlace(step, oldFrames, newFrames, newSteps) {
  let s;
  if (step <= oldFrames) s = Math.max(1, Math.round((step / oldFrames) * newFrames));
  else s = newFrames + (step - oldFrames);
  return Math.min(Math.max(s, 1), newSteps);
}

/**
 * Checks the address of a history file: https, or a relative address on the
 * same site. Returns {url} or {error}.
 */
export function checkSrc(value, base) {
  if (!value) return { error: 'There is no address to load.' };
  if (/[\u0000-\u001f\u007f\s]/.test(value)) return { error: 'The address has spaces or control characters in it.' };
  let url;
  try {
    url = new URL(value, base);
  } catch {
    return { error: 'The address is not valid.' };
  }
  const relative = !/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(value) && !value.startsWith('//');
  if (relative) {
    // It is on the site of the page; the page can be served by http while testing.
    if (url.protocol !== 'https:' && url.protocol !== 'http:') return { error: 'The address is not valid.' };
    return { url: url.href };
  }
  if (url.protocol !== 'https:') return { error: 'Only https:// addresses can be loaded.' };
  if (url.username || url.password) return { error: 'An address with a user name or a password is not accepted.' };
  return { url: url.href };
}

/** The step (from 1) that belongs to a time, clamped to the replay. */
export function stepAt(elapsedMs, fps, steps) {
  const step = Math.floor((Math.max(0, elapsedMs) / 1000) * fps) + 1;
  return Math.min(Math.max(step, 1), steps);
}

/** The time at which a step starts, in milliseconds. */
export function startOf(step, fps) {
  return ((step - 1) / fps) * 1000;
}

/** m:ss */
export function formatTime(seconds) {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

/**
 * A clock that can be paused and moved. Its time stands still while paused;
 * a tab that was in the background does not make it jump back.
 */
export class Clock {
  constructor(now) {
    this.now = now;
    this.offset = 0; // elapsed time when not running
    this.since = null; // the time it started running, or null
  }

  get running() {
    return this.since !== null;
  }

  elapsed() {
    return this.since === null ? this.offset : this.offset + (this.now() - this.since);
  }

  play() {
    if (this.since === null) this.since = this.now();
  }

  pause() {
    if (this.since !== null) {
      this.offset = this.elapsed();
      this.since = null;
    }
  }

  seek(ms) {
    this.offset = Math.max(0, ms);
    if (this.since !== null) this.since = this.now();
  }
}

/**
 * Reads a response up to a limit. Returns a Uint8Array, or throws an Error
 * with code 'too-large'.
 */
export async function readLimited(response, max = MAX_FILE_BYTES, onProgress = () => {}) {
  const length = Number(response.headers.get('content-length'));
  if (Number.isFinite(length) && length > max) throw Object.assign(new Error('too large'), { code: 'too-large' });
  if (!response.body) {
    const buf = new Uint8Array(await response.arrayBuffer());
    if (buf.length > max) throw Object.assign(new Error('too large'), { code: 'too-large' });
    return buf;
  }
  const reader = response.body.getReader();
  const chunks = [];
  let total = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    total += value.length;
    if (total > max) {
      await reader.cancel();
      throw Object.assign(new Error('too large'), { code: 'too-large' });
    }
    chunks.push(value);
    onProgress(total, Number.isFinite(length) && length > 0 ? length : 0);
  }
  const out = new Uint8Array(total);
  let at = 0;
  for (const c of chunks) {
    out.set(c, at);
    at += c.length;
  }
  return out;
}

// ---- the switches of the panel ---------------------------------------------
//
// What can be switched depends on the style, and the program says so: each
// switch is {group, id, label, default}. A group is a list in the address, such
// as scenery=trees,traffic.

/** The ids that are on in a group, for the text of the address ('' is the default). */
export function enabledIn(switches, group, text) {
  const ours = switches.filter((s) => s.group === group);
  const names = String(text || '').toLowerCase().split(',').map((n) => n.trim()).filter(Boolean);
  if (names.length === 0) return new Set(ours.filter((s) => s.default).map((s) => s.id));
  if (names.includes('all')) return new Set(ours.map((s) => s.id));
  return new Set(ours.filter((s) => names.includes(s.id)).map((s) => s.id));
}

/** The text of a group for the program: 'all', 'none', or the ids in order. */
export function listOf(switches, group, enabled) {
  const ours = switches.filter((s) => s.group === group);
  const on = ours.filter((s) => enabled.has(s.id));
  if (on.length === 0) return 'none';
  if (on.length === ours.length) return 'all';
  return on.map((s) => s.id).join(',');
}

/** The text of a group for the address: '' when it is the default. */
export function addressOf(switches, group, enabled) {
  const ours = switches.filter((s) => s.group === group);
  const same = ours.every((s) => enabled.has(s.id) === s.default);
  return same ? '' : listOf(switches, group, enabled);
}
