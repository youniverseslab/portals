"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- historial (solo en el ordenador) ---------------- */
let firmaHist = null;
async function cargarHistorial() {
  const r = await fetch('/api/historial', { cache: 'no-store' }).catch(() => null);
  if (!r || !r.ok) return;
  const lista = (await r.json()).historial;
  firmaHist = estado && estado.historialN;
  const c = $('#listaHist'); c.innerHTML = '';
  $('#histTxt').textContent = lista.length ? TXT[lang].nRegistros(lista.length) : '';
  $('#histBorrar').classList.toggle('oculto', !lista.length);
  if (!lista.length) { c.append(el('div', { class: 'vacio' }, T(estado && estado.ajustes && !estado.ajustes.historial ? 'histApagado' : 'histVacio'))); return; }
  let dia = '';
  for (const x of lista) {
    const f = new Date(x.t), d = diaDe(f);
    if (d !== dia) { dia = d; c.append(el('div', { class: 'dia' }, d)); }
    const tipo = { recibido: ['rec', 'i-bajar', 'hRecibido'], enviado: ['env', 'i-subir', 'hEnviado'], descargado: ['baj', 'i-bajar', 'hDescargado'] }[x.tipo] || ['rec', 'i-doc', 'hRecibido'];
    const meta = [T(tipo[2], { d: x.dispositivo || '—' }), fmt(x.tam)];
    if (x.seg >= 1) meta.push(duracion(x.seg));
    if (x.estado === 'cancelada') meta.push(T('cancelada'));
    c.append(el('div', { class: 'fila' + (x.estado === 'cancelada' ? ' apagada' : '') }, el('div', { class: 'ic ' + tipo[0] }, svgUse(tipo[1])),
      el('div', { class: 'info' }, el('div', { class: 'nom' }, x.nombre), el('div', { class: 'meta' }, meta.join(' · '))),
      el('span', { class: 'hora' }, f.toLocaleTimeString(lang === 'es' ? 'es-ES' : 'en-GB', { hour: '2-digit', minute: '2-digit' }))));
  }
}
function diaDe(f) {
  const hoy = new Date(); hoy.setHours(0, 0, 0, 0);
  const d = new Date(f); d.setHours(0, 0, 0, 0);
  const n = Math.round((hoy - d) / 864e5);
  if (n === 0) return T('hoy');
  if (n === 1) return T('ayer');
  return f.toLocaleDateString(lang === 'es' ? 'es-ES' : 'en-GB', { weekday: 'long', day: 'numeric', month: 'long' });
}
$('#histBorrar').onclick = async () => {
  if (!confirm(T('borrarHistSeguro'))) return;
  await fetch('/api/historial', { method: 'DELETE' }); cargarHistorial();
};
