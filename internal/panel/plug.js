'use strict';
/* a smart plug that holds the battery of a device which cannot stop its charging itself */
let plugIs = {}, plugSaid = {};
async function plugAsk(d) {
  plugIs[d.id] = { asked: true };
  try { const r = await fetch('api/plug/' + encodeURIComponent(d.id)); plugIs[d.id] = r.ok ? await r.json() : { bad: (await r.text()).trim() } } catch { plugIs[d.id] = { bad: 'The panel does not answer.' } }
  if (tab == 'battery') draw();
}
async function plugPut(d, plug) {
  const h = plugIs[d.id], low = +(h.low_ ?? h.low), high = +(h.high_ ?? h.high);
  plugSaid[d.id] = 'One moment…'; draw(); let r; try { r = await post('api/plug/' + encodeURIComponent(d.id), { plug, low, high }) } catch { r = null }
  if (r && r.ok) { plugSaid[d.id] = plug ? 'Home Assistant now looks after it. The automation is in its list, under “Battery of ' + nameOf(d) + '”.' : 'The automation is gone. Turn the plug on again if it is off.'; await plugAsk(d) }
  else { plugSaid[d.id] = r ? 'Not done: ' + (await r.text()).trim() : 'The panel does not answer.'; draw() }
}
function plugs(sel) {
  return sel.filter(d => d.all.has('battery.plug')).map(d => {
    const h = plugIs[d.id]; if (!h) { plugAsk(d); return null } if (h.asked) return null;
    const i = 'plug-' + d.id, is = h.plug_ ?? h.plug, off = !h.battery || !is, keep = (k, v) => { h[k] = v; draw() };
    const level = (k, name, min, max) => el('div', { className: 'row one' }, el('label', { htmlFor: i + k, className: 'what' }, name), el('div', { className: 'ctl' },
      el('input', { type: 'range', id: i + k, min, max, step: 5, value: h[k + '_'] ?? h[k], onchange: e => keep(k + '_', +e.target.value) }), el('output', {}, (h[k + '_'] ?? h[k]) + '%')));
    return el('section', { className: 'part' }, el('header', {}, el('h2', {}, 'Smart plug' + (sel.length > 1 ? ', ' + nameOf(d) : '')), el('small', {}, 'Holds the battery between two levels, with an automation in Home Assistant.')),
      h.bad ? el('p', { className: 'dim' }, h.bad) : el('div', { className: 'card' },
        el('div', { className: 'row one' }, el('div', {}, el('label', { htmlFor: i, className: 'what' }, 'The plug its charger is in'), el('small', {}, h.battery ? 'Choose the right one: it is turned off and on.' : 'Home Assistant has no battery sensor for this device yet.')),
          el('div', { className: 'ctl' }, el('select', { id: i, onchange: e => keep('plug_', e.target.value) }, el('option', { value: '', selected: !is }, 'None'), ...h.plugs.map(p => el('option', { value: p.id, selected: p.id == is }, p.name))))),
        level('low', 'On below', 10, 80), level('high', 'Off above', 20, 95),
        el('div', { className: 'row one' }, el('small', {}, plugSaid[d.id] || 'If the device says nothing for ten minutes, the plug is turned on.'),
          el('div', { className: 'ctl' }, h.plug ? el('button', { onclick: () => plugPut(d, '') }, 'Remove') : null, el('button', { className: 'go', disabled: off, onclick: () => plugPut(d, is) }, h.plug ? 'Change' : 'Make the automation'))),
        el('details', { className: 'row one' }, el('summary', {}, 'As text, to paste yourself'), el('pre', { className: 'wide' }, h.words))));
  }).filter(Boolean);
}
