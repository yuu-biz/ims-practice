package html

// script moves through the slides and the steps of their scenes. Each
// step is drawn from its complete state in the data of the page, never
// from the step before it, so stepping forward, stepping back, choosing
// a slide and opening an address all end in the same picture. The
// address holds the scene and the step (#select/uaa) or the number of a
// slide of blocks (#12), and is replaced, not pushed, at every step.
//
// Motion is short and follows cause and effect: the view glides to the
// part of the diagram that a step shows, then a packet travels along the
// message that the step adds, and only when it arrives do the label of
// the message, the work of the receiver and the card of its fields
// appear. With less motion, from the button or the setting of the
// system, all of it is left out: the step shows its end state at once,
// and nothing is lost.
//
// With "?check" in the address the page shows every slide, draws every
// step of every scene, and lists each box whose text the browser drew
// larger than the box, each name larger than its node and each label
// that covers a node or another label; a browser can so confirm the
// measure of the build with its own fonts.
const script = `(function () {
  'use strict';
  const data = JSON.parse(document.getElementById('data').textContent);
  const words = data.words;
  const scenes = data.scenes;
  const slides = Array.from(document.querySelectorAll('#stage > .slide'));
  const root = document.documentElement;
  let current = { slide: 0, step: 0 };
  let cameras = new WeakMap();
  // The events that each diagram drew in the step before: what a step
  // adds is what it draws and that one did not. A value of a closed node
  // is drawn but not seen; opening the node again shows it, not adds it.
  const drawn = new WeakMap();

  // The motion under way: its animation frames, its timers, the marker of a
  // travelling signal, and the function that puts the slide in the end
  // state of its step. Stopping the motion calls that function, so no
  // step is ever left half drawn, whatever cut the motion short.
  const frames = new Set();
  const timers = new Set();
  let traveller = null;
  let settle = null;

  function stopMotion() {
    frames.forEach(cancelAnimationFrame);
    frames.clear();
    timers.forEach(clearTimeout);
    timers.clear();
    if (traveller) traveller.remove();
    traveller = null;
    const end = settle;
    settle = null;
    if (end) end();
  }

  const still = () => root.classList.contains('still');

  // animate calls draw with the eased share of a change that takes ms
  // milliseconds, then done.
  function animate(ms, draw, done) {
    const start = performance.now();
    const tick = (now) => {
      const t = Math.min(1, (now - start) / ms);
      draw(t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2);
      if (t < 1) frames.add(requestAnimationFrame(tick)); else done();
    };
    frames.add(requestAnimationFrame(tick));
  }

  function wait(ms, done) {
    const id = setTimeout(() => { timers.delete(id); done(); }, ms);
    timers.add(id);
  }

  // run calls the phases of a change one after the other: each gets the
  // function that starts the next.
  function run(phases) {
    let i = 0;
    const next = () => { if (i < phases.length) phases[i++](next); };
    next();
  }

  const lerp = (a, b, e) => a.map((v, i) => v + (b[i] - v) * e);

  function setRect(rect, box) {
    ['x', 'y', 'width', 'height'].forEach((key, i) => rect.setAttribute(key, box[i].toFixed(2)));
  }

  function store(key, value) {
    try { if (value === undefined) return localStorage.getItem(key); localStorage.setItem(key, value); } catch (e) { return null; }
  }

  // ---- drawing one state ----------------------------------------------
  // A step is drawn in the order of cause and effect: an open node that
  // the step leaves closes back into its box; the view glides to what the
  // step is about; a node that the step opens grows out of its box into
  // its parts; a signal travels; and only when it has arrived do its
  // label, the work of the receiver, the values that change and the card
  // of the fields appear. A value that a node changes before it sends a
  // message changes first, and then the message leaves.
  function applyStep(slide, scene, k, animated) {
    const st = scene.steps[k];
    if (!slide.classList.contains('scene')) return;
    const svg = slide.querySelector('svg.diagram');
    const moving = animated && !still();
    const shown = svg.querySelector('.interior[data-state=open]');
    const target = st.open ? svg.querySelector('.interior[data-id="' + st.open + '"]') : null;
    const touched = new Set(st.open ? [st.open] : []);
    const before = drawn.get(svg) || [];
    drawn.set(svg, st.events.slice());
    const fresh = (id) => st.events.includes(id) && !before.includes(id);
    const added = [];
    const gone = [];
    const visible = [];
    let signal = null;
    for (const g of svg.querySelectorAll('.event')) {
      const id = g.dataset.id;
      const was = g.dataset.state;
      // A message to an open node is drawn to its part; the same message
      // to the closed node, to its box. A value and a flow show only in
      // their open node.
      const owner = g.dataset.open || (g.classList.contains('inner') ? g.closest('.interior').dataset.id : '');
      const here = owner ? owner === st.open : !(st.open && (g.dataset.alts || '').split(' ').includes(st.open));
      let state = 'off';
      if (here && st.events.includes(id)) state = id === st.active ? 'active' : 'done';
      g.dataset.state = state;
      if (g.classList.contains('value')) g.toggleAttribute('data-traced', (st.trace || []).includes(id));
      if (state !== 'off' && was === 'off') visible.push(g);
      if (state !== 'off' && fresh(id)) added.push(g);
      if (state === 'off' && before.includes(id) && !st.events.includes(id)) gone.push(g);
      if (state === 'active' && fresh(id) && g.querySelector('line.signal')) signal = g;
      if (state !== 'off' && g.dataset.nodes) g.dataset.nodes.split(' ').forEach((n) => touched.add(n));
    }
    for (const n of svg.querySelectorAll('.node')) {
      const id = n.dataset.id;
      n.dataset.state = (st.under || []).includes(id) ? 'under' : st.focus.includes(id) ? 'focus' : (st.focus.length && !touched.has(id) ? 'dim' : 'plain');
    }
    for (const div of slide.querySelectorAll('.head .action, .panel .step')) div.hidden = div.dataset.step !== st.id;
    for (const div of slide.querySelectorAll('.panel .detail .fields')) div.hidden = !st.detail.includes(div.dataset.id);
    slide.classList.toggle('without-fields', !slide.querySelector('.panel .detail .fields:not([hidden])'));
    const count = slide.querySelector('.panel .count');
    if (count) count.textContent = words.step + ' ' + (k + 1) + ' ' + words.of + ' ' + scene.steps.length;

    // The end state of the step: every change below is on the way to it.
    const camera = displayCamera(svg, st);
    const end = () => {
      for (const inner of svg.querySelectorAll('.interior')) {
        const open = inner === target;
        inner.dataset.state = open ? 'open' : 'closed';
        inner.classList.remove('opening', 'emptying');
        if (open) {
          inner.setAttribute('transform', 'translate(' + st.at[0] + ' ' + st.at[1] + ')');
          inner.dataset.from = st.from.join(' ');
        }
        setRect(inner.querySelector('.frame'), [0, 0, +inner.dataset.w, +inner.dataset.h]);
      }
      for (const g of svg.querySelectorAll('.pending, .popped, .arrived, .veiled, .unsent')) g.classList.remove('pending', 'popped', 'arrived', 'veiled', 'unsent');
      for (const g of svg.querySelectorAll('.ghost')) g.remove();
      slide.classList.remove('pending');
      setCamera(slide, svg, camera, st);
    };
    if (!moving || !svg.closest('.slide:not([hidden])')) { end(); return; }

    // What waits: the label of the signal, the processes and the values
    // that the step adds, the messages through the frame of a node that
    // opens, and the card of the fields.
    const opening = target && target !== shown ? target : null;
    const closing = shown && shown !== target ? shown : null;
    const values = added.filter((g) => g.classList.contains('value'));
    const waiting = added.filter((g) => g === signal || g.classList.contains('process') || g.classList.contains('value'));
    waiting.forEach((g) => g.classList.add('pending'));
    // A message is drawn when it leaves: its line comes with its moving marker.
    if (signal) signal.classList.add('unsent');
    // The messages through the frame of a node that opens come with it.
    const veiled = opening ? visible.filter((g) => g.classList.contains('through')) : [];
    veiled.forEach((g) => g.classList.add('veiled'));
    slide.classList.toggle('pending', waiting.length > 0);
    // A value that takes the place of another in its slot replaces it in
    // sight: the old one stays until the new one comes, then fades out.
    const ghosts = [];
    for (const g of gone) {
      if (!g.classList.contains('value') || !values.some((v) => v.dataset.slot === g.dataset.slot)) continue;
      const ghost = g.cloneNode(true);
      ghost.removeAttribute('data-id');
      ghost.setAttribute('class', 'ghost value');
      g.parentNode.insertBefore(ghost, g);
      ghosts.push(ghost);
    }
    const outgoing = signal && st.open && !signal.classList.contains('inner') && signal.dataset.nodes.split(' ')[0] === st.open;
    // The values that change show as they were for a moment first, so
    // that the change is seen.
    const change = (next) => {
      const swap = () => {
        ghosts.forEach((g) => g.classList.add('struck'));
        values.forEach((g) => { g.classList.remove('pending'); g.classList.add('popped'); });
        if (values.length || ghosts.length) wait(420, next); else next();
      };
      if (ghosts.length) wait(600, swap); else swap();
    };
    const phases = [];
    if (closing) phases.push((next) => closeInterior(closing, next));
    phases.push((next) => {
      if (target && !opening) moveInterior(target, st.at);
      moveCamera(slide, svg, camera, st, next);
    });
    if (opening) phases.push((next) => openInterior(opening, st, next));
    phases.push((next) => { veiled.forEach((g) => g.classList.remove('veiled')); next(); });
    if (outgoing) phases.push(change);
    if (signal) phases.push((next) => { signal.classList.remove('unsent'); travel(signal, Array.from(signal.querySelectorAll('line.signal')), next); });
    phases.push((next) => {
      waiting.filter((g) => !g.classList.contains('value')).forEach((g) => g.classList.remove('pending'));
      slide.classList.remove('pending');
      if (signal) arrive(svg, signal);
      if (outgoing) next(); else change(next);
    });
    phases.push(() => wait(450, () => { settle = null; end(); }));
    settle = end;
    run(phases);
  }

  // arrive marks the end of a signal: the node, or the part of an open
  // node, that takes it.
  function arrive(svg, signal) {
    let at = null;
    if (signal.dataset.part && signal.dataset.nodes.split(' ').pop() === signal.dataset.open) {
      at = svg.querySelector('.interior[data-id="' + signal.dataset.open + '"] .part[data-id="' + signal.dataset.part + '"]');
    } else if (!signal.classList.contains('inner')) {
      at = svg.querySelector('.node[data-id="' + signal.dataset.nodes.split(' ').pop() + '"]');
    }
    if (!at) return;
    at.classList.remove('arrived');
    void at.getBBox();
    at.classList.add('arrived');
  }

  // openInterior grows the frame of a node out of its box, and then shows
  // its parts and what they hold.
  function openInterior(inner, st, next) {
    const frame = inner.querySelector('.frame');
    const whole = [0, 0, +inner.dataset.w, +inner.dataset.h];
    inner.setAttribute('transform', 'translate(' + st.at[0] + ' ' + st.at[1] + ')');
    inner.dataset.from = st.from.join(' ');
    inner.classList.add('opening');
    inner.dataset.state = 'open';
    setRect(frame, st.from);
    animate(420, (e) => setRect(frame, lerp(st.from, whole, e)), () => {
      inner.classList.remove('opening');
      wait(260, next);
    });
  }

  // closeInterior hides what a node holds and shrinks its frame back into
  // its box.
  function closeInterior(inner, next) {
    const frame = inner.querySelector('.frame');
    const whole = [0, 0, +inner.dataset.w, +inner.dataset.h];
    const from = (inner.dataset.from || '0 0 0 0').split(' ').map(Number);
    inner.classList.add('emptying');
    wait(180, () => animate(380, (e) => setRect(frame, lerp(whole, from, e)), () => {
      inner.dataset.state = 'closed';
      inner.classList.remove('emptying');
      setRect(frame, whole);
      next();
    }));
  }

  // moveInterior moves an open frame that hangs under the rows of a
  // ladder down to the rows of the step, with the view.
  function moveInterior(inner, at) {
    const m = /translate\(([-\d.]+) ([-\d.]+)\)/.exec(inner.getAttribute('transform') || '');
    const from = m ? [+m[1], +m[2]] : at;
    if (from[0] === at[0] && from[1] === at[1]) return;
    animate(450, (e) => {
      const p = lerp(from, at, e);
      inner.setAttribute('transform', 'translate(' + p[0].toFixed(2) + ' ' + p[1].toFixed(2) + ')');
    }, () => inner.setAttribute('transform', 'translate(' + at[0] + ' ' + at[1] + ')'));
  }

  // A landscape phone has room for the current exchange and its immediate
  // neighbours. Keep both endpoints on screen with the sticky ladder heads.
  // Whole steps and open node interiors keep their authored framing.
  function displayCamera(svg, st) {
    const c = st.camera;
    if (!document.body.classList.contains('landscape') || st.whole || st.open || !svg.classList.contains('view-ladder')) return c;
    const active = svg.querySelector('.world > .event[data-state=active]');
    if (!active) return c;
    const box = active.getBBox();
    const head = svg.querySelector('.heads .node rect').getBBox();
    const height = Math.min(c[3], Math.max(c[2] * 0.38, head.y + head.height + box.height + 48));
    const y = Math.min(c[1] + c[3] - height, Math.max(c[1], box.y + box.height + 24 - height));
    return [c[0], y, c[2], height];
  }

  // setCamera shows the part of the diagram that a step shows. A label
  // that the view cuts is hidden; its line still shows where the message
  // comes from. Inactive map nodes cut by the frame are left out.
  function setCamera(slide, svg, c, st) {
    viewCamera(slide, svg, c, st);
    svg.setAttribute('viewBox', c.map((v) => Number(v).toFixed(2)).join(' '));
    const heads = svg.querySelector('.heads');
    if (heads) heads.setAttribute('transform', 'translate(0 ' + Number(c[1]).toFixed(2) + ')');
    cameras.set(svg, c.slice());
  }

  function viewCamera(slide, svg, target, st) {
    for (const node of svg.querySelectorAll('.world > .node')) {
      const box = node.querySelector('rect').getBBox();
      const cut = box.x < target[0] || box.y < target[1] ||
        box.x + box.width > target[0] + target[2] || box.y + box.height > target[1] + target[3];
      node.classList.toggle('clipped', cut && node.dataset.state === 'dim');
    }
    for (const g of svg.querySelectorAll('.world .event:not(.inner)')) {
      const pill = g.querySelector('.pill');
      if (!pill) continue;
      const b = pill.getBBox();
      g.classList.toggle('clipped', b.x < target[0] || b.y < target[1] || b.x + b.width > target[0] + target[2] || b.y + b.height > target[1] + target[3]);
    }
    // The narrow layout gives the diagram the height that --aspect says.
    // It follows the target of the move, not the view in between, so the
    // box changes once, when the move starts, and the same stage has the
    // same box however it was reached.
    svg.style.setProperty('--aspect', (target[2] / target[3]).toFixed(3));
  }

  function moveCamera(slide, svg, target, st, done) {
    const from = cameras.get(svg);
    viewCamera(slide, svg, target, st);
    if (!from || from.every((v, i) => v === target[i])) { setCamera(slide, svg, target, st); done(); return; }
    const heads = svg.querySelector('.heads');
    animate(450, (e) => {
      const c = lerp(from, target, e);
      svg.setAttribute('viewBox', c.map((v) => v.toFixed(2)).join(' '));
      if (heads) heads.setAttribute('transform', 'translate(0 ' + c[1].toFixed(2) + ')');
      cameras.set(svg, c);
    }, () => { setCamera(slide, svg, target, st); done(); });
  }

  // A directional marker runs along a message or a flow that a step adds, from its
  // sender to its receiver.
  function travel(group, lines, done) {
    if (!lines.length) { done(); return; }
    const segments = lines.map((line) => ['x1', 'y1', 'x2', 'y2'].map((key) => +line.getAttribute(key)));
    const packet = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    packet.setAttribute('d', 'M -10,-6 L 8,0 -10,6 -6,0 Z');
    packet.setAttribute('class', 'traveller');
    packet.setAttribute('aria-hidden', 'true');
    group.appendChild(packet);
    traveller = packet;
    const start = performance.now();
    const step = (now) => {
      const position = (now - start) / 550;
      if (position >= segments.length) { packet.remove(); traveller = null; done(); return; }
      const i = Math.floor(position);
      const [x1, y1, x2, y2] = segments[i];
      const x = x1 + (x2 - x1) * (position - i);
      const y = y1 + (y2 - y1) * (position - i);
      const angle = Math.atan2(y2 - y1, x2 - x1) * 180 / Math.PI;
      packet.setAttribute('transform', 'translate(' + x + ' ' + y + ') rotate(' + angle + ')');
      frames.add(requestAnimationFrame(step));
    };
    step(start);
  }

  // ---- moving between states ------------------------------------------
  function clamp(pos) {
    const slide = Math.max(0, Math.min(scenes.length - 1, pos.slide));
    const step = Math.max(0, Math.min(scenes[slide].steps.length - 1, pos.step));
    return { slide, step };
  }

  function revealStage(slide) {
    if (!document.body.classList.contains('narrow') || document.body.classList.contains('reading') ||
        !document.getElementById('drawer').hidden) return;
    slide.scrollIntoView({ block: 'start', behavior: 'instant' });
  }

  function show(pos, animate) {
    stopMotion();
    pos = clamp(pos);
    const changed = pos.slide !== current.slide;
    const oneStepForward = !changed && pos.step === current.step + 1;
    current = pos;
    slides.forEach((s, i) => { s.hidden = i !== pos.slide; });
    const slide = slides[pos.slide];
    const scene = scenes[pos.slide];
    applyStep(slide, scene, pos.step, animate && oneStepForward);
    document.getElementById('replay').disabled = !slide.classList.contains('scene') || still();
    document.getElementById('jump').value = String(pos.slide);
    renderSteps(scene, pos.step);
    const st = scene.steps[pos.step];
    const hash = '#' + scene.id + (st.id ? '/' + st.id : '');
    if (location.hash !== hash) history.replaceState(null, '', hash);
    const translation = document.getElementById('translation');
    if (translation) translation.hash = hash;
    document.getElementById('prev').disabled = pos.slide === 0 && pos.step === 0;
    document.getElementById('next').disabled = pos.slide === scenes.length - 1 && pos.step === scene.steps.length - 1;
    const live = document.getElementById('live');
    live.textContent = words.slide + ' ' + (pos.slide + 1) + ' ' + words.of + ' ' + scenes.length + ': ' + scene.title +
      (st.id ? '. ' + words.step + ' ' + (pos.step + 1) + ' ' + words.of + ' ' + scene.steps.length + ': ' + st.title : '');
    if (!document.getElementById('drawer').hidden) openDrawer();
    // A long list of steps can wrap the controls onto a second row.
    fit();
    revealStage(slide);
  }

  function replayStep() {
    if (still()) return;
    const slide = slides[current.slide];
    const scene = scenes[current.slide];
    if (!slide.classList.contains('scene')) return;
    setPlaying(false);
    stopMotion();
    if (current.step > 0) applyStep(slide, scene, current.step - 1, false);
    else drawn.delete(slide.querySelector('svg.diagram'));
    applyStep(slide, scene, current.step, true);
    revealStage(slide);
  }

  function renderSteps(scene, k) {
    const list = document.getElementById('steps');
    // A step button that had the focus gives it to the button of the
    // step it shows now, so that a keyboard keeps its place.
    const focused = list.contains(document.activeElement);
    list.textContent = '';
    if (scene.steps.length < 2) return;
    scene.steps.forEach((st, i) => {
      const li = document.createElement('li');
      const b = document.createElement('button');
      b.type = 'button';
      b.textContent = String(i + 1);
      b.title = st.title;
      b.setAttribute('aria-label', words.step + ' ' + (i + 1) + ': ' + st.title);
      if (i === k) b.setAttribute('aria-current', 'step');
      b.addEventListener('click', () => { setPlaying(false); show({ slide: current.slide, step: i }, true); });
      li.appendChild(b);
      list.appendChild(li);
    });
    if (focused) list.querySelector('[aria-current=step]').focus({ preventScroll: true });
  }

  function next() {
    const scene = scenes[current.slide];
    if (current.step < scene.steps.length - 1) show({ slide: current.slide, step: current.step + 1 }, true);
    else if (current.slide < scenes.length - 1) show({ slide: current.slide + 1, step: 0 }, true);
  }

  // Back from the first step of a slide goes to the last step of the
  // slide before: the state that "next" left it in.
  function prev() {
    if (current.step > 0) show({ slide: current.slide, step: current.step - 1 }, true);
    else if (current.slide > 0) show({ slide: current.slide - 1, step: scenes[current.slide - 1].steps.length - 1 }, true);
  }

  function fromHash() {
    let hash = location.hash.slice(1);
    try { hash = decodeURIComponent(hash); } catch (e) { return { slide: 0, step: 0 }; }
    const [id, step] = hash.split('/');
    let slide = scenes.findIndex((s) => s.id === id);
    if (slide < 0) return { slide: 0, step: 0 };
    let k = scenes[slide].steps.findIndex((s) => s.id === step);
    return { slide, step: Math.max(0, k) };
  }

  // ---- playing ---------------------------------------------------------
  // Play steps through the deck by itself, as a video would: each state
  // stays long enough for its motion to end and for its text to be read
  // at an unhurried pace (the text of a step stands where the narration
  // and its subtitles would). Any move of the reader stops it.
  let playTimer = 0;

  function dwell() {
    const slide = slides[current.slide];
    const step = slide.querySelector('.panel .step:not([hidden])');
    const text = (step || slide).textContent.replace(/\s+/g, ' ').trim();
    const perChar = root.lang === 'ja' ? 125 : 60;
    const motion = root.classList.contains('still') ? 0 : 1600;
    return motion + Math.min(14000, Math.max(2600, text.length * perChar));
  }

  function setPlaying(on) {
    clearTimeout(playTimer);
    playTimer = 0;
    const button = document.getElementById('play');
    button.setAttribute('aria-pressed', String(on));
    button.textContent = on ? words.pause : words.play;
    if (!on) return;
    const tick = () => {
      const last = current.slide === scenes.length - 1 && current.step === scenes[current.slide].steps.length - 1;
      if (last) { setPlaying(false); return; }
      next();
      playTimer = setTimeout(tick, dwell());
    };
    playTimer = setTimeout(tick, dwell());
  }

  function playing() { return playTimer !== 0; }

  // ---- the drawer, the reading view, motion -----------------------------
  function openDrawer() {
    const slide = slides[current.slide];
    const body = slide.querySelector('.body');
    const drawer = document.getElementById('drawer');
    if (!body) { drawer.hidden = true; return; }
    document.getElementById('drawer-title').textContent = scenes[current.slide].title;
    document.getElementById('drawer-body').innerHTML = body.innerHTML;
    drawer.hidden = false;
  }

  function toggleDrawer() {
    const drawer = document.getElementById('drawer');
    if (drawer.hidden) { setPlaying(false); stopMotion(); openDrawer(); if (!drawer.hidden) document.getElementById('drawer-close').focus(); }
    else { drawer.hidden = true; const more = slides[current.slide].querySelector('.more'); if (more) more.focus(); }
  }

  function setReading(on) {
    document.getElementById('reading').hidden = !on;
    document.body.classList.toggle('reading', on);
    if (on) {
      stopMotion();
      setPlaying(false);
      const target = document.getElementById('read-' + current.slide);
      if (target) target.scrollIntoView();
      document.getElementById('read-close').focus();
    } else {
      show(current, false);
      document.getElementById('read').focus();
    }
  }

  function setStill(on, persist = true) {
    root.classList.toggle('still', on);
    if (on) {
      stopMotion();
      applyStep(slides[current.slide], scenes[current.slide], current.step, false);
    }
    document.getElementById('motion').setAttribute('aria-pressed', String(on));
    document.getElementById('replay').disabled = on || !slides[current.slide].classList.contains('scene');
    if (persist) store('ims-slides-still', on ? '1' : '0');
  }

  function fit() {
    const landscape = innerWidth < 1000 && innerWidth > innerHeight && innerHeight <= 520;
    const narrow = landscape || innerWidth < 760 || (innerWidth < innerHeight && innerWidth < 1000);
    const wasLandscape = document.body.classList.contains('landscape');
    document.body.classList.toggle('landscape', landscape);
    document.body.classList.toggle('narrow', narrow);
    if (landscape !== wasLandscape) {
      stopMotion();
      applyStep(slides[current.slide], scenes[current.slide], current.step, false);
    }
    const viewport = document.getElementById('viewport');
    const scale = Math.min(viewport.clientWidth / 1280, viewport.clientHeight / 720);
    root.style.setProperty('--scale', narrow ? 1 : scale);
  }

  // ---- the check mode --------------------------------------------------
  function overlap(a, b) {
    return a.x < b.x + b.width - 1 && b.x < a.x + a.width - 1 && a.y < b.y + b.height - 1 && b.y < a.y + a.height - 1;
  }

  // The smallest sizes, in pixels of the stage, of the label of the
  // active event and of the name of a node in focus: on a video of 1920
  // by 1080 they are 1.5 times as large.
  const minLabel = 13, minName = 15;

  function check() {
    document.body.classList.add('check');
    const report = [];
    slides.forEach((slide, i) => {
      slide.hidden = false;
      const scene = scenes[i];
      if (slide.classList.contains('page')) {
        for (const box of slide.querySelectorAll('.fixed .box')) {
          let height = 0, width = 0;
          for (const p of box.children) {
            height += p.offsetHeight + parseFloat(getComputedStyle(p).marginTop);
            width = Math.max(width, p.scrollWidth);
          }
          const room = box.clientHeight - 2 * parseFloat(getComputedStyle(box).paddingTop);
          const across = box.clientWidth - 2 * parseFloat(getComputedStyle(box).paddingLeft);
          if (height > room + 1 || width > across + 1) {
            report.push('slide ' + slide.id + ': "' + box.textContent.slice(0, 40) + '" needs ' +
              Math.ceil(width) + 'x' + Math.ceil(height) + ' in ' + Math.floor(across) + 'x' + Math.floor(room));
          }
        }
        for (const table of slide.querySelectorAll('.fixed table')) {
          const planned = Array.from(table.rows).reduce((sum, row) => sum + parseFloat(row.style.height), 0);
          if (table.offsetHeight > planned + table.rows.length + 1) {
            report.push('slide ' + slide.id + ': a table needs ' + table.offsetHeight + ' of ' + planned);
          }
        }
        return;
      }
      const svg = slide.querySelector('svg.diagram');
      for (const n of svg.querySelectorAll('.world .node')) {
        const r = n.querySelector('rect').getBBox();
        for (const t of n.querySelectorAll('text')) {
          if (t.getBBox().width > r.width - 6) report.push('scene ' + scene.id + ': the name of node ' + n.dataset.id + ' is wider than its box');
        }
      }
      scene.steps.forEach((st, k) => {
        applyStep(slide, scene, k, false);
        const where = 'scene ' + scene.id + ' step ' + st.id + ': ';
        const panel = slide.querySelector('.panel');
        if (panel.scrollHeight > panel.clientHeight + 1) report.push(where + 'the text of the step needs ' + panel.scrollHeight + ' of ' + panel.clientHeight + ' in the band at the bottom');
        // Legibility: what a step is about must be large enough for a
        // video on a phone. The sizes are those on the 1280 by 720 stage.
        const size = (t) => parseFloat(getComputedStyle(t).fontSize) * t.getScreenCTM().a;
        const active = st.whole ? null : svg.querySelector('.event[data-state=active]:not(.process) .label');
        if (active && size(active) < minLabel) report.push(where + 'the label of the active event is ' + size(active).toFixed(1) + 'px; frame fewer nodes or zoom');
        for (const t of st.whole ? [] : svg.querySelectorAll('.node[data-state=focus] .name')) {
          if (t.closest('[hidden]') || getComputedStyle(t).visibility === 'hidden') continue;
          if (size(t) < minName) report.push(where + 'the name of node ' + t.parentNode.dataset.id + ' is ' + size(t).toFixed(1) + 'px; frame fewer nodes or zoom');
        }
        const head = slide.querySelector('.head');
        const figure = slide.querySelector('.figure');
        if (head.getBoundingClientRect().bottom > figure.getBoundingClientRect().top + 1) report.push(where + 'the scene title and the current action extend into the diagram');
        const card = slide.querySelector('.detail');
        if (card && card.scrollHeight > card.clientHeight + 1) report.push(where + 'the card of the fields needs ' + card.scrollHeight + ' of ' + card.clientHeight);
        const open = svg.querySelector('.interior[data-state=open]');
        const nodes = Array.from(svg.querySelectorAll('.world .node rect')).filter((r) => !open || r.parentNode.dataset.id !== open.dataset.id)
          .map((r) => ({ id: r.parentNode.dataset.id, box: r.getBBox() }));
        const labels = Array.from(svg.querySelectorAll('.event:not(.inner):not([data-state=off])')).map((g) => ({ id: g.dataset.id, box: (g.querySelector('.pill') || g.querySelector('rect')).getBBox(), process: g.classList.contains('process') }));
        if (open) {
          // Inside an open node: every text in its box, and no label of
          // a flow or of a message over a part, a value or another label.
          const rect = (e) => e.getBoundingClientRect();
          const frame = rect(open.querySelector('.frame'));
          const inside = (a, b) => a.left >= b.left - 1 && a.right <= b.right + 1 && a.top >= b.top - 1 && a.bottom <= b.bottom + 1;
          const name = 'the inside of ' + open.dataset.id;
          for (const t of open.querySelectorAll('.inside > text')) if (!inside(rect(t), frame)) report.push(where + 'the name of ' + open.dataset.id + ' is wider than its inside');
          const parts = Array.from(open.querySelectorAll('.part')).map((p) => ({ id: p.dataset.id, box: rect(p.querySelector('rect')) }));
          for (const p of open.querySelectorAll('.part')) {
            if (!inside(rect(p.querySelector('text')), rect(p.querySelector('rect')))) report.push(where + 'the name of the part ' + p.dataset.id + ' of ' + open.dataset.id + ' is wider than the part');
          }
          for (const v of open.querySelectorAll('.event.value:not([data-state=off])')) {
            for (const t of v.querySelectorAll('text')) if (t.textContent && !inside(rect(t), rect(v.querySelector('rect')))) report.push(where + 'the value ' + v.dataset.id + ' is wider than its chip in ' + name);
          }
          const near = (a, b) => a.left < b.right - 1 && b.left < a.right - 1 && a.top < b.bottom - 1 && b.top < a.bottom - 1;
          const flows = Array.from(open.querySelectorAll('.event.flow:not([data-state=off])')).map((g) => ({ id: g.dataset.id, box: rect(g.querySelector('.pill')) }));
          const through = Array.from(svg.querySelectorAll('.event.through:not([data-state=off])')).map((g) => ({ id: g.dataset.id, box: rect(g.querySelector('.pill')) }));
          for (const f of flows) {
            for (const p of parts) if (near(f.box, p.box)) report.push(where + 'the label of the flow ' + f.id + ' covers the part ' + p.id + ' in ' + name);
            for (const o of flows) if (o.id < f.id && near(f.box, o.box)) report.push(where + 'the labels of ' + o.id + ' and ' + f.id + ' overlap in ' + name);
          }
          for (const t of through) if (near(t.box, frame)) report.push(where + 'the label of ' + t.id + ' covers ' + name);
          for (const l of svg.querySelectorAll('.world > .event:not(.through):not([data-state=off]) .pill')) {
            if (near(rect(l), frame)) report.push(where + name + ' covers the label of ' + l.parentNode.dataset.id);
          }
        }
        for (let a = 0; a < labels.length; a++) {
          for (const n of nodes) {
            if (overlap(labels[a].box, n.box) && !labels[a].process) report.push(where + 'the label of ' + labels[a].id + ' covers node ' + n.id);
          }
          for (let b = a + 1; b < labels.length; b++) {
            if (overlap(labels[a].box, labels[b].box)) report.push(where + 'the labels of ' + labels[a].id + ' and ' + labels[b].id + ' overlap');
          }
        }
      });
      applyStep(slide, scene, 0, false);
    });
    const unique = Array.from(new Set(report));
    const out = document.createElement('pre');
    out.id = 'check';
    out.textContent = unique.length + ' boxes overflow\n' + unique.join('\n');
    document.body.appendChild(out);
  }

  // ---- start -----------------------------------------------------------
  for (const svg of document.querySelectorAll('#stage svg.diagram')) {
    const v = svg.viewBox.baseVal;
    cameras.set(svg, [v.x, v.y, v.width, v.height]);
  }
  if (location.search.includes('check')) { check(); return; }
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  const saved = store('ims-slides-still');
  setStill(saved === null ? reduced.matches : saved === '1', false);
  reduced.addEventListener('change', e => setStill(e.matches, false));
  document.getElementById('prev').addEventListener('click', () => { setPlaying(false); prev(); });
  document.getElementById('next').addEventListener('click', () => { setPlaying(false); next(); });
  document.getElementById('replay').addEventListener('click', replayStep);
  function togglePlay() {
    if (playing()) stopMotion(); else revealStage(slides[current.slide]);
    setPlaying(!playing());
  }
  document.getElementById('play').addEventListener('click', togglePlay);
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) { setPlaying(false); stopMotion(); }
  });
  document.getElementById('jump').addEventListener('change', (e) => { setPlaying(false); show({ slide: +e.target.value, step: 0 }, false); });
  document.getElementById('motion').addEventListener('click', () => setStill(!root.classList.contains('still')));
  document.getElementById('read').addEventListener('click', () => setReading(true));
  document.getElementById('read-close').addEventListener('click', () => setReading(false));
  document.getElementById('skip').addEventListener('click', (e) => { e.preventDefault(); setReading(true); });
  document.getElementById('drawer-close').addEventListener('click', toggleDrawer);
  for (const more of document.querySelectorAll('.more')) more.addEventListener('click', toggleDrawer);
  addEventListener('resize', fit);
  new ResizeObserver(fit).observe(document.getElementById('viewport'));
  addEventListener('hashchange', () => { const p = fromHash(); if (p.slide !== current.slide || p.step !== current.step) { setPlaying(false); show(p, false); } });
  addEventListener('keydown', (event) => {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const reading = document.body.classList.contains('reading');
    if (event.key === 'Escape') {
      if (!document.getElementById('drawer').hidden) toggleDrawer(); else if (reading) setReading(false);
      return;
    }
    if (reading) return;
    const tag = event.target.tagName;
    if (['SELECT', 'INPUT', 'TEXTAREA'].includes(tag) || event.target.isContentEditable) return;
    if ((tag === 'BUTTON' || tag === 'A') && (event.key === ' ' || event.key === 'Enter')) return;
    const actions = {
      ArrowRight: next, ArrowDown: next, PageDown: next, ' ': next, Enter: next,
      ArrowLeft: prev, ArrowUp: prev, PageUp: prev, Backspace: prev,
      Home: () => show({ slide: 0, step: 0 }, false),
      End: () => show({ slide: scenes.length - 1, step: scenes[scenes.length - 1].steps.length - 1 }, false),
      d: toggleDrawer, m: () => setStill(!root.classList.contains('still')), r: () => setReading(true),
      f: () => { if (document.fullscreenElement) document.exitFullscreen(); else if (root.requestFullscreen) root.requestFullscreen(); },
    };
    if (event.key === 'p') { event.preventDefault(); togglePlay(); return; }
    const action = actions[event.key];
    if (action) { event.preventDefault(); setPlaying(false); action(); }
  });
  fit();
  show(fromHash(), false);
})();
`
