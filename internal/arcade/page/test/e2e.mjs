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
  const r = spawnSync(program[0], [...program.slice(1), 'arcade', ...options, '-o', out, history], { cwd: root, encoding: 'utf8' });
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
async function cleanup() {
  try { proc.kill('SIGKILL'); } catch { /* gone already */ }
  await sleep(200);
  for (const dir of [profile, work]) {
    try { rmSync(dir, { recursive: true, force: true }); } catch { /* in use */ }
  }
}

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
    await cleanup();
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
async function open(file, { hash = '', webgl = true, width = 1000, height = 700, reducedMotion = false } = {}) {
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
  await tab.send('Page.navigate', { url: pathToFileURL(file).href + hash });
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
          scripts: document.scripts.length, frames: document.querySelectorAll('img,svg,iframe,object,embed,link,base,form,a').length,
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
async function findTip(tab, wanted) {
  const stage = await tab.eval(`(() => { const r = document.getElementById('stage').getBoundingClientRect(); return { x: r.left, y: r.top, w: r.width, h: r.height }; })()`);
  for (let fy = 0.1; fy < 0.9; fy += 0.07) {
    for (let fx = 0.05; fx < 0.95; fx += 0.04) {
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

// ---- the end -------------------------------------------------------------------------

await cleanup();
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
