'use strict';
/* one search for all of it: settings, which can be changed right where they are found, and the pages,
   devices, panels and wake words to go to */

// Other words somebody may look for, by the beginning of a setting's key or by the page.
const ALSO = {
  'saver.': 'idle standby slideshow', 'photos.': 'pictures images slideshow album', 'near.': 'proximity presence distance hand approach', 'bright.': 'dim dimming lux backlight', 'look.turn': 'orientation rotate portrait landscape upside down',
  'look.': 'theme style dark mode light mode', 'night.': 'dark dim bedtime sleep evening', 'clock.24': 'am pm military time', 'clock.': 'time watch', 'weather.': 'forecast temperature', 'calendar.': 'agenda events appointments schedule planner week month', 'home.style': 'landing page layout view agenda dashboard front', 'home.': 'start return idle', 'home.calendar': 'landing page upcoming',
  'cast.': 'dashboard panel', 'touch.step': 'how sliders move precise precision fine sideways range increment steps percent snap volume brightness fader dial', 'gesture.': 'touch finger tap swipe slide press screensaver wake', 'button.': 'key press hardware', 'motion.': 'pick up lift tilt accelerometer', 'lights.': 'led ring', 'voice.mute': 'mute privacy', 'voice.': 'assistant speech listen wakeword', 'house.agent': 'assistant pipeline',
  'intercom.': 'call announce broadcast talk rooms', 'battery.': 'charging power', 'camera.': 'video picture privacy', 'sound.level': 'loudness louder quieter speaker', 'sound.tap': 'click key keyboard button press', 'sound.let': 'click key keyboard button release', 'sound.heard': 'beep chime chirp wake listening', 'sound.done': 'beep chime chirp', 'sound.sorry': 'error beep', 'sound.timer': 'alarm ringtone', 'sound.call': 'ringtone', 'sound.': 'audio speaker noise beep chime tone upload own custom', 'music.': 'audio speaker sync multiroom',
};
const PAGES = { sensors: 'light lux motion position proximity temperature humidity pressure signal battery readings', sound: 'sounds beep chime click tone ringtone upload own custom file mp3 wav volume loud', about: 'name rename room version update address ip system firmware file install app', voice: 'intercom call announce broadcast assistant', lights: 'led ring', camera: 'video picture', home: 'calendar agenda events appointments weather clock', wifi: 'wlan network ssid password internet router restart reconnect signal phone pair pairing speaker proxy ble thermometer iphone android', gestures: 'keys press touch fingers volume' };
const flat = t => String(t || '').toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '');
const terms = q => flat(q).split(/[^\p{L}\p{N}.%]+/u).filter(Boolean);
// How well words fit: 0 when one of them is nowhere. parts are what to look in, the most telling first;
// only there may a word start in the middle of another.
function fit(l, parts) {
  let sum = 0;
  for (const w of l) {
    let best = 0;
    parts.forEach((p, i) => { const n = flat(p), start = (' ' + n.replace(/[^\p{L}\p{N}.%]+/gu, ' ')).includes(' ' + w); if (start || !i && w.length > 2 && n.includes(w)) best = Math.max(best, (start ? 14 : 10) / (i + 1) + (n == w ? 3 : 0)) });
    if (!best) return 0; sum += best;
  }
  return sum;
}
const extra = k => Object.keys(ALSO).filter(b => k.startsWith(b)).map(b => ALSO[b]).join(' ');

let asking = 0;
async function others() { // the panels and the wake words, once somebody searches
  if (asking > Date.now() - 6e4) return; asking = Date.now();
  await Promise.all([book ? null : fetch('api/panels').then(async r => { if (r.ok && !book) { book = await r.json(); book.by = new Map(book.things.map(t => [t.id, t])) } }).catch(() => { }), lex ? null : fetch('api/words').then(async r => { if (r.ok) lex = await r.json() }).catch(() => { })]);
  if ($('seek').value) draw();
}
function clear_() { $('seek').value = '' }
function goto_(f) { clear_(); f(); scrollTo(0, 0) }

// What has to be set first for a setting to be in use, in words.
function first_(m) {
  const [p, w] = (m.def.when || '').split('='), d = m.on[0], up = d.all.get(p); if (!up) return '';
  if (!shown(d, p)) return first_({ def: up, on: [d] });
  if (w == '*') return 'Choose something for “' + up.name + '” first';
  return up.kind == 'switch' ? '“' + up.name + '” is ' + (w == 'true' ? 'off' : 'on') : 'Used when “' + up.name + '” is ' + w.split('|').map(v => say(up, v)).join(', ').replace(/, ([^,]*)$/, ' or $1');
}

function found(q, all, sel, groups) {
  const l = terms(q), out = [], hit = all.map(m => [fit(l, [m.def.name, m.def.page, m.def.options.map(o => o.Name).join(' '), m.def.help, extra(m.key), m.def.tip]), m]).filter(h => h[0]).sort((a, b) => b[0] - a[0]);
  const go = [];
  const lead = (kind, name, f) => go.push(el('button', { onclick: () => goto_(f) }, el('small', {}, kind), name));
  for (const g of groups) if (fit(l, [g.name, PAGES[g.id], lines[g.id], (book_.find(p => p.id == g.id)?.parts || []).map(x => x.name).join(' ')])) lead('Page', g.name, () => { tab = g.id; draw() });
  // A device is chosen alone, but what waits to be applied to others is not lost for it.
  for (const d of devs) if (d.is && fit(l, [nameOf(d), d.room, d.is.model])) lead('Device', nameOf(d), () => { atHouse = false; on = new Set([d.id, ...Object.keys(fresh)]); draw() });
  for (const p of book?.panels || []) if (fit(l, [p.name, 'Panels', p.doc?.room, (p.doc?.pages || []).map(x => x.name).join(' ')])) lead('Panel', p.name, () => { libTab = 'panel'; turn('panels'); edit(p) });
  if (fit(l, ['Panels', 'dashboard room pages editor layout'])) lead('Go to', 'Panels', () => { libTab = 'panel'; turn('panels') });
  for (const [v, n] of SHELVES) if (v != 'panel' && fit(l, [n, 'Library', 'gallery browse faces clocks themes looks'])) lead('Library', n, () => { libTab = v; turn('panels') });
  for (const [v] of SHELVES) if (v != 'panel' && lib) for (const x of things_(v)) if (fit(l, [x.name, 'Library'])) lead(SHELVES.find(s => s[0] == v)[1], x.name, () => { libTab = v; turn('panels'); detail(x) });
  for (const w of lex?.words || []) if (fit(l, [w.phrase, 'Wake words'])) lead('Wake word', w.phrase, () => turn('words'));
  if (fit(l, ['Wake words', 'train record phrase wakeword'])) lead('Go to', 'Wake words', () => turn('words'));
  if (fit(l, ['Compare devices', 'difference align copy match same'])) if (devs.filter(d => d.is).length > 1) lead('Go to', 'Compare devices', () => { draw(); compare() });
  if (fit(l, ['House settings', 'default standard everywhere all devices same'])) lead('Go to', 'House settings', () => visit(true));

  out.push(el('div', { className: 'who' }, el('b', {}, 'Results for “' + q + '”'), sel.length ? el('span', { className: 'dim' }, editing(sel)) : null, el('button', { className: 'link', onclick: () => { clear_(); draw() } }, 'Close search')));
  if (go.length) out.push(el('div', { className: 'leads', role: 'group', 'aria-label': 'Go to' }, ...go.slice(0, 12)));
  const use = hit.filter(h => h[1].see).slice(0, 40), not = hit.filter(h => !h[1].see).slice(0, 12), by = new Map;
  for (const [, m] of use) by.has(m.def.leaf) ? by.get(m.def.leaf).push(m) : by.set(m.def.leaf, [m]); // the page with the best one first
  const head = m => el('h2', {}, el('button', { className: 'link', title: 'Open this page', onclick: () => goto_(() => { tab = m.def.leaf; draw() }) }, m.def.page));
  for (const r of by.values()) out.push(el('section', { className: 'part' }, el('header', {}, head(r[0])), el('div', { className: 'card' }, ...r.map(m => row(m, m.on.length < sel.length ? 'On ' + list(m.on.map(nameOf)) : '')))));
  if (not.length) out.push(el('section', { className: 'part' }, el('header', {}, el('h2', {}, 'Not in use as things are set')), el('div', { className: 'card' }, ...not.map(([, m]) => el('div', { className: 'row one flat' }, el('div', {}, el('span', { className: 'what' }, m.def.name, info(m.def.name, m.def.tip)), el('small', {}, m.def.page + ' · ' + first_(m))), el('div', { className: 'ctl' }, el('button', { className: 'soft', onclick: () => goto_(() => { tab = m.def.leaf; draw() }) }, 'Open page')))))));
  if (!hit.length && !go.length) out.push(el('section', { className: 'card empty' }, el('h2', {}, 'Nothing found'), el('p', { className: 'dim' }, sel.length ? 'Try another word, such as “brightness”, “photos” or “alarm”.' : 'Choose a device to search its settings too.')));
  else if (!sel.length) out.push(el('p', { className: 'dim' }, 'Choose a device to search its settings too.'));
  return out;
}

$('seek').oninput = () => {
  if ($('seek').value.trim() && $('all').hidden) { if (!leave()) { clear_(); return } turn('settings') } else draw();
  if ($('seek').value) others();
};
$('seek').onkeydown = e => { if (e.key == 'Escape' && $('seek').value) { e.preventDefault(); clear_(); draw() } };
for (const t of ['t-pan', 't-word', 't-set']) $(t).addEventListener('click', () => { if ($('seek').value) { clear_(); draw() } });
addEventListener('keydown', e => { if (e.key == '/' && !e.ctrlKey && !e.metaKey && !e.altKey && !e.target.closest?.('input,textarea,select,[contenteditable],dialog')) { e.preventDefault(); $('seek').focus(); $('seek').select() } });
