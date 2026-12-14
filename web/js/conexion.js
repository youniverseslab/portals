"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- cambiar sola a la conexión que ha elegido el ordenador ---------------- */
// Si la conexión actual deja de funcionar (p. ej. se apaga el Wi‑Fi del móvil),
// se prueba por las otras direcciones del ordenador (el cable USB, etc.).
let buscandoSalida = false, avisoSalida = false;
// Los envíos a medias se guardan por dirección: se llevan al saltar, para que
// al volver a elegir el mismo archivo siga por donde iba.
function conPendientes(url) {
  const p = {};
  try { for (let i = 0; i < localStorage.length; i++) { const k = localStorage.key(i); if (k.startsWith(PREFIJO_SUBIDA)) p[k] = localStorage.getItem(k); } } catch (e) {}
  return Object.keys(p).length ? url + '#r=' + encodeURIComponent(JSON.stringify(p)) : url;
}
if (location.hash.startsWith('#r=')) {
  try { const p = JSON.parse(decodeURIComponent(location.hash.slice(3))); for (const k in p) if (k.startsWith(PREFIJO_SUBIDA)) localStorage.setItem(k, p[k]); } catch (e) {}
  history.replaceState(null, '', location.pathname);
}
async function buscarOtraSalida() {
  if (!estado || estado.local || !estado.vale || buscandoSalida || saltando) return;
  if (activos > 0) { if (!avisoSalida) { avisoSalida = true; aviso(T('perdidaEnvio'), 8000); } return; }
  buscandoSalida = true;
  try {
    for (const o of estado.salidas || []) {
      if (o === location.origin) continue;
      const corte = new AbortController(); const reloj = setTimeout(() => corte.abort(), 2500);
      try { await fetch(o + '/api/ping', { mode: 'no-cors', cache: 'no-store', signal: corte.signal }); }
      catch (e) { continue; } finally { clearTimeout(reloj); }
      saltando = true; aviso(T('cambiandoOtra'), 4000);
      setTimeout(() => location.replace(conPendientes(o + '/?s=' + estado.vale)), 600);
      return;
    }
  } finally { buscandoSalida = false; }
}
let ultimoTanteo = 0, saltando = false;
async function mirarConexion(d) {
  if (d.local || !d.origen || saltando || d.origen === location.origin) return;
  if (hayAlgoEnCurso() || probandoVel || Date.now() - ultimoTanteo < 8000) return;
  ultimoTanteo = Date.now();
  const corte = new AbortController(); const reloj = setTimeout(() => corte.abort(), 2500);
  try { await fetch(d.origen + '/api/ping', { mode: 'no-cors', cache: 'no-store', signal: corte.signal }); }
  catch (e) { return; } finally { clearTimeout(reloj); }
  if (hayAlgoEnCurso()) return;
  const r = await post('/api/salto').catch(() => null);
  if (!r || !r.ok) return;
  const j = await r.json(); saltando = true;
  aviso(T('cambiandoRed'), 4000);
  setTimeout(() => location.replace(conPendientes(j.url)), 600);
}
