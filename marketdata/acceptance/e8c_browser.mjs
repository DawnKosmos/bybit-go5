// E8c visible-browser measurement harness (05, overlay 2026-12-22).
// WHY headed: Sebastian must be able to watch the click path live;
// --headless is never used. CDP drives the real Chromium on DISPLAY=:0.
import { spawn } from 'node:child_process';
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

const url = process.env.E8C_URL;
const chrome = process.env.E8C_CHROME || '/usr/bin/chromium';
const profile = process.env.E8C_PROFILE;
const outFile = process.env.E8C_OUT;
if (!url || !profile || !outFile) throw Error('E8C_URL, E8C_PROFILE, E8C_OUT required');

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const origin = new URL(url).origin;

class CDP {
  constructor(ws) {
    this.ws = ws;
    this.seq = 0;
    this.pending = new Map();
    this.listeners = new Map();
    ws.addEventListener('message', (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        if (msg.error) reject(Error(JSON.stringify(msg.error)));
        else resolve(msg.result);
      } else if (msg.method && this.listeners.has(msg.method)) {
        for (const fn of this.listeners.get(msg.method)) fn(msg.params);
      }
    });
  }
  send(method, params = {}) {
    const id = ++this.seq;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }
  on(method, fn) {
    if (!this.listeners.has(method)) this.listeners.set(method, []);
    this.listeners.get(method).push(fn);
  }
  async eval(expression) {
    const r = await this.send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
    if (r.exceptionDetails) throw Error('page eval: ' + JSON.stringify(r.exceptionDetails));
    return r.result.value;
  }
  close() { this.ws.close(); }
}

const proc = spawn(chrome, [
  `--remote-debugging-port=0`, `--user-data-dir=${profile}`,
  '--no-first-run', '--no-default-browser-check', '--disable-background-networking',
  '--disable-extensions', '--disable-component-update', '--disable-sync',
  '--disable-default-apps', '--no-proxy-server', '--window-size=1440,900', url,
], { env: process.env, stdio: ['ignore', 'pipe', 'pipe'] });
let chromeErr = '';
proc.stderr.on('data', (d) => { chromeErr += d.toString(); });

let cdp;
try {
  const portFile = join(profile, 'DevToolsActivePort');
  let port = 0;
  for (let i = 0; i < 200; i++) {
    if (existsSync(portFile)) {
      port = Number(readFileSync(portFile, 'utf8').split('\n')[0]);
      if (port > 0) break;
    }
    if (proc.exitCode !== null) throw Error('chromium exited early: ' + chromeErr.slice(-600));
    await sleep(50);
  }
  if (!port) throw Error('DevToolsActivePort missing: ' + chromeErr.slice(-600));
  let target;
  for (let i = 0; i < 100; i++) {
    const list = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
    target = list.find((t) => t.type === 'page' && t.url.startsWith(origin));
    if (target) break;
    await sleep(50);
  }
  if (!target) throw Error('page target not found on ' + origin);
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    ws.addEventListener('open', resolve, { once: true });
    ws.addEventListener('error', reject, { once: true });
  });
  cdp = new CDP(ws);
  await cdp.send('Page.enable');
  await cdp.send('Runtime.enable');
  await cdp.send('Network.enable');
  await cdp.send('Log.enable');

  const requests = [];
  const errors = [];
  const responseBytes = [];
  cdp.on('Network.requestWillBeSent', (p) => requests.push(p.request.url));
  cdp.on('Network.loadingFinished', (p) => responseBytes.push(p.encodedDataLength));
  cdp.on('Runtime.exceptionThrown', (p) => errors.push(p.exceptionDetails.text));
  cdp.on('Log.entryAdded', (p) => {
    if (p.entry.level === 'error') errors.push(p.entry.text);
  });

  // WHY cold start measured in-page from document start to first populated
  // navigation view (9 views + capability data), not from an external timer.
  await cdp.send('Page.addScriptToEvaluateOnNewDocument', { source: `
    window.__mdBoot = performance.now();
    window.__mdLast = null;
    const bootCheck = () => {
      if (window.__mdColdMs === undefined &&
          document.querySelectorAll('nav.md-nav button').length >= 9 &&
          document.body && document.body.innerText.includes('bybit.spot.bars.pt1m')) {
        window.__mdColdMs = performance.now() - window.__mdBoot;
      }
    };
    new MutationObserver(bootCheck).observe(document, { childList: true, subtree: true, characterData: true });
    document.addEventListener('DOMContentLoaded', bootCheck);
    // WHY double RAF: resolve only after the browser has actually painted.
    window.__mdWatch = (predicate) => new Promise((resolve) => {
      const start = performance.now();
      const tick = () => {
        if (predicate()) requestAnimationFrame(() => requestAnimationFrame(() => resolve(performance.now() - start)));
        else requestAnimationFrame(tick);
      };
      tick();
    });
    window.__mdRecord = (predicate) => {
      window.__mdWatch(predicate).then((ms) => { window.__mdLast = ms; })
        .catch((e) => { window.__mdWatchErr = String(e); });
    };
  ` });
  await cdp.send('Page.reload', { ignoreCache: true });
  const waitValue = async (expr, timeout = 20000) => {
    const end = Date.now() + timeout;
    while (Date.now() < end) {
      const v = await cdp.eval(expr);
      if (v !== null && v !== undefined) return v;
      await sleep(25);
    }
    let diag = '';
    try {
      diag = await cdp.eval(`JSON.stringify({text: document.body.innerText.slice(0, 300),
        canvas: document.querySelectorAll('canvas').length,
        heat: !!document.querySelector('div[aria-label="Volumen-Heatmap"] canvas'),
        rows: document.querySelectorAll('.md-table tbody tr').length,
        last: window.__mdLast, watchErr: window.__mdWatchErr})`);
    } catch {}
    console.error('DIAG', diag, 'ERRORS', errors, 'REQ', requests.slice(-6));
    throw Error('timeout waiting for ' + expr);
  };
  const coldMs = await waitValue('window.__mdColdMs ?? null');
  const navClick = (label) => `Array.from(document.querySelectorAll('nav.md-nav button'))
    .find((b) => b.textContent.trim() === ${JSON.stringify(label)}).click()`;

  // WHY 100 instrument options: the table is virtualized, so DOM rows are
  // bounded by the viewport; verify the full local option list via the
  // same-origin API plus at least one rendered instrument button.
  await cdp.eval(navClick('Quellen und Märkte'));
  const optionCount = await waitValue(`(async () => {
    for (let i = 0; i < 200; i++) {
      const r = await fetch('/api/v1/instruments_list', {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': 'tok' },
        body: JSON.stringify({ capabilityId: 'bybit.spot.bars.pt1m', discoveryVersion: 'local' }),
      });
      const j = await r.json();
      const n = j.result?.items?.length ?? 0;
      if (n >= 100 && document.querySelectorAll('button.md-btn').length > 0) return n;
      await new Promise((done) => setTimeout(done, 25));
    }
    return null;
  })()`);

  // WHY warm chart switches: leave chart and wait for canvas unmount before
  // returning, so every measurement is a real visible remount + data render.
  const chartReady = `() => !!document.querySelector('canvas') &&
    document.querySelectorAll('.md-table tbody tr').length > 0`;
  await cdp.eval(`(() => { window.__mdLast = null;
    window.__mdRecord(${chartReady});
    ${navClick('Chart')}; })()`);
  const firstChart = await waitValue('window.__mdLast');
  const chartSwitches = [];
  for (let i = 0; i < 30; i++) {
    await cdp.eval(navClick('Quellen und Märkte'));
    await waitValue('document.querySelectorAll("canvas").length === 0 ? 1 : null');
    await cdp.eval(`(() => { window.__mdLast = null;
      window.__mdRecord(${chartReady});
      ${navClick('Chart')}; })()`);
    chartSwitches.push(await waitValue('window.__mdLast'));
  }
  // WHY local selection: heatmap toggle is pure local state; warm up its
  // lazy ECharts chunk once, then time 30 local toggles to painted canvas.
  const heatBtn = `Array.from(document.querySelectorAll('button.md-btn'))
    .find((b) => b.textContent.includes('Verteilungs-Heatmap')).click()`;
  const heatOn = `!!document.querySelector('div[aria-label="Volumen-Heatmap"] canvas')`;
  await cdp.eval(`(() => { window.__mdLast = null; window.__mdRecord(() => ${heatOn});
    ${heatBtn}; })()`);
  await waitValue('window.__mdLast');
  const localSelections = [];
  for (let i = 0; i < 30; i++) {
    const wantOn = i % 2 === 1; // warm-up left it ON, so first toggle turns OFF
    await cdp.eval(`(() => { window.__mdLast = null; window.__mdRecord(() => ${heatOn} === ${wantOn});
      ${heatBtn}; })()`);
    localSelections.push(await waitValue('window.__mdLast'));
  }

  // WHY ten mount/unmount cycles: use the documented mount contract,
  // checking canvas/root cleanup and zero active intervals after each cycle.
  const cycles = await cdp.eval(`(async () => {
    const m = window.__mdMount;
    const active = { intervals: 0 };
    const origSet = window.setInterval;
    const origClear = window.clearInterval;
    const ids = new Set();
    window.setInterval = (...a) => { const id = origSet(...a); ids.add(id); return id; };
    window.clearInterval = (id) => { ids.delete(id); return origClear(id); };
    let clean = true;
    for (let i = 0; i < 10; i++) {
      m.cleanup();
      if (document.querySelectorAll('canvas').length !== 0 || m.target.children.length !== 0 || ids.size !== 0) clean = false;
      m.cleanup = m.mount(m.target, m.cfg);
    }
    m.cleanup();
    const endClean = document.querySelectorAll('canvas').length === 0 && m.target.children.length === 0 && ids.size === 0;
    window.setInterval = origSet;
    window.clearInterval = origClear;
    return { clean, endClean };
  })()`);

  const external = requests.filter((u) => /^https?:/.test(u) && !u.startsWith(origin));
  const p95 = (xs) => {
    const s = [...xs].sort((a, b) => a - b);
    return s[Math.max(0, Math.ceil(0.95 * s.length) - 1)];
  };
  const apiMax = Math.max(0, ...responseBytes);
  const result = {
    coldMs, firstChart, optionCount, chartSwitches, localSelections,
    chartP95: p95(chartSwitches), selectionP95: p95(localSelections),
    mountCycles: cycles, requests: requests.length, external, errors, apiMax,
    chromeVersion: (await cdp.send('Browser.getVersion')).product,
    passed: coldMs < 2000 && p95(chartSwitches) < 500 && p95(localSelections) < 100 &&
      cycles.clean && cycles.endClean && external.length === 0 && errors.length === 0,
  };
  writeFileSync(outFile, JSON.stringify(result, null, 2));
  console.log('E8C-BROWSER', JSON.stringify({
    coldMs, chartP95: result.chartP95, selectionP95: result.selectionP95,
    cycles, external: external.length, errors: errors.length, passed: result.passed,
  }));
  cdp.close();
} finally {
  proc.kill('SIGTERM');
  await sleep(300);
  if (proc.exitCode === null) proc.kill('SIGKILL');
}
