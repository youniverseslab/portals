"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- panel del PC ---------------- */
let qrCodigo = '';
function pintarPC(d) {
  $('#panelPC').classList.remove('oculto');
  if (d.codigo + d.url !== qrCodigo) { qrCodigo = d.codigo + d.url; $('#qr').src = '/qr.svg?' + encodeURIComponent(d.codigo + d.url); $('#qr').alt = 'QR · ' + d.codigo; }
  $('#codigoPC').textContent = d.codigo.slice(0, 3) + ' ' + d.codigo.slice(3);
  $('#urlPC').textContent = d.url.replace(/\?c=.*/, '');
  pintarRedes(d);
  const c = $('#dispositivos'); c.innerHTML = '';
  if (!d.dispositivos.length) c.append(el('p', { class: 'peq sub', style: 'margin:0;line-height:1.5' }, T('sinDisp')));
  for (const x of d.dispositivos) {
    const s = Date.now() / 1000 - new Date(x.visto).getTime() / 1000;
    const nombre = el('button', { type: 'button', class: 'n', title: T('renombrar'), onclick: () => renombrar(x, nombre) }, x.nombre);
    c.append(el('div', { class: 'disp' }, el('span', { class: 'latido' + (s < 60 ? '' : ' apagado') }),
      el('div', { class: 'info' }, nombre, el('div', { class: 'meta peq sub' }, s < 60 ? T('vistoAhora') : T('visto', { t: TXT[lang].hace(s) }), s < 60 && x.via === 'cable' ? ' · ' + T('porCable') : s < 60 && x.via === 'wifi' ? ' · ' + T('porWifi') : '', x.temporal ? ' · ' + T('temporal') : '')),
      el('button', { class: 'btn', type: 'button', onclick: async () => { if (confirm(TXT[lang].olvidarSeguro(x.nombre))) { await post('/api/dispositivo', { id: x.id, accion: 'olvidar' }); refrescar(); } } }, T('olvidar'))));
  }
  const a = d.ajustes;
  $('#swRecordar').setAttribute('aria-checked', a.recordar);
  $('#swInicio').setAttribute('aria-checked', a.inicio);
  $('#swHttps').setAttribute('aria-checked', a.https);
  $('#inicioL').textContent = (TXT[lang].inicio[a.so] || TXT[lang].inicio.linux);
  $('#swInicio').setAttribute('aria-label', $('#inicioL').textContent);
  $('#swRecordar').setAttribute('aria-label', T('recordar')); $('#swHttps').setAttribute('aria-label', T('cifrado'));
  $('#rutaRec').textContent = a.recibidos;
  $('#swUnidades').setAttribute('aria-checked', a.unidades); $('#swUnidades').setAttribute('aria-label', T('unidades'));
  const lc = $('#listaComp'); lc.innerHTML = '';
  if (!a.compartidas.length) lc.append(el('div', { class: 'ruta' }, T('ninguna')));
  for (const ruta of a.compartidas) lc.append(el('div', { class: 'item-comp' }, el('div', { class: 'ruta' }, ruta),
    mismaRuta(ruta, a.recibidos) ? el('span', { class: 'recibe' }, T('recibeAqui'))
      : el('button', { class: 'btn', type: 'button', onclick: () => recibirEn(ruta) }, T('recibirAqui')),
    el('button', { class: 'btn', type: 'button', onclick: () => post('/api/carpeta', { cual: 'compartida', accion: 'abrir', ruta }) }, T('abrir')),
    el('button', { class: 'btn peligro', type: 'button', onclick: async () => { await post('/api/carpeta', { cual: 'compartida', accion: 'quitar', ruta }); ultimaFirma = ''; ultimaFirmaPC = ''; refrescar(); } }, T('quitar'))));
  $('#version').replaceChildren('Portals ' + d.version + ' · ' + T('libre') + ' · ',
    el('a', { href: 'https://github.com/youniversesvideo/portals', target: '_blank', rel: 'noopener' }, T('codigoFuente')));
}
function pintarRedes(d) {
  const redes = d.redes || [];
  $('#redes').classList.toggle('oculto', redes.length < 2);
  const c = $('#chipsRed'); c.innerHTML = '';
  const hayWifi = redes.some(r => r.tipo === 'wifi');
  for (const r of redes) {
    const etiqueta = r.tipo === 'wifi' ? T('redWifi') : r.tipo === 'cable' ? `${T('redCable')} · ${r.nombre}` : r.nombre;
    const b = el('button', { class: 'chip-red', type: 'button', 'aria-pressed': String(r.nombre === d.red), onclick: async () => { await post('/api/ajustes', { red: r.nombre }); qrCodigo = ''; ultimaFirma = ''; ultimaFirmaPC = ''; refrescar(); } },
      r.tipo === 'cable' && hayWifi && r.nombre !== d.red ? el('span', { class: 'nuevo' }, T('masRapido')) : null,
      el('span', {}, etiqueta), el('small', {}, r.ip));
    c.append(b);
  }
}
function renombrar(x, boton) {
  const inp = el('input', { value: x.nombre, 'aria-label': T('renombrar'), maxLength: 60 });
  const guardar = async () => { const v = inp.value.trim(); if (v && v !== x.nombre) await post('/api/dispositivo', { id: x.id, accion: 'renombrar', nombre: v }); ultimaFirma = ''; ultimaFirmaPC = ''; refrescar(); };
  inp.addEventListener('keydown', e => { if (e.key === 'Enter') inp.blur(); if (e.key === 'Escape') { inp.value = x.nombre; inp.blur(); } });
  inp.addEventListener('blur', guardar, { once: true });
  boton.replaceWith(inp); inp.focus(); inp.select();
}
function tic() {
  if (estado && estado.local) {
    const s = Math.max(0, Math.round((caducaAt - Date.now()) / 1000));
    $('#caduca').textContent = T('caducaEn', { t: Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0') });
    if (s === 0) refrescar();
  }
}
$('#codigoNuevo').onclick = async () => { await post('/api/codigo-nuevo'); refrescar(); };
$$('.interruptor').forEach(b => b.addEventListener('click', async () => {
  const nuevo = b.getAttribute('aria-checked') !== 'true'; b.setAttribute('aria-checked', nuevo);
  const r = await post('/api/ajustes', { [b.dataset.ajuste]: nuevo });
  if (!r.ok) { b.setAttribute('aria-checked', !nuevo); const j = await r.json().catch(() => ({})); if (j.error) aviso(j.error); }
  ultimaFirma = ''; ultimaFirmaPC = ''; refrescar();
}));
$$('[data-carpeta]').forEach(b => b.addEventListener('click', async () => {
  const cual = b.dataset.carpeta, accion = b.dataset.accion;
  if (accion === 'elegir') { aviso(T('selectorAbierto')); $$('[data-accion=elegir]').forEach(x => x.disabled = true); }
  const r = await post('/api/carpeta', { cual, accion }).finally(() => $$('[data-accion=elegir]').forEach(x => x.disabled = false));
  if (r.status === 501) { const m = $(`[data-manual=${cual}]`); m.classList.remove('oculto'); aviso(T('escribeRuta')); m.querySelector('input').focus(); return; }
  if (!r.ok) aviso(T('rutaMal'));
  ultimaFirma = ''; ultimaFirmaPC = ''; refrescar();
}));
$$('[data-manual]').forEach(m => m.querySelector('button').addEventListener('click', async () => {
  const r = await post('/api/carpeta', { cual: m.dataset.manual, accion: 'fijar', ruta: m.querySelector('input').value });
  if (!r.ok) { aviso(T('rutaMal')); return; }
  m.classList.add('oculto'); ultimaFirma = ''; ultimaFirmaPC = ''; refrescar();
}));
$('#salir').onclick = async () => {
  if (!confirm(T('salirSeguro'))) return;
  await post('/api/salir').catch(() => {});
  document.body.innerHTML = ''; document.body.append(el('div', { class: 'emparejar' }, el('p', { class: 'sub' }, T('cerrado'))));
};

// Lo que se envía desde los dispositivos puede llegar directamente a una carpeta compartida.
const mismaRuta = (a, b) => a.replace(/[\\/]+$/, '').toLowerCase() === b.replace(/[\\/]+$/, '').toLowerCase();
async function recibirEn(ruta) {
  if (!confirm(T('recibirSeguro', { r: ruta }))) return;
  const r = await post('/api/carpeta', { cual: 'recibidos', accion: 'fijar', ruta });
  if (!r.ok) aviso(T('rutaMal'), 4000);
  ultimaFirma = ''; ultimaFirmaPC = ''; refrescar();
}
