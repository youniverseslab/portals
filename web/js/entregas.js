"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- enviar del ordenador a los dispositivos ---------------- */
// En el ordenador: a qué dispositivos va lo que se envía (por defecto, a todos).
// Se guardan los que se han quitado, para que un dispositivo nuevo entre solo.
let sinPara = new Set((() => { try { return JSON.parse(localStorage.getItem('portals:sinPara') || '[]'); } catch (e) { return []; } })());
function pintarPara(d) {
  const c = $('#chipsPara'); c.innerHTML = '';
  $('#para').classList.toggle('oculto', !d.dispositivos.length);
  for (const x of d.dispositivos) {
    const activo = Date.now() - new Date(x.visto) < 60000;
    c.append(el('button', { class: 'chip-red', type: 'button', 'aria-pressed': String(!sinPara.has(x.id)), onclick: () => {
      sinPara.has(x.id) ? sinPara.delete(x.id) : sinPara.add(x.id);
      try { localStorage.setItem('portals:sinPara', JSON.stringify([...sinPara])); } catch (e) {}
      pintarPara(d);
    } }, el('span', { class: 'latido' + (activo ? '' : ' apagado') }), x.nombre));
  }
}
const paraElegidos = () => estado && estado.local ? estado.dispositivos.filter(x => !sinPara.has(x.id)).map(x => x.id) : [];

// En el móvil: lo que el ordenador le ha enviado y aún no ha guardado.
let firmaEntregas = '', vistasEntregas = 0;
function pintarEntregas(d) {
  const lista = d.entregas || [], caja = $('#entregas');
  const firma = JSON.stringify([lang, lista.map(e => e.id)]);
  if (firma === firmaEntregas) return;
  firmaEntregas = firma;
  if (lista.length > vistasEntregas && navigator.vibrate) navigator.vibrate(60);
  vistasEntregas = lista.length;
  caja.classList.toggle('oculto', !lista.length);
  caja.innerHTML = '';
  if (!lista.length) return;
  const quitar = ids => post('/api/entregas', { ids }).then(refrescar);
  caja.append(el('div', { class: 'cab-e' }, svgUse('i-bajar', 'ic-entrega'), el('b', {}, T('nuevoDesde', { pc: lista[0].de })),
    lista.length > 1 ? el('button', { class: 'btn prim', type: 'button', onclick: () => descargarZip('recibidos', lista.map(e => e.nombre)) }, T('guardarTodo')) : null));
  for (const e of lista) {
    const ic = el('div', { class: 'ic' });
    if (IMG.includes(ext(e.nombre)) || VID.includes(ext(e.nombre))) {
      // Primero la miniatura interna (rápida); si no tiene, la propia foto; si tampoco, un icono.
      const i = el('img', { src: '/mini/_r/' + enc(e.nombre), alt: '', loading: 'lazy' });
      i.onerror = () => { if (IMG.includes(ext(e.nombre)) && !i.dataset.entera) { i.dataset.entera = '1'; i.src = '/v/' + enc(e.nombre); } else { i.remove(); ic.append(svgUse(icono(e.nombre))); } };
      ic.append(i);
    } else ic.append(svgUse(icono(e.nombre)));
    caja.append(el('div', { class: 'fila' }, ic,
      el('div', { class: 'info' }, el('div', { class: 'nom' }, e.nombre), el('div', { class: 'meta' }, fmt(e.tam))),
      el('a', { class: 'btn', href: '/d/' + enc(e.nombre), download: e.nombre }, T('guardar')),
      el('button', { class: 'btn icono', type: 'button', 'aria-label': T('descartarEntrega', { n: e.nombre }), onclick: () => quitar([e.id]) }, '✕')));
  }
}
