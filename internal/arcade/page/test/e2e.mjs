// Tests the arcade page in a real browser (Chrome or Chromium, headless), driven over the DevTools
// protocol, as web/test/e2e.mjs does for the web player. Nothing is installed: it needs Node 22 or
// later, the Go tool (or a built program in REPOLAPSE) and a browser on the machine.
//
//   node internal/arcade/page/test/e2e.mjs [history.json.gz]
//
// It opens pages from disk, plays both views to the end, with WebGL 2 and without it, and checks that
// there is no error, no request and no script run by a hostile name. It also tries the keys, the
// address, the information box, a narrow window, reduced motion and full screen. Set CHROME to the
// browser and SHOTS to a folder for screenshots. Without a browser it says so and passes.

import { spawn, spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve, dirname } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
const root = resolve(here, '..', '..', '..', '..');
const shots = process.env.SHOTS ? resolve(process.env.SHOTS) : null;
if (shots) mkdirSync(shots, { recursive: true });

function findChrome() {
  return [
    process.env.CHROME,
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/Applications/Chromium.app/Contents/MacOS/Chromium',
    '/usr/bin/google-chrome', '/usr/bin/google-chrome-stable', '/usr/bin/chromium', '/usr/bin/chromium-browser',
    'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
  ].filter(Boolean).find((c) => existsSync(c));
}
const chrome = findChrome();
if (!chrome) {
  console.log('no Chrome or Chromium found (set CHROME): the browser tests are skipped');
  process.exit(0);
}

// ---- the pages ----------------------------------------------------------------------

const work = mkdtempSync(join(tmpdir(), 'repolapse-arcade-e2e-'));

// A history whose names are all attacks on the page: in the authors, the paths, the subjects and the name of the repository.
const attack = [
  '<img src=x onerror="window.__pwned=1">', '</script><script>window.__pwned=2</script>', '"><svg onload=window.__pwned=3>',
  "'; window.__pwned=4; '", '\u202eevil\u202c name', 'a\u0000b', '<a href="javascript:window.__pwned=5">x</a>',
];
function hostileHistory() {
  const authors = attack.slice(0, 6).concat(['plain person']);
  const paths = attack.map((a, i) => `dir${i % 3}/${a}.go`).concat(['README.md']);
  const commits = [];
  let t = 1_600_000_000;
  for (let i = 0; i < 90; i++) {
    // Work in bursts, with a pause of a year in the middle, so that there is a pause to point at.
    t += i === 45 ? 365 * 86400 : 3600 * (1 + (i % 7));
    const a = i % authors.length;
    const changes = [`A${i % paths.length}`, `M${(i * 3) % paths.length}`, i % 11 === 10 ? `D${(i * 5) % paths.length}` : `M${(i * 7) % paths.length}`];
    commits.push({ a, d: '2020-09-13', h: 12, z: 'Z', t, s: String(1000000 + i), m: attack[(i + 2) % attack.length] + ' subject', c: [...new Set(changes)].join(' ') });
  }
  return { format: 'repolapse-history', version: 1, source: { name: '</title><img src=x onerror="window.__pwned=6">' }, anonymized: false, authors, paths, initial: [], commits };
}

const program = process.env.REPOLAPSE ? [process.env.REPOLAPSE] : ['go', 'run', './cmd/repolapse'];
function makePage(history, out, ...options) {
  const r = spawnSync(program[0], [...program.slice(1), 'arcade', '--no-open', ...options, '-o', out, history], { cwd: root, encoding: 'utf8' });
  if (r.status !== 0) throw new Error(`arcade failed (${r.status}): ${r.stderr}`);
}

const hostileFile = join(work, 'hostile.json');
writeFileSync(hostileFile, JSON.stringify(hostileHistory()));
const hostilePage = join(work, 'hostile.html');
makePage(hostileFile, hostilePage);
// The page to try the controls on: the history that is given, or the hostile one.
const normalPage = join(work, 'normal.html');
makePage(process.argv[2] ? resolve(process.argv[2]) : hostileFile, normalPage);

// ---- the browser ---------------------------------------------------------------------

const profile = mkdtempSync(join(tmpdir(), 'repolapse-arcade-profile-'));
const proc = spawn(chrome, [
  '--headless=new', '--no-sandbox', '--disable-dev-shm-usage', '--disable-crash-reporter', '--use-angle=swiftshader',
  '--enable-unsafe-swiftshader', '--no-first-run', '--no-default-browser-check', '--hide-scrollbars',
  `--user-data-dir=${profile}`, '--remote-debugging-port=0', 'about:blank',
], { stdio: ['ignore', 'ignore', 'pipe'] });
let chromeErr = '';
proc.stderr.on('data', (d) => { chromeErr = (chromeErr + d).slice(-4000); });
let exited = null;
proc.on('exit', (code, signal) => { exited = `${code ?? signal}`; });

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
// Whatever ends the test, an error or Ctrl+C too, the browser is stopped and its files are removed.
process.on('exit', () => {
  try { proc.kill('SIGKILL'); } catch { /* gone already */ }
  for (const dir of [profile, work]) {
    try {
      rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
    } catch (e) {
      console.error(`could not remove ${dir}: ${e.message}`);
    }
  }
});
for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.on(signal, () => process.exit(1));

let port;
for (const end = Date.now() + 60000; ;) {
  const file = join(profile, 'DevToolsActivePort');
  if (existsSync(file)) {
    const first = readFileSync(file, 'utf8').split('\n')[0].trim();
    if (first) {
      port = Number(first);
      break;
    }
  }
  if (exited !== null || Date.now() > end) {
    throw new Error(`the browser did not start (${exited === null ? 'timeout' : 'exit ' + exited}):\n${chromeErr}`);
  }
  await sleep(100);
}

class Tab {
  constructor(ws, id) {
    this.ws = ws;
    this.targetId = id;
    this.id = 0;
    this.pending = new Map();
    this.problems = [];
    this.requests = [];
    ws.addEventListener('message', (m) => {
      const msg = JSON.parse(m.data);
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve: ok, reject } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        if (msg.error) reject(new Error(msg.error.message)); else ok(msg.result);
      } else if (msg.method) {
        this.onEvent(msg);
      }
    });
  }

  onEvent({ method, params }) {
    if (method === 'Runtime.exceptionThrown') this.problems.push(`exception: ${params.exceptionDetails.text} ${params.exceptionDetails.exception?.description ?? ''}`);
    if (method === 'Runtime.consoleAPICalled' && (params.type === 'error' || params.type === 'assert')) {
      this.problems.push(`console.${params.type}: ${params.args.map((a) => a.value ?? a.description).join(' ')}`);
    }
    if (method === 'Log.entryAdded' && params.entry.level === 'error') this.problems.push(`log: ${params.entry.text} ${params.entry.url ?? ''}`);
    if (method === 'Network.requestWillBeSent' && !params.request.url.startsWith('data:')) this.requests.push(params.request.url);
  }

  send(method, params = {}) {
    const id = ++this.id;
    return new Promise((ok, reject) => {
      this.pending.set(id, { resolve: ok, reject });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }

  async eval(expression, userGesture = false) {
    const r = await this.send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true, userGesture });
    if (r.exceptionDetails) throw new Error(`${expression}: ${r.exceptionDetails.exception?.description ?? r.exceptionDetails.text}`);
    return r.result.value;
  }

  async close() {
    this.ws.close();
    await fetch(`http://127.0.0.1:${port}/json/close/${this.targetId}`).catch(() => {});
  }

  async waitFor(expression, what, ms = 20000) {
    for (const end = Date.now() + ms; ;) {
      if (await this.eval(expression)) return;
      if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
      await sleep(50);
    }
  }

  async shot(name) {
    if (!shots) return;
    const r = await this.send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(join(shots, name + '.png'), Buffer.from(r.data, 'base64'));
  }
}

// Opens a tab on a page, with what runs before the page does: a note of every violation of the policy, and
// the loss of WebGL 2 when asked.
async function open(file, { query = '', hash = '', webgl = true, width = 1000, height = 700, reducedMotion = false } = {}) {
  const target = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((r) => { ws.onopen = r; });
  const tab = new Tab(ws, target.id);
  await Promise.all(['Runtime', 'Page', 'Network', 'Log'].map((d) => tab.send(d + '.enable')));
  await tab.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false });
  if (reducedMotion) await tab.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
  await tab.send('Page.addScriptToEvaluateOnNewDocument', {
    source: `window.__violations = [];
      document.addEventListener('securitypolicyviolation', (e) => window.__violations.push(e.violatedDirective + ' ' + e.blockedURI));
      ${webgl ? '' : "const original = HTMLCanvasElement.prototype.getContext; HTMLCanvasElement.prototype.getContext = function (kind, ...rest) { return kind === 'webgl2' || kind === 'webgl' ? null : original.call(this, kind, ...rest); };"}`,
  });
  await tab.send('Page.navigate', { url: pathToFileURL(file).href + query + hash });
  await tab.waitFor('window.arcade !== undefined', 'the page to start');
  return tab;
}

// ---- the tests ----------------------------------------------------------------------

const results = [];
async function check(name, fn) {
  const start = Date.now();
  try {
    await fn();
    results.push({ name, ok: true, ms: Date.now() - start });
  } catch (error) {
    results.push({ name, ok: false, error: error.stack ?? String(error) });
  }
}
const assert = (condition, message) => {
  if (!condition) throw new Error(message);
};

// Plays a view from the start to the end, in steps, drawing now and then.
async function playToTheEnd(tab, view) {
  return tab.eval(`(async () => {
    arcade.show(${JSON.stringify(view)});
    arcade.seek(0);
    arcade.play();
    let state = arcade.state();
    for (let i = 0; i < 100 && !state.finished; i++) {
      state = arcade.steps(i % 4 === 3 ? 200 : 100);
      if (i % 4 !== 3) continue;
      arcade.draw();
    }
    return state;
  })()`);
}

for (const webgl of [true, false]) {
  // The hostile page is played with and without WebGL 2; the other one, with it, to keep the test short.
  for (const [label, file] of webgl ? [['hostile', hostilePage], ['normal', normalPage]] : [['hostile', hostilePage]]) {
    await check(`${label} page, both views played to the end, WebGL 2 ${webgl ? 'on' : 'off'}`, async () => {
      const tab = await open(file, { webgl });
      try {
        const wanted = await tab.eval(`(() => { const c = document.createElement('canvas'); return !!c.getContext('webgl2'); })()`);
        assert(wanted === webgl || webgl === true, 'WebGL 2 was not turned off');
        for (const view of ['authors', 'sediments']) {
          const state = await playToTheEnd(tab, view);
          assert(state.finished, `the ${view} did not end: ${JSON.stringify(state).slice(0, 200)}`);
        }
        assert(tab.problems.length === 0, `errors: ${tab.problems.join(' | ')}`);
        assert(tab.requests.length === 1, `requests: ${tab.requests.join(' ')}`);
        const page = await tab.eval(`({
          violations: window.__violations, pwned: window.__pwned,
          scripts: document.scripts.length, // The icons of the bar are the only inline SVG of the page.
          frames: [...document.querySelectorAll('img,svg,iframe,object,embed,link,base,form,a')].filter((e) => !(e.localName === 'svg' && e.closest('.bar'))).length,
          handlers: [...document.querySelectorAll('*')].filter((e) => [...e.attributes].some((a) => a.name.startsWith('on'))).length,
        })`);
        assert(page.violations.length === 0, `the policy was violated: ${page.violations}`);
        assert(page.pwned === undefined, `a script ran: ${page.pwned}`);
        assert(page.scripts === 2 && page.frames === 0 && page.handlers === 0, `the page has other elements: ${JSON.stringify(page)}`);
        await tab.shot(`end-${label}-webgl-${webgl ? 'on' : 'off'}`);
      } finally {
        await tab.close();
      }
    });
  }
}

await check('the keys: space, left, right, Home, f', async () => {
  const tab = await open(normalPage);
  try {
    await tab.eval(`arcade.show('authors'); arcade.seek(0); arcade.pause(); arcade.seek(40); 1`);
    const key = async (key, code, text) => {
      await tab.send('Input.dispatchKeyEvent', { type: 'keyDown', key, code, text, windowsVirtualKeyCode: key === ' ' ? 32 : 0 });
      await tab.send('Input.dispatchKeyEvent', { type: 'keyUp', key, code });
    };
    const state = () => tab.eval('arcade.state()');
    const before = await state();
    await key(' ', 'Space', ' ');
    assert((await state()).playing === !before.playing, 'space did not play or pause');
    await key(' ', 'Space', ' ');
    assert((await state()).playing === before.playing, 'a second space did not undo the first');
    await tab.eval('arcade.pause(); 1');
    const at = (await state()).position;
    await key('ArrowRight', 'ArrowRight');
    const right = (await state()).position;
    assert(right > at, `right did not move on: ${at} -> ${right}`);
    await key('ArrowLeft', 'ArrowLeft');
    const left = (await state()).position;
    assert(Math.abs(left - at) < 1e-6, `left did not undo right: ${at} -> ${right} -> ${left}`);
    // One second of the show, whatever the view.
    for (const view of ['authors', 'sediments']) {
      await tab.eval(`arcade.show(${JSON.stringify(view)}); arcade.seek(100); 1`);
      const seconds = await tab.eval('arcade.secondsAt()');
      await key('ArrowRight', 'ArrowRight');
      const after = await tab.eval('arcade.secondsAt()');
      assert(Math.abs(after - seconds - 1) < 0.01, `${view}: right moved ${after - seconds} seconds`);
    }
    await key('Home', 'Home');
    assert((await state()).position === 0, 'Home did not go to the start');
    // Keys typed in the position slider are the slider's.
    await tab.eval(`arcade.seek(50); document.getElementById('position').focus(); 1`);
    await key(' ', 'Space', ' ');
    assert(!(await state()).playing, 'a space typed in the slider started the show');
    await tab.eval('document.activeElement.blur(); 1');
    await key('f', 'KeyF', 'f');
    await sleep(300);
    const full = await tab.eval('document.fullscreenElement ? document.fullscreenElement.id : null');
    if (full === null) console.log('note: full screen was not entered with the key f (a browser may need a real gesture)');
    else assert(full === 'app', `full screen element ${full}`);
  } finally {
    await tab.close();
  }
});

await check('the address: #style and #t, and values of another kind are ignored', async () => {
  const tab = await open(normalPage, { hash: '#style=sediments&t=12.5' });
  try {
    const s = await tab.eval('arcade.state()');
    const seconds = await tab.eval('arcade.secondsAt()');
    assert(s.view === 'sediments' && !s.playing && Math.abs(seconds - 12.5) < 0.01, `style and time: ${JSON.stringify(s)} ${seconds}`);
  } finally {
    await tab.close();
  }
  for (const hash of ['#style=skyline&t=abc', '#style=&t=-3', '#t=1e3', '#t=', '#style=Authors', '#t=0x10']) {
    const other = await open(normalPage, { hash });
    try {
      const s = await other.eval('arcade.state()');
      assert(s.view === 'authors' && s.playing && s.position < 30, `${hash} was not ignored: ${JSON.stringify(s)}`);
    } finally {
      await other.close();
    }
  }
});

await check('reduced motion starts paused', async () => {
  const tab = await open(normalPage, { reducedMotion: true });
  try {
    await sleep(500);
    const s = await tab.eval('arcade.state()');
    assert(!s.playing && s.position === 0, `playing with reduced motion: ${JSON.stringify(s)}`);
  } finally {
    await tab.close();
  }
});

// Moves the pointer over a grid of points of the stage, and gives the first information box that shows.
async function findTip(tab, wanted, coarse = false) {
  const stage = await tab.eval(`(() => { const r = document.getElementById('stage').getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height }; })()`);
  for (let fy = 0.1; fy < 0.9; fy += coarse ? 0.16 : 0.07) {
    for (let fx = 0.05; fx < 0.95; fx += coarse ? 0.1 : 0.04) {
      await tab.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: stage.x + fx * stage.w, y: stage.y + fy * stage.h });
      const tip = await tab.eval(`(() => {
        const t = document.getElementById('tip');
        if (t.hidden) return null;
        const r = t.getBoundingClientRect(), s = document.getElementById('stage').getBoundingClientRect();
        return { text: t.textContent, rows: t.children.length, markup: t.querySelectorAll('*').length - t.children.length,
          inside: r.left >= s.left - 0.5 && r.top >= s.top - 0.5 && r.right <= s.right + 0.5 && r.bottom <= s.bottom + 0.5 };
      })()`);
      if (tip && wanted.test(tip.text)) return tip;
    }
  }
  return null;
}

await check('the information box: a dig, a pause and a block, as text, inside the picture', async () => {
  const tab = await open(normalPage);
  try {
    await tab.eval(`arcade.show('authors'); arcade.seek(arcade.state().last); arcade.pause(); arcade.draw(); 1`);
    const dig = await findTip(tab, /commit/);
    assert(dig, 'no information box on a dig');
    assert(dig.inside && dig.markup === 0, `the box on a dig: ${JSON.stringify(dig)}`);
    await tab.shot('tip-dig');
    const pause = await findTip(tab, /Dig stopped/);
    if (pause) {
      assert(pause.inside && pause.markup === 0, 'the box on a pause is not text inside the picture');
      await tab.shot('tip-pause');
    } else {
      console.log('note: no pause was found to point at on this history');
    }
    await tab.eval(`arcade.show('sediments'); arcade.seek(arcade.state().last); arcade.pause(); arcade.draw(); 1`);
    await sleep(300);
    const block = await findTip(tab, /Last change|Not changed|Changed just now/);
    assert(block, 'no information box on a block');
    assert(block.inside && block.markup === 0, `the box on a block: ${JSON.stringify(block)}`);
    await tab.shot('tip-block');
  } finally {
    await tab.close();
  }
});

await check('the hostile names in the information box are text', async () => {
  const tab = await open(hostilePage);
  try {
    await tab.eval(`arcade.show('sediments'); arcade.seek(arcade.state().last); arcade.pause(); arcade.draw(); 1`);
    await sleep(300);
    const tip = await findTip(tab, /[<>]|evil/);
    assert(tip && tip.markup === 0 && tip.inside, `no box with an attack name, or it is not text: ${JSON.stringify(tip)}`);
    const pwned = await tab.eval('window.__pwned');
    assert(pwned === undefined, `a script ran: ${pwned}`);
  } finally {
    await tab.close();
  }
});

await check('a narrow window of 400 pixels, and full screen', async () => {
  const tab = await open(normalPage, { width: 400, height: 800 });
  try {
    await tab.eval(`arcade.seek(arcade.state().last / 2); arcade.pause(); arcade.draw(); 1`);
    await sleep(300);
    const fit = await tab.eval(`(() => {
      const wide = document.documentElement.scrollWidth, boxes = [...document.querySelectorAll('button, input, #stage')].filter((e) => !e.hidden && e.offsetParent !== null)
        .map((e) => e.getBoundingClientRect()).filter((r) => r.left < -0.5 || r.right > innerWidth + 0.5);
      return { wide, outside: boxes.length, stage: document.getElementById('stage').getBoundingClientRect().width };
    })()`);
    assert(fit.wide <= 400 && fit.outside === 0, `the page does not fit 400 pixels: ${JSON.stringify(fit)}`);
    await tab.shot('narrow');
    const tip = await findTip(tab, /./);
    assert(tip === null || (tip.inside && tip.markup === 0), 'the box does not stay in the picture on a narrow window');
    await tab.shot('narrow-tip');
    // Full screen: the stage keeps its ratio inside the screen.
    const entered = await tab.eval(`document.getElementById('app').requestFullscreen().then(() => true, () => false)`, true);
    if (entered) {
      await sleep(300);
      const box = await tab.eval(`(() => { const r = document.getElementById('stage').getBoundingClientRect(); return { w: r.width, h: r.height, iw: innerWidth, ih: innerHeight }; })()`);
      assert(box.w <= box.iw + 0.5 && box.h <= box.ih + 0.5 && Math.abs(box.w / box.h - 16 / 9) < 0.02, `full screen: ${JSON.stringify(box)}`);
      await tab.shot('fullscreen');
      await tab.eval('document.exitFullscreen().then(() => 1)');
    } else {
      console.log('note: full screen could not be entered in this browser');
    }
  } finally {
    await tab.close();
  }
});

// ---- the panel and the size of the picture --------------------------------------------

// Waits for two frames, so that the layout and the drawing have followed what was just done.
const frames = `new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)))`;

await check('the panel: every setting in both views, then the page again from its address', async () => {
  const tab = await open(normalPage, { reducedMotion: true });
  try {
    const key = async (key, code, text) => {
      await tab.send('Input.dispatchKeyEvent', { type: 'keyDown', key, code, text, windowsVirtualKeyCode: { ' ': 32, Escape: 27 }[key] || 0 });
      await tab.send('Input.dispatchKeyEvent', { type: 'keyUp', key, code });
    };
    const click = (selector) => tab.eval(`document.querySelector(${JSON.stringify(selector)}).click(); 1`);
    const pick = (id, value) => tab.eval(`(() => { const s = document.getElementById(${JSON.stringify(id)}); s.value = ${JSON.stringify(String(value))}; s.dispatchEvent(new Event('change', { bubbles: true })); return s.value; })()`);
    const settings = () => tab.eval('arcade.settings()');
    const defaults = await settings();
    assert(defaults.view === 'authors' && defaults.speed === 1 && defaults.highlight === -1 && defaults.hidden.length === 0, `defaults: ${JSON.stringify(defaults)}`);

    const entries = await tab.eval('history.length');

    // The panel opens with the gear and the keys of the page leave a list of it alone.
    await click('#gear');
    assert(await tab.eval(`!document.getElementById('panel').hidden && document.getElementById('gear').getAttribute('aria-expanded') === 'true'`), 'the gear did not open the panel');
    await tab.eval(`document.getElementById('length').focus(); 1`);
    const place = () => tab.eval('(() => { const s = arcade.state(); return JSON.stringify([s.playing, s.position]); })()');
    const before = await place();
    await key('Home', 'Home');
    // Space on the button that is chosen, not on the list: on Linux it opens the list, and the first Escape closes only that.
    await tab.eval(`document.querySelector('input[name=view]:checked').focus(); 1`);
    await key(' ', 'Space', ' ');
    await key('Home', 'Home');
    assert((await place()) === before, 'a key typed in the panel moved the show');
    await key('Escape', 'Escape');
    assert(await tab.eval(`document.getElementById('panel').hidden && document.activeElement.id === 'gear'`), 'Escape did not close the panel and give the focus back');
    await click('#gear');

    // Every setting, in the authors view and then in the sediments.
    const parts = ['header', 'names', 'words', 'legend', 'ticker', 'map', 'lights', 'particles'];
    const authorsChoice = await tab.eval(`document.getElementById('highlight').options[1].value`);
    await pick('length', 30);
    await click('input[name=speed][value="4"]');
    await pick('highlight', authorsChoice);
    for (const part of parts) await click(`input[data-part="${part}"]`);
    let now = await settings();
    assert(now.view === 'authors' && now.seconds === 30 && now.speed === 4 && String(now.highlight) === authorsChoice && now.hidden.length === parts.length, `authors: ${JSON.stringify(now)}`);
    assert(await tab.eval(`document.getElementById('plain').hidden === false && document.getElementById('picture').hidden`), 'the lights are off but the picture is the one with lights');
    await tab.eval(`arcade.draw(); 1`);
    await click('input[name=view][value="sediments"]');
    assert((await settings()).view === 'sediments', 'the panel did not change the view');
    assert(await tab.eval(`document.querySelector('[data-part="map"]').closest('label').hidden`), 'the map is offered in the sediments');
    await click('input[data-part="particles"]');
    await click('input[data-part="lights"]');
    await click('input[data-part="header"]');
    await click('input[name=speed][value="2"]');
    await pick('length', 120);
    await tab.eval(`arcade.draw(); 1`);
    // The buttons of the bar agree with the panel.
    await tab.waitFor(`document.getElementById('speed').textContent.includes('2') && document.querySelector('#views button[data-view=sediments]').getAttribute('aria-pressed') === 'true'`, 'the bar to agree with the panel');
    now = await settings();
    assert(now.view === 'sediments' && now.seconds === 120 && now.speed === 2 && now.hidden.join() === 'names,words,legend,ticker,map', `sediments: ${JSON.stringify(now)}`);
    const address = await tab.eval('location.hash');
    assert(address.startsWith('#') && address.includes('style=sediments') && !/(^#|&)t=/.test(address), `address: ${address}`);
    assert((await tab.eval('history.length')) === entries, 'a choice added an entry to the history');

    // The same page from the address it left.
    await tab.eval(`window.__old = true; 1`);
    await tab.send('Page.reload');
    await tab.waitFor('window.arcade !== undefined && !window.__old', 'the page to start again');
    assert(JSON.stringify(await settings()) === JSON.stringify(now), `after the reload: ${JSON.stringify(await settings())}`);
    await click('#gear');
    const shown = await tab.eval(`({
      view: document.querySelector('input[name=view]:checked').value, speed: document.querySelector('input[name=speed]:checked').value,
      length: document.getElementById('length').value, off: [...document.querySelectorAll('input[data-part]')].filter((i) => !i.checked).map((i) => i.dataset.part).join(),
    })`);
    assert(shown.view === 'sediments' && shown.speed === '2' && shown.length === '120' && shown.off === 'names,words,legend,ticker,map', `the panel after the reload: ${JSON.stringify(shown)}`);

    // The button of the defaults keeps the view on show, and the address keeps the style.
    await click('#reset');
    now = await settings();
    assert(now.view === 'sediments' && now.seconds === defaults.seconds && now.speed === 1 && now.highlight === -1 && now.hidden.length === 0, `after the reset: ${JSON.stringify(now)}`);
    assert((await tab.eval('location.hash')) === '#style=sediments', `the address after the reset: ${await tab.eval('location.hash')}`);
    assert(tab.problems.length === 0, `errors: ${tab.problems.join(' | ')}`);
    const others = tab.requests.filter((u) => !u.startsWith('file:'));
    assert(others.length === 0, `requests: ${others.join(' ')}`);
  } finally {
    await tab.close();
  }
});

await check('the picture, the bar and the text fit the window, in both views, with the panel open and closed', async () => {
  const tab = await open(normalPage, { width: 1440, height: 780, reducedMotion: true });
  try {
    const measure = () => tab.eval(`(() => {
      const box = (s) => { const r = document.querySelector(s).getBoundingClientRect(); return { top: r.top, bottom: r.bottom, left: r.left, right: r.right, w: r.width, h: r.height }; };
      const d = document.documentElement;
      const text = document.getElementById('extra').textContent ? '#extra' : '#how';
      return { stage: box('#stage'), bar: box('.bar'), text: box(text), panel: document.getElementById('panel').hidden ? null : box('#panel'),
        scrollH: d.scrollHeight, scrollW: d.scrollWidth, innerH: innerHeight, innerW: innerWidth };
    })()`);
    const widths = {};
    for (const [w, h] of [[1440, 780], [1280, 650], [1024, 600]]) {
      await tab.send('Emulation.setDeviceMetricsOverride', { width: w, height: h, deviceScaleFactor: 1, mobile: false });
      for (const view of ['authors', 'sediments']) {
        await tab.eval(`arcade.show(${JSON.stringify(view)}); ${frames}`);
        for (const open of [false, true]) {
          if ((await tab.eval(`!document.getElementById('panel').hidden`)) !== open) await tab.eval(`document.getElementById('gear').click(); ${frames}`);
          const m = await measure();
          const where = `${w}x${h} ${view} panel ${open ? 'open' : 'closed'}`;
          assert(m.scrollH <= m.innerH && m.scrollW <= m.innerW, `${where}: the page scrolls (${m.scrollW}x${m.scrollH} in ${m.innerW}x${m.innerH})`);
          assert(m.bar.bottom <= m.innerH && m.text.bottom <= m.innerH, `${where}: the bar or the text is cut off (${m.bar.bottom}, ${m.text.bottom} of ${m.innerH})`);
          assert(m.stage.w >= 480 && m.stage.w <= 1280.5 && Math.abs(m.stage.w / m.stage.h - 16 / 9) < 0.02, `${where}: the picture is ${m.stage.w}x${m.stage.h}`);
          assert(m.stage.bottom <= m.bar.top + 0.5 && m.bar.w >= m.stage.w - 0.5, `${where}: the bar is not under the picture and as wide`);
          if (m.panel) assert(m.panel.top >= m.stage.top && m.panel.bottom <= m.stage.bottom && m.panel.left >= m.stage.left && m.panel.right <= m.stage.right, `${where}: the panel is not inside the picture`);
          widths[`${w}x${h} ${view}`] = Math.round(m.stage.w);
        }
      }
    }
    // The window is lower than the picture would be: it is smaller there.
    assert(widths['1280x650 authors'] < 1256 && widths['1024x600 authors'] < 1000 && widths['1440x780 authors'] < 1256, `the picture is not smaller in a low window: ${JSON.stringify(widths)}`);
    console.log(`note: width of the picture: ${JSON.stringify(widths)}`);

    // No jump while playing, and no step by step shrinking in a frame that takes the height of its content.
    await tab.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 650, deviceScaleFactor: 1, mobile: false });
    await tab.eval(`arcade.show('sediments'); arcade.play(); ${frames}`);
    const seen = await tab.eval(`(async () => { const w = []; for (let i = 0; i < 40; i++) { await new Promise(requestAnimationFrame); w.push(document.getElementById('stage').getBoundingClientRect().width); } return new Set(w).size; })()`);
    assert(seen === 1, `the picture changed its size while playing (${seen} sizes)`);
    const sizes = [];
    for (let i = 0; i < 4; i++) {
      sizes.push(await tab.eval(`document.getElementById('stage').getBoundingClientRect().width`));
      const height = await tab.eval('document.documentElement.scrollHeight');
      await tab.send('Emulation.setDeviceMetricsOverride', { width: 1280, height, deviceScaleFactor: 1, mobile: false });
      await tab.eval(frames);
    }
    assert(new Set(sizes).size === 1, `the picture shrinks in a frame that follows its content: ${sizes}`);

    // The information box is at the pointer and a click on the whole section goes to its depth, in the smaller picture.
    await tab.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 650, deviceScaleFactor: 1, mobile: false });
    await tab.eval(`arcade.show('authors'); arcade.seek(arcade.state().last); arcade.pause(); arcade.draw(); ${frames}`);
    const tip = await findTip(tab, /./, true);
    assert(tip === null || (tip.inside && tip.markup === 0), 'the box does not stay in the picture in a low window');
    await tab.eval(`document.querySelector('#section').click(); ${frames}`);
    await tab.waitFor(`arcade.state().overview >= 1`, 'the whole section');
    const stage = await tab.eval(`(() => { const r = document.getElementById('stage').getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height }; })()`);
    // A click on the whole section goes to the depth it points at: lower in the picture, deeper in the mine.
    const depths = [];
    for (const fraction of [0.3, 0.6]) {
      if (fraction > 0.3) {
        await tab.eval(`document.querySelector('#section').click(); ${frames}`);
        await tab.waitFor(`arcade.state().overview >= 1`, 'the whole section again');
      }
      const y = stage.y + stage.h * fraction;
      await tab.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: stage.x + stage.w / 2, y, button: 'left', clickCount: 1 });
      await tab.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: stage.x + stage.w / 2, y, button: 'left', clickCount: 1 });
      await tab.waitFor(`arcade.state().overview <= 0`, 'the click to go back to the mine');
      depths.push(await tab.eval('arcade.depth()'));
    }
    assert(depths[1] > depths[0] + 100, `a click lower in the picture did not go deeper: ${depths}`);
  } finally {
    await tab.close();
  }
});

// A page that holds the arcade page in a frame and keeps the messages it gets from it.
const framePage = join(work, 'frame.html');
writeFileSync(framePage, `<!doctype html><meta charset="utf-8"><body><script>
window.messages = [];
window.addEventListener('message', (e) => window.messages.push(e.data));
</script><iframe id="f" width="900" height="600" allow="fullscreen"></iframe></body>`);

for (const sandbox of [null, 'allow-scripts']) {
  await check(`in a frame${sandbox ? ' with a sandbox' : ''}: the options and the end are told to the page that holds it`, async () => {
    const target = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })).json();
    const ws = new WebSocket(target.webSocketDebuggerUrl);
    await new Promise((r) => { ws.onopen = r; });
    const tab = new Tab(ws, target.id);
    try {
      await Promise.all(['Runtime', 'Page', 'Network', 'Log'].map((d) => tab.send(d + '.enable')));
      await tab.send('Page.navigate', { url: pathToFileURL(framePage).href });
      await tab.waitFor('document.getElementById("f") !== null', 'the host page');
      const src = pathToFileURL(normalPage).href + '#duration=10&speed=4';
      await tab.eval(`(() => { const f = document.getElementById('f'); ${sandbox ? `f.setAttribute('sandbox', ${JSON.stringify(sandbox)});` : ''} f.src = ${JSON.stringify(src)}; })()`);
      await tab.waitFor(`messages.some((m) => m.type === 'repolapse-options')`, 'the first options message');
      const first = await tab.eval(`messages.find((m) => m.type === 'repolapse-options')`);
      assert(first.duration === 10 && first.speed === 4 && first.hash === 'duration=10&speed=4', `options ${JSON.stringify(first)}`);
      await tab.waitFor(`messages.some((m) => m.type === 'repolapse-ended')`, 'the end message', 60000);
      await sleep(1500);
      const ends = await tab.eval(`messages.filter((m) => m.type === 'repolapse-ended').length`);
      assert(ends === 1, `the end was told ${ends} times`);
      const name = await tab.eval(`messages.find((m) => m.type === 'repolapse-ended').name`);
      assert(typeof name === 'string', 'the end message has no name');
      assert(tab.requests.filter((u) => !u.startsWith('file:')).length === 0, `requests: ${tab.requests}`);
    } finally {
      await tab.close();
    }
  });
}

await check('?embed=1 puts the choice of the view away and keeps it in the panel; the page of its own keeps the bar as it is', async () => {
  const state = (tab) => tab.eval(`(() => {
    const shown = (id) => { const e = document.getElementById(id); return !!e && e.offsetParent !== null; };
    return { embed: document.body.classList.contains('embed'), views: shown('views'), play: shown('play'), gear: shown('gear'),
      app: document.getElementById('app').getBoundingClientRect().width, inner: document.documentElement.clientWidth,
      label: document.getElementById('section').getAttribute('aria-label'), pressed: document.getElementById('section').getAttribute('aria-pressed'),
      text: document.getElementById('section').textContent.trim() };
  })()`);
  // One tab at a time: a tab behind another one is not drawn.
  const framed = await open(normalPage, { query: '?embed=1', width: 1600, height: 800 });
  let f;
  try {
    f = await state(framed);
    assert(f.embed && !f.views && f.play && f.gear, `the page in a frame: ${JSON.stringify(f)}`);
    assert(f.app === f.inner, `the page in a frame fills the frame: ${JSON.stringify(f)}`);
    // The panel still has the choice.
    await framed.eval(`document.getElementById('gear').click(); 1`);
    assert(await framed.eval(`document.querySelector('#panel input[name=view]').offsetParent !== null`), 'the panel has no choice of the view in a frame');
  } finally {
    await framed.close();
  }
  const alone = await open(normalPage, { width: 1600, height: 800 });
  try {
    const a = await state(alone);
    assert(!a.embed && a.views && a.play && a.gear, `the page of its own: ${JSON.stringify(a)}`);
    assert(a.app < a.inner, `the page of its own keeps its largest width: ${JSON.stringify(a)}`);
    assert(await alone.eval(`document.getElementById('app').firstElementChild.getBoundingClientRect().width <= 1280`), 'the page of its own is wider than 1280 pixels');
    // The button of the whole section names the action and holds no text, whatever the view.
    assert(a.label === 'Full overview' && a.pressed === 'false' && a.text === '', `the overview button: ${JSON.stringify(a)}`);
    await alone.eval(`arcade.show('authors'); arcade.seek(arcade.state().last); arcade.pause(); document.querySelector('#section').click(); ${frames}`);
    await alone.waitFor(`document.getElementById('section').getAttribute('aria-pressed') === 'true'`, 'the button to say that it is pressed');
    assert((await state(alone)).label === 'Return to replay', 'the pressed overview button does not offer the return');
  } finally {
    await alone.close();
  }
});

// ---- the end -------------------------------------------------------------------------

let failed = 0;
for (const r of results) {
  if (r.ok) console.log(`ok   ${r.name} (${(r.ms / 1000).toFixed(1)} s)`);
  else {
    failed++;
    console.log(`FAIL ${r.name}\n${r.error}`);
  }
}
console.log(failed === 0 ? `${results.length} browser checks passed` : `${failed} of ${results.length} browser checks failed`);
process.exit(failed === 0 ? 0 : 1);
