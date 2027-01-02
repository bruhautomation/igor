'use strict';
/* the library: everything a screen can show and a device can play, in one place. What comes with Igor and what is in the
   gallery stays as it is; changing one makes a copy, and copies are the owner's own. */

const SHELVES = [['home', 'Home screens'], ['screensaver', 'Screensavers'], ['theme', 'Colors'], ['sounds', 'Sounds'], ['panel', 'Panels']];
const KEY_OF = { home: 'home.style', screensaver: 'saver.kind', theme: 'look.theme' };
const ONE = { home: 'home screen', screensaver: 'screensaver', theme: 'set of colors', sounds: 'set of sounds', panel: 'panel' };
let lib = null, libTab = 'home', libAt = '', libSaid = '', libPlay = null, libSeen = new Map; // the library, the shelf, the device it is looked at for
try { libTab = SHELVES.some(s => s[0] == localStorage.getItem('igor.shelf')) ? localStorage.getItem('igor.shelf') : libTab } catch { }

async function libLoad() {
  let r; try { r = await fetch('api/library') } catch { r = null }
  if (r?.ok) { lib = await r.json(); libSaid = '' } else libSaid = 'The library could not be read. Try Refresh.';
  if (!$('library').hidden) libDraw();
}
function libOpen(to) { if (to) libTab = to; $('library').hidden = !!ed; libDraw(); libLoad() }
const libDevs = () => devs.filter(d => d.is && (libTab == 'sounds' ? d.all.has('sound.theme') : d.is.screen && d.all.has('home.style')));
const libDev = () => { const l = libDevs(); return l.find(d => d.id == libAt) || l.find(d => on.has(d.id)) || l[0] };

/* what there is, in one shape: where it is from is from: yours, gallery or igor */
function things_(shelf) {
  const kind = ['home', 'screensaver'].includes(shelf) ? 'face' : shelf, fits = x => x.kind == kind && (kind != 'face' || (x.use || []).includes(shelf));
  const own = (lib?.mine || []).filter(fits), pure = x => own.find(o => o.pristine && o.from == x.id);
  const show = (lib?.gallery || []).filter(fits).map(x => ({ ...x, from: x.set ? 'igor' : 'gallery', has: x.set ? '' : pure(x)?.id || '', doc: kind == 'sounds' || !!x.files[kind + '.json'] }));
  const mine = own.filter(o => !o.pristine || !show.some(x => x.id == o.from)).map(o => ({ ...o, of: o.from, from: 'yours', has: o.id, doc: true }));
  const rank = x => { const k = KEY_OF[shelf]; if (!k || !x.set) return 0; for (const d of devs) { const i = d.all?.get(k)?.options?.findIndex(o => o.Value == x.set[k]); if (i >= 0) return i } return 99 };
  show.sort((a, b) => rank(a) - rank(b));
  return [...mine, ...show].map(x => ({ ...x, shelf }));
}
const tuneIds = x => Object.entries(x.sounds || {}).map(([w, f]) => ['sound.' + w, 'own-' + x.files[f]?.sum.slice(0, 10)]);
function inUse(x, d) {
  if (!d?.all) return false; const is = k => now(d, k);
  if (x.shelf == 'sounds' && x.from == 'yours') return x.on.includes(d.id) && Object.entries(x.wants).every(([k, v]) => !d.all.has(k) || is(k) == v);
  if (x.shelf == 'sounds' && things_('sounds').some(y => y.from == 'yours' && inUse(y, d))) return false; // it is called what they call it
  if (x.shelf == 'sounds' && x.sounds) return tuneIds(x).every(([k, v]) => !d.all.has(k) || is(k) == v);
  if (x.shelf == 'sounds') return is('sound.theme') == x.set['sound.theme'] && !things_('sounds').some(y => y.from == 'gallery' && inUse(y, d));
  if (x.set) return Object.entries(x.set).every(([k, v]) => typeof v != 'string' || is(k) == v);
  return !!x.has && is(KEY_OF[x.shelf]) == x.has;
}
const usedOn = x => devs.filter(d => d.is && inUse(x, d));
const origin = x => x.from == 'yours' ? 'Yours' : x.from == 'igor' ? 'Comes with Igor' : 'Gallery, by ' + x.by;
// What a preview of it is told: the device's own settings, and those that choose it. Colors show on the home screen that
// has the most of them, because one's own may have its own colors.
const base = (x, d) => ({ ...looks(d), ...(x.shelf == 'theme' ? { 'home.style': 'all' } : {}) });
const wear = (x, d) => ({ ...base(x, d), ...(x.set || { [KEY_OF[x.shelf]]: x.has && x.from == 'yours' ? x.has : 'own-gallery-' + x.id }) });
const libShow = shelf => shelf == 'screensaver' ? 'saver' : 'home';

/* pictures are drawn when they come into sight, a few at a time */
let drawing_ = 0; const queue_ = [];
function nextPic() { while (drawing_ < 3 && queue_.length) { const [i, q, v] = queue_.shift(); if (!i.isConnected) continue; drawing_++; still(q, v).then(u => { if (u) i.src = u; drawing_--; nextPic() }) } }
const sight_ = new IntersectionObserver(l => { for (const e of l) if (e.isIntersecting) { sight_.unobserve(e.target); queue_.push(libSeen.get(e.target)); libSeen.delete(e.target); nextPic() } }, { rootMargin: '300px' });
// The picture of what does not depend on a device.
const still_ = x => x.shelf == 'sounds' && x.from == 'yours' ? `api/library/${x.id}/picture.png?v=${x.versions[0].v}` : x.shot ? `api/gallery/${x.kind}/${x.id}/${x.shot}` : '';
function shot(x, d, wide = 360) {
  const i = el('img', { alt: '' });
  if (x.shelf == 'sounds' || x.shelf == 'panel' || !d) { const u = still_(x); if (u) i.src = u; return i }
  const [w, h] = shape(d); libSeen.set(i, [i, { set: wear(x, d), show: libShow(x.shelf), w, h, wide }, x.versions?.[0].v]); sight_.observe(i); return i;
}

/* the page */
function libDraw() {
  const box = $('library'); if (box.hidden) return;
  const d = libDev(), all = libDevs(), at = document.activeElement?.id, y = scrollY; libSeen.clear(); sight_.disconnect();
  const bar = el('div', { className: 'lib-top' }, el('nav', { 'aria-label': 'Library' }, ...SHELVES.map(([v, n]) => el('button', { id: 'shelf-' + v, 'aria-current': String(v == libTab), onclick: () => { libTab = v; try { localStorage.setItem('igor.shelf', v) } catch { } libPlay = null; turn('panels') } }, n))),
    libTab != 'panel' && all.length > 1 ? el('label', { className: 'line' }, el('span', { className: 'dim' }, 'For'), el('select', { id: 'lib-at', onchange: e => { libAt = e.target.value; libDraw() } }, ...all.map(x => el('option', { value: x.id, selected: x == d }, nameOf(x))))) : null);
  $('panels').hidden = libTab != 'panel';
  if (libTab == 'panel') { libPlay = null; box.replaceChildren(bar); if (!ed && book && !$('panels').querySelector('.from-gallery')) $('panels').append(...libPanels()); return }
  const l = things_(libTab), [mine, got, has] = ['yours', 'gallery', 'igor'].map(f => l.filter(x => x.from == f)), no = t => el('p', { className: 'dim' }, t);
  const part = (h, line, xs, none) => xs.length || none ? el('section', { className: 'lib-part' }, el('header', {}, el('h2', {}, h), el('small', {}, line)), xs.length ? el('div', { className: 'lib-grid' + (d && shape(d)[1] > shape(d)[0] && libTab != 'sounds' ? ' tall' : '') }, ...xs.map(x => tile(x, d))) : no(none)) : null;
  if (!d && !looked || !lib && !libSaid) box.replaceChildren(bar, no('Opening the library…'));
  else if (!lib) box.replaceChildren(bar, no(libSaid));
  else box.replaceChildren(...[bar, d ? libNow(l.find(x => inUse(x, d)), d) : null,
    part('Yours', 'Change them as you like. A change ' + (libTab == 'sounds' ? 'is heard on every device' : 'shows on every screen') + ' that uses it, and older versions are kept.', mine, 'None yet. Open any ' + ONE[libTab] + ' below and choose “Make my own copy”, or ask your assistant for one. It appears here.'),
    el('div', { className: 'lib-rule' }, el('b', {}, 'These never change.'), ' Changing one makes a copy that is yours, and it appears above.'),
    part('From the gallery', 'Made by people who have Igor, and shared on GitHub.', got), part('Comes with Igor', 'On every device already.', has),
    libTab == 'sounds' ? ownSounds() : null,
    lib.away ? el('p', { className: 'dim' }, 'Whether the gallery has anything new could not be seen just now: ' + lib.away + '.') : null].filter(Boolean));
  if (at && at != document.activeElement?.id) $(at)?.focus({ preventScroll: true }); scrollTo(0, y);
}
function tile(x, d) {
  const u = usedOn(x), here = d && inUse(x, d), [w, h] = d && x.shelf != 'sounds' ? shape(d) : [16, 10];
  return el('button', { className: 'lib-tile' + (here ? ' on' : ''), id: 'tile-' + x.from + '-' + x.id, onclick: () => detail(x) }, el('span', { className: 'pic', style: `aspect-ratio:${w}/${h}` }, shot(x, d)),
    el('b', {}, x.name, x.new ? el('i', { className: 'tag' }, 'New') : null), el('small', {}, u.length ? 'In use on ' + (u.length > 2 ? plural(u.length, 'device') : list(u.map(nameOf))) : x.from == 'yours' ? 'Changed ' + ago(x.versions[0].at) : x.from == 'gallery' ? 'By ' + x.by : ' '));
}
const ago = t => { const m = (Date.now() - new Date(t)) / 6e4; return m < 2 ? 'just now' : m < 60 ? Math.round(m) + ' minutes ago' : m < 1440 ? plural(Math.round(m / 60), 'hour') + ' ago' : m < 14400 ? plural(Math.round(m / 1440), 'day') + ' ago' : new Date(t).toLocaleDateString() };

// What is on the device now: how it looks, where it is from, and what of it is shown.
const PIECES = ['weather.on', 'home.calendar', 'home.date', 'home.playing', 'clock.24'];
function libNow(x, d) {
  const k = KEY_OF[libTab], say_ = k ? say(d.all.get(k), now(d, k)) : themeName([d]), name = x?.name || say_, [w, h] = shape(d), put = (key, v, t) => force({ [d.id]: { [key]: v } }, t, true);
  const acts = x ? el('div', { className: 'acts' }, el('button', { className: 'go', onclick: () => detail(x) }, x.from == 'yours' ? 'Change it' : x.doc ? 'Look closer, or make a copy' : 'Look closer')) : null;
  const sw = s => el('label', { className: 'lib-switch' }, el('span', {}, s.name, s.help ? el('small', {}, s.help) : null), s.kind == 'switch' ? el('input', { type: 'checkbox', id: 'lib-' + s.key, checked: !!now(d, s.key), onchange: e => put(s.key, e.target.checked, s.name + (e.target.checked ? ' is on.' : ' is off.')) }) : control(s, now(d, s.key), 'lib-' + s.key, v => put(s.key, v, s.name + ' is ' + say(s, v) + ' now.'), [d]));
  const has = PIECES.filter(q => d.all.has(q)), cal = d.all.get('calendar.of'), pieces = libTab == 'home' ? [
    el('h3', {}, 'Show on the home screen'), ...has.filter(q => q != 'home.calendar' || cal?.value).map(q => sw(d.all.get(q))),
    !String(now(d, k)).startsWith('own-') && now(d, k) != 'big' && d.all.has('clock.face') ? sw(d.all.get('clock.face')) : null,
    has.includes('home.calendar') ? cal && !cal.value ? el('small', {}, 'Events show once you choose your calendars under Settings › Calendar.') : null : el('small', {}, 'Update Igor on ' + nameOf(d) + ' to turn the calendar, the date and the music on and off here too.'),
    el('small', {}, 'These hold for every home screen, also for your own. Those that come with Igor move together to fill the space.')] : libTab == 'screensaver' ? [el('small', {}, 'When it starts, and what else it shows, is under Settings › Screensaver.')] : [];
  let pic;
  if (libTab == 'sounds') { libPlay = null; pic = x ? shot(x, d) : null }
  else {
    const q = { set: looks(d), show: libShow(libTab), w, h, wide: 800 }, key = JSON.stringify([d.id, q]);
    if (libPlay?.key == key && $('library').contains(libPlay.img)) pic = libPlay.img; else { pic = libPlay?.id == d.id && libPlay.tab == libTab ? libPlay.img : el('img', {}); pic.alt = 'What ' + nameOf(d) + ' shows'; libPlay = { key, img: pic, id: d.id, tab: libTab }; play(pic, q, ++run) }
  }
  return el('section', { className: 'card lib-now' + (h > w && libTab != 'sounds' ? ' tall' : '') }, pic ? el('span', { className: 'glass', style: libTab == 'sounds' ? 'aspect-ratio:16/10;--r:1.6' : `--r:${w / h};aspect-ratio:${w}/${h}` }, pic) : null,
    el('div', { className: 'lib-side' }, el('div', {}, el('small', {}, 'On ' + nameOf(d) + ' now'), el('h2', {}, name), x ? el('span', { className: 'badge ' + x.from }, origin(x)) : null), acts, ...pieces.filter(Boolean)));
}

/* bringing one to devices, and choosing it there */
async function libUse(x, l) {
  let set = x.set, sets_ = null, bad = {}, t = x.name;
  if (x.shelf == 'sounds' || !set) {
    let r; try { r = await post('api/library/use', { kind: x.kind, id: x.has || x.id, as: x.shelf, devices: l.map(d => d.id) }) } catch { r = null }
    if (!r?.ok) throw r ? (await r.text()).trim() : 'The panel does not answer.'; const j = await r.json(); set = j.set; sets_ = j.sets; bad = j.bad || {}; lib.mine = j.mine; if (sets_) await load();
  }
  if (x.shelf == 'screensaver') set = { ...set, 'saver.on': true };
  const to = l.map(d => devs.find(o => o.id == d.id)).filter(d => d?.is && !bad[d.id]), no = Object.entries(bad).map(([i, w]) => nameOf(devs.find(d => d.id == i)) + ': ' + w + '.').join(' ');
  if (!to.length) throw no;
  const sets = {}; for (const d of to) {
    sets[d.id] = Object.fromEntries(Object.entries(sets_?.[d.id] || set).filter(([k]) => d.all.has(k)));
  }
  await force(sets, t + ' is on ' + (to.length > 2 ? plural(to.length, 'device') : list(to.map(nameOf))) + ' now.' + (no ? ' ' + no : ''), true);
}

/* the parts of a face, in words: what is alike goes on and off together */
const WORD = { 'time|hour|minute|half|half_up|ampm|second|seconds': 'Time', 'date|weekday|day|day_short|month|month_short|month_number|year|week': 'Date', 'temp|sky|high|low|rain|humidity|wind': 'Weather', battery: 'Battery', name: 'Name of the device', 'sunrise|sunset|sun': 'Sunrise and sunset', 'title|artist|song|playing': 'Music', timer: 'Timer' };
const wordOf = w => w.startsWith('event') ? 'Next event' : WORD[Object.keys(WORD).find(k => k.split('|').includes(w))] || w.replaceAll('_', ' ');
const PIECE = { clock: 'Clock', weather: 'Weather', forecast: 'Weather of the next days', days: 'Weather of the next days', events: 'Events', week: 'The week', hand: 'Clock hands', ring: 'Rings', bar: 'Bars', dots: 'Dots', ticks: 'Ticks', numerals: 'Numbers on the dial', image: 'Picture', icon: 'Icons' };
function pieceOf(p) {
  if (p.kind == 'text') { const w = [...new Set([...String(p.text).matchAll(/\{(\w+)\}/g)].map(m => wordOf(m[1])))]; return w.length ? list(w.map((t, i) => i ? t.toLowerCase() : t)) : '“' + String(p.text).slice(0, 30) + '”' }
  if (p.kind == 'icon' && p.icon == '{sky}') return 'Weather';
  return PIECE[p.kind] || 'Lines and shapes';
}
const tidy = doc => { const o = [], j = JSON.stringify, many = l => '[\n    ' + l.map(x => j(x)).join(',\n    ') + '\n  ]'; for (const k in doc) o.push('  ' + j(k) + ': ' + (['parts', 'tall'].includes(k) && doc[k]?.length ? many(doc[k]) : j(doc[k]))); return '{\n' + o.join(',\n') + '\n}' };

async function detail(x) {
  let doc = null, was = '', text = false, bad = '', busy_ = false, sure = false, all = false, mine = 0, d = libDev(); const yours = x.from == 'yours', face_ = x.kind == 'face', img = el('img', { alt: x.name });
  const box = el('div', { className: 'lib-detail' }), dlg = dialog(true, box); dlg.classList.add('wide'); dlg.onclose = () => { dlg.onclose = null; mine++; hush(); libPlay = null; libDraw() };
  const again_ = id => { dlg.onclose = null; mine++; dlg.close(); libDraw(); const y = things_(x.shelf).find(o => o.has == id && o.from == 'yours'); if (y) detail(y) };
  const run_ = async f => { busy_ = true; bad = ''; body(); try { await f() } catch (e) { bad = String(e?.message || e).trim() } busy_ = false; if (box.isConnected) body() };
  const call = async (to, q) => { let r; try { r = await post('api/library/' + to, q) } catch { throw 'The panel does not answer.' } if (!r.ok) throw await r.text(); const j = await r.json(); if (j.mine) lib.mine = j.mine; return j };
  const changed = () => doc && JSON.stringify(doc) != was;
  // It moves, as it will there; what is not saved yet is shown too.
  async function look_() {
    const me = ++mine, id = 'd' + Math.random().toString(36).slice(2), [w, h] = d ? shape(d) : [1280, 800]; let url = '';
    while (me == mine && box.isConnected) {
      const q = { id, set: changed() ? { ...base(x, d), [KEY_OF[x.shelf]]: 'own-try' } : wear(x, d), show: libShow(x.shelf), w, h, wide: 900, ...(changed() ? { Try: { kind: x.kind, doc }, Like: x.id } : {}) };
      let r; try { r = await post('api/preview', q) } catch { r = null } if (me != mine) return;
      if (r?.ok) { const u = URL.createObjectURL(await r.blob()); img.src = u; if (url) URL.revokeObjectURL(url); url = u; if (bad && !busy_ && bad.startsWith('Not drawn')) { bad = ''; body() } } else if (r?.status == 422) { const t = 'Not drawn: ' + (await r.text()).trim(); if (bad != t) { bad = t; body() } return } else await wait(2e3);
      await wait(x.shelf == 'screensaver' ? 90 : 900);
    }
  }
  const save_ = more => run_(async () => { const j = await call('save', { id: x.id, ...more }); if (x.shelf == 'sounds') await load(); if (j.bad?.length) { said = list(j.bad) + '. It is brought there later.' } else said = x.name + ' is saved' + (x.on?.length ? (x.shelf == 'sounds' ? ', and is used on ' : ', and shows on ') + list(x.on.map(i => nameOf(devs.find(o => o.id == i) || { name: i }))) : '') + '.'; x = things_(x.shelf).find(o => o.from == 'yours' && o.id == x.id) || x; await open_() });
  async function open_() { if (!yours || !['face', 'theme', 'sounds'].includes(x.kind)) return; const r = await fetch('api/library/' + x.id); if (!r.ok) throw await r.text(); doc = (await r.json()).doc; was = JSON.stringify(doc); text = false; if (x.shelf == 'sounds') { tunesOf().then(() => body()); img.src = still_(x) } else look_() }
  function pieces() {
    const by = new Map; for (const p of [...doc.parts || [], ...doc.tall || []]) by.set(pieceOf(p), [...(by.get(pieceOf(p)) || []), p]);
    return [el('h3', {}, 'What it shows'), el('div', { className: 'lib-pieces' }, ...[...by].map(([n, l]) => el('label', {}, el('input', { type: 'checkbox', checked: l.some(p => !p.off), onchange: e => { for (const p of l) e.target.checked ? delete p.off : p.off = true; body(); look_() } }), n)))];
  }
  function colors() { const n = { top: 'Background, top', low: 'Background, bottom', card: 'Cards', line: 'Lines', text: 'Text', quiet: 'Quiet text', accent: 'Accent', on_accent: 'Text on the accent', bad: 'Warnings', warm: 'Warm' };
    return [el('h3', {}, 'Colors'), el('div', { className: 'lib-pieces' }, ...Object.entries(doc.colors || {}).map(([k, v]) => el('label', {}, el('input', { type: 'color', value: String(v).slice(0, 7), oninput: e => { doc.colors[k] = e.target.value; look_() }, onchange: () => body() }), n[k] || k)))] }
  function versions() { const l = x.versions || []; return l.length < 2 ? [] : [el('details', { open: all, ontoggle: e => all = e.target.open }, el('summary', {}, plural(l.length - 1, 'older version')), el('ul', { className: 'lib-old' }, ...l.slice(1).map(v => el('li', {}, el('span', {}, new Date(v.at).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }), v.note ? el('small', {}, ' ' + v.note) : null), el('button', { className: 'link', disabled: busy_, onclick: () => save_({ back: v.v }) }, 'Go back to this')))))] }
  // Which sound is for what, in a set of their own.
  function tuning() {
    const at = [d, ...devs].filter(o => o?.all), def = k => { for (const o of at) if (o.all.has(k)) return o.all.get(k) }, themes = def('sound.theme')?.options || [], title = themes.find(o => o.Value == doc.theme)?.Name;
    const pick = (id, label, v, groups, to) => el('select', { id, 'aria-label': label, onchange: e => { to(e.target.value); hush(); body() } }, ...groups.map(([h, l]) => h ? l.length ? el('optgroup', { label: h }, ...l.map(([a, b]) => el('option', { value: a, selected: a == v }, b))) : null : l.map(([a, b]) => el('option', { value: a, selected: a == v }, b))).flat().filter(Boolean));
    const keys = [...new Set(at.flatMap(o => [...o.all.values()]).filter(s => s.sound && s.key != 'sound.theme').map(s => s.key))], l = Object.assign(d ? [d] : [], { theme: doc.theme });
    return [el('h3', {}, 'Its sounds'), el('label', { className: 'lib-tune' }, el('span', {}, 'Theme'), el('span', {}, pick('set-theme', 'Theme', doc.theme || '', [['', [['', 'The one that is on the device'], ...themes.map(o => [o.Value, o.Name])]]], v => { if (v) doc.theme = v; else delete doc.theme }))),
      ...keys.map(k => { const s = def(k), w = k.slice(6), v = doc.sounds?.[w] ?? '', o = s.options.filter(o => !isOwn(o.Value)).map(o => [o.Value, o.Value == 'theme' ? 'From the theme' : o.Name]), plain_ = o.filter(([a]) => !isThemes(a)), known = (tunes || []).map(t => [t.id, t.name]); if (isOwn(v) && !known.some(([a]) => a == v)) known.push([v, 'One of your own']);
        const heard = v || s.options.find(o => o.Value == usual[k])?.Value || 'theme', can = !silent(heard) && (heard != 'theme' || doc.theme);
        return el('div', { className: 'lib-tune' }, el('label', { htmlFor: 'set-' + w }, s.name), el('span', {}, el('button', { className: 'icon', type: 'button', disabled: !can, 'aria-label': 'Play: ' + s.name, 'data-plays': k + heard, onclick: () => { const p = playAt; playAt = ''; hear(s, heard, l); playAt = p } }, icon(PLAY)),
          pick('set-' + w, s.name, v, [['', [['', doc.theme ? 'As usual in ' + title : 'As it was before']]], ['Your own', known], ['', plain_], ['From a theme', o.filter(([a]) => isThemes(a))]], n => { doc.sounds ||= {}; if (n) doc.sounds[w] = n; else delete doc.sounds[w] }))) }),
      el('small', {}, 'Add a sound file under “Your own sounds” on the page of the sounds. It is a choice here then.')];
  }
  function hearing() {
    if (x.shelf != 'sounds') return []; if (yours) return doc ? tuning() : []; const l = [...(d?.all || new Map).values()].filter(s => s.sound && s.key != 'sound.theme' && (x.sounds ? x.sounds[s.key.slice(6)] : s.options.some(o => o.Value == 'theme')));
    return [el('h3', {}, 'Listen'), el('div', { className: 'lib-pieces' }, ...l.map(s => { const v = x.sounds ? s.key : x.set['sound.theme'] + '-' + (s.key == 'sound.tap' ? 'press' : s.key.slice(6)), key = x.sounds ? 'lib' + s.key : s.key + v;
      return el('button', { className: 'hear', type: 'button', onclick: () => { if (!x.sounds) { playAt = ''; return hear(s, v, [d]) } const w = playsWhat; hush(); if (w == key) return; const a = new Audio(`api/gallery/sounds/${x.id}/${x.sounds[s.key.slice(6)]}`); playing = a; playsWhat = key; marks(); a.onended = a.onerror = () => { if (playing == a) hush() }; a.play().catch(() => hush()) } }, el('span', { className: 'icon', 'data-plays': key }, icon(PLAY)), s.name) }))];
  }
  function ask_() {
    if (!x.doc) return []; const t = yours ? `Change my Igor ${ONE[x.shelf]} “${x.name}” (${x.id})${d ? ' on ' + nameOf(d) : ''}: ` : `Make me an Igor ${ONE[x.shelf]} like “${x.name}”${d ? ' for ' + nameOf(d) : ''}, but `;
    const b = el('button', { className: 'link', onclick: () => { navigator.clipboard?.writeText(t); b.textContent = 'Copied' } }, 'Copy');
    return [el('div', { className: 'lib-ask' }, el('small', {}, yours ? 'Or ask your assistant, such as Claude. It changes this one, here and wherever it is used:' : 'Or ask your assistant, such as Claude. It makes a copy for you, and this one stays:'), el('div', { className: 'line' }, el('q', {}, t + '…'), b))];
  }
  function body() {
    d = devs.find(o => o.id == d?.id) || d; // it was asked again since
    const u = usedOn(x), here = d && inUse(x, d), ls = libDevs(), rest = ls.filter(o => !inUse(x, o)), y = box.querySelector('.lib-side')?.scrollTop || 0, [w, h] = d && x.shelf != 'sounds' && x.shelf != 'panel' ? shape(d) : [16, 10], at = document.activeElement?.id;
    const name = yours ? el('input', { type: 'text', id: 'lib-name', value: doc?.name || x.name, maxLength: 40, 'aria-label': 'Name', onchange: e => { if (doc && e.target.value.trim()) { doc.name = e.target.value.trim(); body() } } }) : el('h2', {}, x.name);
    const go = changed() ? el('button', { className: 'go', disabled: busy_ || !!bad, onclick: () => save_({ doc }) }, busy_ ? 'Saving…' : 'Save') : here ? el('button', { disabled: true }, 'In use on ' + nameOf(d)) : d ? el('button', { className: 'go', disabled: busy_, onclick: () => run_(async () => { await libUse(x, [d]); x = things_(x.shelf).find(o => o.from == x.from && o.id == x.id) || x }) }, busy_ ? 'One moment…' : 'Use on ' + nameOf(d)) : null;
    box.replaceChildren(el('span', { className: 'glass', style: `--r:${w / h};aspect-ratio:${w}/${h}` }, img), el('div', { className: 'lib-side' }, ...[
      el('div', { className: 'line' }, el('span', { className: 'badge ' + x.from }, origin(x)), el('button', { className: 'icon', 'aria-label': 'Close', onclick: () => dlg.close() }, icon(CLOSE))), name, x.about ? el('p', {}, x.about) : null,
      yours && x.of ? el('small', {}, 'Made from ' + ((lib.gallery || []).find(g => g.id == x.of && g.kind == x.kind)?.name || x.of) + '.') : null,
      u.length ? el('small', {}, 'In use on ' + list(u.map(nameOf)) + '.' + (yours && changed() ? ' Saving changes it there.' : '')) : null,
      el('div', { className: 'acts' }, go, changed() ? el('button', { onclick: () => { doc = JSON.parse(was); bad = ''; body(); if (x.shelf != 'sounds') look_() } }, 'Discard') : null,
        !changed() && rest.length > 1 ? el('button', { disabled: busy_, onclick: () => run_(async () => { await libUse(x, rest); x = things_(x.shelf).find(o => o.from == x.from && o.id == x.id) || x }) }, 'Use on all ' + (x.shelf == 'sounds' ? 'devices' : 'screens')) : null,
        x.doc && !changed() ? el('button', { disabled: busy_, onclick: () => run_(async () => again_((await call('copy', { kind: x.kind, id: yours ? x.id : x.id })).id)) }, yours ? 'Copy' : 'Make my own copy') : null),
      bad ? el('p', { className: 'bad', role: 'alert' }, bad) : null,
      !yours && x.doc ? el('small', {}, 'It stays as it is. Your copy is yours to change, and is kept under “Yours”.') : null,
      ...hearing(), ...(yours && doc && x.shelf != 'sounds' ? face_ ? pieces() : colors() : []), ...versions(),
      yours && doc ? el('details', { open: text, ontoggle: e => text = e.target.open }, el('summary', {}, 'Edit as text'), el('textarea', { id: 'lib-text', spellcheck: false, value: tidy(doc), 'aria-label': 'The document', onchange: e => { try { doc = JSON.parse(e.target.value); bad = '' } catch (er) { bad = 'That is not complete: ' + er.message } body(); if (!bad && x.shelf != 'sounds') look_() } })) : null,
      ...ask_(),
      yours ? el('div', { className: 'line lib-end' }, el('a', { href: 'api/library/' + x.id + '/folder.zip', download: '' }, 'Download to share'), el('button', { className: 'soft' + (sure ? ' bad' : ''), disabled: busy_, onclick: () => { if (!sure) { sure = true; body(); return } sure = false; run_(async () => { await call('save', { id: x.id, gone: true }); said = x.name + ' was deleted.'; dlg.close(); draw() }) } }, sure ? 'Delete it, with all versions?' : 'Delete')) : null,
      !yours ? el('small', {}, 'License: ' + x.license + '.') : null].filter(Boolean)));
    box.querySelector('.lib-side').scrollTop = y; marks(); if (at) $(at)?.focus({ preventScroll: true });
  }
  if (x.shelf == 'sounds') img.src = still_(x); else if (!yours) look_();
  body(); if (yours) try { await open_(); body() } catch (e) { bad = String(e); body() }
}

// Panels of the gallery stand below the owner's own; one is where a new panel can begin.
function libPanels() {
  const l = things_('panel'); if (!l.length) return [];
  return [el('section', { className: 'lib-part from-gallery' }, el('header', {}, el('h2', {}, 'From the gallery'), el('small', {}, 'To begin a panel of your own with. Then choose your lights and rooms in place of the ones in it.')), el('div', { className: 'lib-grid' }, ...l.map(x => el('button', { className: 'lib-tile', onclick: () => libPanel(x) }, el('span', { className: 'pic', style: 'aspect-ratio:16/10' }, shot(x)), el('b', {}, x.name), el('small', {}, x.about)))))];
}
async function libPanel(x) {
  const bad = el('p', { className: 'bad', role: 'alert' }), go = el('button', { className: 'go', onclick: async () => {
    go.disabled = true; try { const r = await fetch('api/gallery/panel/' + x.id); if (!r.ok) throw { why: await r.text() }; const doc = await (await ask('read', { text: (await r.json()).text })).json(); d.close(); edit({ id: '', name: x.name, theme: '', doc, used: [] }) } catch (e) { bad.textContent = e.why || String(e); go.disabled = false }
  } }, 'Start a panel with it');
  const d = dialog(true, el('div', { className: 'lib-detail' }, el('span', { className: 'glass', style: '--r:1.6;aspect-ratio:16/10' }, shot(x)), el('div', { className: 'lib-side' }, el('div', { className: 'line' }, el('span', { className: 'badge gallery' }, origin(x)), el('button', { className: 'icon', 'aria-label': 'Close', onclick: () => d.close() }, icon(CLOSE))), el('h2', {}, x.name), el('p', {}, x.about), el('div', { className: 'acts' }, go), bad, el('small', {}, 'This makes a new panel. The ones you have stay as they are.'))));
  d.classList.add('wide');
}
