// The web player: loads a history file, asks the program (compiled to
// WebAssembly) for the picture of each step, and paints it.
//
// Nothing from the file is ever put into the page as HTML: names and messages
// are set as text, and the picture is painted on the canvas.

import { Painter, chooseGrid, MIN_COLS, MIN_ROWS } from './painter.js';
import { Stats, mayCount, request } from './stats.js';
import {
  parseParams, checkSrc, stepAt, startOf, formatTime, Clock, readLimited, MAX_FILE_BYTES,
  enabledIn, listOf, addressOf, describePacing, keepPlace,
} from './logic.js';

const $ = (id) => document.getElementById(id);
const els = {
  stage: $('stage'), canvas: $('canvas'), message: $('message'), title: $('message-title'),
  text: $('message-text'), progress: $('progress'), actions: $('message-actions'),
  openButton: $('open-button'), summary: $('summary'), play: $('play'), restart: $('restart'),
  seek: $('seek'), time: $('time'), fullscreen: $('fullscreen'), openSmall: $('open-small'),
  file: $('file'), version: $('version'), optionsButton: $('options-button'), options: $('options'),
  pacingDescription: $('pacing-description'),
  notice: $('notice'), noticeText: $('notice-text'), noticeClose: $('notice-close'),
};

const params = parseParams(location.search);
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)').matches;
if (params.embed) document.body.classList.add('embed');
if (params.embed && params.options) document.body.classList.add('with-options');
if (params.embed && params.controls) document.body.classList.add('with-controls');

const state = {
  loaded: false,
  info: null,
  steps: 0,
  fps: params.fps,
  shown: 0, // the step on the canvas
  buffers: null,
  grid: null,
  ended: false,
  highlight: '', // the author highlighted, when the program could use the name
};

const clock = new Clock(() => performance.now());

// A count of how the player is used (see stats.js for what it holds and what it never does).
// The key can only write counts to one property; it cannot read anything.
const STATS = { id: 'G-FEFPY9DSF8', key: 'TewH3KJcSrWdG2aHf2H_ZA', site: 'ctaverna.github.io' };
const counting = mayCount({
  ...STATS,
  hostname: location.hostname,
  doNotTrack: navigator.doNotTrack,
  gpc: navigator.globalPrivacyControl === true,
});
const stats = new Stats({
  random: () => (crypto.randomUUID ? crypto.randomUUID() : String(Math.random()).slice(2)),
  send: (visit, name, params) => {
    if (!counting) return;
    const { url, init } = request(STATS, visit, name, params);
    fetch(url, init).catch(() => {});
  },
});
let styleOnShowNow = '';
document.addEventListener('visibilitychange', () => {
  if (document.visibilityState === 'hidden') stats.end(styleOnShowNow);
});
addEventListener('pagehide', () => stats.end(styleOnShowNow));
const painter = new Painter(els.canvas, { devicePixelRatio: window.devicePixelRatio || 1 });
let wasmReady = null;

// ---- messages ----------------------------------------------------------------

function showMessage(title, text, { error = false, progress = false, actions = false } = {}) {
  els.title.textContent = title;
  els.text.textContent = text;
  els.message.classList.toggle('error', error);
  els.progress.hidden = !progress;
  if (progress) els.progress.removeAttribute('value');
  els.actions.hidden = !actions;
  els.message.hidden = false;
}

function hideMessage() {
  els.message.hidden = true;
}

// What was left out of the replay, and why: each message is a line of text.
// Patterns and names are the visitor's, so they are only ever set as text.
function showNotices(list) {
  els.noticeText.replaceChildren(...list.map((text) => {
    const line = document.createElement('p');
    line.textContent = text;
    return line;
  }));
  els.notice.hidden = list.length === 0;
}

els.noticeClose.addEventListener('click', () => showNotices([]));

function showError(text) {
  state.loaded = false;
  clock.pause();
  showMessage('This history could not be played', text, { error: true, actions: true });
  updateControls();
}

// ---- the program -------------------------------------------------------------

function loadWasm() {
  if (wasmReady) return wasmReady;
  wasmReady = (async () => {
    if (typeof Go === 'undefined') throw new Error('wasm_exec.js is missing');
    const go = new Go();
    let result;
    try {
      result = await WebAssembly.instantiateStreaming(fetch('repolapse.wasm'), go.importObject);
    } catch {
      // A server that does not say application/wasm: read the bytes instead.
      const response = await fetch('repolapse.wasm');
      if (!response.ok) throw new Error(`repolapse.wasm: ${response.status}`);
      result = await WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
    }
    go.run(result.instance); // runs until the page closes
    els.version.textContent = repolapse.version || 'dev';
  })();
  return wasmReady;
}

// ---- loading a history -------------------------------------------------------

async function fetchSource(url) {
  let response;
  try {
    response = await fetch(url, { credentials: 'omit', referrerPolicy: 'no-referrer', redirect: 'follow' });
  } catch {
    throw new Error('The file could not be fetched. The address may be wrong, the site may be down, or it may not allow other pages to read it.');
  }
  if (!response.ok) {
    throw new Error(`The site answered ${response.status}${response.statusText ? ' ' + response.statusText : ''} for this address.`);
  }
  try {
    return await readLimited(response, MAX_FILE_BYTES, (done, total) => {
      if (total) {
        els.progress.max = total;
        els.progress.value = done;
      }
    });
  } catch (e) {
    if (e.code === 'too-large') throw new Error('The file is larger than 64 MB.');
    throw new Error('The file could not be read to the end.');
  }
}

async function openBytes(bytes, label) {
  showNotices([]);
  showMessage('Reading the history…', label, { progress: true });
  await new Promise((r) => setTimeout(r, 0)); // let the message show before the work
  try {
    await loadWasm();
  } catch (e) {
    showError(`The player could not start: ${e.message}`);
    return;
  }
  const info = repolapse.load(bytes, {
    duration: params.duration, pace: params.pace, hasStart: params.hasStart, fps: params.fps, style: params.style, scenery: params.scenery, hud: params.hud,
    exclude: params.exclude, only: params.only, highlight: params.highlight,
  });
  if (info.error) {
    showError(describeProgramError(info.error));
    return;
  }
  start(info, [...params.warnings, ...info.notices]);
}

function describeProgramError(message) {
  if (/larger than the limit/.test(message)) return 'The file is larger than the limit (64 MB once unpacked).';
  if (/not a repolapse history file/.test(message)) return 'This is not a repolapse history file.';
  if (/version \d+ is not supported/.test(message)) return `This file was made by a newer version of repolapse (${message.replace(/^.*?: /, '')}).`;
  return `The file is not a history file that can be read (${message.replace(/^history file: /, '')}).`;
}

async function openUrl(address) {
  const checked = checkSrc(address, location.href);
  if (checked.error) {
    showError(checked.error);
    return;
  }
  showMessage('Loading the history…', checked.url, { progress: true });
  try {
    const bytes = await fetchSource(checked.url);
    await openBytes(bytes, 'Preparing the city');
  } catch (e) {
    showError(e.message);
  }
}

async function openFile(file) {
  if (file.size > MAX_FILE_BYTES) {
    showError('The file is larger than 64 MB.');
    return;
  }
  showMessage('Loading the history…', file.name, { progress: true });
  try {
    await openBytes(new Uint8Array(await file.arrayBuffer()), file.name);
  } catch {
    showError('The file could not be read.');
  }
}

// ---- starting and playing ----------------------------------------------------

function start(info, notices = []) {
  state.loaded = true;
  state.highlight = info.highlight || '';
  state.info = info;
  state.steps = info.steps;
  state.fps = info.fps;
  state.shown = 0;
  state.ended = false;
  showPacing();
  document.title = `${info.name} · repolapse`;
  els.seek.max = String(info.steps);
  els.seek.value = '1';
  els.summary.textContent = '';
  hideMessage();
  showNotices(notices);
  styleOnShowNow = info.style || 'skyline';
  stats.started({ style: styleOnShowNow, embed: params.embed ? 1 : 0, from_link: params.src ? 1 : 0 });
  buildOptions(info.style);
  resize(true);

  const from = Math.min(params.t * 1000, startOf(info.steps, info.fps));
  clock.pause();
  clock.seek(from);
  if (reducedMotion) {
    // No motion unless asked for: show the end, with the summary.
    clock.seek(startOf(info.steps, info.fps));
    render(info.steps);
    finish(false);
  } else {
    clock.play();
  }
  updateControls();
  wake();
}

// The loop of pictures runs only while the replay plays: a replay that is paused or at its end costs nothing. What
// starts the clock starts the loop again.
let ticking = false;
let inView = true;

function wake() {
  if (ticking) return;
  ticking = true;
  stats.tick(performance.now(), false); // the time that the loop was not running is not time of play
  requestAnimationFrame(tick);
}

// A player that is not seen (scrolled out of the page that holds it) goes on with its time, and draws again when seen.
new IntersectionObserver((entries) => {
  inView = entries[entries.length - 1].isIntersecting;
  if (inView) wake();
}).observe(els.stage);

function tick() {
  ticking = false;
  if (!state.loaded) return;
  stats.tick(performance.now(), clock.running);
  const step = stepAt(clock.elapsed(), state.fps, state.steps);
  if (step !== state.shown && inView) render(step);
  if (clock.running && step >= state.steps) {
    if (params.loop) {
      clock.seek(0);
    } else {
      clock.pause();
      clock.seek(startOf(state.steps, state.fps));
      finish(true);
    }
  }
  updateControls();
  if (clock.running) {
    ticking = true;
    requestAnimationFrame(tick);
  }
}

function render(step) {
  const b = state.buffers;
  const result = repolapse.render(step, b.runes, b.fg, b.bg);
  if (result.error) {
    showError(`The picture could not be drawn: ${result.error}`);
    return;
  }
  painter.paint(b.runes, b.fg, b.bg);
  state.shown = step;
  state.ended = step >= state.steps;
}

function finish(notify) {
  if (notify) stats.reachedEnd();
  els.summary.textContent = repolapse.summary();
  if (notify && window.parent !== window) {
    window.parent.postMessage({ type: 'repolapse-ended', name: state.info.name }, '*');
  }
}

// ---- size --------------------------------------------------------------------

let ratio = null;

function resize(force = false) {
  if (!state.loaded && !force) return;
  if (ratio === null) ratio = painter.measureWidthRatio();
  const rect = els.stage.getBoundingClientRect();
  const g = chooseGrid(rect.width, rect.height, ratio, params.font || undefined);
  if (!force && painter.cols === g.cols && painter.rows === g.rows && painter.fontSize === g.fontSize) return;
  painter.fontSize = g.fontSize;
  painter.setGrid(g.cols, g.rows, g.fontSize);
  els.canvas.style.width = `${painter.cssWidth}px`;
  els.canvas.style.height = `${painter.cssHeight}px`;
  const set = repolapse.setSize(g.cols, g.rows);
  if (set.error) {
    showError(set.error);
    return;
  }
  state.buffers = {
    runes: new Uint8Array(4 * g.cols * g.rows),
    fg: new Uint8Array(3 * g.cols * g.rows),
    bg: new Uint8Array(3 * g.cols * g.rows),
  };
  els.canvas.setAttribute('aria-label',
    `A city that grows as the history of ${state.info.name} is replayed: ${state.info.commits} commits, ${state.info.authors} authors.`);
  if (g.tooSmall) {
    // Smaller than the picture was drawn for: it still plays, with less room.
    els.canvas.setAttribute('data-small', `${MIN_COLS}x${MIN_ROWS}`);
  } else {
    els.canvas.removeAttribute('data-small');
  }
  if (state.shown > 0) {
    const step = state.shown;
    state.shown = 0;
    render(step);
  }
}

new ResizeObserver(() => resize()).observe(els.stage);

// ---- controls ----------------------------------------------------------------

function updateControls() {
  const loaded = state.loaded;
  els.play.disabled = !loaded;
  els.restart.disabled = !loaded;
  els.seek.disabled = !loaded;
  if (!loaded) return;
  const playing = clock.running;
  const label = playing ? 'Pause' : state.ended ? 'Play again' : 'Play';
  // Only when it changes. Both symbols are in the page and the style shows one: replacing the symbol on every frame
  // would swallow a click that starts on it, as the button under the pointer would be another one by the time the
  // mouse is let go.
  const symbol = String(playing);
  if (els.play.dataset.playing !== symbol) els.play.dataset.playing = symbol;
  if (els.play.getAttribute('aria-label') !== label) {
    els.play.setAttribute('aria-label', label);
    els.play.title = label;
  }
  if (document.activeElement !== els.seek) els.seek.value = String(state.shown || 1);
  const at = formatTime(startOf(state.shown || 1, state.fps) / 1000);
  const total = formatTime(startOf(state.steps, state.fps) / 1000);
  if (els.time.textContent !== `${at} / ${total}`) {
    els.seek.setAttribute('aria-valuetext', `${at} of ${total}`);
    els.time.textContent = `${at} / ${total}`;
  }
}

function togglePlay() {
  if (!state.loaded) return;
  if (clock.running) {
    clock.pause();
  } else {
    if (state.ended) {
      els.summary.textContent = '';
      clock.seek(0);
    }
    clock.play();
    wake();
  }
  updateControls();
}

function seekTo(step) {
  if (!state.loaded) return;
  const s = Math.min(Math.max(step, 1), state.steps);
  stats.moved();
  clock.seek(startOf(s, state.fps));
  render(s);
  if (s < state.steps) els.summary.textContent = '';
  updateControls();
}

els.play.addEventListener('click', togglePlay);
els.restart.addEventListener('click', () => {
  seekTo(1);
});
els.seek.addEventListener('input', () => seekTo(Number(els.seek.value)));
els.fullscreen.addEventListener('click', () => {
  if (document.fullscreenElement) document.exitFullscreen();
  else {
    document.documentElement.requestFullscreen?.();
    stats.fullscreen();
  }
});
els.canvas.addEventListener('click', togglePlay);

document.addEventListener('keydown', (e) => {
  if (e.ctrlKey || e.metaKey || e.altKey) return;
  if (!els.options.hidden && (els.options.contains(e.target) || e.key === 'Escape')) {
    // The panel has its own keys: Tab and Space as usual, Escape to close.
    if (e.key === 'Escape') {
      closeOptions();
      els.optionsButton.focus();
    }
    return;
  }
  const onRange = e.target === els.seek;
  const onButton = e.target instanceof HTMLButtonElement;
  switch (e.key) {
    case ' ':
      if (onButton) return; // the button does its own
      e.preventDefault();
      togglePlay();
      break;
    case 'ArrowLeft':
      if (onRange) return;
      e.preventDefault();
      seekTo(state.shown - state.fps);
      break;
    case 'ArrowRight':
      if (onRange) return;
      e.preventDefault();
      seekTo(state.shown + state.fps);
      break;
    case 'Home':
      if (onRange) return;
      e.preventDefault();
      seekTo(1);
      break;
    case 'f':
    case 'F':
      els.fullscreen.click();
      break;
    default:
  }
});

// ---- what to show ------------------------------------------------------------
//
// The panel is made from what the program says can be switched for the style
// on show, so another style gets its own panel. Each change is applied at once,
// keeps the replay where it is, and is written in the address, so that the
// link can be shared. In a frame (embed) it is offered only when the address
// asks for it (options=1); the address of a frame is not the one people see,
// so each change is also told to the page that holds the frame.

const choices = {}; // group -> Set of the ids that are on
let switches = [];
let styleOnShow = '';

// The panel starts with the style; its other switches are the ones of the
// style on show, so choosing a style builds the rest of the panel again.
function buildOptions(style, keepOpen = false) {
  const wasOpen = keepOpen && !els.options.hidden;
  closeOptions();
  els.options.replaceChildren();
  pacingLine = null;
  els.optionsButton.disabled = true;
  styleOnShow = style;
  if (params.embed && !params.options) return;
  const list = repolapse.switches(style);
  if (!Array.isArray(list)) return;
  switches = list;
  for (const group of Object.keys(choices)) delete choices[group];

  // The order stays the same for every style: the panels, which all the
  // styles share, then the style, then its own scenery at the bottom.
  const titles = { scenery: 'Scenery', hud: 'Panels' };
  const section = (group) => {
    choices[group] = enabledIn(switches, group, params[group]);
    els.options.append(heading(titles[group] || group));
    const grid = document.createElement('div');
    grid.className = `switches ${group}`;
    for (const sw of switches.filter((s) => s.group === group)) {
      const label = document.createElement('label');
      const box = document.createElement('input');
      box.type = 'checkbox';
      box.checked = choices[group].has(sw.id);
      box.addEventListener('change', () => {
        if (box.checked) choices[group].add(sw.id);
        else choices[group].delete(sw.id);
        applyOptions();
      });
      const text = document.createElement('span');
      text.textContent = sw.label;
      label.append(box, text);
      grid.append(label);
    }
    els.options.append(grid);
  };
  const groups = [...new Set(switches.map((s) => s.group))];
  if (groups.includes('hud')) section('hud');

  pacingSection();

  const styles = typeof repolapse.styles === 'function' ? repolapse.styles() : [];
  if (Array.isArray(styles) && styles.length > 1) {
    els.options.append(heading('Style'));
    const row = document.createElement('div');
    row.className = 'styles';
    row.setAttribute('role', 'radiogroup');
    row.setAttribute('aria-label', 'Style');
    for (const name of styles) {
      const label = document.createElement('label');
      const radio = document.createElement('input');
      radio.type = 'radio';
      radio.name = 'style';
      radio.value = name;
      radio.checked = name === style;
      radio.addEventListener('change', () => {
        if (radio.checked) changeStyle(name, styles[0]);
      });
      const text = document.createElement('span');
      text.textContent = name;
      label.append(radio, text);
      row.append(label);
    }
    els.options.append(row);
  }

  for (const group of groups) {
    if (group !== 'hud') section(group);
  }
  els.optionsButton.disabled = false;
  if (wasOpen) {
    els.options.hidden = false;
    els.optionsButton.setAttribute('aria-expanded', 'true');
    els.options.querySelector('input[name="style"]:checked')?.focus();
  }
}

// ---- pace and length ---------------------------------------------------------
//
// What the program resolved, for the tooltip and the screen reader text on the
// time in the bar, and for the line of the panel. It is all set as text.

const PACE_CHOICES = [['commits', 'By commit'], ['time', 'By date'], ['auto', 'Automatic']];
const LENGTH_CHOICES = [15, 30, 60, 120, 300];
let pacingLine = null;

function showPacing() {
  const { line, description } = describePacing(state.info);
  els.time.title = description;
  els.pacingDescription.textContent = description;
  if (pacingLine) pacingLine.textContent = line;
}

// What was asked for, as the program takes it: 'auto', or the pace and the
// number of seconds that were resolved.
function askedPace() {
  return state.info.autoPace ? 'auto' : state.info.pace;
}

function askedLength() {
  return state.info.autoDuration ? 'auto' : state.info.seconds;
}

function pacingSection() {
  els.options.append(heading('Pace and length'));
  const row = document.createElement('div');
  row.className = 'pace';

  const paces = document.createElement('div');
  paces.className = 'paces';
  paces.setAttribute('role', 'radiogroup');
  paces.setAttribute('aria-label', 'Pace');
  for (const [value, label] of PACE_CHOICES) {
    const item = document.createElement('label');
    const radio = document.createElement('input');
    radio.type = 'radio';
    radio.name = 'pace';
    radio.value = value;
    radio.checked = value === askedPace();
    radio.addEventListener('change', () => {
      if (radio.checked) changePacing(value, askedLength(), 'pace');
    });
    const text = document.createElement('span');
    text.textContent = label;
    item.append(radio, text);
    paces.append(item);
  }

  // Not a label element: the choice is a list, named by the text beside it.
  const length = document.createElement('div');
  length.className = 'length';
  const lengthText = document.createElement('span');
  lengthText.id = 'length-text';
  lengthText.textContent = 'Length';
  const select = document.createElement('select');
  select.name = 'length';
  select.setAttribute('aria-labelledby', 'length-text');
  const current = askedLength();
  const choices = [['auto', 'Automatic'], ...LENGTH_CHOICES.map((n) => [String(n), `${n} seconds`])];
  // The number of the link, when it is not one of the list.
  if (current !== 'auto' && !LENGTH_CHOICES.includes(current)) choices.push([String(current), `${current} seconds`]);
  for (const [value, label] of choices) {
    const option = document.createElement('option');
    option.value = value;
    option.textContent = label;
    option.selected = value === String(current);
    select.append(option);
  }
  select.addEventListener('change', () => {
    changePacing(askedPace(), select.value === 'auto' ? 'auto' : Number(select.value), 'duration');
  });
  length.append(lengthText, select);

  pacingLine = document.createElement('p');
  pacingLine.className = 'pacing-line';
  pacingLine.textContent = describePacing(state.info).line;
  row.append(paces, length);
  els.options.append(row, pacingLine);
}

// Applies a choice at once, without reading the file again, and keeps the
// place in the replay as a share of its length. `chosen` is what the visitor
// touched: it is written in the address, also when it is the default.
function changePacing(pace, duration, chosen) {
  stats.changed();
  const result = repolapse.setPacing({ pace, duration });
  if (result.error) {
    showNotices([`The pace and length could not be changed: ${result.error}`]);
    buildOptions(state.info.style, true);
    return;
  }
  const oldFrames = state.info.frames;
  const at = Math.min(Math.max(state.shown, 1), state.steps);
  state.info = { ...state.info, ...result };
  state.steps = result.steps;
  els.seek.max = String(result.steps);
  const step = keepPlace(at, oldFrames, result.frames, result.steps);
  state.shown = 0;
  clock.seek(startOf(step, state.fps));
  render(step);
  if (step < state.steps) els.summary.textContent = '';
  else if (!clock.running) finish(false);
  showPacing();

  if (chosen === 'pace') params.pace = pace;
  else params.duration = duration;
  const url = new URL(location.href);
  url.searchParams.set(chosen, String(chosen === 'pace' ? pace : duration));
  history.replaceState(null, '', url);
  if (params.embed && window.parent !== window) {
    window.parent.postMessage(optionsMessage(), '*');
  }
  updateControls();
}

// What the host page is told when a choice changes (repolapse-options).
function optionsMessage() {
  const message = { type: 'repolapse-options' };
  for (const group of Object.keys(choices)) message[group] = params[group];
  message.style = params.style;
  message.pace = params.pace || '';
  message.duration = params.duration === null ? '' : String(params.duration);
  return message;
}

function heading(text) {
  const h = document.createElement('h2');
  h.textContent = text;
  return h;
}

// Another style: its own scenery, all on, and the same panels.
function changeStyle(style, defaultStyle) {
  params.style = style === defaultStyle ? '' : style;
  styleOnShowNow = style;
  params.scenery = '';
  buildOptions(style, true);
  applyOptions();
}

function applyOptions() {
  stats.changed();
  const lists = { style: styleOnShow, highlight: state.highlight };
  for (const group of Object.keys(choices)) lists[group] = listOf(switches, group, choices[group]);
  const result = repolapse.configure(lists);
  if (result.error) {
    showError(result.error);
    return;
  }
  if (result.notice) {
    // The name is not an author of the history on show: the highlight is off.
    state.highlight = '';
    showNotices([result.notice]);
  }
  state.steps = result.steps;
  els.seek.max = String(result.steps);
  const step = Math.min(Math.max(state.shown, 1), result.steps);
  state.shown = 0;
  render(step);
  // The address says what differs from the default, and nothing else.
  const url = new URL(location.href);
  if (params.style) url.searchParams.set('style', params.style);
  else url.searchParams.delete('style');
  for (const group of Object.keys(choices)) {
    const text = addressOf(switches, group, choices[group]);
    params[group] = text;
    if (text) url.searchParams.set(group, text);
    else url.searchParams.delete(group);
  }
  history.replaceState(null, '', url);
  if (params.embed && window.parent !== window) {
    window.parent.postMessage(optionsMessage(), '*');
  }
  updateControls();
}

function closeOptions() {
  els.options.hidden = true;
  els.optionsButton.setAttribute('aria-expanded', 'false');
}

els.optionsButton.addEventListener('click', () => {
  const open = els.options.hidden;
  els.options.hidden = !open;
  els.optionsButton.setAttribute('aria-expanded', String(open));
  if (open) els.options.querySelector('input')?.focus();
});
document.addEventListener('click', (e) => {
  if (!els.options.hidden && !els.options.contains(e.target) && !els.optionsButton.contains(e.target)) closeOptions();
});

// ---- opening a file ----------------------------------------------------------

function chooseFile() {
  els.file.click();
}
els.openButton.addEventListener('click', chooseFile);
els.openSmall.addEventListener('click', chooseFile);
els.file.addEventListener('change', () => {
  const file = els.file.files[0];
  els.file.value = '';
  if (file) openFile(file);
});

for (const type of ['dragenter', 'dragover']) {
  document.addEventListener(type, (e) => {
    e.preventDefault();
    els.message.classList.add('dragging');
  });
}
document.addEventListener('dragleave', (e) => {
  if (e.target === document.documentElement || e.target === document.body) els.message.classList.remove('dragging');
});
document.addEventListener('drop', (e) => {
  e.preventDefault();
  els.message.classList.remove('dragging');
  const file = e.dataTransfer?.files?.[0];
  if (file) openFile(file);
});

// ---- go ----------------------------------------------------------------------

updateControls();
if (params.src) {
  openUrl(params.src);
} else {
  showMessage('repolapse', 'Choose a history file made with “repolapse export”, or drop one on this page. Nothing is uploaded: the file is read in your browser.', { actions: true });
}
// The program is fetched while the visitor reads.
loadWasm().catch(() => {});
