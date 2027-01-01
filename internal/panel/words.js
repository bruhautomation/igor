'use strict';
/* wake words of the owner's own: record, train, hand out */
let lex = null, rec = null, wsaid = '', wrun = 0, wsure = '';
const askw = async (path, q) => { let r; try { r = await post('api/words' + path, q) } catch { throw 'The panel does not answer.' } if (!r.ok) throw (await r.text()).trim(); return r.headers.get('Content-Type')?.includes('json') ? r.json() : null };
const ears = () => devs.filter(d => d.is?.words);
const uses = id => devs.filter(d => d.is && (now(d, 'voice.word') == id || now(d, 'voice.word2') == id));
const enough = 20;

async function wordsOpen() {
  const me = ++wrun; drawWords();
  while (me == wrun && !$('words').hidden) {
    try { const r = await fetch('api/words'); if (r.ok) lex = await r.json(); else wsaid = await r.text() } catch { wsaid = 'The panel does not answer.' }
    if (me != wrun) return;
    if (!rec && !$('words').contains(document.activeElement?.closest?.('input,audio')) && ![...document.querySelectorAll('#words audio')].some(a => !a.paused)) drawWords();
    await wait(5000);
  }
}
async function again_() { try { const r = await fetch('api/words'); if (r.ok) lex = await r.json() } catch {} drawWords() }
async function doing(f) { wsaid = ''; try { await f() } catch (e) { wsaid = String(e) } await again_() }

async function record(w, other) {
  const d = devs.find(x => x.id == rec.device); if (!d) return;
  rec.on = true; rec.done = 0; rec.stop = false; rec.other = other; rec.said = 'Listen for the chime, then speak.'; drawWords();
  const most = other ? 1 : rec.count; let bad = 0;
  while (rec && !rec.stop && rec.done < most) {
    try { await askw('/' + w.id + '/record', { Device: d.id, Other: other }); rec.done++; bad = 0; rec.said = other ? 'Kept.' : 'Take ' + rec.done + ' of ' + most + ' kept.' + (rec.done < most ? ' Again after the chime, a little differently.' : '') }
    catch (e) { rec.said = e + (++bad < 3 ? ' That one was not kept.' : ' It stopped after three tries.'); if (bad == 3) rec.stop = true }
    await again_(); if (rec && !rec.stop && rec.done < most) await wait(900);
  }
  if (rec) { rec.on = false; drawWords() }
}

const goal = w => { const n = w.takes.length; return n >= enough ? plural(n, 'recording') + ' of the phrase' : n ? n + ' of about ' + enough + ' recordings' : 'No recordings yet' };
function wordCard(w) {
  const j = w.job, on = uses(w.id), sc = w.score, open_ = rec?.word == w.id;
  const state = j ? el('p', { className: j.is == 'failed' ? 'bad' : 'dim', role: 'status' }, j.is == 'waiting' ? lex.trainer ? 'Waiting for ' + lex.trainer + ' to begin.' : 'Waiting for a training computer. See below.' : j.is == 'failed' ? 'The training failed: ' + (j.said || 'no reason was given') : 'Training on ' + j.by + '. ' + (j.said || '')) : null;
  const kinds_ = (list_, name) => list_.length ? el('details', { className: 'takes' }, el('summary', {}, name + ' (' + list_.length + ')'), ...list_.map(t => el('div', { className: 'take' }, el('audio', { controls: true, preload: 'none', src: 'api/words/' + w.id + '/take?take=' + encodeURIComponent(t) }), el('button', { className: 'small', onclick: () => doing(() => askw('/' + w.id + '/drop', { Take: t })) }, 'Delete')))) : null;
  const file = el('input', { type: 'file', multiple: true, accept: '.json,.tflite', hidden: true, onchange: e => doing(async () => {
    const f = [...e.target.files], c = f.find(x => x.name.endsWith('.json')), m = f.find(x => x.name.endsWith('.tflite'));
    if (!c || !m) throw 'Choose both files of the model together: the .tflite and the .json.';
    let conf; try { conf = JSON.parse(await c.text()) } catch { throw 'The .json file cannot be read.' }
    const b = new Uint8Array(await m.arrayBuffer()); let s = ''; for (let i = 0; i < b.length; i += 8192) s += String.fromCharCode(...b.subarray(i, i + 8192));
    await askw('/' + w.id + '/model', { Config: conf, Model: btoa(s) });
  }) });
  return el('section', { className: 'card word', 'aria-label': w.phrase },
    el('header', {}, el('div', {}, el('h2', {}, w.phrase), el('small', {}, goal(w))),
      el('span', { className: 'chip' + (w.model ? ' on' : '') }, w.model ? 'Ready' : 'Not trained yet')),
    state,
    w.model ? el('p', {}, on.length ? 'In use on ' + list(on.map(nameOf)) + '.' : 'On every device that is up to date. Choose it under Settings, Voice and intercom, Wake word.',
      sc?.of ? ' It hears ' + sc.heard + ' of your ' + plural(sc.of, 'recording') + (sc.other ? ', and wakes by mistake in ' + sc.false + ' of ' + sc.other + ' of other talk' : '') + '.' : '') : null,
    open_ ? recorder(w) : null,
    kinds_(w.takes, 'Recordings of the phrase'), kinds_(w.other, 'Other talk'),
    el('div', { className: 'acts' },
      open_ ? null : el('button', { onclick: () => { rec = { word: w.id, device: ears()[0]?.id || '', count: 10, said: '' }; drawWords() }, disabled: !!rec?.on }, 'Record'),
      j && j.is != 'failed' ? el('button', { onclick: () => doing(() => askw('/' + w.id + '/train', { Stop: true })) }, 'Stop the training') : el('button', { className: 'go', disabled: !!rec?.on, onclick: () => doing(() => askw('/' + w.id + '/train', {})) }, w.model ? 'Train again' : 'Train'),
      el('button', { onclick: () => file.click() }, 'Add a model file'), file,
      el('button', { className: 'plain', onclick: () => { if (wsure != w.id) { wsure = w.id; drawWords(); setTimeout(() => { if (wsure == w.id) { wsure = ''; drawWords() } }, 5e3); return } wsure = ''; if (rec?.word == w.id) rec = null; doing(() => askw('/' + w.id + '/delete', {})) } }, wsure == w.id ? 'Delete it and its recordings?' : 'Delete')));
}
function recorder(w) {
  const all = ears();
  if (!all.length) return el('p', { className: 'bad' }, 'No device can record yet. Update a device that has a microphone first.');
  const at = el('select', { id: 'rec-at', disabled: rec.on, onchange: e => { rec.device = e.target.value } }, ...all.map(d => el('option', { value: d.id, selected: d.id == rec.device }, nameOf(d))));
  const n = el('select', { id: 'rec-n', disabled: rec.on, onchange: e => { rec.count = +e.target.value } }, ...[5, 10, 20].map(x => el('option', { value: x, selected: x == rec.count }, x + ' times')));
  return el('div', { className: 'rec' },
    el('p', {}, 'Say “', el('b', {}, w.phrase), '” after each chime. Everybody who will use it should record some, from near and far, and in the rooms where the devices are.'),
    el('div', { className: 'where' }, el('label', { htmlFor: 'rec-at' }, 'Device'), at, el('label', { htmlFor: 'rec-n' }, 'How often'), n),
    el('p', { className: 'told', role: 'status' }, rec.said),
    el('div', { className: 'acts' }, rec.on ? el('button', { onclick: () => { rec.stop = true; rec.said = 'Stopping after this one.'; drawWords() } }, 'Stop') : el('button', { className: 'go', onclick: () => record(w, false) }, 'Start recording'),
      rec.on ? null : el('button', { onclick: () => record(w, true), title: 'Twelve seconds of talk without the phrase. It teaches the model what to ignore.' }, 'Record other talk'),
      rec.on ? null : el('button', { onclick: () => { rec = null; drawWords() } }, 'Close')));
}
function drawWords() {
  const box = $('words'); if (box.hidden) return;
  if (!lex) { box.replaceChildren(el('p', { className: 'dim', role: 'status' }, wsaid || 'Looking for wake words…')); return }
  const opened = [...box.querySelectorAll('details[open]')].map(d => d.closest('section').getAttribute('aria-label') + d.firstChild.textContent.split(' (')[0]);
  const name = el('input', { type: 'text', id: 'w-new', maxLength: 60, placeholder: 'Hey computer', 'aria-label': 'The new wake phrase', value: $('w-new')?.value || '' });
  const line = 'python3 tools/trainer.py http://' + (devs.map(d => d.is?.house).find(Boolean) || 'http://homeassistant.local').replace(/^https?:\/\//, '').replace(/[:/].*$/, '') + ':' + lex.port + ' ' + lex.key;
  box.replaceChildren(...[
    el('div', { className: 'intro' }, el('h2', {}, 'Wake words of your own'), el('p', {}, 'Record the phrase on your devices, train on a computer at home, and every device gets the result. Recordings stay in this app and on that computer.')),
    el('form', { className: 'newword', onsubmit: e => { e.preventDefault(); const v = name.value; if (v.trim()) doing(async () => { await askw('', { Phrase: v }); if ($('w-new')) $('w-new').value = '' }) } }, name, el('button', { className: 'go' }, 'Add')),
    wsaid ? el('p', { className: 'bad', role: 'alert' }, wsaid) : null,
    ...lex.words.map(wordCard),
    el('section', { className: 'card word', 'aria-label': 'Training computer' }, el('header', {}, el('div', {}, el('h2', {}, 'Training computer'), el('small', {}, lex.trainer || 'None is connected')), el('span', { className: 'chip' + (lex.trainer ? ' on' : '') }, lex.trainer ? 'Connected' : 'Off')),
      el('p', {}, 'Training is too heavy for the devices and for most Home Assistant machines. It runs on a PC with Linux, or Windows with WSL, and takes a couple of hours with a good graphics card. The PC needs Igor’s source and wakesmith (github.com/HuskerMinion/wakesmith). Then leave this running there:'),
      el('div', { className: 'cmd' }, el('code', {}, line), el('button', { className: 'small', onclick: e => { const r = document.createRange(); r.selectNodeContents(e.target.previousSibling); getSelection().removeAllRanges(); getSelection().addRange(r); let ok = false; try { ok = document.execCommand('copy') } catch {} e.target.textContent = ok ? 'Copied' : 'Selected' } }, 'Copy')))].filter(Boolean));
  for (const d of box.querySelectorAll('details')) if (opened.includes(d.closest('section').getAttribute('aria-label') + d.firstChild.textContent.split(' (')[0])) d.open = true;
}
