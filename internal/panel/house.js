'use strict';
/* house settings: how every device should be set. They change nothing by themselves: devices that differ get
   a mark in the list, and are brought back when somebody wants that */

const HOME = 'M4 11l8-7l8 7M6 9.5V20h12V9.5';
// Whether a device can be set to a value at all: not every one has the same buttons or wake words.
const holds = (s, v) => s.kind == 'switch' ? typeof v == 'boolean' : s.kind == 'range' || s.kind == 'time' ? typeof v == 'number' && v >= s.min && (v <= s.max || s.kind == 'time')
  : typeof v == 'string' && (!['choice', 'many'].includes(s.kind) || (s.kind == 'many' ? v.split(',') : [v]).every(x => s.kind == 'many' && !x || (s.options || []).some(o => o.Value === x)));
const alike = (s, a, b) => a === b || s.kind == 'many' && same(String(a).split(',').filter(Boolean), String(b).split(',').filter(Boolean));
const strays = (d, k) => { const s = d.all?.get(k); return !!s && !s.own && k in house && holds(s, house[k]) && !alike(s, val(d, k), house[k]) };
const odd = d => d.is ? Object.keys(house).filter(k => strays(d, k) && shown(d, k)) : [];

async function keep(set_) {
  let r; try { r = await post('api/house', { set: set_ }) } catch { r = null }
  if (r?.ok) house = (await r.json()).house; else said = r ? await r.text() : 'The panel does not answer.';
  draw(); return !!r?.ok;
}
// Gives devices the house settings. As everything else, it is applied with the others.
function toHouse(l, keys = Object.keys(house)) {
  let page = '';
  for (const d of l) for (const k of keys) if (strays(d, k)) {
    const s = d.all.get(k), f = fresh[d.id] ||= {}; if (shown(d, k)) page ||= s.group;
    alike(s, now(d, k), house[k]) ? delete f[k] : f[k] = house[k]; if (!Object.keys(f).length) delete fresh[d.id];
  }
  on = new Set([...on, ...l.map(d => d.id)]); said = ''; return page;
}
function useHouse(d) { on = new Set([d.id, ...Object.keys(fresh)]); const p = toHouse([d]); if (p) tab = p; clear_(); draw() }

// The small house beside a setting, and what it says below.
function houseMark(m) {
  if (m.def.own) return null; const is = m.key in house;
  return el('button', { className: 'i home', type: 'button', id: 'h-' + m.key, 'aria-pressed': String(is), 'aria-label': m.def.name + ': house setting', 'data-tip': is ? 'A house setting: devices that are set differently are marked. Click to let every device be as it is.' : 'Make this a house setting: every device should be set like this, and those that are not get a mark.', onclick: () => {
    tip(null); if (is) return keep({ [m.key]: null });
    if (m.value !== undefined) return keep({ [m.key]: m.value });
    const vals = [...new Set(m.on.map(d => val(d, m.key)))]; // they differ: which one is it to be
    const d = dialog(false, el('div', { className: 'pickone' }, el('h2', {}, m.def.name), el('p', {}, 'Which is the house setting?'), el('div', { className: 'chips' }, ...vals.map(v => el('button', { onclick: () => { d.close(); keep({ [m.key]: v }) } }, say(m.def, v)))), el('div', { className: 'end' }, el('button', { onclick: () => d.close() }, 'Cancel'))));
  } }, icon(HOME));
}
function houseNote(m) {
  if (!(m.key in house) || m.def.own) return null; const off_ = m.on.filter(d => strays(d, m.key));
  if (!off_.length) return m.on.every(d => alike(d.all.get(m.key), val(d, m.key), house[m.key])) ? el('small', { className: 'ofhouse' }, 'House setting') : el('small', {}, 'House setting: ' + say(m.def, house[m.key]) + '. Not possible here');
  return el('small', { className: 'ofhouse' }, 'House setting: ' + say(m.def, house[m.key]) + ' ', el('button', { className: 'link', onclick: () => { toHouse(off_, [m.key]); draw() } }, 'Use it'),
    m.value !== undefined ? ' · ' : null, m.value !== undefined ? el('button', { className: 'link', onclick: () => keep({ [m.key]: m.value }) }, 'Make “' + say(m.def, m.value) + '” the house setting') : null);
}
// The mark in the list of devices.
function houseFlag(d) {
  const n = odd(d).length; if (!n) return null;
  return el('small', { className: 'flag' }, plural(n, 'setting') + (n == 1 ? ' differs ' : ' differ '), el('button', { className: 'link', type: 'button', title: 'Give ' + nameOf(d) + ' the house settings: ' + odd(d).map(k => d.all.get(k).name).join(', '), onclick: e => { e.preventDefault(); useHouse(d) } }, 'Use house settings'));
}
const houseFoot = () => devs.filter(d => d.is).length < 2 && !Object.keys(house).length ? null : el('div', { className: 'foot' },
  el('button', { className: 'link', id: 'houses', onclick: houses }, 'House settings' + (Object.keys(house).length ? ' (' + Object.keys(house).length + ')' : '')),
  devs.filter(d => d.is).length > 1 ? el('button', { className: 'link', id: 'compare', title: 'See where devices are set differently, and make one like the others', onclick: compare }, 'Compare settings') : null);

// All of them at once.
function houses() {
  const box = el('div', { className: 'diff houses' }), all = el('button', { className: 'go', onclick: () => { const p = toHouse(devs.filter(d => odd(d).length)); if (p) tab = p; d.close(); draw() } }, 'Use them everywhere');
  function show() {
    const at = k => { const i = order.indexOf(k); return i < 0 ? 1e3 : i }, keys = Object.keys(house).map(k => [k, devs.find(d => d.all.has(k))?.all.get(k)]);
    keys.sort((a, b) => pages.indexOf(a[1]?.group) - pages.indexOf(b[1]?.group) || at(a[0]) - at(b[0])); let page = ''; const out = [];
    for (const [k, s] of keys) {
      if ((s?.page || 'Not reached now') != page) out.push(el('h3', {}, page = s?.page || 'Not reached now'));
      const l = devs.filter(d => d.is && strays(d, k) && shown(d, k));
      out.push(el('div', { className: 'one' }, el('b', {}, s?.name || k, l.length ? el('small', { className: 'flag' }, 'Different on ' + list(l.map(nameOf))) : null), el('span', {}, s ? say(s, house[k]) : String(house[k])),
        el('button', { className: 'icon', title: 'No longer a house setting', 'aria-label': (s?.name || k) + ': no longer a house setting', onclick: async () => { await keep({ [k]: null }); show() } }, icon(CLOSE))));
    }
    if (!keys.length) out.push(el('p', { className: 'dim' }, 'There are none yet. Click the small house beside a setting, and every device should be set like that.'));
    box.replaceChildren(...out); all.hidden = !devs.some(d => odd(d).length);
  }
  show();
  const d = dialog(true, el('div', { className: 'pickone' }, el('h2', {}, 'House settings'), el('p', { className: 'dim' }, 'How every device should be set. Devices that differ are marked in the list, and change only when you say so.'), box, el('div', { className: 'end' }, el('button', { onclick: () => d.close() }, 'Close'), all)));
}
