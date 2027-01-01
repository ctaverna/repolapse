// Tests the built page in a real browser (Chrome or Chromium, headless),
// driven over the DevTools protocol. Nothing is installed: it needs Node 22 or
// later and a browser on the machine.
//
//   scripts/build-web.sh dist-web
//   node web/test/e2e.mjs dist-web small.json.gz [big.json.gz]
//
// The first file is a small history, the second (optional) a big one, to time
// the load. Set CHROME to the browser, SHOTS to a folder for screenshots.
// Without a browser the test says so and passes.

import { createServer } from 'node:http';
import { spawn } from 'node:child_process';
import { readFileSync, existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { join, extname, resolve } from 'node:path';
import { tmpdir } from 'node:os';
import { gunzipSync } from 'node:zlib';

const [siteArg, smallArg, bigArg] = process.argv.slice(2);
if (!siteArg || !smallArg) {
  console.error('usage: node web/test/e2e.mjs SITE_DIR SMALL_HISTORY [BIG_HISTORY]');
  process.exit(2);
}
const site = resolve(siteArg);
const small = resolve(smallArg);
const big = bigArg ? resolve(bigArg) : null;
const shots = process.env.SHOTS ? resolve(process.env.SHOTS) : null;
if (shots) mkdirSync(shots, { recursive: true });

function findChrome() {
  const candidates = [
    process.env.CHROME,
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
    '/Applications/Chromium.app/Contents/MacOS/Chromium',
    '/usr/bin/google-chrome', '/usr/bin/google-chrome-stable', '/usr/bin/chromium', '/usr/bin/chromium-browser',
    'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
  ].filter(Boolean);
  return candidates.find((c) => existsSync(c));
}

const chrome = findChrome();
if (!chrome) {
  console.log('no Chrome or Chromium found (set CHROME): the browser tests are skipped');
  process.exit(0);
}

// ---- a server for the page and the files -----------------------------------------

const types = {
  '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.wasm': 'application/wasm',
  '.json': 'application/json', '.gz': 'application/gzip', '.txt': 'text/plain',
};
const extra = {
  '/small.json.gz': small,
  '/big.json.gz': big,
  '/notjson.txt': null, // generated below
  '/other.json': null,
};
const requests = [];
const server = createServer((req, res) => {
  const path = new URL(req.url, 'http://x').pathname;
  requests.push(path);
  let body;
  let type;
  if (path === '/notjson.txt') {
    body = Buffer.from('this is not a history file at all');
    type = 'text/plain';
  } else if (path === '/other.json') {
    body = Buffer.from('{"format":"something-else","version":1}');
    type = 'application/json';
  } else if (path === '/host.html') {
    // A page that holds the player in a frame and listens to it.
    body = Buffer.from('<!doctype html><title>host</title><iframe id="f" width="800" height="500"></iframe>' +
      '<script>window.ended=null;window.messages=[];addEventListener("message",e=>{window.messages.push(e.data);if(e.data.type==="repolapse-ended")window.ended=e.data});' +
      'document.getElementById("f").src="/index.html"+location.search</script>');
    type = 'text/html';
  } else if (path in extra && extra[path]) {
    body = readFileSync(extra[path]);
    type = types[extname(path)] || 'application/octet-stream';
  } else {
    const file = join(site, path === '/' ? 'index.html' : path.slice(1));
    if (!file.startsWith(site) || !existsSync(file)) {
      res.writeHead(404, { 'content-type': 'text/plain' });
      res.end('not found');
      return;
    }
    body = readFileSync(file);
    type = types[extname(file)] || 'application/octet-stream';
  }
  res.writeHead(200, { 'content-type': type, 'content-length': body.length });
  res.end(body);
});
await new Promise((r) => server.listen(0, '127.0.0.1', r));
const origin = `http://127.0.0.1:${server.address().port}`;

// ---- the browser ---------------------------------------------------------------------

const profile = mkdtempSync(join(tmpdir(), 'repolapse-e2e-'));
// Port 0: the browser picks a free port and writes it into DevToolsActivePort.
const proc = spawn(chrome, [
  '--headless=new', '--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage', '--disable-crash-reporter',
  '--no-first-run', '--no-default-browser-check', '--hide-scrollbars',
  `--user-data-dir=${profile}`, '--remote-debugging-port=0', 'about:blank',
], { stdio: ['ignore', 'ignore', 'pipe'] });
let chromeErr = '';
proc.stderr.on('data', (d) => { chromeErr = (chromeErr + d).slice(-4000); });
let exited = null;
proc.on('exit', (code, signal) => { exited = `${code ?? signal}`; });

// Whatever ends the test, an error or Ctrl+C too, the browser is stopped and its files are removed.
process.on('exit', () => {
  try { proc.kill('SIGKILL'); } catch { /* gone already */ }
  for (const dir of [profile]) {
    try {
      rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 100 });
    } catch (e) {
      console.error(`could not remove ${dir}: ${e.message}`);
    }
  }
});
for (const signal of ['SIGINT', 'SIGTERM', 'SIGHUP']) process.on(signal, () => process.exit(1));

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function waitFor(fn, what, ms = 20000) {
  const end = Date.now() + ms;
  for (;;) {
    const v = await fn();
    if (v) return v;
    if (Date.now() > end) throw new Error(`timed out waiting for ${what}`);
    await sleep(50);
  }
}

let port;
{
  const file = join(profile, 'DevToolsActivePort');
  const end = Date.now() + 60000;
  for (;;) {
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
}

class Tab {
  constructor(ws) {
    this.ws = ws;
    this.id = 0;
    this.pending = new Map();
    this.events = [];
    this.consoleErrors = [];
    this.urls = [];
    ws.addEventListener('message', (m) => {
      const msg = JSON.parse(m.data);
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve: ok, reject } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        if (msg.error) reject(new Error(`${msg.error.message}`)); else ok(msg.result);
      } else if (msg.method) {
        this.onEvent(msg);
      }
    });
  }

  onEvent({ method, params }) {
    if (method === 'Runtime.exceptionThrown') this.consoleErrors.push(`exception: ${params.exceptionDetails.text} ${params.exceptionDetails.exception?.description ?? ''}`);
    if (method === 'Runtime.consoleAPICalled' && (params.type === 'error' || params.type === 'assert')) {
      this.consoleErrors.push(`console.${params.type}: ${params.args.map((a) => a.value ?? a.description).join(' ')}`);
    }
    if (method === 'Log.entryAdded' && params.entry.level === 'error') this.consoleErrors.push(`log: ${params.entry.text} ${params.entry.url ?? ''}`);
    if (method === 'Network.requestWillBeSent') this.urls.push(params.request.url);
  }

  send(method, params = {}) {
    const id = ++this.id;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }

  async eval(expression) {
    const r = await this.send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
    if (r.exceptionDetails) throw new Error(`${expression}: ${r.exceptionDetails.exception?.description ?? r.exceptionDetails.text}`);
    return r.result.value;
  }

  async open(path) {
    this.consoleErrors.length = 0;
    this.urls.length = 0;
    await this.send('Page.navigate', { url: origin + path });
    await waitFor(() => this.eval('document.readyState === "complete"'), 'the page');
  }

  async key(key, code, extraParams = {}) {
    const base = { key, code, windowsVirtualKeyCode: extraParams.vk ?? 0, text: extraParams.text };
    await this.send('Input.dispatchKeyEvent', { type: 'keyDown', ...base });
    await this.send('Input.dispatchKeyEvent', { type: 'keyUp', ...base });
  }

  async click(selector) {
    const r = await this.eval(`(() => { const b = document.querySelector(${JSON.stringify(selector)}).getBoundingClientRect(); return [b.x + b.width / 2, b.y + b.height / 2]; })()`);
    for (const type of ['mousePressed', 'mouseReleased']) {
      await this.send('Input.dispatchMouseEvent', { type, x: r[0], y: r[1], button: 'left', clickCount: 1 });
    }
  }

  async shot(name) {
    if (!shots) return;
    const { data } = await this.send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(join(shots, `${name}.png`), Buffer.from(data, 'base64'));
  }

  text(selector) {
    return this.eval(`document.querySelector(${JSON.stringify(selector)}).textContent`);
  }
}

async function newTab() {
  const r = await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' });
  const info = await r.json();
  const ws = new WebSocket(info.webSocketDebuggerUrl);
  await new Promise((ok, bad) => { ws.addEventListener('open', ok); ws.addEventListener('error', bad); });
  const tab = new Tab(ws);
  for (const m of ['Page.enable', 'Runtime.enable', 'Log.enable', 'Network.enable', 'DOM.enable']) await tab.send(m);
  await tab.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
  return tab;
}

// ---- the tests -----------------------------------------------------------------------

const results = [];
async function test(name, fn) {
  const tab = await newTab();
  const started = Date.now();
  try {
    await fn(tab);
    results.push({ name, ok: true, ms: Date.now() - started });
    console.log(`ok   ${name} (${Date.now() - started} ms)`);
  } catch (e) {
    results.push({ name, ok: false });
    console.log(`FAIL ${name}\n     ${e.message}`);
    await tab.shot(`FAIL-${name.replace(/\W+/g, '-')}`).catch(() => {});
  } finally {
    tab.ws.close();
  }
}

function assert(cond, message) {
  if (!cond) throw new Error(message);
}

const ready = (tab) => waitFor(() => tab.eval('!document.getElementById("seek").disabled'), 'the history to load');
const seekValue = (tab) => tab.eval('Number(document.getElementById("seek").value)');
// The clock stops at once, the picture on the next frame: that frame may still show one more step.
const nextFrame = (tab) => tab.eval('new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(true))))');
const playLabel = (tab) => tab.eval('document.getElementById("play").getAttribute("aria-label")');

await test('a history plays, pauses, seeks and ends', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&duration=20');
  await ready(tab);
  await waitFor(async () => (await seekValue(tab)) > 6, 'the replay to move');
  assert((await playLabel(tab)) === 'Pause', 'it plays on its own');
  assert(!(await tab.eval('document.getElementById("message").hidden === false')), 'no message over the picture');
  await tab.shot('playing');

  await tab.key(' ', 'Space', { text: ' ', vk: 32 });
  assert((await playLabel(tab)) === 'Play', 'space pauses');
  await nextFrame(tab);
  const at = await seekValue(tab);
  await sleep(700);
  assert((await seekValue(tab)) === at, 'a paused replay stands still');

  await tab.key('ArrowRight', 'ArrowRight', { vk: 39 });
  const after = await seekValue(tab);
  assert(after >= at + 12, `right moves a second on (${at} -> ${after})`);
  await tab.key('ArrowLeft', 'ArrowLeft', { vk: 37 });
  assert((await seekValue(tab)) <= after - 11, 'left moves a second back');
  await tab.key('Home', 'Home', { vk: 36 });
  assert((await seekValue(tab)) === 1, 'Home goes to the start');

  await tab.click('#canvas');
  assert((await playLabel(tab)) === 'Pause', 'a click on the picture plays');
  await tab.click('#canvas');
  assert((await playLabel(tab)) === 'Play', 'and pauses');

  await tab.eval('(() => { const s = document.getElementById("seek"); s.value = s.max; s.dispatchEvent(new Event("input", { bubbles: true })); })()');
  await tab.click('#play');
  await waitFor(async () => (await tab.text('#summary')).includes('commits'), 'the summary at the end', 40000);
  assert((await playLabel(tab)) === 'Play again', `at the end the button offers to play again (${await playLabel(tab)})`);
  assert((await tab.text('#summary')).includes('authors'), 'the summary says what was shown');
  await tab.shot('ended');
  assert(tab.consoleErrors.length === 0, `console errors: ${tab.consoleErrors.join(' | ')}`);
});

await test('the page asks for nothing but its own files, and stores nothing', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&duration=10');
  await ready(tab);
  await sleep(500);
  const foreign = tab.urls.filter((u) => !u.startsWith(origin) && !u.startsWith('data:') && !u.startsWith('blob:') && u !== 'about:blank');
  assert(foreign.length === 0, `requests to other places: ${foreign.join(', ')}`);
  const stored = await tab.eval('JSON.stringify([localStorage.length, sessionStorage.length, document.cookie])');
  assert(stored === '[0,0,""]', `the page stored something: ${stored}`);
});

await test('addresses and files that cannot be played give a plain message', async (tab) => {
  const cases = [
    ['/index.html?src=http%3A%2F%2Fexample.org%2Fa.json', 'Only https'],
    ['/index.html?src=javascript%3Aalert(1)', 'Only https'],
    ['/index.html?src=https%3A%2F%2Fuser%3Apw%40example.org%2Fa.json', 'user name or a password'],
    ['/index.html?src=missing.json', '404'],
    ['/index.html?src=notjson.txt', 'not a history file'],
    ['/index.html?src=other.json', 'not a repolapse history file'],
  ];
  for (const [path, want] of cases) {
    await tab.open(path);
    await waitFor(async () => (await tab.eval('document.getElementById("message").classList.contains("error")')), `an error for ${path}`);
    const text = await tab.text('#message-text');
    assert(text.includes(want), `${path}: "${text}" does not say "${want}"`);
    assert((await tab.eval('document.getElementById("play").disabled')) === true, 'nothing to play');
  }
  await tab.shot('error');
  const requested = requests.filter((p) => p === '/a.json');
  assert(requested.length === 0, 'an address that is refused is never fetched');
});

await test('someone who prefers reduced motion gets the last picture, paused', async (tab) => {
  await tab.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }] });
  await tab.open('/index.html?src=small.json.gz&duration=20');
  await ready(tab);
  await sleep(500);
  assert((await playLabel(tab)) !== 'Pause', 'it does not play');
  assert((await seekValue(tab)) === Number(await tab.eval('document.getElementById("seek").max')), 'it shows the last step');
  assert((await tab.text('#summary')).includes('commits'), 'the summary is there');
  await tab.shot('reduced-motion');
});

await test('a file chosen by hand plays, with no request for it', async (tab) => {
  await tab.open('/index.html');
  assert((await tab.eval('document.getElementById("message").hidden')) === false, 'the welcome message');
  const { root } = await tab.send('DOM.getDocument');
  const { nodeId } = await tab.send('DOM.querySelector', { nodeId: root.nodeId, selector: '#file' });
  const before = requests.length;
  await tab.send('DOM.setFileInputFiles', { nodeId, files: [small] });
  await ready(tab);
  assert(requests.slice(before).every((p) => !p.includes('small.json')), 'the file was not fetched');
  assert((await tab.eval('document.title')).includes('repolapse'), 'the title');
});

await test('inside a frame (embed) only the picture and one control show, and the end is announced', async (tab) => {
  await tab.open('/host.html?embed=1&src=small.json.gz&duration=3');
  await waitFor(() => tab.eval('window.ended !== null'), 'the end message', 30000);
  const msg = await tab.eval('JSON.stringify(window.ended)');
  const data = JSON.parse(msg);
  assert(data.type === 'repolapse-ended' && typeof data.name === 'string' && Object.keys(data).length === 2, `message ${msg}`);
  await tab.shot('embed');
});

await test('a frame with options=1 has the gear button, and tells the page of each change', async (tab) => {
  await tab.open('/host.html?embed=1&options=1&src=small.json.gz&duration=60');
  const inFrame = (js) => tab.eval(`(() => { const d = document.getElementById('f').contentDocument; return ${js}; })()`);
  await waitFor(() => inFrame('d && d.getElementById("seek") && !d.getElementById("options-button").disabled'), 'the frame to load');
  assert((await inFrame('getComputedStyle(d.getElementById("options-button")).display')) !== 'none', 'the gear button shows');
  assert((await inFrame('getComputedStyle(d.getElementById("seek")).display')) === 'none', 'the other controls stay hidden');
  await inFrame('(d.getElementById("options-button").click(), true)');
  assert(await inFrame('!d.getElementById("options").hidden && getComputedStyle(d.getElementById("options")).display !== "none"'), 'the panel opens');
  await inFrame('([...d.querySelectorAll("#options label")].find(l => l.textContent === "Traffic").querySelector("input").click(), true)');
  await waitFor(() => tab.eval('window.messages.some(m => m.type === "repolapse-options")'), 'the message to the page');
  const msg = JSON.parse(await tab.eval('JSON.stringify(window.messages.find(m => m.type === "repolapse-options"))'));
  assert(msg.scenery === 'trees,weather' && msg.hud === '', `message ${JSON.stringify(msg)}`);
  await tab.shot('embed-options');
});

await test('the window can change size, and the picture follows', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&duration=60');
  await ready(tab);
  for (const [w, h, mobile, name] of [[1280, 800, false, 'wide'], [600, 420, false, 'small'], [390, 760, true, 'phone'], [2200, 1300, false, 'huge']]) {
    await tab.send('Emulation.setDeviceMetricsOverride', { width: w, height: h, deviceScaleFactor: mobile ? 2 : 1, mobile });
    await sleep(400);
    const fit = await tab.eval(`(() => {
      const c = document.getElementById('canvas').getBoundingClientRect();
      const s = document.getElementById('stage').getBoundingClientRect();
      return { cw: c.width, ch: c.height, sw: s.width, sh: s.height, ok: document.getElementById('message').hidden };
    })()`);
    assert(fit.cw > 0 && fit.cw <= fit.sw + 1 && fit.ch <= fit.sh + 1, `${name}: canvas ${fit.cw}x${fit.ch} in ${fit.sw}x${fit.sh}`);
    assert(fit.ok, `${name}: a message is over the picture`);
    await tab.shot(`size-${name}`);
  }
  // Touch targets.
  const small44 = await tab.eval(`[...document.querySelectorAll('#controls button')].filter(b => b.offsetParent).every(b => b.getBoundingClientRect().height >= 44)`);
  assert(small44, 'buttons are at least 44 pixels high');
});

await test('a click that starts on the symbol of a button works', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&duration=60');
  await ready(tab);
  const label = () => tab.eval('document.getElementById("play").getAttribute("aria-label")');
  const before = await label();
  // Press on the symbol, and let go a moment later, as a person does: the
  // symbol must not be replaced in between.
  const at = await tab.eval(`(() => { const b = document.getElementById('play').getBoundingClientRect(); return [b.x + b.width / 2, b.y + b.height / 2]; })()`);
  await tab.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: at[0], y: at[1], button: 'left', clickCount: 1 });
  await sleep(300);
  await tab.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: at[0], y: at[1], button: 'left', clickCount: 1 });
  await sleep(200);
  assert((await label()) !== before, `the button did not react (${before})`);
});

await test('the panel of choices changes the picture and the address, and is not in a frame', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&duration=60&scenery=trees');
  await ready(tab);
  assert(await tab.eval('document.getElementById("options").hidden'), 'the panel starts closed');
  assert(await tab.eval('!document.getElementById("options-button").disabled'), 'the button works once a history is loaded');
  await tab.click('#options-button');
  assert(!(await tab.eval('document.getElementById("options").hidden')), 'the button opens the panel');
  assert((await tab.eval('document.getElementById("options-button").getAttribute("aria-expanded")')) === 'true', 'aria-expanded says so');
  const labels = JSON.parse(await tab.eval('JSON.stringify([...document.querySelectorAll("#options label")].map(l => l.textContent))'));
  assert(labels.length >= 6 && labels.includes('Trees') && labels.includes('Calendar'), `labels ${labels}`);
  // The address said trees only: that one is on, the others off.
  const on = JSON.parse(await tab.eval('JSON.stringify([...document.querySelectorAll("#options label")].filter(l => l.querySelector("input").checked).map(l => l.textContent))'));
  assert(on.includes('Trees') && !on.includes('Traffic') && on.includes('Calendar'), `on: ${on}`);
  await tab.shot('panel');

  // Switching traffic on writes it in the address, and nothing breaks.
  await tab.eval('[...document.querySelectorAll("#options label")].find(l => l.textContent === "Traffic").querySelector("input").click()');
  await waitFor(async () => (await tab.eval('location.search')).includes('scenery=trees%2Ctraffic'), 'the address to say so');
  // Switching all the scenery on takes it out of the address, as it is the default.
  await tab.eval('[...document.querySelectorAll("#options label")].find(l => l.textContent === "Weather").querySelector("input").click()');
  await waitFor(async () => !(await tab.eval('location.search')).includes('scenery'), 'the default to leave the address');
  // The summary is held longer, so there are more steps.
  const before = await tab.eval('Number(document.getElementById("seek").max)');
  await tab.eval('[...document.querySelectorAll("#options label")].find(l => l.textContent === "Summary at the end").querySelector("input").click()');
  await waitFor(async () => (await tab.eval('Number(document.getElementById("seek").max)')) > before, 'more steps with the summary');
  await tab.key('Escape', 'Escape', { vk: 27 });
  assert(await tab.eval('document.getElementById("options").hidden'), 'Escape closes the panel');
  assert(tab.consoleErrors.length === 0, `console errors: ${tab.consoleErrors.join(' | ')}`);

  // In a frame the panel is not there: the address decides.
  await tab.open('/index.html?src=small.json.gz&duration=3&embed=1');
  await ready(tab);
  assert((await tab.eval('getComputedStyle(document.getElementById("options-button")).display')) === 'none', 'no button in a frame');
  assert(await tab.eval('document.getElementById("options").children.length === 0'), 'no panel built in a frame');
});

await test('the panel changes the style, and the scenery with it', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&duration=60&hud=header,ticker');
  await ready(tab);
  await tab.click('#options-button');
  const styles = JSON.parse(await tab.eval('JSON.stringify([...document.querySelectorAll("#options .styles input")].map(i => i.value))'));
  assert(styles.join() === 'skyline,treemap,petri', `styles ${styles}`);
  await tab.eval('document.querySelector("#options .styles input[value=petri]").click()');
  await waitFor(async () => (await tab.eval('location.search')).includes('style=petri'), 'the address to say petri');
  const labels = JSON.parse(await tab.eval('JSON.stringify([...document.querySelectorAll("#options .switches label")].map(l => l.textContent))'));
  assert(labels.includes('Life') && !labels.includes('Trees') && labels.includes('Ticker'), `labels ${labels}`);
  assert(!(await tab.eval('document.getElementById("options").hidden')), 'the panel stays open');
  // The panels are kept: only header and ticker are on.
  const on = JSON.parse(await tab.eval('JSON.stringify([...document.querySelectorAll("#options .switches label")].filter(l => l.querySelector("input").checked).map(l => l.textContent))'));
  assert(on.includes('Header') && on.includes('Ticker') && !on.includes('Calendar') && on.includes('Life'), `on: ${on}`);
  await tab.shot('panel-petri');
  // Back to the default: the style leaves the address.
  await tab.eval('document.querySelector("#options .styles input[value=skyline]").click()');
  await waitFor(async () => !(await tab.eval('location.search')).includes('style='), 'the default style to leave the address');
  assert(tab.consoleErrors.length === 0, `console errors: ${tab.consoleErrors.join(' | ')}`);
});

// What a link says about filters and the highlight: the counts are in the label of the picture.
const counts = async (tab) => {
  const m = (await tab.eval('document.getElementById("canvas").getAttribute("aria-label")')).match(/: (\d+) commits, (\d+) authors\./);
  return m ? { commits: Number(m[1]), authors: Number(m[2]) } : null;
};
const notices = (tab) => tab.eval('(() => { const n = document.getElementById("notice"); return n.hidden ? [] : [...document.querySelectorAll("#notice-text p")].map((p) => p.textContent); })()');

// ---- pace and length ------------------------------------------------------------------

const tooltip = (tab) => tab.eval('document.getElementById("time").title');
const described = (tab) => tab.text('#pacing-description');
const panelLine = (tab) => tab.text('#options .pacing-line');
const totalTime = async (tab) => (await tab.text('#time')).split(' / ')[1];
const stepsOf = (tab) => tab.eval('Number(document.getElementById("seek").max)');
const fileRequests = () => requests.filter((p) => p === '/small.json.gz').length;

await test('a link with duration=auto and pace=time says what it is playing', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&duration=auto&pace=time');
  await ready(tab);
  const text = await tooltip(tab);
  assert(/^Length \d+ seconds, chosen automatically\. Pace by date\.$/.test(text), `tooltip: ${text}`);
  assert((await described(tab)) === text, 'screen readers get the same text');
  assert((await tab.eval('document.getElementById("time").getAttribute("aria-describedby")')) === 'pacing-description', 'the time is described by it');
  assert((await notices(tab)).length === 0, 'the notice box is not used for it');
  await tab.click('#options-button');
  const line = await panelLine(tab);
  assert(/^\d+ s \(chosen automatically\), by date$/.test(line), `line: ${line}`);
  assert(await tab.eval('document.querySelector("#options input[name=pace]:checked").value === "time"'), 'the pace shows as chosen');
  assert((await tab.eval('document.querySelector("#options select[name=length]").value')) === 'auto', 'the length shows as automatic');
  assert(tab.consoleErrors.length === 0, `console errors: ${tab.consoleErrors.join(' | ')}`);
});

await test('with nothing in the link the length and the pace come from the history', async (tab) => {
  await tab.open('/index.html?src=small.json.gz');
  await ready(tab);
  const text = await tooltip(tab);
  assert(/^Length \d+ seconds, chosen automatically\. Pace by (date|commit), chosen automatically\.$/.test(text), `tooltip: ${text}`);
  await tab.click('#options-button');
  assert(/\(both chosen automatically\)$/.test(await panelLine(tab)), `line: ${await panelLine(tab)}`);
});

await test('a link with t keeps the length and the pace of the older links, each on its own', async (tab) => {
  // The same moment as before: 60 seconds and the pace by commit. The total
  // in the bar is the length and the held picture (3 seconds), less the last step.
  await tab.open('/index.html?src=small.json.gz&t=5');
  await ready(tab);
  assert((await totalTime(tab)) === '1:02', `total ${await totalTime(tab)}`);
  assert((await tooltip(tab)) === 'Length 60 seconds. Pace by commit.', `tooltip: ${await tooltip(tab)}`);
  const at = await seekValue(tab);
  assert(at >= 5 * 24 + 1 && at < 5 * 24 + 1 + 24 * 4, `the replay starts at step ${at}, want about ${5 * 24 + 1}`);

  // A duration in the link wins; the pace is still the old one.
  await tab.open('/index.html?src=small.json.gz&t=5&duration=30');
  await ready(tab);
  assert((await totalTime(tab)) === '0:32', `total ${await totalTime(tab)}`);
  assert((await tooltip(tab)) === 'Length 30 seconds. Pace by commit.', `tooltip: ${await tooltip(tab)}`);

  // A pace in the link wins; the length is still 60 seconds.
  await tab.open('/index.html?src=small.json.gz&t=5&pace=time');
  await ready(tab);
  assert((await totalTime(tab)) === '1:02', `total ${await totalTime(tab)}`);
  assert((await tooltip(tab)) === 'Length 60 seconds. Pace by date.', `tooltip: ${await tooltip(tab)}`);

  // auto in the link is auto, with t as without.
  await tab.open('/index.html?src=small.json.gz&t=5&duration=auto&pace=auto');
  await ready(tab);
  assert(/^Length \d+ seconds, chosen automatically\. Pace by (date|commit), chosen automatically\.$/.test(await tooltip(tab)), `tooltip: ${await tooltip(tab)}`);
});

await test('an unknown pace is left out, with a message in the notice box', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&pace=%3Cb%3Eweekly%3C%2Fb%3E&duration=10');
  await ready(tab);
  const list = await notices(tab);
  assert(list.length === 1 && list[0].includes('pace was ignored') && !list[0].includes('<b>'), `messages: ${list}`);
  assert(/^Length 10 seconds\. Pace by (date|commit), chosen automatically\.$/.test(await tooltip(tab)), `tooltip: ${await tooltip(tab)}`);
  // A length that is not valid is left out with no message.
  await tab.open('/index.html?src=small.json.gz&duration=100000');
  await ready(tab);
  assert((await notices(tab)).length === 0, 'no message for a length');
  assert(/^Length \d+ seconds, chosen automatically/.test(await tooltip(tab)), `tooltip: ${await tooltip(tab)}`);
});

await test('the panel changes the length and the pace at once, keeps the place and writes the address', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&t=1&duration=60&pace=commits');
  await ready(tab);
  const loads = fileRequests();
  await tab.click('#options-button');
  // Pause and go to half of the frames.
  await tab.eval('document.getElementById("play").getAttribute("aria-label") === "Pause" && document.getElementById("play").click()');
  const held = 3 * 24;
  const steps60 = await stepsOf(tab);
  const half = Math.round((steps60 - held) / 2);
  await tab.eval(`(() => { const s = document.getElementById("seek"); s.value = ${half}; s.dispatchEvent(new Event("input", { bubbles: true })); })()`);

  // A length from the list: it is written in the address and the place is kept as a share.
  await tab.eval('(() => { const s = document.querySelector("#options select[name=length]"); s.value = "30"; s.dispatchEvent(new Event("change", { bubbles: true })); })()');
  await waitFor(async () => (await stepsOf(tab)) !== steps60, 'the new length');
  const steps30 = await stepsOf(tab);
  assert(steps30 - held === 30 * 24, `30 seconds are ${steps30 - held} frames`);
  const now = await seekValue(tab);
  assert(Math.abs(now - (steps30 - held) / 2) <= 1, `the place is ${now}, want about ${(steps30 - held) / 2}`);
  assert((await tooltip(tab)) === 'Length 30 seconds. Pace by commit.', `tooltip: ${await tooltip(tab)}`);
  assert((await panelLine(tab)) === '30 s, by commit', `line: ${await panelLine(tab)}`);
  let q = new URLSearchParams(await tab.eval('location.search'));
  assert(q.get('duration') === '30' && q.get('pace') === 'commits' && q.get('t') === '1', `address ${q}`);

  // The pace: written in the address.
  await tab.eval('document.querySelector("#options input[name=pace][value=time]").click()');
  await waitFor(async () => (await tooltip(tab)).includes('Pace by date'), 'the new pace');
  assert((await tooltip(tab)) === 'Length 30 seconds. Pace by date.', `tooltip: ${await tooltip(tab)}`);
  assert((await stepsOf(tab)) === steps30, 'the pace does not change the number of frames');
  q = new URLSearchParams(await tab.eval('location.search'));
  assert(q.get('pace') === 'time' && q.get('duration') === '30', `address ${q}`);

  // Automatic length and pace: written as auto, also though it is the default.
  await tab.eval('(() => { const s = document.querySelector("#options select[name=length]"); s.value = "auto"; s.dispatchEvent(new Event("change", { bubbles: true })); })()');
  await waitFor(async () => (await tooltip(tab)).includes('chosen automatically'), 'the automatic length');
  await tab.eval('document.querySelector("#options input[name=pace][value=auto]").click()');
  await waitFor(async () => /Pace by (date|commit), chosen automatically\.$/.test(await tooltip(tab)), 'the automatic pace');
  q = new URLSearchParams(await tab.eval('location.search'));
  assert(q.get('duration') === 'auto' && q.get('pace') === 'auto', `address ${q}`);
  assert(/\(both chosen automatically\)$/.test(await panelLine(tab)), `line: ${await panelLine(tab)}`);

  // The panel is built again with another style, and keeps what was chosen.
  await tab.eval('document.querySelector("#options .styles input[value=petri]").click()');
  await waitFor(async () => (await tab.eval('location.search')).includes('style=petri'), 'the style');
  assert((await tab.eval('document.querySelector("#options select[name=length]").value')) === 'auto', 'the length is kept');
  assert(await tab.eval('document.querySelector("#options input[name=pace]:checked").value === "auto"'), 'the pace is kept');

  assert(fileRequests() === loads, 'the file was not read again');
  assert(tab.consoleErrors.length === 0, `console errors: ${tab.consoleErrors.join(' | ')}`);
  await tab.shot('panel-pace');
});

await test('a number of seconds in the link that is not in the list is offered in the panel', async (tab) => {
  await tab.open('/index.html?src=small.json.gz&duration=45');
  await ready(tab);
  await tab.click('#options-button');
  const values = JSON.parse(await tab.eval('JSON.stringify([...document.querySelectorAll("#options select[name=length] option")].map(o => o.value))'));
  assert(values.join() === 'auto,15,30,60,120,300,45', `lengths ${values}`);
  assert((await tab.eval('document.querySelector("#options select[name=length]").value')) === '45', 'the number of the link is chosen');
});

await test('a frame with options=1 tells the page the pace and the length', async (tab) => {
  await tab.open('/host.html?embed=1&options=1&src=small.json.gz&duration=60&pace=commits');
  const inFrame = (js) => tab.eval(`(() => { const d = document.getElementById('f').contentDocument; return ${js}; })()`);
  await waitFor(() => inFrame('d && d.getElementById("seek") && !d.getElementById("options-button").disabled'), 'the frame to load');
  await inFrame('(d.getElementById("options-button").click(), true)');
  await inFrame('(d.querySelector("#options input[name=pace][value=time]").click(), true)');
  await waitFor(() => tab.eval('window.messages.some(m => m.type === "repolapse-options" && m.pace === "time")'), 'the message to the page');
  const msg = JSON.parse(await tab.eval('JSON.stringify(window.messages.filter(m => m.type === "repolapse-options").pop())'));
  assert(msg.pace === 'time' && msg.duration === '60', `message ${JSON.stringify(msg)}`);
  // A frame without options=1 has no panel to choose with.
  await tab.open('/index.html?src=small.json.gz&duration=3&embed=1');
  await ready(tab);
  assert(await tab.eval('document.getElementById("options").children.length === 0'), 'no panel built in a frame');
  assert((await tooltip(tab)).startsWith('Length 3 seconds'), `the time still says it: ${await tooltip(tab)}`);
});

await test('the filters and the highlight of the link', async (tab) => {
  const text = readFileSync(small);
  const authors = JSON.parse((text[0] === 0x1f && text[1] === 0x8b ? gunzipSync(text) : text).toString()).authors;
  const name = encodeURIComponent(authors[0]);
  const base = '/index.html?src=small.json.gz&duration=10';

  await tab.open(base);
  await ready(tab);
  const all = await counts(tab);
  assert(all && all.commits > 1 && (await notices(tab)).length === 0, 'no message without the parameters');

  // A folder and a name: the history is the filtered one, with no message.
  await tab.open(`${base}&only=cmd,internal&exclude=*_test.go&highlight=${name}`);
  await ready(tab);
  const some = await counts(tab);
  assert(some && some.commits > 0 && some.commits < all.commits, `the filter keeps ${some && some.commits} of ${all.commits} commits`);
  assert((await notices(tab)).length === 0, `messages: ${await notices(tab)}`);
  await tab.shot('filter-and-highlight');

  // No file: a message, and the whole history plays.
  await tab.open(`${base}&only=no%20such%20folder`);
  await ready(tab);
  let list = await notices(tab);
  assert(list.length === 1 && list[0].includes('no file matches the filters'), `messages: ${list}`);
  assert((await counts(tab)).commits === all.commits, 'the whole history plays without the filter');

  // A bad pattern and an unknown name: two messages, set as text, never as markup.
  await tab.open(`${base}&exclude=${encodeURIComponent('<b>x</b>[')}&highlight=${encodeURIComponent('<i>Nobody</i>')}`);
  await ready(tab);
  list = await notices(tab);
  assert(list.length === 2 && list[0].includes('<b>x</b>[') && list[1].includes('<i>Nobody</i>'), `messages: ${list}`);
  assert(await tab.eval('document.querySelectorAll("#notice *").length === 4'), 'the messages hold no element of their own'); // text, p, p, button
  assert((await counts(tab)).commits === all.commits, 'the whole history plays');
  await tab.shot('notices');
  await tab.click('#notice-close');
  assert((await notices(tab)).length === 0, 'the message can be dismissed');

  // Over the limits: ignored, with a message from the page.
  await tab.open(`${base}&only=${Array.from({ length: 21 }, (_, i) => 'p' + i).join(',')}&highlight=${'a'.repeat(101)}`);
  await ready(tab);
  list = await notices(tab);
  assert(list.length === 2 && list[0].includes('more than 20') && list[1].includes('longer than 100'), `messages: ${list}`);

  // The highlight goes through configure, with no reload; a name no author has is left off, with a message.
  const configure = (highlight) => tab.eval(`repolapse.configure({ style: 'skyline', scenery: 'all', hud: 'all', highlight: ${JSON.stringify(highlight)} })`);
  assert((await configure(authors[0].toUpperCase())).notice === '', 'a known name in another case');
  assert((await configure('Nobody')).notice === 'The highlight was ignored: no author named "Nobody"', 'an unknown name');
  assert((await configure('')).notice === '', 'no highlight');
  assert(tab.consoleErrors.length === 0, `console errors: ${tab.consoleErrors.join(' | ')}`);
});

// The colours are those of the arcade page.
await test('both colour schemes are readable', async (tab) => {
  for (const scheme of ['dark', 'light']) {
    await tab.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: scheme }] });
    await tab.open('/index.html?src=missing.json');
    await waitFor(() => tab.eval('document.getElementById("message").classList.contains("error")'), 'the message');
    const bg = await tab.eval('getComputedStyle(document.body).backgroundColor');
    assert(scheme === 'dark' ? bg === 'rgb(18, 18, 24)' : bg === 'rgb(255, 255, 255)', `${scheme}: background ${bg}`);
    await tab.shot(`scheme-${scheme}`);
  }
});

if (big) {
  await test('a history of 70 000 commits loads in the browser in good time', async (tab) => {
    const t0 = Date.now();
    await tab.open('/index.html?src=big.json.gz');
    await ready(tab);
    const ms = Date.now() - t0;
    console.log(`     loaded and shown in ${ms} ms`);
    assert(ms < 10000, `took ${ms} ms`);
    await sleep(1500);
    assert(tab.consoleErrors.length === 0, `console errors: ${tab.consoleErrors.join(' | ')}`);
    await tab.shot('big');
    // Seeking back and forth.
    const t1 = Date.now();
    await tab.eval('(() => { const s = document.getElementById("seek"); s.value = s.max; s.dispatchEvent(new Event("input", { bubbles: true })); })()');
    await tab.eval('(() => { const s = document.getElementById("seek"); s.value = 5; s.dispatchEvent(new Event("input", { bubbles: true })); })()');
    console.log(`     jump to the end and back: ${Date.now() - t1} ms`);
  });
}

const failed = results.filter((r) => !r.ok);
console.log(`\n${results.length - failed.length} of ${results.length} browser tests passed`);
process.exit(failed.length ? 1 : 0);
