"use strict";
const $ = s => document.querySelector(s), $$ = s => [...document.querySelectorAll(s)];
const el = (tag, props = {}, ...hijos) => { const e = document.createElement(tag); for (const [k, v] of Object.entries(props)) { if (k === 'class') e.className = v; else if (k.startsWith('on')) e.addEventListener(k.slice(2), v); else if (k in e) e[k] = v; else e.setAttribute(k, v); } hijos.flat().forEach(h => h != null && e.append(h)); return e; };
const svgUse = (id, cls) => { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); if (cls) s.setAttribute('class', cls); s.setAttribute('aria-hidden', 'true'); const u = document.createElementNS('http://www.w3.org/2000/svg', 'use'); u.setAttribute('href', '#' + id); s.append(u); return s; };
const enc = encodeURIComponent;

/* ---------------- logo (en línea, para poder animarlo) ---------------- */
$$('[data-logo]').forEach(h => {
  const t = h.dataset.logo, etiqueta = h.dataset.etiqueta;
  h.outerHTML = `<svg class="logo" width="${t}" height="${t}" viewBox="0 0 120 120" ${etiqueta ? `role="img" aria-label="${etiqueta}"` : 'aria-hidden="true"'}>
    <rect width="120" height="120" rx="30" fill="#12162A"/><rect x="20" y="24" width="36" height="72" rx="18" fill="#6C5CE7"/>
    <rect class="anillo" x="66" y="27" width="34" height="66" rx="17" fill="none" stroke="#22D3EE" stroke-width="6"/>
    <rect class="linea" x="40" y="57" width="42" height="6" rx="3" fill="#ECEEF7"/></svg>`;
});

/* ---------------- idioma ---------------- */
let lang = (() => { try { const l = localStorage.getItem('portals:idioma'); if (l) return l; } catch (e) {} return (navigator.language || 'es').toLowerCase().startsWith('es') ? 'es' : 'en'; })();
const T = (k, vars) => { let v = TXT[lang][k]; if (typeof v === 'string' && vars) for (const [a, b] of Object.entries(vars)) v = v.replace('{' + a + '}', b); return v; };
function aplicarIdioma() {
  document.documentElement.lang = lang;
  if (typeof firmaHist !== 'undefined') { firmaHist = null; firmaEntregas = ''; }
  $$('[data-t]').forEach(e => e.textContent = T(e.dataset.t));
  $$('[data-idioma]').forEach(b => b.setAttribute('aria-pressed', b.dataset.idioma === lang));
  $('#nuevoTexto').placeholder = T('textoPh');
  $$('[data-t-title]').forEach(e => e.title = T(e.dataset.tTitle));
  $$('[data-t-aria]').forEach(e => e.setAttribute('aria-label', T(e.dataset.tAria)));
  ultimaFirma = ''; ultimaFirmaPC = ''; pintar(); pintarTransferencias();
}
$$('[data-idioma]').forEach(b => b.addEventListener('click', () => {
  lang = b.dataset.idioma; try { localStorage.setItem('portals:idioma', lang); } catch (e) {}
  aplicarIdioma(); if (estado && estado.local) post('/api/ajustes', { idioma: lang });
}));

/* ---------------- utilidades ---------------- */
const fmt = n => { const u = ['B', 'KB', 'MB', 'GB', 'TB']; let i = 0; while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; } return (i ? n.toFixed(n < 10 ? 1 : 0) : n) + ' ' + u[i]; };
const ext = n => (n.includes('.') ? n.split('.').pop() : '').toLowerCase();
const IMG = ['jpg', 'jpeg', 'png', 'gif', 'webp', 'avif', 'bmp', 'heic', 'heif'], VID = ['mp4', 'mov', 'm4v', 'webm', '3gp'], AUD = ['mp3', 'm4a', 'wav', 'ogg', 'opus', 'aac', 'flac'], ZIP = ['zip', 'rar', '7z', 'gz', 'tar'];
const CATEG = e => IMG.includes(e) ? 'img' : VID.includes(e) ? 'vid' : AUD.includes(e) ? 'aud' : ZIP.includes(e) ? 'zip' : e === 'pdf' ? 'pdf' : 'doc';
const COLOR = { img: ['#22D3EE', '#0A0C16'], vid: ['#6C5CE7', '#FFFFFF'], aud: ['#22D3EE', '#0A0C16'], zip: ['#6C5CE7', '#FFFFFF'], pdf: ['#ECEEF7', '#0A0C16'], doc: ['#9CA3BF', '#0A0C16'] };
const GLIFO = {
  img: c => `<circle cx="27" cy="19" r="3" fill="${c}"/><path d="M12 31l6-7 5 5 4-4 6 6" fill="none" stroke="${c}" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`,
  vid: c => `<path d="M18 16.5l10 6.5-10 6.5z" fill="${c}"/>`,
  aud: c => `<path d="M19 29V17l9-2v11" fill="none" stroke="${c}" stroke-width="2.2" stroke-linejoin="round"/><circle cx="17" cy="29" r="2.6" fill="${c}"/><circle cx="26" cy="26" r="2.6" fill="${c}"/>`,
  zip: c => `<path d="M22 14v2m0 3v2m0 3v2" stroke="${c}" stroke-width="2.2" stroke-linecap="round"/><rect x="19.5" y="27" width="5" height="5" rx="1" fill="${c}"/>`,
  pdf: c => `<path d="M14 18h16M14 23h16M14 28h10" stroke="${c}" stroke-width="2.2" stroke-linecap="round"/>`,
  doc: c => `<path d="M14 18h16M14 23h16M14 28h10" stroke="${c}" stroke-width="2.2" stroke-linecap="round"/>`,
};
function iconoArchivo(nombre, alto) {
  const e = ext(nombre).replace(/[^a-z0-9]/g, '').slice(0, 4), cat = CATEG(e), [b, t] = COLOR[cat];
  const ancho = Math.round(alto * 44 / 52), etiqueta = (e || '?').toUpperCase();
  const span = document.createElement('span'); span.className = 'ic-arch';
  span.innerHTML = `<svg viewBox="0 0 44 52" width="${ancho}" height="${alto}" aria-hidden="true"><path d="M8 2h20l12 12v32a4 4 0 0 1-4 4H8a4 4 0 0 1-4-4V6a4 4 0 0 1 4-4z" fill="#181D35" stroke="${b}" stroke-width="2"/><path d="M28 2v8a4 4 0 0 0 4 4h8" fill="none" stroke="${b}" stroke-width="2"/>${GLIFO[cat](b)}<rect x="8" y="36" width="28" height="10" rx="3" fill="${b}"/><text x="22" y="43.4" text-anchor="middle" font-family="Geist Mono, ui-monospace, monospace" font-size="${etiqueta.length > 3 ? 6.4 : 7.4}" font-weight="600" fill="${t}">${etiqueta}</text></svg>`;
  return span;
}
const icono = n => { const e = ext(n); return AUD.includes(e) ? 'i-audio' : ZIP.includes(e) ? 'i-zip' : 'i-doc'; };
// Velocidad de los últimos 3 segundos, a partir de muestras [momento, bytes].
function velocidad(muestras, valor) {
  const ahora = performance.now();
  muestras.push([ahora, valor]); while (muestras.length > 2 && ahora - muestras[0][0] > 3000) muestras.shift();
  const dt = (ahora - muestras[0][0]) / 1000; return dt > .4 ? (valor - muestras[0][1]) / dt : 0;
}
const duracion = s => s < 60 ? `${Math.max(1, Math.round(s))} s` : `${Math.floor(s / 60)} min ${String(Math.round(s % 60)).padStart(2, '0')} s`;
const post = (u, d) => fetch(u, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(d || {}) });
function aviso(txt, ms) { const t = el('div', { class: 'toast aparece', role: 'status' }, txt); document.body.append(t); setTimeout(() => t.remove(), ms || 2600); }
function copiar(texto, boton) {
  const listo = () => { const o = boton.textContent; boton.textContent = T('copiado'); setTimeout(() => boton.textContent = o, 1400); };
  if (navigator.clipboard && window.isSecureContext) { navigator.clipboard.writeText(texto).then(listo, () => {}); return; }
  const t = el('textarea', { value: texto }); t.style.cssText = 'position:fixed;opacity:0'; document.body.append(t); t.select(); t.setSelectionRange(0, texto.length);
  try { document.execCommand('copy'); listo(); } catch (e) {} t.remove();
}
function descargarZip(origen, nombres, ruta, fuente) {
  const f = $('#formZip'); f.innerHTML = '';
  f.append(el('input', { type: 'hidden', name: 'origen', value: origen }));
  if (fuente) f.append(el('input', { type: 'hidden', name: 'f', value: fuente }));
  if (ruta != null) f.append(el('input', { type: 'hidden', name: 'ruta', value: ruta }));
  nombres.forEach(n => f.append(el('input', { type: 'hidden', name: 'n', value: n })));
  f.submit(); vigilarDescargas(15000);
}

/* ---------------- emparejar ---------------- */
function mostrarEmparejar() {
  $('#vistaApp').classList.add('oculto'); $('#vistaEmparejar').classList.remove('oculto');
  if (new URLSearchParams(location.search).has('caducado')) $('#emparejarError').textContent = T('caducado');
}
$('#formEmparejar').addEventListener('submit', async e => {
  e.preventDefault();
  const r = await post('/api/emparejar', { codigo: $('#codigo').value }).catch(() => null);
  if (r && r.ok) { history.replaceState(null, '', '/'); $('#vistaEmparejar').classList.add('oculto'); refrescar(); }
  else { $('#emparejarError').textContent = T('codigoMal'); $('#codigo').select(); }
});

/* ---------------- estado ---------------- */
let estado = null, ultimaFirma = '', ultimaFirmaPC = '', fallos = 0, tab = 'recibidos', conocidos = null, caducaAt = 0;
const t0 = performance.now();
function quitarSplash() { const sp = $('#splash'); if (sp.classList.contains('oculto') || sp.classList.contains('fuera')) return; setTimeout(() => sp.classList.add('fuera'), Math.max(0, 1200 - (performance.now() - t0))); }
setTimeout(quitarSplash, 3500);
async function refrescar() {
  let r;
  try { r = await fetch('/api/estado', { cache: 'no-store' }); } catch (e) { fallos++; pintarEstado(); if (fallos >= 2) buscarOtraSalida(); return; }
  quitarSplash();
  if (r.status === 401) { mostrarEmparejar(); return; }
  if (!r.ok) return;
  fallos = 0;
  const d = await r.json();
  const primera = !estado;
  estado = d;
  if (primera) {
    document.body.classList.toggle('pc', d.local);
    $('#vistaApp').classList.remove('oculto'); $('#vistaEmparejar').classList.add('oculto');
    if (location.search) history.replaceState(null, '', '/');
    let guardado = null; try { guardado = localStorage.getItem('portals:idioma'); } catch (e) {}
    if (d.idioma && !guardado) { lang = d.idioma; aplicarIdioma(); }
  }
  if (d.local) caducaAt = Date.now() + d.caduca * 1000;
  ponerDescargas(d.descargas || []);
  pintar(); actualizarPrueba(); mirarConexion(d);
}
function pintarEstado() {
  if (!estado) return;
  const punto = $('#punto');
  if (fallos > 1) { punto.classList.add('apagado'); $('#estadoTxt').textContent = T('sinConexion', { pc: estado.pc }); return; }
  punto.classList.remove('apagado');
  $('#estadoTxt').textContent = estado.local ? TXT[lang].dispConectados(estado.dispositivos.length) : T('conectadoA', { pc: estado.pc });
}
function pintar() {
  if (!estado) return;
  pintarEstado();
  const d = estado;
  $('#enviarTit').textContent = T(d.local ? 'enviarPC' : 'enviarMovil');
  $('#enviarSub').textContent = T(d.local ? 'enviarPCSub' : 'enviarMovilSub', { pc: d.pc });
  const hayFuentes = d.fuentes && d.fuentes.length;
  $('#tab-compartida').classList.toggle('oculto', !hayFuentes);
  if (!hayFuentes && tab === 'compartida') elegirTab('recibidos');
  const firmaF = JSON.stringify(d.fuentes || []);
  if (firmaF !== firmaFuentes) { firmaFuentes = firmaF; if (tab === 'compartida') cargarCompartida(fuenteSel, rutaC); }
  $('#cuentaRec').textContent = d.archivos.length || '';
  // Lista de archivos y panel del PC por separado: así lo que cambia a menudo
  // (el "visto hace…" de los dispositivos) no vuelve a pintar las miniaturas.
  const firma = JSON.stringify([lang, d.archivos, d.textos, sel.size, seleccionando]);
  if (firma !== ultimaFirma) { ultimaFirma = firma; pintarArchivos(d.archivos); pintarTextos(d.textos); }
  if (d.local) {
    const firmaPC = JSON.stringify([lang, d.dispositivos.map(x => [x.id, x.nombre, x.temporal, x.via, Date.now() - new Date(x.visto) < 60000 ? 0 : Math.floor((Date.now() - new Date(x.visto)) / 60000)]), d.ajustes, d.codigo, d.url, d.redes, d.red]);
    if (firmaPC !== ultimaFirmaPC) { ultimaFirmaPC = firmaPC; pintarPC(d); pintarPara(d); }
    if (tab === 'historial' && d.historialN !== firmaHist) cargarHistorial();
  } else pintarEntregas(d);
  actualizarConsejos(d);
}

/* ---------------- pestañas ---------------- */
function elegirTab(t) {
  tab = t;
  $$('[role=tab]').forEach(b => b.setAttribute('aria-selected', b.dataset.tab === t));
  ['recibidos', 'compartida', 'texto', 'historial'].forEach(p => $('#panel-' + p).classList.toggle('oculto', p !== t));
  if (t === 'compartida') cargarCompartida(fuenteSel, rutaC);
  if (t === 'historial') cargarHistorial();
}
$$('[role=tab]').forEach(b => b.addEventListener('click', () => elegirTab(b.dataset.tab)));
