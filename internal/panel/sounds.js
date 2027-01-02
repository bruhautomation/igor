'use strict';
/* sounds: a list to hear and choose from instead of a plain menu, here or on a device; and the owner's own */

const PLAY = 'M8 5.5v13l10.5-6.5z', PAUSE = 'M9 6v12M15 6v12', CHECK = 'M5 12.5l4.5 4.5L19 7.5', PEN = 'M4 20l1-4L16 5l3 3L8 19zM14 7l3 3', BIN = 'M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13';
const isOwn = v => String(v).startsWith('own-'), silent = v => v == 'none' || v == 'home' || v === undefined || v === '';
let tunes = null, playAt = '', playing = null, playsWhat = '', tuneSaid = '', tuneBusy = false;

// Hearing one. What a key does depends on which key is chosen for going down, and what the theme's own is on the theme.
const oneOf = (l, k, or) => (atHouse ? [HOUSE] : l).filter(d => d.all.has(k)).map(d => val(d, k)).find(v => v !== undefined) || or;
const themeOf = l => l.theme || oneOf(l, 'sound.theme', 'mechanical'), themeName = l => { const v = themeOf(l); if (new Set((atHouse ? [HOUSE] : l).filter(d => d.all.has('sound.theme')).map(d => val(d, 'sound.theme'))).size > 1) return ''; for (const d of devs) { const o = d.all?.get('sound.theme')?.options?.find(o => o.Value == v); if (o) return o.Name } return v };
const ofTheme = (k, v, l) => v == 'theme' ? themeOf(l) + '-' + (k == 'sound.tap' ? 'press' : k.replace('sound.', '')) : v;
const tapOf = l => ofTheme('sound.tap', oneOf(l, 'sound.tap', 'clicky'), l), isThemes = v => /^(mechanical|felt|wood|kalimba|chimes|soft)-/.test(v);
const fromTheme = l => { const n = themeName(l); return 'From the theme' + (n ? ': ' + n : '') };
function hush() { if (playing) { playing.pause(); playing = null } playsWhat = ''; marks() }
const marks = () => { for (const b of document.querySelectorAll('[data-plays]')) { const is = b.dataset.plays == playsWhat; b.classList.toggle('on', is); b.replaceChildren(icon(is ? PAUSE : PLAY)) } };
async function hear(s, v, l) {
  const was = playsWhat; hush(); if (silent(v) || was && was == s.key + v) return;
  const sound = ofTheme(s.key, v, l);
  if (playAt) { let r; try { r = await post('api/try/' + encodeURIComponent(playAt), { id: sound, kind: s.sound }) } catch { r = null } tuneSaid = r?.ok ? '' : r ? 'It did not play: ' + (await r.text()).trim() : 'The panel does not answer.'; const p = $('tune-said'); if (p) p.textContent = tuneSaid; return }
  const of = tapOf(l), id = v == 'tap' ? of : sound, as = v == 'tap' ? 'press' : ['press', 'swipe', 'theme'].find(k => k == s.sound);
  const a = new Audio('api/sound/' + encodeURIComponent(id) + (as ? '?as=' + as : s.sound == 'release' ? '?as=release&of=' + encodeURIComponent(of) : ''));
  playing = a; playsWhat = s.key + v; marks(); a.onended = a.onerror = () => { if (playing == a) hush() }; a.play().catch(() => { if (playing == a) hush() });
}

// In the row of a setting: what is chosen, to hear it or to choose another.
function soundControl(s, v, id, to, l) {
  const mix = v === undefined, name = mix ? mixed() : say(s, v);
  return el('span', { className: 'sound' }, silent(v) ? null : el('button', { className: 'icon', type: 'button', 'aria-label': 'Play ' + name, title: 'Play', 'data-plays': s.key + v, onclick: () => hear(s, v, l) }, icon(PLAY)),
    el('button', { id, type: 'button', className: 'pick', 'aria-haspopup': 'dialog', 'aria-label': s.name + ': ' + name, onclick: () => chooser(s, v, to, l) }, el('span', {}, name), icon(DOWN)));
}
// What was chosen by itself and so does not follow the theme, with a way to have it follow.
function offTheme(l) {
  const by = new Map; for (const d of l) for (const [k, s] of d.all) { const v = val(d, k); if (s.sound && s.options.some(o => o.Value == 'theme') && v !== undefined && v != 'theme' && v != 'none' && v != usual[k]) by.set(k, [...(by.get(k) || []), d]) }
  if (!by.size) return null;
  const names = [...by].map(([k, on]) => on[0].all.get(k).name), n = names.length;
  return el('small', {}, (n > 3 ? plural(n, 'sound') + ' below ' + 'do' : list(names) + (n == 1 ? ' does' : ' do')) + ' not follow it, as ' + (n == 1 ? 'it was' : 'they were') + ' chosen by hand. ',
    el('button', { className: 'link', type: 'button', onclick: () => { if (atHouse) keep({ set: Object.fromEntries([...by.keys()].map(k => [k, 'theme'])) }); else for (const [k, on] of by) set(on, k, 'theme') } }, 'Let ' + (n == 1 ? 'it' : 'them') + ' follow the theme'));
}
async function tunesOf() { try { const r = await fetch('api/sounds'); if (r.ok) tunes = (await r.json()).sounds } catch { } return tunes || [] }

const tuneTone = () => tuneSaid.startsWith('Only') ? 'dim' : 'bad';
function chooser(s, v, to, l) {
  tuneSaid = ''; const at = devs.filter(d => d.is?.sounds), box = el('div', { className: 'pickone sounds' });
  if (playAt && !at.some(d => d.id == playAt)) playAt = '';
  const choose = x => { v = x; to(x); body() };
  const parts = [['Your own', o => isOwn(o.Value)], ['', o => ['theme', 'none', 'home', 'same', 'tap'].includes(o.Value)], ['The same from a theme', o => isThemes(o.Value)], [s.sound == 'theme' ? '' : 'More', () => true]];
  const line = o => el('div', { className: 'tune' + (o.Value === v ? ' on' : '') },
    silent(o.Value) ? el('span', { className: 'gap' }) : el('button', { className: 'icon', type: 'button', 'aria-label': 'Play ' + o.Name, 'data-plays': s.key + o.Value, onclick: () => hear(s, o.Value, l) }, icon(PLAY)),
    el('button', { className: 'name', type: 'button', 'aria-pressed': String(o.Value === v), onclick: () => { choose(o.Value); if (playsWhat != s.key + o.Value) hear(s, o.Value, l) } }, el('span', {}, o.Value == 'theme' ? fromTheme(l) : o.Name), o.Value === v ? icon(CHECK) : null));
  function body() {
    const y = box.querySelector('.tunes')?.scrollTop || 0, own = s.sound == 'theme' ? [] : (tunes || []).map(t => ({ Value: t.id, Name: t.name })); let rest = [...own, ...s.options.filter(o => !isOwn(o.Value))]; const rows = [];
    for (const [h, is] of parts) { const some = rest.filter(is); rest = rest.filter(o => !some.includes(o)); if (some.length) rows.push(h ? el('h3', {}, h) : null, ...some.map(line)) }
    box.replaceChildren(...[el('h2', {}, s.name), s.tip ? el('p', { className: 'dim' }, s.tip) : null,
      at.length ? el('label', { className: 'playat' }, 'Play on', el('select', { id: 'play-at', onchange: e => { hush(); playAt = e.target.value } }, el('option', { value: '' }, 'This browser'), ...at.map(d => el('option', { value: d.id, selected: d.id == playAt }, nameOf(d))))) : null,
      el('div', { className: 'tunes', role: 'group', 'aria-label': s.name }, ...rows.filter(Boolean)),
      el('p', { className: tuneTone(), role: 'status', id: 'tune-said' }, tuneSaid),
      el('div', { className: 'line' }, s.sound == 'theme' ? null : tuneAdder(id => { s = { ...s, options: [...s.options, ...(tunes || []).filter(t => t.id == id).map(t => ({ Value: t.id, Name: t.name }))] }; choose(id) }, body), el('button', { className: 'go', type: 'button', onclick: () => $('card').close() }, 'Done'))].filter(Boolean));
    box.querySelector('.tunes').scrollTop = y; marks();
  }
  body(); const d = dialog(true, box); d.onclose = () => { d.onclose = null; hush() };
  const on = box.querySelector('.tune.on'); if (on) on.scrollIntoView({ block: 'center' });
  tunesOf().then(() => { if (d.open && box.isConnected) body() });
}

/* files of the owner's own: this browser reads any kind it can play, and makes one plain kind of them */
const LONGEST = 30, RATE = 48000;
async function plainWav(file) {
  if (file.size > 60e6) throw 'That file is too large. A sound can be up to ' + LONGEST + ' seconds long.';
  let b; try { b = await new OfflineAudioContext(1, 1, RATE).decodeAudioData(await file.arrayBuffer()) } catch { throw 'This browser cannot read that file. Try an MP3 or a WAV.' }
  const n = b.length, x = new Float32Array(n); for (let c = 0; c < b.numberOfChannels; c++) { const y = b.getChannelData(c); for (let i = 0; i < n; i++) x[i] += y[i] / b.numberOfChannels }
  let top = 0; for (const v of x) top = Math.max(top, Math.abs(v)); if (top < .001) throw 'There is nothing to hear in that file.';
  let from = 0, to = n - 1; while (Math.abs(x[from]) < top * .01) from++; while (Math.abs(x[to]) < top * .003) to--;
  from = Math.max(0, from - 48); const cut = to - from > LONGEST * RATE; to = Math.min(n, to + 480, from + LONGEST * RATE);
  // As loud as the sounds beside it, by what a small speaker plays of it.
  const o = new OfflineAudioContext(1, to - from, RATE), src = o.createBufferSource(), part = o.createBuffer(1, to - from, RATE), f = o.createBiquadFilter();
  const s = x.slice(from, to); part.copyToChannel(s, 0); src.buffer = part; f.type = 'highpass'; f.frequency.value = 350; src.connect(f).connect(o.destination); src.start();
  const h = (await o.startRendering()).getChannelData(0), w = Math.min(4800, h.length); let sum = 0, most = 1e-12; for (let i = 0; i < h.length; i++) { sum += h[i] * h[i]; if (i >= w) sum -= h[i - w] * h[i - w]; if (i >= w - 1) most = Math.max(most, sum / w) }
  const k = Math.min(.11 / Math.sqrt(most), .89 / top), end = Math.min(cut ? RATE / 2 : 480, s.length >> 2);
  const out = new DataView(new ArrayBuffer(44 + 2 * s.length)), str = (p, t) => [...t].forEach((c, i) => out.setUint8(p + i, c.charCodeAt()));
  str(0, 'RIFF'); out.setUint32(4, 36 + 2 * s.length, true); str(8, 'WAVEfmt '); out.setUint32(16, 16, true); out.setUint16(20, 1, true); out.setUint16(22, 1, true); out.setUint32(24, RATE, true); out.setUint32(28, 2 * RATE, true); out.setUint16(32, 2, true); out.setUint16(34, 16, true); str(36, 'data'); out.setUint32(40, 2 * s.length, true);
  for (let i = 0; i < s.length; i++) out.setInt16(44 + 2 * i, Math.round(32767 * Math.max(-1, Math.min(1, s[i] * k * Math.min(1, (s.length - i) / end)))), true);
  return { wav: new Uint8Array(out.buffer), cut };
}
const sixty4 = b => { let s = ''; for (let i = 0; i < b.length; i += 8192) s += String.fromCharCode(...b.subarray(i, i + 8192)); return btoa(s) };
// The button that takes a file. done gets the id of the new sound, always runs in any case.
function tuneAdder(done, always) {
  const file = el('input', { type: 'file', accept: 'audio/*,.mp3,.wav,.ogg,.flac,.m4a,.aac,.opus', hidden: true, onchange: async e => {
    const f = e.target.files[0]; if (!f) return; tuneBusy = true; tuneSaid = ''; always();
    let id = ''; try {
      const { wav, cut } = await plainWav(f), r = await post('api/sounds', { Name: f.name.replace(/\.[^.]*$/, '').replace(/[_]+/g, ' ').slice(0, 60) || 'My sound', Wav: sixty4(wav) }).catch(() => { throw 'The panel does not answer.' });
      if (!r.ok) throw (await r.text()).trim(); const j = await r.json(); id = j.id; tunes = j.sounds; if (cut) tuneSaid = 'Only the first ' + LONGEST + ' seconds were kept.'; await load();
    } catch (x) { tuneSaid = String(x) }
    tuneBusy = false; if (id) done(id); always();
  } });
  return el('span', {}, el('button', { className: 'soft', type: 'button', disabled: tuneBusy, onclick: () => file.click() }, tuneBusy ? 'Adding it…' : 'Add your own sound'), file);
}

// On the page of the sounds: what the owner has brought.
let tuneSure = '', tuneName = '', tunesAt = 0;
async function tuneDo(id, q) { tuneSaid = ''; let r; try { r = await post('api/sounds/' + id, q) } catch { r = null } if (r?.ok) { tunes = (await r.json()).sounds; await load() } else tuneSaid = r ? (await r.text()).trim() : 'The panel does not answer.'; tuneSure = tuneName = ''; draw() }
function ownSounds() {
  if (!devs.some(d => d.is?.sounds)) return null;
  if (!tunes || Date.now() - tunesAt > 3e4) { tunesAt = Date.now(); const was = JSON.stringify(tunes); tunesOf().then(() => { if (was != JSON.stringify(tunes) && tab == 'sounds') draw() }) }
  const used = id => devs.filter(d => d.is && [...d.all.values()].some(s => s.sound && now(d, s.key) == id));
  const one = t => { const u = used(t.id);
    if (tuneName == t.id) { const i = el('input', { type: 'text', id: 'tune-name', value: t.name, maxLength: 60, required: true, 'aria-label': 'Name of the sound' }); return el('form', { className: 'tune', onsubmit: e => { e.preventDefault(); tuneDo(t.id, { Name: i.value }) } }, i, el('button', { className: 'go soft' }, 'Save'), el('button', { className: 'soft', type: 'button', onclick: () => { tuneName = ''; draw() } }, 'Cancel')) }
    return el('div', { className: 'tune' }, el('button', { className: 'icon', type: 'button', 'aria-label': 'Play ' + t.name, 'data-plays': 'own' + t.id, onclick: () => { const at = playAt; playAt = ''; hear({ key: 'own', sound: 'tone' }, t.id, []); playAt = at } }, icon(PLAY)),
      el('span', { className: 'name' }, el('span', {}, t.name, el('small', {}, (t.seconds < 10 ? t.seconds.toFixed(1) : Math.round(t.seconds)) + ' s' + (u.length ? ' · in use on ' + list(u.map(nameOf)) : '')))),
      el('button', { className: 'icon', type: 'button', 'aria-label': 'Rename ' + t.name, title: 'Rename', onclick: () => { tuneName = t.id; draw(); $('tune-name').select() } }, icon(PEN)),
      tuneSure == t.id ? el('button', { className: 'soft bad', type: 'button', onclick: () => tuneDo(t.id, {}) }, 'Delete it?') : el('button', { className: 'icon', type: 'button', 'aria-label': 'Delete ' + t.name, title: 'Delete', onclick: () => { tuneSure = t.id; draw(); setTimeout(() => { if (tuneSure == t.id) { tuneSure = ''; draw() } }, 5e3) } }, icon(BIN))) };
  return el('section', { className: 'part' }, el('header', {}, el('h2', {}, 'Your own sounds'), el('small', {}, 'Any MP3, WAV or other sound file. Then choose it for anything above.')),
    el('div', { className: 'card mine' }, ...(tunes || []).map(one), $('card').open ? null : el('p', { className: tuneTone(), role: 'status' }, tuneSaid), tuneAdder(() => { }, draw)));
}
