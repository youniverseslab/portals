"use strict";
/* ---------------- descargas (las guarda el navegador; Portals las sigue desde el ordenador) ---------------- */
let bajadas = [], vigilaHasta = 0, relojBajadas = null;
const muestrasBajada = {};
function ponerDescargas(lista) {
  const ahora = performance.now();
  for (const b of lista) {
    const m = muestrasBajada[b.id] || (muestrasBajada[b.id] = []);
    m.push([ahora, b.enviado]); while (m.length > 2 && ahora - m[0][0] > 3000) m.shift();
    const dt = (ahora - m[0][0]) / 1000; b.v = dt > .4 ? (b.enviado - m[0][1]) / dt : 0;
  }
  bajadas = lista; pintarBajadas();
  if (bajadas.some(b => b.estado === 'bajando' || b.estado === 'pausa') || Date.now() < vigilaHasta) vigilarDescargas();
}
function vigilarDescargas(ms) {
  if (ms) vigilaHasta = Math.max(vigilaHasta, Date.now() + ms);
  if (relojBajadas) return;
  relojBajadas = setTimeout(async () => {
    relojBajadas = null;
    try { const r = await fetch('/api/descargas', { cache: 'no-store' }); if (r.ok) ponerDescargas((await r.json()).descargas); } catch (e) {}
  }, 1000);
}
function textoBajada(b) {
  const pct = b.tam ? Math.floor(b.enviado / b.tam * 100) + '% · ' : fmt(b.enviado) + ' · ';
  if (b.estado === 'bajando') return pct + fmt(b.v || 0) + '/s';
  if (b.estado === 'pausa') return T('enPausa') + ' · ' + pct.slice(0, -3);
  if (b.estado === 'ok') return `${T('descargado')} · ${fmt(b.enviado)}` + (b.seg > 1 ? ` · ${duracion(b.seg)}` : '');
  if (b.estado === 'cancelada') return T('cancelada');
  return T('cortada');
}
function pintarBajadas() {
  const c = $('#bajadas'); c.innerHTML = '';
  for (const b of bajadas) {
    const acc = el('div', { class: 'acc' });
    if (b.estado === 'bajando') acc.append(el('button', { type: 'button', onclick: () => controlBajada(b, 'pausar') }, T('pausar')));
    if (b.estado === 'pausa') acc.append(el('button', { type: 'button', onclick: () => controlBajada(b, 'seguir') }, T('reanudar')));
    if (b.estado === 'bajando' || b.estado === 'pausa') acc.append(el('button', { type: 'button', class: 'para', onclick: () => { if (confirm(T('cancelarBajada', { n: b.nombre }))) controlBajada(b, 'cancelar'); } }, T('cancelarEnvio')));
    const barra = el('div', { class: 'barra' }, el('i')); barra.firstChild.style.width = (b.estado === 'ok' ? 100 : b.tam ? b.enviado / b.tam * 100 : 0) + '%';
    c.append(el('div', { class: 'tr bajada ' + b.estado }, el('div', { class: 'n' }, '↓ ' + b.nombre), el('div', { class: 'm' }, textoBajada(b)), barra, acc.childElementCount ? acc : null,
      b.estado === 'cortada' ? el('p', { class: 'peq sub', style: 'grid-column:1/-1;margin:0' }, T('cortadaAyuda')) : null));
  }
  actualizarPrueba();
}
async function controlBajada(b, accion) {
  await post('/api/descargas', { id: b.id, accion }).catch(() => {});
  vigilarDescargas(3000);
}
document.addEventListener('click', e => { if (e.target.closest && e.target.closest('a[download]')) vigilarDescargas(15000); }, true);

/* ---------------- la prueba de velocidad no se puede hacer con algo enviándose ---------------- */
let probandoVel = false;
function hayAlgoEnCurso() {
  return activos > 0 || envios.some(it => it.estado === 'cola' || it.estado === 'pausa') ||
    bajadas.some(b => b.estado === 'bajando' || b.estado === 'pausa') || !!(estado && estado.ocupado);
}
function actualizarPrueba() {
  const b = $('#btnPrueba'); if (!b) return;
  const ocupado = hayAlgoEnCurso();
  b.disabled = ocupado || probandoVel;
  b.title = ocupado ? T('pruebaEspera') : '';
  const aviso = $('#pruebaRes');
  if (ocupado && !probandoVel && !aviso.dataset.res) aviso.textContent = T('pruebaEspera');
  if (!ocupado && aviso.textContent === T('pruebaEspera')) aviso.textContent = '';
}
