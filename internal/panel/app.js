'use strict';
const $ = i => document.getElementById(i);
const el = (t, a = {}, ...c) => {
  const e = document.createElement(t);
  for (const k in a) k.startsWith('on') ? e[k] = a[k] : k in e && k != 'list' && k != 'style' ? e[k] = a[k] : e.setAttribute(k, a[k]);
  e.append(...c.filter(x => x != null && x !== false));
  return e;
};
const icon = d => { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('aria-hidden', 'true'); const p = document.createElementNS(s.namespaceURI, 'path'); p.setAttribute('d', d); s.append(p); return s };
const PEN = 'M4 20h4L19 9l-4-4L4 16zM13 7l4 4', SPLIT = 'M4 6h9M4 12h9M4 18h9M17 6h3M17 12h3M17 18h3';
const post = (u, b) => fetch(u, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Igor': '1' }, body: JSON.stringify(b) });
const wait = ms => new Promise(r => setTimeout(r, ms));
const plural = (n, w) => n + ' ' + w + (n == 1 ? '' : 's');
const list = l => l.length < 3 ? l.join(' and ') : l.slice(0, -1).join(', ') + ' and ' + l.at(-1);
const same = (a, b) => a.length == b.length && a.every(x => b.includes(x));

let devs = [], sets = {}, pages = [], order = [], near = [], rooms = [], version = '';
let on = new Set, tab = '', fresh = {}, open = new Set; // chosen devices, the page, what is about to change by device, rows shown device by device
let said = '', busy = false, first = true, adding = '', word = '', only = '', ups = {}, stamp = Date.now();

/* the devices and their settings */
const chosen = () => devs.filter(d => on.has(d.id) && d.is);
const nameOf = d => d.is ? d.is.name : d.name;
const now = (d, k) => d.all.get(k)?.value;
const val = (d, k) => fresh[d.id] && k in fresh[d.id] ? fresh[d.id][k] : now(d, k);
const shown = (d, k) => { // whether it matters, as the others are set
  const s = d.all.get(k); if (!s) return false; if (!s.when) return true;
  const [p, w] = s.when.split('=');
  return !(d.all.has(p) && !shown(d, p)) && w.split('|').includes(String(val(d, p)));
};
const changes = () => Object.values(fresh).reduce((n, s) => n + Object.keys(s).length, 0);
function set(l, k, v) {
  for (const d of l) {
    if (!d.all.has(k)) continue;
    const f = fresh[d.id] ||= {};
    v === now(d, k) || v === undefined ? delete f[k] : f[k] = v;
    if (!Object.keys(f).length) delete fresh[d.id];
  }
  said = ''; draw();
}
let looked = false;
async function load() {
  $('again').disabled = true; let r;
  try { r = await fetch('api/devices') } catch { r = null }
  $('again').disabled = false; looked = true;
  if (!r || !r.ok) { $('sub').textContent = r ? await r.text() : 'The panel does not answer.'; draw(); return }
  const j = await r.json(); sets = j.sets || {}; pages = j.pages || []; order = j.order || []; devs = j.devices; version = j.version;
  for (const d of devs) { d.all = new Map; for (const g of d.is ? d.is.groups : []) for (const s of g.settings) { s.group = g.id; s.page = g.name; d.all.set(s.key, s) } }
  devs.sort((a, b) => (a.room || '~').localeCompare(b.room || '~') || nameOf(a).localeCompare(nameOf(b)));
  if (first) { for (const d of devs) if (d.is) on.add(d.id); first = false }
  for (const i of [...on]) if (!devs.some(d => d.id == i && d.is)) { on.delete(i); delete fresh[i] }
  $('sub').textContent = devs.length ? plural(devs.length, 'device') : ''; draw(); reshelve();
}
// every setting of the chosen devices, once
function merged() {
  const by = new Map, sel = chosen();
  for (const d of sel) for (const [k, s] of d.all) {
    if (s.own && sel.length > 1) continue;
    let m = by.get(k); if (!m) by.set(k, m = { key: k, def: { ...s, options: [...(s.options || [])] }, on: [], see: false });
    m.on.push(d); m.see ||= shown(d, k);
    for (const o of s.options || []) if (!m.def.options.some(x => x.Value == o.Value)) m.def.options.push(o);
  }
  return [...by.values()].map((m, i) => {
    const v = m.on.map(d => val(d, m.key)); m.value = v.every(x => x === v[0]) ? v[0] : undefined;
    m.new = m.on.some(d => fresh[d.id] && m.key in fresh[d.id]);
    m.at = order.indexOf(m.key); if (m.at < 0) m.at = 1e3 + i; return m;
  }).sort((a, b) => a.at - b.at);
}
const clock = v => String(v / 60 | 0).padStart(2, '0') + ':' + String(v % 60).padStart(2, '0');
const say = (s, v) => s.kind == 'switch' ? (v ? 'On' : 'Off') : s.kind == 'range' ? v + (s.unit == '%' ? '%' : ' ' + s.unit) : s.kind == 'time' ? clock(v)
  : s.kind == 'many' ? (String(v).split(',').map(x => (s.options.find(o => o.Value == x) || {}).Name || x).join(', ') || 'None') : (s.options || []).find(o => o.Value == v)?.Name || (v === '' ? 'Not set' : String(v));

/* one setting */
function control(s, v, id, to) {
  const mix = v === undefined;
  if (s.kind == 'switch') { const a = el('input', { type: 'checkbox', id, checked: !!v, onchange: e => to(e.target.checked) }); a.indeterminate = mix; return a }
  if (s.kind == 'range') {
    const o = el('output', {}, mix ? 'Mixed' : say(s, v));
    return el('span', { className: 'ctl' }, el('input', { type: 'range', id, min: s.min, max: s.max, step: s.step || 1, value: mix ? (+s.min + +s.max) / 2 : v, oninput: e => o.textContent = say(s, +e.target.value), onchange: e => to(+e.target.value) }), o);
  }
  if (s.kind == 'color') {
    const known = s.options.some(o => o.Value == v), c = s.options.find(o => o.Value == v)?.Color || (String(v)[0] == '#' ? v : '#ffffff');
    return el('span', { className: 'dots', role: 'group', 'aria-label': s.name },
      ...s.options.map(o => el('button', { className: 'dot' + (o.Color ? '' : ' word'), title: o.Name, 'aria-label': o.Name, 'aria-pressed': String(o.Value == v), ...(o.Color ? { style: 'background:' + o.Color } : {}), onclick: () => to(o.Value) }, o.Color ? '' : o.Name)),
      el('span', { className: 'own' + (!mix && !known ? ' on' : ''), title: 'Any color' }, el('input', { type: 'color', id, 'aria-label': s.name + ': any color', value: c, onchange: e => to(e.target.value) })));
  }
  if (s.kind == 'choice') return el('select', { id, onchange: e => to(e.target.value) }, mix ? el('option', { value: '', selected: true, disabled: true }, 'Mixed') : null, ...s.options.map(o => el('option', { value: o.Value, selected: o.Value === v }, o.Name)));
  if (s.kind == 'many') return el('span', { className: 'many', role: 'group', 'aria-label': s.name }, ...s.options.map(o => el('label', {}, el('input', {
    type: 'checkbox', checked: !mix && String(v).split(',').includes(o.Value), onchange: e => {
      const l = mix ? [] : String(v).split(',').filter(x => x && x != o.Value); if (e.target.checked) l.push(o.Value);
      to(s.options.map(x => x.Value).filter(x => l.includes(x)).join(','));
    }
  }), o.Name)));
  if (s.kind == 'time') return el('input', { type: 'time', id, value: mix ? '' : clock(v), onchange: e => { if (!e.target.value) return; const [h, n] = e.target.value.split(':'); to(h * 60 + +n) } });
  return el('input', { type: 'text', id, value: mix ? '' : v, placeholder: mix ? 'Mixed' : '', onchange: e => to(e.target.value.trim()) });
}
function row(m) {
  const s = m.def, one = m.on.length == 1, note = [], each = !one && open.has(m.key), id = 'f-' + m.key;
  if (m.value === undefined) {
    const by = new Map; for (const d of m.on) { const t = say(d.all.get(m.key), val(d, m.key)); by.set(t, [...(by.get(t) || []), nameOf(d)]) }
    note.push([...by].map(([t, l]) => t + ': ' + (l.length < 4 ? list(l) : plural(l.length, 'device'))).join(' · '));
  } else if (m.new) { const was = [...new Set(m.on.map(d => say(d.all.get(m.key), now(d, m.key))))]; note.push('Was ' + list(was)) }
  const pics = THUMBS[m.key] && glassy(m.on)[0];
  return el('div', { className: 'row' + (m.new ? ' new' : '') + (one ? ' one' : '') + (s.kind == 'switch' ? ' flat' : '') },
    el('div', {}, el('label', { htmlFor: id }, s.name), s.help ? el('small', {}, s.help) : null,
      ...note.map(t => el('small', {}, t)), m.new ? el('small', {}, el('button', { className: 'link', title: 'Leave it as it was', onclick: () => set(m.on, m.key) }, 'Undo')) : null),
    el('div', { className: 'ctl' }, pics ? '' : control(s, m.value, id, v => set(m.on, m.key, v))),
    one ? null : el('button', { className: 'icon', id: 'e-' + m.key, title: 'Set each device by itself', 'aria-label': s.name + ': set each device by itself', 'aria-expanded': String(each), onclick: () => { each ? open.delete(m.key) : open.add(m.key); draw() } }, icon(SPLIT)),
    pics ? thumbs(m, pics) : null,
    each ? el('div', { className: 'each' }, ...m.on.map(d => { const i = 'f-' + m.key + '-' + d.id; return el('div', {}, el('label', { htmlFor: i }, nameOf(d)), el('div', { className: 'ctl' }, control(d.all.get(m.key), val(d, m.key), i, v => set([d], m.key, v)))) })) : null);
}
// The settings stand under what the devices that have them have in common.
function trait(l, sel) {
  if (l.length == sel.length) return 'All ' + plural(sel.length, 'device');
  if (l.length == 1) return nameOf(l[0]);
  if (same(l, sel.filter(d => d.is.screen))) return 'Devices with a screen';
  if (same(l, sel.filter(d => d.all.has('lights.on')))) return 'Devices with a light ring';
  if (same(l, sel.filter(d => d.is.model == l[0].is.model))) return l[0].is.model;
  return plural(l.length, 'device');
}
function parts(rows, sel) {
  const by = new Map;
  for (const m of rows) { const k = m.on.map(d => d.id).join(); by.has(k) ? by.get(k).push(m) : by.set(k, [m]) }
  return [...by.values()].sort((a, b) => b[0].on.length - a[0].on.length).map((l, _, all) => {
    const w = l[0].on, whole = w.length == sel.length, t = trait(w, sel);
    return el('section', { className: 'part' }, whole && all.length < 2 ? null : el('header', {}, el('h2', {}, t), whole || w.length == 1 ? null : el('small', {}, list(w.map(nameOf)))), el('div', { className: 'card' }, ...l.map(row)));
  });
}

/* what it will look like: drawn by the very code that runs on the devices */
const glassy = l => l.filter(d => d.is.screen);
const shape = d => d.is.glass && d.is.glass[0] ? d.is.glass : [1280, 720];
const THUMBS = { 'saver.kind': 'saver', 'night.saver': 'nightsaver', 'clock.face': 'home', 'clock.saver': 'saver' };
const LOOKS = {
  screensaver: [['saver', 'Screensaver']], display: [['home', 'Home'], ['weather', 'Weather'], ['panel', 'Quick panel'], ['talk', 'Listening']], night: [['nightsaver', 'Screensaver'], ['night', 'In use']],
  home: [['home', 'Home'], ['weather', 'Weather']], gestures: [['panel', 'Quick panel'], ['home', 'Home']], voice: [['talk', 'Listening']],
};
const RING = [['listen', 'Listening'], ['think', 'Thinking'], ['reply', 'Answering'], ['ring', 'Alarm'], ['mute', 'Microphone off'], ['idle', 'Nothing happens']];
const slow = { home: 1, night: 1, weather: 1, panel: 1 };
const looks = d => { const o = {}; for (const [k, s] of d.all) if (['screensaver', 'display', 'night', 'home'].includes(s.group)) o[k] = val(d, k); return o };
const pics = new Map;
async function still(q) { // one picture, kept
  const k = JSON.stringify(q);
  if (!pics.has(k)) {
    if (pics.size > 120) { const [o, p] = pics.entries().next().value; pics.delete(o); p.then(u => u && URL.revokeObjectURL(u)) }
    pics.set(k, post('api/preview', q).then(async r => r.ok ? URL.createObjectURL(await r.blob()) : '').catch(() => ''));
  }
  return pics.get(k);
}
function thumbs(m, d) {
  const [w, h] = shape(d);
  return el('div', { className: 'thumbs' + (h > w ? ' tall' : ''), role: 'group', 'aria-label': m.def.name }, ...m.def.options.map(o => {
    const s = { ...looks(d), [m.key]: o.Value }; if (m.key == 'clock.saver') s['saver.kind'] = 'clock';
    const i = el('img', { alt: '' });
    if (o.Value != 'dark') still({ set: s, show: THUMBS[m.key], w, h, wide: 320 }).then(u => { if (u) i.src = u; else i.remove() }); else i.hidden = true;
    return el('button', { 'aria-pressed': String(o.Value === m.value), onclick: () => set(m.on, m.key, o.Value) }, el('span', { className: 'pic', style: `aspect-ratio:${w}/${h}` }, i), o.Name);
  }));
}
let look = '', lookAt = '', ringOf = 'listen', seen = null, run = 0;
function view(all, sel) {
  const box = $('view'), g = glassy(sel), ring = tab == 'lights', kinds = LOOKS[tab];
  if (!(ring || kinds && g.length)) { $('all').className = ''; box.replaceChildren(); seen = null; run++; return }
  $('all').className = 'seen';
  if (ring) { drawRing(all, box); return }
  if (!kinds.some(k => k[0] == look)) look = kinds[0][0];
  const d = g.find(x => x.id == lookAt) || g[0], [w, h] = shape(d), q = { set: looks(d), show: look, w, h, wide: 640 }, key = JSON.stringify([d.id, q]);
  if (seen?.key == key && box.contains(seen.img) && seen.n == g.length && seen.tab == tab) return;
  const img = seen?.img && seen.tab == tab ? seen.img : el('img', { alt: 'What ' + nameOf(d) + ' will look like' });
  seen = { key, img, n: g.length, tab };
  const k = Math.min(1, 300 / w, 260 / h), small = matchMedia('(max-width:1150px)').matches ? .62 : 1;
  const real = tab == 'display' ? el('figure', {}, el('small', {}, 'On the screen now'), el('img', { src: 'api/screen/' + d.id + '?' + stamp, alt: 'What ' + nameOf(d) + ' shows now', onerror: e => e.target.parentNode.remove() })) : null;
  box.replaceChildren(el('section', { className: 'card look', 'aria-label': 'Preview' },
    el('header', {}, el('h2', {}, 'Preview'), g.length > 1 ? el('select', { 'aria-label': 'Preview on', onchange: e => { lookAt = e.target.value; seen = null; draw() } }, ...g.map(x => el('option', { value: x.id, selected: x == d }, nameOf(x)))) : el('small', { style: 'margin:0' }, nameOf(d))),
    el('div', { className: 'stage' }, el('span', { className: 'glass', style: `width:${Math.round(w * k * small) + 10}px;aspect-ratio:${w}/${h}` }, img)),
    kinds.length > 1 ? el('div', { className: 'chips' }, ...kinds.map(([v, n]) => el('button', { 'aria-pressed': String(v == look), onclick: () => { look = v; seen = null; draw() } }, n))) : null, real));
  play(img, q, ++run);
}
async function play(img, q, mine) {
  const id = Math.random().toString(36).slice(2); let url = '';
  while (mine == run) {
    const t = performance.now();
    if (!document.hidden) {
      try {
        const r = await post('api/preview', { ...q, id });
        if (mine != run) break;
        if (r.ok) { const u = URL.createObjectURL(await r.blob()); img.src = u; if (url) URL.revokeObjectURL(url); url = u } else await wait(3e3);
      } catch { await wait(3e3) }
    }
    await wait(Math.max(20, (document.hidden || matchMedia('(prefers-reduced-motion:reduce)').matches ? 2e3 : slow[q.show] ? 900 : 80) - (performance.now() - t)));
  }
}
let frames = [], asked = '', timer, live = null;
function drawRing(all, box) {
  const NS = 'http://www.w3.org/2000/svg', svg = document.createElementNS(NS, 'svg'); seen = null; run++;
  svg.setAttribute('viewBox', '0 0 200 200'); svg.setAttribute('role', 'img'); svg.setAttribute('aria-label', 'What the ring will look like');
  const put = (t, a) => { const e = document.createElementNS(NS, t); for (const k in a) e.setAttribute(k, a[k]); svg.append(e); return e };
  put('circle', { cx: 100, cy: 100, r: 96, fill: '#17191a' }); put('circle', { cx: 100, cy: 100, r: 58, fill: '#101213' });
  live = [...Array(12)].map((_, i) => { const a = (i * 30 + 180) * Math.PI / 180; return put('circle', { cx: 100 + 77 * Math.sin(a), cy: 100 - 77 * Math.cos(a), r: 10, fill: '#222526' }) });
  box.replaceChildren(el('section', { className: 'card look', 'aria-label': 'Preview' }, el('header', {}, el('h2', {}, 'Preview')), el('div', { className: 'stage' }, svg),
    el('div', { className: 'chips' }, ...RING.map(([k, n]) => el('button', { 'aria-pressed': String(ringOf == k), onclick: () => { ringOf = k; draw() } }, n)))));
  const v = {}; for (const m of all) if (m.def.group == 'lights') v[m.key] = m.value === undefined ? val(m.on[0], m.key) : m.value;
  const q = JSON.stringify({ set: v, show: ringOf });
  if (q != asked) { asked = q; clearTimeout(timer); timer = setTimeout(async () => { const r = await post('api/ring', { set: v, show: ringOf }); if (r.ok && q == asked) frames = await r.json() }, 60) }
}
const t0 = performance.now();
setInterval(() => {
  if (!live || !frames.length || document.hidden || !live[0].isConnected) return;
  const f = frames[Math.floor((performance.now() - t0) / 33.3) % frames.length];
  live.forEach((e, i) => { const c = f[i], m = Math.max(...c) / 255, g = m ? Math.sqrt(m) / m : 0; e.setAttribute('fill', m < .01 ? '#222526' : `rgb(${c.map(x => Math.min(255, x * g) | 0).join(',')})`) });
}, 33);

/* how the intercom is used */
const CALLS = { intercom: 'Call a room', broadcast: 'Talk to everyone' };
let give = '', gives = 'intercom';
function intercom(all, sel) {
  const may = all.filter(m => m.def.kind == 'choice' && !m.key.includes('.saver.') && m.def.options.some(o => o.Value == 'intercom')), has = [];
  for (const m of may) for (const a in CALLS) { const l = m.on.filter(d => val(d, m.key) == a); if (l.length) has.push([m, a, l]) }
  if (!may.some(m => m.key == give)) give = (may.find(m => m.key.endsWith('.double')) || may[0])?.key || '';
  const speak = sel.filter(d => val(d, 'intercom.words')), w = speak[0], phrase = w && (w.all.get('voice.word')?.options || []).find(o => o.Value == val(w, 'voice.word'))?.Name || 'the wake word';
  const pull = glassy(sel).filter(d => val(d, 'gesture.top') == 'panel'), can = devs.filter(d => d.is?.speaker && d.is.kin);
  const room = can.find(d => d.room)?.room || 'Kitchen';
  return el('section', { className: 'card how', 'aria-label': 'How to call' },
    el('section', {}, el('h2', {}, 'By voice'), speak.length ? el('p', {}, el('q', {}, phrase + ', call the ' + room.toLowerCase()), ' or ', el('q', {}, phrase + ', talk to everyone')) : el('p', { className: 'dim' }, 'Turned off below, under “Start a call by voice”.'),
      speak.length ? el('small', {}, 'Any device or room name works.' + (speak.length < sel.length ? ' Turned on for ' + list(speak.map(nameOf)) + '.' : '')) : null),
    pull.length ? el('section', {}, el('h2', {}, 'On the screen'), el('p', {}, 'Swipe down from the top and tap Intercom, then tap a room or Everyone.'), pull.length < sel.length ? el('small', {}, list(pull.map(nameOf))) : null) : null,
    may.length ? el('section', {}, el('h2', {}, 'With a button or a swipe'),
      has.length ? el('ul', {}, ...has.map(([m, a, l]) => el('li', {}, el('span', {}, m.def.name + ' → ' + CALLS[a], l.length < sel.length ? el('small', {}, ' ' + list(l.map(nameOf))) : null), el('button', { className: 'link', onclick: () => set(l, m.key, l.every(d => now(d, m.key) != a) ? undefined : 'nothing') }, 'Remove')))) : el('p', { className: 'dim' }, 'None yet. Choose one here:'),
      el('form', { onsubmit: e => { e.preventDefault(); const m = may.find(x => x.key == give); if (m) set(m.on, m.key, gives) } },
        el('select', { id: 'give', 'aria-label': 'Button or swipe', onchange: e => give = e.target.value }, ...may.map(m => el('option', { value: m.key, selected: m.key == give }, m.def.name + (m.on.length < sel.length ? ' (' + (m.on.length < 3 ? list(m.on.map(nameOf)) : plural(m.on.length, 'device')) + ')' : '')))),
        el('select', { id: 'gives', 'aria-label': 'What it does', onchange: e => gives = e.target.value }, ...Object.entries(CALLS).map(([v, n]) => el('option', { value: v, selected: v == gives }, n))), el('button', {}, 'Use it')),
      el('small', {}, '“Call a room” shows a list on a screen. A speaker without one calls the room chosen for it: pick that speaker alone, then look below.')) : null,
    el('section', {}, el('h2', {}, 'From Home Assistant'), el('p', {}, 'In automations and on dashboards, use the action ', el('code', {}, 'esphome.' + (sel[0].is.node || 'device').replaceAll('-', '_') + '_intercom'), ' with a room, a device name or “everyone”.')),
    el('section', {}, el('h2', {}, 'Devices that can be called'), el('p', { className: can.length > 1 ? '' : 'dim' }, can.length > 1 ? list(can.map(d => nameOf(d) + (d.room && d.room != nameOf(d) ? ' (' + d.room + ')' : ''))) : 'At least two devices with a microphone and a speaker are needed.')));
}

/* the side: devices, updates, saved sets */
const kinds = [['screen', 'Screen', d => d.is?.screen], ['ring', 'Light ring', d => d.is && d.all.has('lights.on')]];
function listed() {
  const w = word.trim().toLowerCase();
  return devs.filter(d => (!w || [nameOf(d), d.room, d.is?.model].join(' ').toLowerCase().includes(w)) && (!only || only == 'room:' + d.room || kinds.some(k => k[0] == only && k[2](d))));
}
const search = el('input', { type: 'search', id: 'word', placeholder: 'Name, room or model', 'aria-label': 'Search devices', oninput: e => { word = e.target.value; draw() } });
function side() {
  const see = listed(), up = see.filter(d => d.is), every = up.length && up.every(d => on.has(d.id)), lots = devs.length > 7, sel = chosen();
  const chips = [...kinds.filter(k => devs.some(k[2]) && !devs.every(k[2])).map(k => [k[0], k[1]]), ...[...new Set(devs.map(d => d.room).filter(Boolean))].map(r => ['room:' + r, r])];
  const newer = devs.filter(d => d.newer && !ups[d.id]);
  return [
    el('button', { id: 'pick', 'aria-expanded': String($('side').classList.contains('open')), onclick: () => { $('side').classList.toggle('open'); draw() } }, el('span', {}, el('b', {}, editing(sel)), el('small', { style: 'display:block' }, sel.length ? sel.length < 4 ? list(sel.map(nameOf)) : sel.slice(0, 2).map(nameOf).join(', ') + ' and ' + (sel.length - 2) + ' more' : '')), el('span', { className: 'dim' }, $('side').classList.contains('open') ? 'Done' : 'Change')),
    waiting(),
    newer.length ? el('section', { className: 'card tools note', 'aria-label': 'Updates' }, el('div', { className: 'line' }, el('span', {}, 'Version ' + version + ' is ready for ' + (newer.length == 1 ? nameOf(newer[0]) : plural(newer.length, 'device'))), el('button', { className: 'go soft', onclick: () => newer.forEach(renew) }, newer.length == 1 ? 'Update' : 'Update all'))) : null,
    el('section', { className: 'card', 'aria-label': 'Devices' }, el('div', { className: 'top' }, el('h2', {}, 'Devices'), up.length > 1 ? el('button', { className: 'link', onclick: () => { for (const d of up) every ? off(d) : on.add(d.id); draw() } }, every ? 'Choose none' : see.length < devs.length ? 'Choose these' : 'Choose all') : null),
      lots ? el('div', { className: 'find' }, search, chips.length > 1 ? el('div', { className: 'chips' }, ...chips.map(([v, n]) => el('button', { 'aria-pressed': String(only == v), onclick: () => { only = only == v ? '' : v; draw() } }, n))) : null) : null,
      el('div', { className: 'list' }, ...see.map(d => {
        const c = on.has(d.id), u = ups[d.id];
        return el('label', { className: 'dev' + (c ? ' on' : '') }, el('input', { type: 'checkbox', id: 'd-' + d.id, checked: c, disabled: !d.is, onchange: e => { e.target.checked ? on.add(d.id) : off(d); draw() } }),
          el('span', { style: 'min-width:0' }, el('b', {}, nameOf(d)), u ? el('small', { className: u.bad ? 'bad' : '' }, u.said) : d.is ? el('small', {}, [d.room, d.is.model].filter(Boolean).join(' · ')) : el('small', { className: 'bad' }, 'Not reached: ' + d.problem)),
          el('button', { className: 'icon', title: 'Name, room and version', 'aria-label': 'Name, room and version of ' + nameOf(d), onclick: e => { e.preventDefault(); about(d) } }, icon(PEN)));
      }), see.length || !devs.length ? null : el('p', { className: 'dim', style: 'padding:.6rem .9rem' }, 'None match.'))),
    sel.length ? el('section', { className: 'card tools', 'aria-label': 'Saved sets' }, el('h2', {}, 'Saved sets'), Object.keys(sets).length ? el('div', { className: 'sets' }, ...Object.keys(sets).sort().map(n => el('span', {}, el('button', { title: 'Put these settings on the chosen devices', onclick: () => use(sets[n]) }, n), el('button', { title: 'Forget this set', 'aria-label': 'Forget ' + n, onclick: async () => { sets = await (await post('api/sets', { name: n })).json(); draw() } }, '×')))) : el('small', {}, 'Make some changes, then save them here to use on other devices.')) : null,
  ].filter(Boolean);
}
const editing = sel => !sel.length ? 'No device chosen' : sel.length == 1 ? 'Editing ' + nameOf(sel[0]) : sel.length == devs.length ? 'Editing all ' + sel.length + ' devices' : 'Editing ' + sel.length + ' devices';
function off(d) { on.delete(d.id); delete fresh[d.id] }
function use(s) { for (const d of chosen()) for (const k in s) if (d.all.has(k) && !d.all.get(k).own) { const f = fresh[d.id] ||= {}; s[k] === now(d, k) ? delete f[k] : f[k] = s[k]; if (!Object.keys(f).length) delete fresh[d.id] } said = changes() ? '' : 'They have these settings already.'; draw() }

/* one device: its name, room and version */
function about(d) {
  const c = $('card'), bad = el('p', { className: 'bad', role: 'alert' }), fresh_ = el('input', { type: 'text', id: 'newroom', maxLength: 60, placeholder: 'Name of the room', 'aria-label': 'Name of the new room', hidden: true });
  const name = el('input', { type: 'text', id: 'newname', maxLength: 60, required: true, value: nameOf(d) });
  const room = el('select', { id: 'inroom', onchange: () => { fresh_.hidden = room.value != '+'; if (!fresh_.hidden) fresh_.focus() } }, el('option', { value: '' }, 'No room'), ...rooms.map(r => el('option', { value: r.id, selected: r.id == d.area }, r.name)), el('option', { value: '+' }, 'New room…'));
  const save = el('button', { className: 'go' }, 'Save'), u = ups[d.id];
  c.replaceChildren(el('form', {
    onsubmit: async e => {
      e.preventDefault(); if (room.value == '+' && !fresh_.value.trim()) { fresh_.focus(); return } save.disabled = true; bad.textContent = ''; let r;
      try { r = await post('api/name/' + encodeURIComponent(d.id), { name: name.value.trim(), room: room.value == '+' ? '+' + fresh_.value.trim() : room.value }) } catch { r = null }
      save.disabled = false; if (r && r.ok) { c.close(); said = 'Saved.'; await load(); find() } else bad.textContent = r ? await r.text() : 'The panel does not answer.';
    }
  }, el('div', { className: 'line' }, el('h2', {}, d.is ? d.is.model : nameOf(d)), d.is ? el('button', { type: 'button', className: 'soft', title: 'Lights it up for a moment, so you see which one it is', onclick: async e => { e.target.disabled = true; await post('api/find/' + encodeURIComponent(d.id)); await wait(4e3); e.target.disabled = false } }, 'Show which one') : null),
    el('label', {}, el('span', {}, 'Name'), name), el('label', {}, el('span', {}, 'Room'), room, fresh_), bad,
    el('div', { className: 'end' }, el('button', { type: 'button', onclick: () => c.close() }, 'Cancel'), save),
    ...(d.is ? [el('hr'), el('div', { className: 'line' }, el('span', {}, 'Version ' + d.is.version, d.is.update.system && d.is.update.system != d.is.version ? el('small', {}, ' · system ' + d.is.update.system) : null),
      d.newer && !u ? el('button', { type: 'button', className: 'soft go', onclick: () => { c.close(); renew(d) } }, 'Update to ' + d.newer) : el('small', { className: u?.bad ? 'bad' : '' }, u ? u.said : d.is.update.can ? 'Up to date' : 'Needs one update over USB first')),
    d.is.update.can ? el('details', {}, el('summary', {}, 'Install a system file'), el('div', {}, el('small', {}, 'A whole system you built for this device, ending in .igor. The device checks it before it starts it, and goes back by itself if it does not run.'), el('input', { type: 'file', accept: '.igor', 'aria-label': 'System file', onchange: e => { const f = e.target.files[0]; if (f) { c.close(); system(d, f) } } }))) : null] : [])));
  c.showModal();
}
async function renew(d) { await bring(d, () => post('api/update/' + encodeURIComponent(d.id), {}), d.newer) }
async function system(d, f) { await bring(d, () => fetch('api/system/' + encodeURIComponent(d.id), { method: 'POST', headers: { 'X-Igor': '1', 'Content-Type': 'application/octet-stream' }, body: f })) }
async function bring(d, send, to) {
  const tell = (t, bad) => { ups[d.id] = { said: t, bad }; draw() }, was = d.is.version;
  tell('Sending the new version…'); let r; try { r = await send() } catch { r = null }
  if (!r || !r.ok) { tell(r ? 'Not updated: ' + (await r.text()).trim() : 'The panel does not answer.', true); return }
  tell('Starting the new version…');
  for (let i = 0; i < 100; i++) {
    await wait(3e3); let j = null; try { const q = await fetch('api/device/' + encodeURIComponent(d.id)); if (q.ok) j = await q.json() } catch { }
    if (!j) continue;
    const s = j.is.update.said || '';
    if (s.startsWith('failed')) { tell('Not updated: ' + (s.replace(/^failed\s*/, '') || 'it went back to the version before'), true); await load(); return }
    if (s.startsWith('done') && (to ? j.is.version == to : j.is.version != was || i > 10)) { delete ups[d.id]; said = nameOf(d) + ' now runs ' + j.is.version + '.'; await load(); return }
    if (j.is.version != was) tell('Running ' + j.is.version + ', checking that it stays up…');
  }
  tell('It has not said how the update went.', true);
}

/* devices that wait to be added */
async function find() { try { const r = await fetch('api/new'); if (!r.ok) return; const j = await r.json(); near = j.new || []; rooms = j.rooms || []; draw() } catch { } }
function waiting() {
  return near.length ? el('section', { className: 'card note', 'aria-label': 'New devices' }, el('div', { className: 'top' }, el('h2', {}, 'New on your network')), ...near.map(n => {
    const at = el('select', { id: 'room-' + n.id, 'aria-label': 'Room for ' + n.name }, el('option', { value: '' }, 'No room'), ...rooms.map(r => el('option', { value: r.id }, r.name)));
    return el('div', { className: 'dev new' }, el('b', {}, n.name), el('small', {}, n.model), el('div', { className: 'addto' }, at, el('button', {
      className: 'go', disabled: !!adding, onclick: async () => {
        const room = at.value; adding = n.id; said = ''; draw(); let r; try { r = await post('api/add', { id: n.id, room }) } catch { r = null }
        adding = ''; said = r && r.ok ? n.name + ' was added.' : r ? await r.text() : 'The panel does not answer.'; if (r && r.ok) near = near.filter(x => x != n); draw(); if (r && r.ok) { await wait(4e3); await load(); find() }
      }
    }, adding == n.id ? 'Adding…' : 'Add')));
  })) : null;
}

/* all of it */
function draw() {
  const at = document.activeElement?.id, all = merged(), sel = chosen(), groups = [], y = scrollY, box = document.querySelector('.list')?.scrollTop;
  for (const m of all) if (m.see && !groups.some(g => g.id == m.def.group)) groups.push({ id: m.def.group, name: m.def.page });
  groups.sort((a, b) => pages.indexOf(a.id) - pages.indexOf(b.id));
  if (!groups.some(g => g.id == tab)) tab = groups[0]?.id || '';
  $('side').replaceChildren(...side()); if (box) document.querySelector('.list').scrollTop = box;
  if (!devs.length && !looked) $('main').replaceChildren();
  else if (!devs.length) $('main').replaceChildren(el('section', { className: 'card empty' }, el('h2', {}, 'No devices yet'), el('p', { className: 'dim' }, 'Put OpenIgor on a device and connect it to your Wi-Fi. It then shows up here by itself, ready to be added.')));
  else if (!sel.length) $('main').replaceChildren(el('section', { className: 'card empty' }, el('h2', {}, 'Choose one or more devices'), el('p', { className: 'dim' }, 'What you change is set on every device you choose.')));
  else {
    const bar = document.querySelector('nav')?.scrollLeft || 0;
    $('main').replaceChildren(
      el('div', { className: 'who' }, el('b', {}, editing(sel)), sel.length > 1 ? el('span', { className: 'dim' }, sel.length < 7 ? list(sel.map(nameOf)) : '') : null),
      el('nav', { 'aria-label': 'Settings' }, ...groups.map(g => { const n = all.filter(m => m.def.group == g.id && m.new).length; return el('button', { 'aria-current': String(g.id == tab), onclick: () => { tab = g.id; draw() } }, g.name, n ? el('i', {}, n) : null) })),
      ...(tab == 'intercom' ? [intercom(all, sel)] : []), ...parts(all.filter(m => m.def.group == tab && m.see), sel));
    const n = document.querySelector('nav'), c = n.querySelector('[aria-current=true]'); n.scrollLeft = bar;
    if (c && (c.offsetLeft - n.offsetLeft < bar || c.offsetLeft + c.offsetWidth - n.offsetLeft > bar + n.clientWidth)) n.scrollLeft = c.offsetLeft - n.offsetLeft - 40;
  }
  view(all, sel);
  const n = all.filter(m => m.new).length, to = devs.filter(d => fresh[d.id]);
  $('bar').hidden = !n && !said || !$('panels').hidden; $('said').textContent = said || plural(n, 'change') + ' for ' + (to.length == 1 ? nameOf(to[0]) : plural(to.length, 'device'));
  for (const b of ['put', 'drop', 'go']) $(b).hidden = !n; $('go').disabled = busy; $('go').textContent = busy ? 'Applying…' : 'Apply';
  if (at && at != document.activeElement?.id) $(at)?.focus({ preventScroll: true }); scrollTo(0, y);
}
$('drop').onclick = () => { fresh = {}; said = ''; draw() };
$('again').onclick = () => { said = ''; stamp = Date.now(); seen = null; load(); find() };
$('put').onclick = () => { $('named').hidden = false; $('name').value = ''; $('name').focus() };
$('named').onsubmit = async e => {
  e.preventDefault(); const n = $('name').value.trim(); if (!n) return;
  const s = {}; for (const m of merged()) if (m.new && !m.def.own) s[m.key] = m.value === undefined ? val(m.on.find(d => fresh[d.id] && m.key in fresh[d.id]), m.key) : m.value;
  const r = await post('api/sets', { name: n, set: s }); if (r.ok) { sets = await r.json(); $('named').hidden = true; said = '' } else said = await r.text(); draw();
};
$('go').onclick = async () => {
  busy = true; draw(); const sent = structuredClone(fresh); let r;
  try { r = await post('api/apply', { devices: sent }) } catch { r = null } busy = false;
  if (!r || !r.ok) { said = r ? await r.text() : 'The panel does not answer.'; draw(); return }
  const got = await r.json(), bad = []; let ok = 0;
  for (const id in sent) {
    const g = got[id] || {}, d = devs.find(x => x.id == id); if (g.problem) { bad.push(nameOf(d) + ': ' + g.problem); continue }
    const no = Object.keys(g.bad || {}); if (no.length) bad.push(nameOf(d) + ': ' + Object.values(g.bad).join(', ')); else ok++;
    for (const k in sent[id]) if (!no.includes(k) && fresh[id]) delete fresh[id][k]; if (fresh[id] && !Object.keys(fresh[id]).length) delete fresh[id];
  }
  said = [ok ? 'Saved on ' + plural(ok, 'device') + '.' : '', ...bad.map(t => t + '.')].filter(Boolean).join(' '); stamp = Date.now(); seen = null; await load();
  if (!bad.length) { const t = said; setTimeout(() => { if (said == t) { said = ''; draw() } }, 5e3) }
};
load(); find();
