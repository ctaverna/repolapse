// The settings of the page: what the panel chooses, what the address says and what the page was made with.
//
// A setting is one of: the view, the length, the speed, the highlighted author, and the parts that are drawn. The
// address is read here, each value on its own: a value of any other kind is ignored, and the default of the
// page, which is what the page was made with, is used. This file does not touch the document, so that Node tests it.

'use strict';

const SPEED_CHOICES = [0.5, 1, 2, 4];
const LENGTH_CHOICES = [30, 60, 120, 300]; // besides automatic, and the length the page was made with
const MIN_SECONDS = 10;
const MAX_SECONDS = 600;
// The names of the parts that can be turned off, as --hud and --scenery name them. The panels, then the scenery.
const PANEL_NAMES = ['header', 'names', 'words', 'legend', 'ticker', 'map'];
const SCENERY_NAMES = ['lights', 'particles'];
const PART_NAMES = [...PANEL_NAMES, ...SCENERY_NAMES];
const VIEW_NAMES = ['authors', 'sediments'];
// An address longer than this, or a value longer than the other, is not read.
const MAX_ADDRESS_LENGTH = 2000;
const MAX_VALUE_LENGTH = 200;

// The settings that the page was made with: the view it opens with, its length, the author of --highlight and
// the parts that --hud and --scenery left on.
function defaultsOf(data, view) {
  return {
    view: VIEW_NAMES.includes(view) ? view : 'authors',
    seconds: data.seconds,
    speed: 1,
    highlight: data.highlight,
    hidden: PART_NAMES.filter((name) => data.hidden.includes(name)),
  };
}

// The authors that can be chosen to highlight: those with a shaft of their own, the ones with the most commits
// first, and the author of --highlight. A choice is the number of the person and the name.
function authorChoices(data) {
  const people = new Set();
  for (const lane of data.authors.lanes) for (const span of lane.spans) if (span[2] >= 0) people.add(span[2]);
  if (data.highlight >= 0) people.add(data.highlight);
  // The people are in the order of their commits already.
  return [...people].sort((a, b) => a - b).map((person) => ({ person, name: data.people[person] }));
}

// A number in the text of an address: digits, and at most three decimals.
const NUMBER = /^\d{1,4}(\.\d{1,3})?$/;
// The second to start at (t) keeps the limits it had before the panel: nine digits and six decimals.
const START = /^\d{1,9}(\.\d{1,6})?$/;

// The names of a list such as "header,names", "all" or "none", as the parts that are on, or null when a
// name is not one of the names.
function readList(text, names) {
  const on = new Set();
  for (const raw of text.split(',')) {
    const name = raw.trim().toLowerCase();
    if (name === 'all') names.forEach((n) => on.add(n));
    else if (name === '' || name === 'none') continue;
    else if (names.includes(name)) on.add(name);
    else return null;
  }
  return on;
}

// Reads the address (what follows the #). Gives the settings, with the defaults for what the address does not say, or
// says in another way than it should, and t, the second of the show to start at, or null.
function readSettings(hash, defaults, data) {
  const settings = { ...defaults, hidden: [...defaults.hidden] };
  const result = { settings, t: null };
  if (typeof hash !== 'string' || hash.length > MAX_ADDRESS_LENGTH) return result;
  const params = new URLSearchParams(hash);
  // The first of a key that is repeated; a value that is too long is not read.
  const value = (key) => {
    const v = params.get(key);
    return v !== null && v.length <= MAX_VALUE_LENGTH ? v : null;
  };

  const view = value('style');
  if (VIEW_NAMES.includes(view)) settings.view = view;

  const duration = value('duration');
  if (duration !== null) {
    if (duration.toLowerCase() === 'auto') settings.seconds = data.autoSeconds;
    else if (NUMBER.test(duration) && Number(duration) >= MIN_SECONDS && Number(duration) <= MAX_SECONDS) settings.seconds = Number(duration);
  }

  const speed = value('speed');
  if (speed !== null && NUMBER.test(speed) && SPEED_CHOICES.includes(Number(speed))) settings.speed = Number(speed);

  const highlight = value('highlight');
  if (highlight !== null) {
    if (highlight === '') settings.highlight = -1;
    else {
      const wanted = highlight.trim().toLowerCase();
      const found = authorChoices(data).find((a) => a.name.trim().toLowerCase() === wanted);
      if (found) settings.highlight = found.person;
    }
  }

  // A list says what is on; what is not in it is off.
  const hud = value('hud');
  const panels = hud === null ? null : readList(hud, PANEL_NAMES);
  const scenery = value('scenery');
  const parts = scenery === null ? null : readList(scenery, SCENERY_NAMES);
  settings.hidden = PART_NAMES.filter((name) => {
    const list = PANEL_NAMES.includes(name) ? panels : parts;
    return list ? !list.has(name) : defaults.hidden.includes(name);
  });

  const t = value('t');
  if (t !== null && START.test(t)) result.t = Number(t);
  return result;
}

// The text of a list of the parts that are on: all, none, or the names.
function writeList(names, hidden) {
  const on = names.filter((name) => !hidden.includes(name));
  return on.length === names.length ? 'all' : on.length === 0 ? 'none' : on.join(',');
}

// The address for the settings: only what differs from the defaults (R5.2). Never the place, which is not a setting.
function writeSettings(settings, defaults, data) {
  const out = [];
  const add = (key, text) => out.push(key + '=' + encodeURIComponent(text).replace(/%2C/g, ','));
  if (settings.view !== defaults.view) add('style', settings.view);
  if (settings.seconds !== defaults.seconds) add('duration', settings.seconds === data.autoSeconds ? 'auto' : String(settings.seconds));
  if (settings.speed !== defaults.speed) add('speed', String(settings.speed));
  if (settings.highlight !== defaults.highlight) add('highlight', settings.highlight < 0 ? '' : data.people[settings.highlight]);
  const same = (names) => names.every((n) => settings.hidden.includes(n) === defaults.hidden.includes(n));
  if (!same(PANEL_NAMES)) add('hud', writeList(PANEL_NAMES, settings.hidden));
  if (!same(SCENERY_NAMES)) add('scenery', writeList(SCENERY_NAMES, settings.hidden));
  return out.join('&');
}

function sameSettings(a, b) {
  return a.view === b.view && a.seconds === b.seconds && a.speed === b.speed && a.highlight === b.highlight &&
    a.hidden.length === b.hidden.length && a.hidden.every((n) => b.hidden.includes(n));
}

// What a host page is told when the settings change (repolapse-options), as the web player tells it: the choices as
// the address words them, and the address itself (hash), so that the host can build its own link without reading the
// page. highlight is the name of the author, or empty.
function optionsMessage(settings, defaults, data) {
  return {
    type: 'repolapse-options',
    style: settings.view,
    duration: settings.seconds,
    speed: settings.speed,
    highlight: settings.highlight < 0 ? '' : data.people[settings.highlight],
    hud: writeList(PANEL_NAMES, settings.hidden),
    scenery: writeList(SCENERY_NAMES, settings.hidden),
    hash: writeSettings(settings, defaults, data),
  };
}

// Tells once that the show has reached its end (repolapse-ended). update is given whether the show is finished now: it
// answers true on the way from not finished to finished, and not again until the show has been not finished, or reset
// has been called (a view that was changed).
class EndNotice {
  constructor() {
    this.sent = false;
  }

  update(finished) {
    if (!finished) {
      this.sent = false;
      return false;
    }
    if (this.sent) return false;
    this.sent = true;
    return true;
  }

  reset() {
    this.sent = false;
  }
}
