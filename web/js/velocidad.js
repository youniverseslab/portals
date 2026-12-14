"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- prueba de velocidad ---------------- */
$('#btnPrueba').onclick = async () => {
  const b = $('#btnPrueba'), res = $('#pruebaRes');
  if (hayAlgoEnCurso()) { res.textContent = T('pruebaEspera'); return; }
  probandoVel = true; delete res.dataset.res;
  b.disabled = true; res.textContent = T('probando');
  const LIMITE = 3000; // ms por sentido
  try {
    const trozo = new Uint8Array(1 << 20); for (let i = 0; i < trozo.length; i += 65536) crypto.getRandomValues(trozo.subarray(i, i + 65536));
    const bloque = new Blob(Array(2).fill(trozo));
    let t0 = performance.now(), enviados = 0;
    while (performance.now() - t0 < LIMITE) {
      await new Promise((ok, mal) => { const x = new XMLHttpRequest(); x.open('POST', '/api/velocidad'); x.timeout = 8000; x.onload = () => x.status === 200 ? ok() : mal(new Error(x.status === 409 ? 'ocupado' : 'mal')); x.onerror = x.ontimeout = mal; x.send(bloque); });
      enviados += bloque.size;
    }
    const subida = enviados / ((performance.now() - t0) / 1000);
    const corte = new AbortController(); let n = 0; t0 = performance.now();
    const reloj = setTimeout(() => corte.abort(), LIMITE);
    try {
      const r = await fetch('/api/velocidad', { cache: 'no-store', signal: corte.signal });
      if (r.status === 409) throw new Error('ocupado');
      const lector = r.body.getReader();
      for (;;) { const { done, value } = await lector.read(); if (done) break; n += value.length; }
    } catch (e) { if (e.name !== 'AbortError') throw e; }
    clearTimeout(reloj);
    const bajada = n / ((performance.now() - t0) / 1000);
    res.innerHTML = T('pruebaRes', { s: fmt(subida) + '/s', b: fmt(bajada) + '/s' }) + '<br>' + T(subida > 6e6 ? 'redBien' : 'redLenta'); res.dataset.res = '1';
  } catch (e) { res.textContent = T(e && e.message === 'ocupado' ? 'pruebaEspera' : 'pruebaMal'); }
  probandoVel = false; actualizarPrueba();
};
