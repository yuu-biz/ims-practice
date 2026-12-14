// check-html.js opens every deck that "go run ./cmd/slides build" wrote
// in a headless Chromium, in the check mode of the HTML (?check), and
// fails when the browser drew text larger than its box on any slide. The
// check mode also draws every step of every scene and reports a panel
// whose text does not fit, a node whose name is wider than its box, and
// a label of a message that covers a node or another label. The
// generator measures text with fixed widths; this measures it with the
// fonts that the machine has.
//
// It also fails when the browser drew more than 1% of the glyphs of a
// deck in fonts that the style sheet of the deck does not name: without
// the fonts of the decks the browser falls back to others, and a check
// with those says nothing about the slides. A symbol that none of the
// named fonts has, such as the "⊕" of the VoLTE deck, is drawn from
// another font on any machine; it is listed but does not fail.
//
// Then it steps through each deck that has scenes: forward from the
// first slide to the last step, back to the first, and once more by
// opening the address of every state, in another order. Each state has
// to look the same each way: the same events drawn and in the same
// state, the same nodes in focus, the same text and fields, the same
// view. It also fails when the page asks the network for anything.
//
// Run it in slides/ after the build, with Playwright and its Chromium
// installed (it loads nothing else):
//
//	node check-html.js [dist]
//
// A managed browser can set CHROMIUM_PATH to its executable and
// SLIDES_CHECK_BASE_URL to the local server serving that same dist (ending
// in /). Only the deck document itself may be requested in either mode.
'use strict';

const fs = require('fs');
const path = require('path');
const { pathToFileURL } = require('node:url');
const { chromium } = require('playwright');

// The elements whose fonts are read: every text box, table cell and
// piece of code, and the text of the scenes: their headings, the text
// of the steps, the fields and the labels of the diagrams.
const textElements = '.box p, td, th, code, .mono, .scene h2, .scene .lead, .action, .step p, .fields h4, .fields dt, .fields dd, .diagram text';

async function fontsOf(page, client) {
  const { root } = await client.send('DOM.getDocument', { depth: -1 });
  const { nodeIds } = await client.send('DOM.querySelectorAll', { nodeId: root.nodeId, selector: textElements });
  const used = new Map();
  for (const nodeId of nodeIds) {
    const [{ fonts }, { computedStyle }] = await Promise.all([
      client.send('CSS.getPlatformFontsForNode', { nodeId }),
      client.send('CSS.getComputedStyleForNode', { nodeId }),
    ]);
    const family = computedStyle.find((p) => p.name === 'font-family').value;
    const named = family.split(',').map((f) => f.trim().replace(/^["']|["']$/g, '').toLowerCase());
    for (const font of fonts) {
      const name = font.familyName;
      const entry = used.get(name) || { glyphs: 0, named: false };
      entry.glyphs += font.glyphCount;
      entry.named = entry.named || named.includes(name.toLowerCase());
      used.set(name, entry);
    }
  }
  return used;
}

// stateOf describes what the current slide shows, for comparing the
// ways of reaching a state.
function stateOf() {
  // The page runs this function alone, so it holds its own helpers.
  const box = (e) => {
    const r = e.getBoundingClientRect();
    return Math.round(r.width * 10) / 10 + 'x' + Math.round(r.height * 10) / 10;
  };
  const s = document.querySelector('#stage > .slide:not([hidden])');
  const svg = s.querySelector('svg.diagram');
  const shown = (list) => Array.from(list).filter((e) => !e.hidden).map((e) => e.dataset.step || e.dataset.id).join(',');
  return [
    location.hash,
    Array.from(s.querySelectorAll('.event')).map((g) => g.dataset.id + ':' + g.dataset.state).join(','),
    Array.from(s.querySelectorAll('.world .node')).map((g) => g.dataset.id + ':' + g.dataset.state).join(','),
    // The inside of the open node: where its frame is and how large, so
    // that a frame cut short in its growing or its moving shows.
    Array.from(s.querySelectorAll('.interior'), (i) => {
      const f = i.querySelector('.frame');
      return i.dataset.id + ':' + i.dataset.state + (i.dataset.state === 'open'
        ? ' ' + i.getAttribute('transform') + ' ' + ['x', 'y', 'width', 'height'].map((k) => Number(f.getAttribute(k)).toFixed(1)).join(',') : '');
    }).join(','),
    // Nothing of a change under way is left: no value waiting to appear
    // or replaced, no message waiting to be sent, no node half open.
    s.querySelectorAll('.pending, .veiled, .unsent, .popped, .ghost, .opening, .emptying, .traveller').length,
    shown(s.querySelectorAll('.panel .step')),
    shown(s.querySelectorAll('.panel .detail .fields')),
    svg ? svg.getAttribute('viewBox') : '',
    // The height that the narrow layout gives the diagram comes from
    // --aspect, so it has to follow the view as well.
    svg ? svg.style.getPropertyValue('--aspect') + ' ' + box(svg) : '',
  ].join('|');
}

// checkMotion steps through the registration deck with the clock of
// the browser in hand, and fails when the motion is out of the order of
// cause and effect or leaves anything behind: a signal travels before
// its label appears; a node opens after the view has moved, grows out of
// its box and only then shows what it holds; it closes before the view
// moves away; stepping faster than the motion, or stopping it, ends in
// the state that the address of the step opens.
async function checkMotion(browser, url) {
  const page = await browser.newPage({ reducedMotion: 'no-preference' });
  const inside = () => page.evaluate(() => {
    const i = document.querySelector('#stage > .slide:not([hidden]) .interior[data-id="scscf"]');
    const f = i.querySelector('.frame');
    return { state: i.dataset.state, opening: i.classList.contains('opening'), emptying: i.classList.contains('emptying'),
      grown: Number(f.getAttribute('width')) >= Number(i.dataset.w) - 0.5,
      waiting: document.querySelectorAll('#stage > .slide:not([hidden]) .pending').length };
  });
  // A goto that changes only the hash of the address does not load the
  // page again: it returns once the address has changed, and the page
  // shows the step later, when its hashchange event runs. A key pressed
  // in between would step from the state before, so visit waits until the
  // page shows the step of the address.
  const visit = async (hash) => {
    await page.goto(url + hash);
    const [scene, step] = hash.slice(1).split('/');
    const shown = (want) => {
      const slide = document.querySelector('#stage > .slide:not([hidden])');
      const text = slide ? slide.querySelector('.panel .step:not([hidden])') : null;
      const now = (slide ? slide.id.replace(/^slide-/, '') : '') + '/' + (text ? text.dataset.step : '');
      return want ? now === want : now;
    };
    try {
      await page.waitForFunction(shown, scene + '/' + step, { timeout: 5000 });
    } catch (e) {
      throw new Error('the page did not show ' + hash + ' within 5 s of opening it; it shows ' + await page.evaluate(shown).catch(() => '(unknown)'));
    }
  };
  try {
    await page.clock.install();
    await visit('#challenge/assign');
    await page.clock.pauseAt(new Date(Date.now() + 1000));
    await page.keyboard.press('ArrowRight');
    await page.clock.runFor(80);
    const dot = page.locator('.traveller');
    if (await dot.count() !== 1) throw new Error('expected an in-flight MAA');
    await page.keyboard.press('m');
    const stopped = await page.evaluate(stateOf);
    if (await dot.count()) throw new Error('traveller survived reduced motion');
    await page.clock.runFor(700);
    if (await page.evaluate(stateOf) !== stopped) throw new Error('camera moved after stopping');
    await page.reload();
    if (await page.evaluate(stateOf) !== stopped) throw new Error('stopped state differs from direct link');
    await page.keyboard.press('m');
    await visit('#challenge/assign');
    await page.keyboard.press('ArrowRight');
    await page.keyboard.press('ArrowLeft');
    await visit('#routes/path');
    await page.clock.runFor(700);
    if (await dot.count()) throw new Error('old signal survived navigation');

    // Replay uses the authored predecessor, even when the URL opened
    // directly on MAA. Backgrounding settles that same stop and cancels
    // the next autoplay tick.
    await visit('#challenge/maa');
    const landed = await page.evaluate(stateOf);
    await page.locator('#replay').click();
    await page.clock.runFor(80);
    if (await dot.count() !== 1) throw new Error('replay did not send MAA again');
    await page.keyboard.press('p');
    await page.evaluate(() => {
      Object.defineProperty(document, 'hidden', { configurable: true, value: true });
      document.dispatchEvent(new Event('visibilitychange'));
      delete document.hidden;
      document.dispatchEvent(new Event('visibilitychange'));
    });
    await page.clock.runFor(24000);
    if (await page.evaluate(stateOf) !== landed || await page.locator('#play').getAttribute('aria-pressed') !== 'false') {
      throw new Error('background replay did not settle on the linked MAA');
    }

    // The S-CSCF opens: the view moves first, then the frame grows out
    // of the box, then the values come.
    await visit('#challenge/maa');
    await page.keyboard.press('ArrowRight');
    await page.clock.runFor(100);
    let s = await inside();
    if (s.state !== 'closed') throw new Error('the S-CSCF opened before the view moved to it');
    await page.clock.runFor(600);
    s = await inside();
    if (s.state !== 'open' || !s.opening || s.grown) throw new Error('the S-CSCF did not grow out of its box after the view moved: ' + JSON.stringify(s));
    if (s.waiting === 0) throw new Error('the values of the S-CSCF came before it had opened');
    await page.clock.runFor(3000);
    s = await inside();
    if (s.opening || !s.grown || s.waiting) throw new Error('the S-CSCF did not end open: ' + JSON.stringify(s));

    // Stepping faster than the motion ends where the address opens.
    await visit('#challenge/maa');
    for (let i = 0; i < 3; i++) await page.keyboard.press('ArrowRight');
    await page.clock.runFor(4000);
    const fast = await page.evaluate(stateOf);
    await page.reload();
    if (await page.evaluate(stateOf) !== fast) throw new Error('fast stepping left another state than the address of the step opens:\n' + fast);

    // The S-CSCF closes before the view moves away from it.
    await visit('#challenge/challenge-401');
    await page.keyboard.press('ArrowRight');
    await page.clock.runFor(100);
    s = await inside();
    if (s.state !== 'open' || !s.emptying) throw new Error('the S-CSCF did not close in place first: ' + JSON.stringify(s));
    await page.clock.runFor(3000);
    if ((await inside()).state !== 'closed') throw new Error('the S-CSCF did not end closed');
  } finally {
    await page.close();
  }
}

// A real click scrolls the controls into view on a phone. The destination
// and its transfer must be visible again, without taking keyboard focus.
async function checkLandscapeControls(browser, url) {
  for (const viewport of [{ width: 640, height: 360 }, { width: 844, height: 390 }]) {
    const page = await browser.newPage({ viewport, reducedMotion: 'no-preference' });
    try {
      await page.clock.install();
      await page.goto(url + '#challenge/nonce');
      for (const control of ['next', 'replay']) {
        await page.locator('#' + control).click();
        await page.clock.runFor(180);
        const visible = await page.evaluate(() => {
          const slide = document.querySelector('#stage > .scene:not([hidden])');
          const title = slide.querySelector('.action:not([hidden])').getBoundingClientRect();
          const diagram = slide.querySelector('.diagram').getBoundingClientRect();
          return title.top >= 0 && diagram.bottom <= innerHeight + 1;
        });
        if (!visible || !page.url().endsWith('#challenge/store')) {
          throw new Error(viewport.width + 'px: ' + control + ' left the active exchange outside the viewport');
        }
        if (await page.evaluate(() => document.activeElement.id) !== control) {
          throw new Error(viewport.width + 'px: ' + control + ' lost focus');
        }
      }
      await page.keyboard.press('r');
      const readingPosition = await page.evaluate(() => {
        scrollTo(0, 600);
        return scrollY;
      });
      await page.evaluate(() => { location.hash = '#challenge/maa'; });
      await page.clock.runFor(50);
      if (await page.evaluate(() => scrollY) !== readingPosition) {
        throw new Error('navigation scrolled the reading view');
      }
    } finally {
      await page.close();
    }
  }
}

// checkReplacement steps to a value that takes the place of another in
// the VoLTE deck: the old value shows first and is struck through as the
// new one comes, and nothing of either is left over.
async function checkReplacement(browser, url) {
  const page = await browser.newPage({ reducedMotion: 'no-preference' });
  const ghosts = () => page.evaluate(() => Array.from(document.querySelectorAll('#stage > .slide:not([hidden]) .ghost'), (g) => g.classList.contains('struck')));
  try {
    await page.clock.install();
    await page.goto(url + '#precondition/update');
    await page.clock.pauseAt(new Date(Date.now() + 1000));
    await page.keyboard.press('ArrowRight');
    await page.clock.runFor(1900);
    let g = await ghosts();
    if (g.length !== 2 || g.some(Boolean)) throw new Error('the old values of volte12 do not show before they change: ' + JSON.stringify(g));
    await page.clock.runFor(500);
    g = await ghosts();
    if (g.length !== 2 || !g.every(Boolean)) throw new Error('the old values of volte12 are not struck through as the new ones come: ' + JSON.stringify(g));
    await page.clock.runFor(4000);
    if ((await ghosts()).length) throw new Error('replaced values were left behind');
  } finally {
    await page.close();
  }
}

// steps walks a deck forward, back and by address, and returns its
// problems.
async function steps(browser, url, viewport) {
  const context = await browser.newContext({ viewport, reducedMotion: 'reduce' });
  const problems = [];
  context.on('request', (r) => {
    if (r.url().split('#')[0] !== url) problems.push('asks the network for ' + r.url());
  });
  const page = await context.newPage();
  page.on('pageerror', (e) => problems.push('script error: ' + e));
  await page.goto(url);
  const scenes = await page.evaluate(() => document.querySelectorAll('#stage > .scene').length);
  if (scenes === 0) {
    await context.close();
    return { states: 0, problems };
  }
  const forward = [];
  for (;;) {
    forward.push(await page.evaluate(stateOf));
    if (await page.evaluate(() => document.getElementById('next').disabled)) break;
    await page.keyboard.press('ArrowRight');
  }
  for (let i = forward.length - 1; i >= 0; i--) {
    const state = await page.evaluate(stateOf);
    if (state !== forward[i]) problems.push('stepping back to ' + forward[i].split('|')[0] + ' shows another state');
    await page.keyboard.press('ArrowLeft');
  }
  const order = visitingOrder(forward.length);
  for (const i of order) {
    await page.goto(url + forward[i].split('|')[0]);
    // Only the address changed, so the page has not loaded again: a link
    // or a reload loads it from the start.
    await page.reload();
    if ((await page.evaluate(stateOf)) !== forward[i]) problems.push('opening ' + forward[i].split('|')[0] + ' shows another state than stepping to it');
  }
  await page.goto(url + '#no-such-scene/no-step');
  if (!(await page.evaluate(stateOf)).startsWith(forward[0].split('|')[0])) problems.push('an unknown address does not open the first slide');
  await context.close();
  return { states: forward.length, opened: order.length, problems };
}

function gcd(a, b) {
  return b === 0 ? a : gcd(b, a % b);
}

// visitingOrder is every index below length once, in an order that is
// neither forward nor back: a stride round the deck that shares no
// factor with its length, so that it comes back to the start only after
// it has met every state.
function visitingOrder(length) {
  let stride = 7;
  while (length > 1 && gcd(stride, length) !== 1) stride++;
  const order = Array.from({ length }, (_, i) => (i * stride) % length);
  if (new Set(order).size !== length) throw new Error(`the order of ${length} states misses some: ${order}`);
  return order;
}

// Published numeric links still open the original reference pages after
// the rollback scene was inserted ahead of them.
async function checkCallReferenceLinks(browser, url, lang) {
  const titles = lang === 'ja'
    ? ['参照', 'コードの場所', '自分で動かす場合']
    : ['Reference', 'Where the code is', 'Running it yourself'];
  const page = await browser.newPage();
  try {
    for (const [i, title] of titles.entries()) {
      const hash = '#' + (20 + i);
      await page.goto(url + hash);
      await page.waitForFunction(({ hash, title }) => {
        const shown = document.querySelector('#stage .page:not([hidden])');
        return location.hash === hash && shown?.getAttribute('aria-label') === title
          && document.querySelector('#translation')?.hash === hash;
      }, { hash, title });
    }
  } finally {
    await page.close();
  }
}

async function main() {
  for (const length of [1, 2, 7, 14, 49, 105, 11]) visitingOrder(length);
  const dist = path.resolve(process.argv[2] || 'dist');
  const decks = fs.readdirSync(dist)
    .flatMap((lang) => fs.readdirSync(path.join(dist, lang)).filter((f) => f.endsWith('.html')).map((f) => path.join(dist, lang, f)))
    .sort();
  if (decks.length === 0) {
    console.error(`no deck in ${dist}; run "go run ./cmd/slides build" first`);
    process.exit(2);
  }
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH });
  let failed = false;
  try {
    for (const file of decks) {
      const relative = path.relative(dist, file).split(path.sep).join('/');
      const url = process.env.SLIDES_CHECK_BASE_URL
        ? new URL(relative, process.env.SLIDES_CHECK_BASE_URL).href
        : pathToFileURL(file).href;
      if (path.basename(file) === '04-registration.html') {
        await checkMotion(browser, url);
        await checkLandscapeControls(browser, url);
      }
      if (path.basename(file) === '05-call.html') await checkCallReferenceLinks(browser, url, path.basename(path.dirname(file)));
      if (path.basename(file) === '09-volte.html') await checkReplacement(browser, url);
      const page = await browser.newPage({ viewport: { width: 1280, height: 720 } });
      await page.goto(url + '?check');
      await page.evaluate(() => document.fonts.ready);
      const report = await page.textContent('#check');
      const client = await page.context().newCDPSession(page);
      await client.send('DOM.enable');
      await client.send('CSS.enable');
      const fonts = await fontsOf(page, client);
      const name = path.relative(dist, file);
      const overflow = parseInt(report, 10);
      const unnamed = [...fonts].filter(([, f]) => !f.named);
      const glyphs = [...fonts].reduce((sum, [, f]) => sum + f.glyphs, 0);
      const fallback = unnamed.reduce((sum, [, f]) => sum + f.glyphs, 0);
      const list = [...fonts].map(([n, f]) => `${n} ${f.glyphs}`).join(', ');
      if (Number.isNaN(overflow) || overflow > 0 || fallback > glyphs / 100) {
        failed = true;
      }
      console.log(`${name}: ${report.split('\n')[0]}; fonts: ${list}`);
      for (const line of report.split('\n').slice(1).filter(Boolean)) {
        console.log('  ' + line);
      }
      if (unnamed.length > 0) {
        console.log(`  ${fallback} of ${glyphs} glyphs in fonts that the deck does not name: ` + unnamed.map(([n]) => n).join(', '));
      }
      await page.close();
      // A wide window, and a phone, where the diagram takes the width
      // of the screen and its height comes from --aspect.
      for (const [label, viewport] of [['wide', { width: 1280, height: 720 }], ['narrow', { width: 390, height: 844 }]]) {
        const walk = await steps(browser, url, viewport);
        if (walk.states > 0) {
          console.log(`  ${walk.states} states on a ${label} window, ${walk.opened} of them opened by address, the same forward, back and by address`.replace('the same', walk.problems.length ? 'not all the same' : 'the same'));
        }
        for (const p of walk.problems) {
          console.log(`  (${label}) ${p}`);
          failed = true;
        }
      }
    }
  } finally {
    await browser.close();
  }
  if (failed) {
    console.log('FAIL');
    process.exit(1);
  }
  console.log(`${decks.length} decks: no box overflows, the fonts that each deck names drew its text, every step of every scene looks the same however it is reached, and no additional resources are requested`);
}

main().catch((err) => {
  console.error(err);
  process.exit(2);
});
