"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- cartel de primer uso ---------------- */
// Discreto: se cierra con la X y desaparece solo cuando ya no hace falta
// (en el ordenador, al conectar el primer dispositivo; en el móvil, tras el primer envío).
const consejoVisto = id => { try { return localStorage.getItem('portals:' + id) === '1'; } catch (e) { return false; } };
function cerrarConsejo(id) {
  try { localStorage.setItem('portals:' + id, '1'); } catch (e) {}
  $('#' + id).classList.add('oculto');
}
$$('[data-cerrar]').forEach(b => b.addEventListener('click', () => cerrarConsejo(b.dataset.cerrar)));
function actualizarConsejos(d) {
  if (d.local) {
    if (d.dispositivos.length && !consejoVisto('consejoPC')) cerrarConsejo('consejoPC');
    $('#consejoPC').classList.toggle('oculto', consejoVisto('consejoPC'));
  } else {
    if (envios.some(it => it.estado === 'ok') && !consejoVisto('consejoMovil')) cerrarConsejo('consejoMovil');
    $('#consejoMovil').classList.toggle('oculto', consejoVisto('consejoMovil'));
  }
}
