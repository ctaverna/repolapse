// Rules about the page itself, checked on its files: what it may load, what it
// may use, and whether its colours can be read.

import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';

const web = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (name) => readFileSync(join(web, name), 'utf8');
const html = read('index.html');
const css = read('style.css');
const scripts = readdirSync(web).filter((f) => f.endsWith('.js')).map((f) => [f, read(f)]);

// ---- what the page may load -----------------------------------------------------

test('the page loads nothing from another site', () => {
  for (const [name, text] of [['index.html', html], ['style.css', css], ...scripts]) {
    // Strip comments, which may name sites.
    const code = text.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '').replace(/<!--[\s\S]*?-->/g, '');
    const urls = code.match(/https?:\/\/[^\s"'`)<>]+/g) || [];
    // The only address a script may hold is the one in a message to the visitor.
    // The one exception: stats.js, which names the address of the count (and no other).
    const allowed = name.endsWith('stats.js') ? /^https:\/\/www\.google-analytics\.com\/mp\/collect$/ : /(?!)/;
    assert.deepEqual(urls.filter((u) => !/example\.org|^https:\/\/$/.test(u) && !allowed.test(u)), [], `${name} names a site`);
  }
  assert.ok(!/@import|url\(/.test(css), 'the style loads nothing');
  assert.ok(!/<link[^>]+href="https?:/.test(html) && !/<script[^>]+src="https?:/.test(html) && !/<img/.test(html));
});

test('the Content Security Policy is there and is tight', () => {
  const meta = html.match(/<meta http-equiv="Content-Security-Policy" content="([^"]+)"/);
  assert.ok(meta, 'a CSP meta tag');
  const policy = Object.fromEntries(meta[1].split(';').map((d) => d.trim()).filter(Boolean).map((d) => {
    const [name, ...values] = d.split(/\s+/);
    return [name, values];
  }));
  assert.deepEqual(policy['default-src'], ["'none'"]);
  assert.deepEqual(policy['script-src'], ["'self'", "'wasm-unsafe-eval'"]);
  assert.deepEqual(policy['style-src'], ["'self'"]);
  assert.deepEqual(policy['connect-src'], ['https:', "'self'"]);
  assert.deepEqual(policy['base-uri'], ["'none'"]);
  assert.deepEqual(policy['form-action'], ["'none'"]);
  assert.ok(!/unsafe-inline|unsafe-eval'/.test(meta[1].replace("'wasm-unsafe-eval'", '')), 'no unsafe-inline, no unsafe-eval');
  assert.ok(!/<script(?![^>]*\bsrc=)[^>]*>/.test(html), 'no inline script');
  assert.ok(!/\sstyle=|\sonclick=|\son[a-z]+=/.test(html), 'no inline style or event attribute');
});

// ---- what the page may use ---------------------------------------------------------

test('no script puts text into the page as HTML, stores anything, or runs text', () => {
  const forbidden = [
    /\binnerHTML\b/, /\bouterHTML\b/, /\binsertAdjacentHTML\b/, /\bdocument\.write\b/, /\bsetHTML\b/,
    /\blocalStorage\b/, /\bsessionStorage\b/, /\bindexedDB\b/, /\bdocument\.cookie\b/, /\bcaches\b\./,
    /\beval\s*\(/, /\bnew Function\b/, /\bsetTimeout\s*\(\s*['"`]/, /\bXMLHttpRequest\b/, /\bsendBeacon\b/,
    /\bWebSocket\b/, /\bimportScripts\b/, /\bnavigator\.serviceWorker\b/,
  ];
  for (const [name, text] of scripts) {
    for (const re of forbidden) assert.ok(!re.test(text), `${name} uses ${re}`);
  }
});

test('the page sends nothing to anyone but the file it was asked to load', () => {
  const fetches = scripts.flatMap(([name, text]) => [...text.matchAll(/\bfetch\(([^)]*)\)/g)].map((m) => [name, m[1]]));
  assert.ok(fetches.length > 0);
  for (const [name, args] of fetches) {
    // Either the program itself, or the address that was checked.
    assert.ok(/repolapse\.wasm|\burl\b/.test(args), `${name}: fetch(${args})`);
  }
  // The file is requested with no cookie and no referrer.
  const player = read('player.js');
  assert.match(player, /credentials: 'omit'/);
  assert.match(player, /referrerPolicy: 'no-referrer'/);
  // The messages to another window: the end, with a type and a name; and,
  // in a frame with options=1, the choices, with a type, the lists, the style,
  // the pace and the length, and nothing else. A choice of the panel sends the
  // same message, so there are three places that send and one that builds it.
  const posts = [...player.matchAll(/postMessage\(([^;]*)\);/g)].map((m) => m[1]);
  assert.equal(posts.length, 3);
  assert.match(posts[0], /\{ type: 'repolapse-ended', name: state\.info\.name \}/);
  assert.match(posts[1], /^optionsMessage\(\), '\*'$/);
  assert.match(posts[2], /^optionsMessage\(\), '\*'$/);
  const build = player.match(/function optionsMessage\(\) \{([\s\S]*?)\n\}/)[1];
  assert.match(build, /const message = \{ type: 'repolapse-options' \};\n\s*for \(const group of Object\.keys\(choices\)\) message\[group\] = params\[group\];/);
  assert.deepEqual([...build.matchAll(/message\.(\w+) =/g)].map((m) => m[1]), ['style', 'pace', 'duration']);
});

test('the page does not try to keep itself out of a frame', () => {
  for (const [name, text] of scripts) {
    assert.ok(!/top\.location|window\.top\b|frameElement/.test(text), `${name} looks at its frame`);
  }
});

// ---- accessibility -----------------------------------------------------------------

test('every control has a name and a real element behind it', () => {
  for (const id of ['play', 'restart', 'fullscreen', 'open-small']) {
    assert.match(html, new RegExp(`<button[^>]*id="${id}"[^>]*aria-label="[^"]+"`), `${id} has a name`);
  }
  assert.match(html, /<input type="range"[^>]*aria-label="[^"]+"/);
  assert.match(html, /<canvas[^>]*role="img"[^>]*aria-label="[^"]+"/);
  assert.match(html, /id="summary"[^>]*aria-live="polite"/);
  assert.match(html, /<html lang="en">/);
  assert.match(html, /<meta name="viewport"/);
});

test('controls are at least 44 pixels high, and there is a visible focus', () => {
  assert.match(css, /button\s*\{[^}]*min-height:\s*44px/);
  assert.match(css, /min-width:\s*44px/);
  assert.match(css, /#seek\s*\{[^}]*height:\s*44px/);
  assert.match(css, /button:focus-visible/);
  assert.match(css, /prefers-reduced-motion/);
});

// ---- colours -------------------------------------------------------------------------

function luminance([r, g, b]) {
  const f = (v) => {
    const c = v / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
}

function contrast(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

function rgb(hex) {
  const h = hex.replace('#', '');
  return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16));
}

function schemes() {
  const root = css.match(/:root\s*\{([^}]*)\}/)[1];
  const light = css.match(/prefers-color-scheme:\s*light\)\s*\{\s*:root\s*\{([^}]*)\}/)[1];
  const vars = (block) => Object.fromEntries([...block.matchAll(/--([a-z]+):\s*(#[0-9a-fA-F]{6})/g)].map((m) => [m[1], rgb(m[2])]));
  const dark = vars(root);
  return { dark, light: { ...dark, ...vars(light) } };
}

test('text and controls have enough contrast, in the dark and the light scheme', () => {
  for (const [scheme, c] of Object.entries(schemes())) {
    const need = (a, b, min, what) => {
      const got = contrast(c[a], c[b]);
      assert.ok(got >= min, `${scheme}: ${what} is ${got.toFixed(2)}, needs ${min}`);
    };
    need('text', 'panel', 4.5, 'text on the panel');
    need('muted', 'panel', 4.5, 'secondary text on the panel');
    need('error', 'panel', 4.5, 'error text on the panel');
    need('bg', 'accent', 4.5, 'text on the main button');
    need('accent', 'panel', 3, 'the accent against the panel');
    need('focus', 'panel', 3, 'the focus ring against the panel');
    need('line', 'panel', 1.2, 'the border against the panel'); // decoration only
  }
});

// ---- the link parameters of the filters and the highlight ------------------------------

test('what a link says about filters and the highlight reaches the page only as text', () => {
  const player = read('player.js');
  // The messages have a place that is announced, and a way to be dismissed.
  assert.match(html, /<div id="notice" role="status" aria-live="polite" hidden>/);
  assert.match(html, /<button[^>]*id="notice-close"[^>]*aria-label="[^"]+"/);
  // Each message is a paragraph whose text is set with textContent, from a list of strings.
  const fn = player.match(/function showNotices\(list\) \{[\s\S]*?\n\}\n/)[0];
  assert.match(fn, /createElement\('p'\)/);
  assert.match(fn, /line\.textContent = text;/);
  assert.ok(!/innerHTML|insertAdjacent|outerHTML/.test(fn));
  // The patterns and the name go to the program as values, not into the page.
  assert.match(player, /exclude: params\.exclude, only: params\.only, highlight: params\.highlight/);
  assert.match(player, /showNotices\(\[\.\.\.params\.warnings, \.\.\.info\.notices\]\)|start\(info, \[\.\.\.params\.warnings, \.\.\.info\.notices\]\)/);
  // They are not written back into the address: the address keeps what the visitor typed.
  assert.ok(!/searchParams\.set\('(exclude|only|highlight)'/.test(player));
});
