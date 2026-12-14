"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- archivos recibidos ---------------- */
const sel = new Set(); let seleccionando = false;
function vista(nombre, src, p) {
  const e = ext(nombre);
  if (IMG.includes(e)) { const i = el('img', { loading: 'lazy', src, alt: '', decoding: 'async' }); i.onerror = () => { i.remove(); p.prepend(iconoArchivo(nombre, 64)); }; p.append(i); }
  else if (RAW.includes(e)) { const i = el('img', { loading: 'lazy', src: '/mini/_r/' + enc(nombre), alt: '' }); i.onerror = () => { i.remove(); p.prepend(iconoArchivo(nombre, 64)); }; p.append(i); }
  else if (VID.includes(e)) { p.append(el('video', { src: src + '#t=0.1', preload: 'metadata', muted: true, playsInline: true }), el('span', { class: 'play' }, svgUse('i-play'))); }
  else p.append(iconoArchivo(nombre, 64));
  return p;
}
function pintarArchivos(lista) {
  const c = $('#rejilla'); c.innerHTML = ''; c.classList.toggle('seleccionando', seleccionando);
  for (const n of [...sel]) if (!lista.some(a => a.nombre === n)) sel.delete(n);
  if (!lista.length) { c.append(el('p', { class: 'vacio', style: 'grid-column:1/-1' }, T('vacio'))); }
  const nuevos = conocidos ? lista.filter(a => !conocidos.has(a.nombre)).map(a => a.nombre) : [];
  conocidos = new Set(lista.map(a => a.nombre));
  for (const a of lista) {
    const src = '/v/' + enc(a.nombre), marcado = sel.has(a.nombre);
    const abrirPrev = el('button', { class: 'prev', type: 'button', 'aria-label': a.nombre, onclick: () => { if (seleccionando) { marcado ? sel.delete(a.nombre) : sel.add(a.nombre); pintar(); } else window.open(src, '_blank'); } });
    vista(a.nombre, src, abrirPrev);
    abrirPrev.append(el('span', { class: 'marca-sel' }, svgUse('i-check')));
    const bajar = el('a', { class: 'btn icono bajar', href: '/d/' + enc(a.nombre), download: a.nombre, 'aria-label': T('descargar') + ' ' + a.nombre }, svgUse('i-bajar'));
    c.append(el('div', { class: 'item' + (marcado ? ' sel' : '') + (nuevos.includes(a.nombre) ? ' llega' : '') }, abrirPrev,
      el('div', { class: 'pie' }, el('div', { style: 'flex:1;min-width:0' }, el('div', { class: 'nom', title: a.nombre }, a.nombre), el('div', { class: 'meta' }, fmt(a.tam) + ' · ' + TXT[lang].hace(Date.now() / 1000 - a.t))), seleccionando ? null : bajar)));
  }
  $('#selModo').textContent = T(seleccionando ? 'cancelar' : 'seleccionar');
  $('#selModo').classList.toggle('oculto', !lista.length);
  ['#selTodo', '#selBajar', '#selBorrar'].forEach(s => $(s).classList.toggle('oculto', !seleccionando));
  $('#selBajar').disabled = $('#selBorrar').disabled = !sel.size;
  $('#selTxt').textContent = seleccionando ? TXT[lang].nSel(sel.size) : '';
}
$('#selModo').onclick = () => { seleccionando = !seleccionando; sel.clear(); pintar(); };
$('#selTodo').onclick = () => { estado.archivos.forEach(a => sel.add(a.nombre)); pintar(); };
$('#selBajar').onclick = () => { if (sel.size === 1) { const n = [...sel][0]; location.href = '/d/' + enc(n); vigilarDescargas(15000); } else descargarZip('recibidos', [...sel]); };
$('#selBorrar').onclick = async () => { if (!confirm(TXT[lang].borrarSeguro(sel.size))) return; await post('/api/borrar', { nombres: [...sel] }); sel.clear(); seleccionando = false; refrescar(); };

/* ---------------- compartida: carpetas, discos, tarjetas ---------------- */
let fuenteSel = null, rutaC = '', selC = new Set(), entradasC = [], firmaFuentes = '';
const RAW = ['cr2', 'cr3', 'nef', 'arw', 'dng', 'orf', 'rw2', 'pef', 'srw'];
const icoFuente = t => ({ sd: 'i-sd', camara: 'i-camara', disco: 'i-disco' }[t] || 'i-carpeta');
const urlFuente = (f, ruta) => `/${f}/` + ruta.split('/').map(enc).join('/');
async function cargarCompartida(f, ruta) {
  const fs = (estado && estado.fuentes) || [];
  if (!fs.some(x => x.id === f)) { f = fs.length === 1 ? fs[0].id : null; ruta = ''; }
  fuenteSel = f; selC.clear();
  if (!f) { pintarFuentes(fs); return; }
  const r = await fetch(`/api/compartida?f=${enc(f)}&ruta=${enc(ruta || '')}`).catch(() => null);
  if (!r || !r.ok) { if (ruta) return cargarCompartida(f, ''); aviso(T('noDisponible')); fuenteSel = null; pintarFuentes(fs); return; }
  const d = await r.json(); rutaC = ruta || ''; entradasC = d.entradas; pintarCompartida(d.fuente, fs.length > 1);
}
function pintarFuentes(fs) {
  $('#migas').innerHTML = ''; pintarSelC();
  const c = $('#listaC'); c.innerHTML = '';
  c.append(el('p', { class: 'peq sub', style: 'margin:14px 0 0' }, T('fuentesT')));
  const g = el('div', { class: 'fuentes' });
  for (const f of fs) g.append(el('button', { type: 'button', class: 'fuente', onclick: () => cargarCompartida(f.id, '') },
    el('span', { class: 'ic' }, svgUse(icoFuente(f.tipo))), el('div', {}, el('b', {}, f.nombre), el('span', {}, TXT[lang].tipoFuente[f.tipo] || ''))));
  c.append(g);
}
function pintarCompartida(f, variasFuentes) {
  const m = $('#migas'); m.innerHTML = '';
  if (variasFuentes) m.append(el('button', { type: 'button', onclick: () => cargarCompartida(null, '') }, T('compartida')), el('span', {}, '/'));
  const partes = rutaC ? rutaC.split('/') : [];
  m.append(el('button', { type: 'button', onclick: () => cargarCompartida(f.id, '') }, f.nombre));
  partes.forEach((p, i) => m.append(el('span', {}, '/'), el('button', { type: 'button', onclick: () => cargarCompartida(f.id, partes.slice(0, i + 1).join('/')) }, p)));
  const c = $('#listaC'); c.innerHTML = '';
  if (!entradasC.length) c.append(el('p', { class: 'vacio' }, T('vacioC')));
  for (const e of entradasC) {
    const ruta = (rutaC ? rutaC + '/' : '') + e.nombre, x = ext(e.nombre);
    const casilla = el('input', { type: 'checkbox', class: 'casilla', 'aria-label': e.nombre, checked: selC.has(e.nombre), onchange: ev => { ev.target.checked ? selC.add(e.nombre) : selC.delete(e.nombre); pintarSelC(); } });
    const verlo = IMG.includes(x) || VID.includes(x) || x === 'pdf';
    const info = el('button', { type: 'button', class: 'info', onclick: () => e.dir ? cargarCompartida(f.id, ruta) : window.open('/c' + urlFuente(f.id, ruta) + (verlo ? '?ver=1' : ''), '_blank') },
      el('div', { class: 'nom' }, e.nombre), el('div', { class: 'meta' }, e.dir ? T('carpeta') : fmt(e.tam) + ' · ' + TXT[lang].hace(Date.now() / 1000 - e.t)));
    let ic;
    if (e.dir) ic = el('span', { class: 'ic' }, svgUse(e.nombre.toUpperCase() === 'DCIM' ? 'i-camara' : 'i-carpeta'));
    else if (['jpg', 'jpeg'].includes(x) || RAW.includes(x)) {
      ic = el('span', { class: 'ic', style: 'background:none' });
      const img = el('img', { loading: 'lazy', alt: '', src: '/mini' + urlFuente(f.id, ruta) });
      img.onerror = () => { img.replaceWith(iconoArchivo(e.nombre, 34)); };
      ic.append(img);
    } else ic = el('span', { class: 'ic', style: 'background:none' }, iconoArchivo(e.nombre, 34));
    const bajar = e.dir ? el('button', { type: 'button', class: 'btn icono', 'aria-label': T('descargar') + ' ' + e.nombre, onclick: () => descargarZip('compartida', [e.nombre], rutaC, f.id) }, svgUse('i-bajar'))
      : el('a', { class: 'btn icono', href: '/c' + urlFuente(f.id, ruta), download: e.nombre, 'aria-label': T('descargar') + ' ' + e.nombre }, svgUse('i-bajar'));
    c.append(el('div', { class: 'fila' }, casilla, ic, info, bajar));
  }
  pintarSelC();
}
function pintarSelC() { $('#cSelTxt').textContent = selC.size ? TXT[lang].nSel(selC.size) : ''; $('#cSelBajar').classList.toggle('oculto', !selC.size); $('#cBarra').classList.toggle('oculto', !selC.size); }
$('#cSelBajar').onclick = () => descargarZip('compartida', [...selC], rutaC, fuenteSel);

/* ---------------- portapapeles ---------------- */
function pintarTextos(lista) {
  const c = $('#textos'); c.innerHTML = '';
  for (const x of lista) {
    const cp = el('button', { class: 'btn', type: 'button', onclick: () => copiar(x.texto, cp) }, T('copiar'));
    const bo = el('button', { class: 'btn icono', type: 'button', 'aria-label': T('borrar'), onclick: async () => { await post('/api/texto/borrar', { id: x.id }); refrescar(); } }, '✕');
    c.append(el('div', { class: 'fila' }, el('div', { class: 'info' }, el('div', { class: 'texto' }, x.texto), el('div', { class: 'meta' }, T('de', { x: x.de }) + ' · ' + TXT[lang].hace(Date.now() / 1000 - x.t))), cp, bo));
  }
}
$('#enviarTexto').onclick = async () => { const v = $('#nuevoTexto').value; if (!v.trim()) return; await post('/api/texto', { texto: v }); $('#nuevoTexto').value = ''; refrescar(); };
