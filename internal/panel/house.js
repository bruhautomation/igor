'use strict';
/* house settings: how every device should be set. They begin with what Igor would choose and are changed like
   those of a device, on the same pages. They change nothing by themselves: devices that differ get a mark in
   the list, and take them over when somebody wants that */

const HOME = 'M4 11l8-7l8 7M6 9.5V20h12V9.5';
let atHouse = false, usual = {}, undoing = null; // whether the pages show the house; what it begins with; how to take the last change back
// The house, as the pages see it: one more device, with every setting that any device here has.
const HOUSE = { id: 'house', room: '', is: { name: 'House settings', model: '', groups: [], update: {} }, all: new Map };
function furnish() {
  HOUSE.all = new Map;
  for (const d of devs) for (const [k, s] of d.is ? d.all : []) {
    if (s.own) continue;
    const h = HOUSE.all.get(k); if (!h) { HOUSE.all.set(k, { ...s, options: [...(s.options || [])], value: house[k] }); continue }
    for (const o of s.options || []) if (!h.options.some(x => x.Value == o.Value)) h.options.push(o);
  }
  const g = devs.find(d => d.is?.screen); HOUSE.is.screen = !!g; HOUSE.is.glass = g?.is.glass;
}
function visit(yes) { atHouse = yes; clear_(); said = ''; if ($('all').hidden) turn('settings'); draw() }

// Whether a device can be set to a value at all: not every one has the same buttons or wake words.
const holds = (s, v) => s.kind == 'switch' ? typeof v == 'boolean' : s.kind == 'range' || s.kind == 'time' ? typeof v == 'number' && v >= s.min && (v <= s.max || s.kind == 'time')
  : typeof v == 'string' && (!['choice', 'many'].includes(s.kind) || (s.kind == 'many' ? v.split(',') : [v]).every(x => s.kind == 'many' && !x || (s.options || []).some(o => o.Value === x)));
const alike = (s, a, b) => a === b || s.kind == 'many' && same(String(a).split(',').filter(Boolean), String(b).split(',').filter(Boolean));
const strays = (d, k, v = now) => { const s = d.all?.get(k); return !!s && !s.own && k in house && holds(s, house[k]) && !alike(s, v(d, k), house[k]) };
// What differs, as far as it matters: as the device is set, or once it is set like the house.
const after = (d, k) => strays(d, k) ? house[k] : now(d, k);
const odd = d => { if (!d.is) return []; const at = k => { const i = order.indexOf(k); return i < 0 ? 1e3 : i };
  return Object.keys(house).filter(k => strays(d, k) && (shown(d, k, now) || shown(d, k, after))).sort((a, b) => pages.indexOf(d.all.get(a).group) - pages.indexOf(d.all.get(b).group) || at(a) - at(b)) };

async function keep(q) {
  let r; try { r = await post('api/house', q) } catch { r = null }
  if (r?.ok) { house = (await r.json()).house; said = ''; furnish() } else said = r ? await r.text() : 'The panel does not answer.';
  draw(); return !!r?.ok;
}
// Sets devices at once, without Apply: somebody has seen what changes and pressed the button for it.
async function force(sets, done, back) {
  const l = devs.filter(d => sets[d.id]), was = {}; undoing = null; said = 'Setting ' + (l.length == 1 ? nameOf(l[0]) : plural(l.length, 'device')) + '…'; draw();
  for (const d of l) was[d.id] = Object.fromEntries(Object.keys(sets[d.id]).map(k => [k, now(d, k)]));
  let r; try { r = await post('api/apply', { devices: sets }) } catch { r = null }
  if (!r?.ok) { said = r ? await r.text() : 'The panel does not answer.'; draw(); return }
  const got = await r.json(), bad = l.map(d => [d, got[d.id]?.problem || Object.values(got[d.id]?.bad || {}).join(', ')]).filter(x => x[1]);
  for (const d of l) for (const k in sets[d.id]) if (fresh[d.id]) { delete fresh[d.id][k]; if (!Object.keys(fresh[d.id]).length) delete fresh[d.id] }
  await load(); said = bad.length ? bad.map(([d, t]) => nameOf(d) + ': ' + t).join('. ') + '.' : done;
  if (back && bad.length < l.length) undoing = { said, sets: was }; draw();
}
const conform = l => force(Object.fromEntries(l.map(d => [d.id, Object.fromEntries(odd(d).map(k => [k, house[k]]))])), (l.length == 1 ? nameOf(l[0]) + ' uses' : plural(l.length, 'device') + ' use') + ' the house settings now.', true);
$('undo').onclick = () => { const u = undoing; if (u) force(u.sets, 'Set back to how it was.') };

// In the list of devices: what differs, and the way to change that, on one line.
function houseFlag(d) {
  const n = odd(d).length; if (!n || ups[d.id]) return null;
  return el('small', { className: 'flag' }, el('button', { className: 'link', type: 'button', id: 'odd-' + d.id, 'aria-label': nameOf(d) + ': ' + plural(n, 'setting') + (n == 1 ? ' differs' : ' differ') + ' from the house settings. Show', title: 'See what differs', onclick: e => { e.preventDefault(); differing(d) } }, plural(n, 'setting') + (n == 1 ? ' differs' : ' differ')), ' · ',
    el('button', { className: 'link', type: 'button', 'aria-label': 'Use the house settings on ' + nameOf(d), onclick: e => { e.preventDefault(); conform([d]) } }, 'Use house settings'));
}
function differing(d) {
  const l = odd(d); let page = '';
  const box = dialog(true, el('div', { className: 'pickone' }, el('h2', {}, nameOf(d) + ': ' + plural(l.length, 'setting') + (l.length == 1 ? ' differs' : ' differ')),
    el('div', { className: 'diff' }, el('table', {}, el('thead', {}, el('tr', {}, ...['Setting', 'On ' + nameOf(d), 'House setting'].map(t => el('th', { scope: 'col' }, t)))),
      el('tbody', {}, ...l.flatMap(k => { const s = d.all.get(k), head = s.page != page; page = s.page; return [head ? el('tr', {}, el('th', { colSpan: 3, scope: 'colgroup' }, page)) : null, el('tr', {}, el('th', { scope: 'row' }, s.name), el('td', {}, say(s, now(d, k))), el('td', {}, say(s, house[k])))] }).filter(Boolean)))),
    el('div', { className: 'end' }, el('button', { className: 'soft', onclick: () => box.close() }, 'Close'), el('button', { onclick: () => { box.close(); visit(true) } }, 'Change the house settings'), el('button', { className: 'go', onclick: () => { box.close(); conform([d]) } }, 'Use house settings'))));
}
// Above the devices: the way to the house itself.
const houseRow = () => el('button', { id: 'houses', className: 'dev house' + (atHouse ? ' on' : ''), 'aria-pressed': String(atHouse), onclick: () => visit(!atHouse) }, icon(HOME), el('span', {}, el('b', {}, 'House settings'), el('small', {}, 'How every device should be set')));
const houseFoot = () => devs.filter(d => d.is).length < 2 ? null : el('div', { className: 'foot' }, el('button', { className: 'link', id: 'compare', title: 'See where devices are set differently from each other', onclick: compare }, 'Compare devices'));
// What the page of the house begins with.
function houseHead() {
  const l = devs.filter(d => odd(d).length);
  return el('section', { className: 'card housing' }, el('div', {}, el('b', {}, 'How every device should be set'), el('small', {}, 'It starts with Igor’s defaults. Changes here are saved at once, and no device changes until you say so.')),
    el('div', { className: 'line' }, l.length ? el('button', { className: 'go soft', onclick: () => conform(l) }, l.length == 1 ? 'Use on ' + nameOf(l[0]) : 'Use on ' + plural(l.length, 'device') + ' that differ') : el('small', {}, 'Every device is set like this.'), el('button', { onclick: () => visit(false) }, 'Done')));
}

// Beside a setting of the house: whether it is one, or each device has its own.
function houseMark(m) {
  if (!atHouse) return null; const is = m.key in house;
  return el('button', { className: 'i home', type: 'button', id: 'h-' + m.key, 'aria-pressed': String(is), 'aria-label': m.def.name + ': the same on every device', 'data-tip': is ? 'Every device should be set like this. Click to let each device have its own.' : 'Each device has its own. ' + (m.key in usual ? 'Click' : 'Choose something') + ' to set it for the house.', onclick: () => { tip(null); if (is) keep({ set: { [m.key]: null } }); else if (m.key in usual) keep({ reset: [m.key] }) } }, icon(HOME));
}
// Below a setting: where it differs from the house, and in the house, from what Igor would choose.
function houseNote(m) {
  if (m.def.own) return null;
  if (atHouse) return !(m.key in house) ? el('small', {}, 'Each device has its own') : m.key in usual && !alike(m.def, house[m.key], usual[m.key]) ? el('small', {}, 'Igor’s default: ' + say(m.def, usual[m.key]) + ' ', el('button', { className: 'link', onclick: () => keep({ reset: [m.key] }) }, 'Use it')) : null;
  const off_ = m.on.filter(d => strays(d, m.key, val)); if (!off_.length) return null;
  return el('small', { className: 'ofhouse' }, 'House setting: ' + say(m.def, house[m.key]) + ' ', el('button', { className: 'link', onclick: () => set(off_, m.key, house[m.key]) }, 'Use it'),
    m.value !== undefined ? ' · ' : null, m.value !== undefined ? el('button', { className: 'link', onclick: () => keep({ set: { [m.key]: m.value } }) }, 'Make “' + say(m.def, m.value) + '” the house setting') : null);
}
