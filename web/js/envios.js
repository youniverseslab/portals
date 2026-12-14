"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- envíos reanudables ---------------- */
// Clave con la que se guarda en el móvil cada envío a medias (para reanudarlo).
const PREFIJO_SUBIDA = 'portals:subida4:', claveSubida = f => `${PREFIJO_SUBIDA}${f.name}:${f.size}:${f.lastModified}`;
// Problemas del ordenador al guardar: no se arreglan reintentando.
const MOTIVOS_DISCO = ['sin-espacio', 'sin-carpeta', 'sin-permiso'];
const TROZO = 8 * 1024 * 1024, PARALELO = 5, TROZOS_A_LA_VEZ = 5, MAX_EN_VUELO = 5;
// Huella CRC32 de cada trozo: el ordenador la comprueba y, si algo no cuadra, se reenvía.
const TABLA_CRC = (() => { const t = new Uint32Array(256); for (let n = 0; n < 256; n++) { let c = n; for (let k = 0; k < 8; k++) c = c & 1 ? 0xEDB88320 ^ (c >>> 1) : c >>> 1; t[n] = c >>> 0; } return t; })();
function crc32(u8) { let c = 0xFFFFFFFF; for (let i = 0; i < u8.length; i++) c = TABLA_CRC[(c ^ u8[i]) & 0xFF] ^ (c >>> 8); return ((c ^ 0xFFFFFFFF) >>> 0).toString(16); }
// Como mucho MAX_EN_VUELO peticiones a la vez entre todos los envíos (el navegador
// permite 6 conexiones por servidor; dejamos una libre para el resto de la página).
let enVuelo = 0; const colaVuelo = [];
function permiso() { if (enVuelo < MAX_EN_VUELO) { enVuelo++; return Promise.resolve(); } return new Promise(r => colaVuelo.push(r)); }
function liberar() { const r = colaVuelo.shift(); if (r) r(); else enVuelo--; }
const cola = [], envios = []; let activos = 0, bloqueoPantalla = null;
const entrada = $('#entrada');
$('#enviar').onclick = () => entrada.click();
entrada.onchange = () => { encolar(entrada.files); entrada.value = ''; };
let arrastre = 0;
addEventListener('dragenter', e => { e.preventDefault(); arrastre++; document.body.classList.add('arrastrando'); });
addEventListener('dragleave', () => { if (--arrastre <= 0) { arrastre = 0; document.body.classList.remove('arrastrando'); } });
addEventListener('dragover', e => e.preventDefault());
addEventListener('drop', e => { e.preventDefault(); arrastre = 0; document.body.classList.remove('arrastrando'); if (e.dataTransfer.files.length) encolar(e.dataTransfer.files); });
document.addEventListener('paste', e => { if (e.target.tagName === 'TEXTAREA' || e.target.tagName === 'INPUT') return; const f = e.clipboardData && e.clipboardData.files; if (f && f.length) { e.preventDefault(); encolar(f); } });
addEventListener('beforeunload', e => { if (activos) { e.preventDefault(); e.returnValue = ''; } });
addEventListener('scroll', () => $('#cabecera').classList.toggle('sombra', scrollY > 4), { passive: true });

function encolar(files) {
  if (probandoVel) { aviso(T('esperaPrueba')); return; }
  for (const f of files) { const it = { f, estado: 'cola', enviado: 0, t0: 0, para: paraElegidos() }; envios.unshift(it); cola.push(it); }
  pintarTransferencias(); bombear();
}
let relojRefresco = null;
function refrescarPronto() { if (relojRefresco) return; relojRefresco = setTimeout(() => { relojRefresco = null; refrescar(); }, activos ? 1200 : 150); }
function bombear() {
  while (activos < PARALELO && cola.length) {
    const it = cola.shift(); activos++;
    subir(it).catch(() => { it.estado = 'mal'; }).finally(() => { activos--; pintarTransferencias(); bombear(); refrescarPronto(); });
  }
  const viajando = activos > 0;
  document.body.classList.toggle('viajando', viajando);
  if (viajando && !bloqueoPantalla && navigator.wakeLock) navigator.wakeLock.request('screen').then(l => bloqueoPantalla = l).catch(() => {});
  if (!viajando && bloqueoPantalla) { bloqueoPantalla.release().catch(() => {}); bloqueoPantalla = null; }
}
function trozoXHR(url, blob, progreso, it) {
  return new Promise((ok, mal) => {
    const x = new XMLHttpRequest(); x.open('PUT', url); x.timeout = 180000;
    (it.xhrs || (it.xhrs = new Set())).add(x); x.onloadend = () => it.xhrs.delete(x);
    x.onabort = () => mal(new Error('parado'));
    x.upload.onprogress = e => progreso(e.loaded);
    x.onload = () => { let j = {}; try { j = JSON.parse(x.responseText); } catch (e) {} ok({ status: x.status, j }); };
    x.onerror = x.ontimeout = () => mal(new Error('red'));
    x.send(blob);
  });
}
const dormir = ms => new Promise(r => setTimeout(r, ms));
async function dormirSalvo(ms, it) { const fin = performance.now() + ms; while (performance.now() < fin && !it.parar) await dormir(200); }
async function subir(it) {
  const f = it.f, clave = claveSubida(f);
  let id = null, trozo = TROZO, pendientes = null;
  try { id = localStorage.getItem(clave); } catch (e) {}
  if (id) {
    const r = await fetch('/api/subida/' + id).catch(() => null);
    if (r && r.ok) { const j = await r.json(); trozo = j.trozo; pendientes = j.pendientes; } else id = null;
  }
  if (it.parar) return terminarParada(it, id, clave);
  if (!id) {
    const r = await post('/api/subida', { nombre: f.name, tam: f.size, trozo: TROZO, para: it.para || [] });
    if (r.status === 401) { mostrarEmparejar(); throw new Error('acceso'); }
    if (!r.ok) { const j = await r.json().catch(() => ({})); it.motivo = MOTIVOS_DISCO.includes(j.error) ? j.error : null; throw new Error('crear'); }
    const j = await r.json(); id = j.id; trozo = j.trozo; pendientes = j.pendientes;
    try { localStorage.setItem(clave, id); } catch (e) {}
  }
  it.idSubida = id; it.clave = clave;
  const total = Math.max(1, Math.ceil(f.size / trozo));
  const largo = i => Math.max(0, Math.min(trozo, f.size - i * trozo));
  let hechos = 0; for (let i = 0; i < total; i++) if (!pendientes.includes(i)) hechos += largo(i);
  const enCurso = {};
  const progreso = () => { it.enviado = hechos + Object.values(enCurso).reduce((a, b) => a + b, 0); actualizarFila(it); avisoLento(it); };
  it.estado = 'enviando'; it.t0 = performance.now(); it.base = hechos; it.muestras = [];
  it.trozosTotal = total; it.trozosOk = total - pendientes.length; it.reintentos = 0; it.reanudado = hechos > 0;
  progreso(); pintarTransferencias();

  // El archivo se lee de principio a fin, una sola vez y en orden (en el móvil,
  // saltar a posiciones lejanas de un archivo grande puede ser muy lento).
  // Los trozos leídos se reparten entre varios envíos a la vez.
  const faltan = new Set(pendientes), reintentos = [];
  let lector = null, leido = 0, siguiente = 0, buf = [], bufLen = 0, finLectura = false;
  try { lector = f.stream().getReader(); } catch (e) { lector = null; }
  async function leerTrozo() {
    if (reintentos.length) return reintentos.shift();
    for (;;) {
      if (siguiente >= total) return null;
      const i = siguiente;
      if (!lector) { siguiente++; if (faltan.has(i)) return { i, datos: f.slice(i * trozo, i * trozo + largo(i)) }; continue; }
      while (bufLen < largo(i) && !finLectura) {
        const { done, value } = await lector.read();
        if (done) { finLectura = true; break; }
        buf.push(value); bufLen += value.length; leido += value.length;
      }
      const datos = new Uint8Array(largo(i)); let pos = 0;
      while (pos < datos.length && buf.length) {
        const c = buf[0], n = Math.min(c.length, datos.length - pos);
        datos.set(c.subarray(0, n), pos); pos += n;
        if (n === c.length) buf.shift(); else buf[0] = c.subarray(n);
      }
      bufLen -= pos; siguiente++;
      if (faltan.has(i)) return { i, datos };
    }
  }
  let fin = null, fatal = null, intentos = 0, leyendo = Promise.resolve();
  const pedir = () => { const p = leyendo.then(leerTrozo); leyendo = p.catch(() => {}); return p; };
  async function trabajador() {
    for (;;) {
      if (fin || fatal || it.parar) return;
      const t = await pedir();
      if (!t) return;
      if (it.parar) { reintentos.push(t); return; }
      const { i, datos } = t;
      try {
        if (datos instanceof Uint8Array && !t.crc) t.crc = crc32(datos);
        await permiso();
        let r;
        try { r = await trozoXHR(`/api/subida/${id}?i=${i}` + (t.crc ? `&crc=${t.crc}` : ''), datos, n => { enCurso[i] = n; progreso(); }, it); }
        finally { liberar(); }
        delete enCurso[i];
        if (r.status === 200) { hechos += largo(i); intentos = 0; it.trozosOk++; if (it.estado === 'espera') { it.estado = 'enviando'; pintarTransferencias(); } if (r.j.fin) fin = r.j.nombre; progreso(); }
        else if (r.status === 404) { fatal = 'perdida'; }
        else if (r.status === 401) { fatal = 'acceso'; }
        else if (r.status === 507 || ['sin-carpeta', 'sin-permiso'].includes(r.j.error)) { fatal = r.j.error || 'sin-espacio'; }
        else throw new Error('servidor');
      } catch (e) {
        delete enCurso[i]; reintentos.push(t);
        if (it.parar) { progreso(); return; }
        intentos++; it.reintentos++;
        it.estado = 'espera'; pintarTransferencias();
        await dormirSalvo(Math.min(15000, 800 * 2 ** Math.min(intentos, 5)), it);
      }
    }
  }
  await Promise.all(Array.from({ length: TROZOS_A_LA_VEZ }, trabajador));
  if (lector) lector.cancel().catch(() => {});
  if (it.parar && !fin) return terminarParada(it, id, clave);
  it.parar = null;
  if (fatal === 'acceso') { mostrarEmparejar(); throw new Error('acceso'); }
  if (fatal) {
    try { localStorage.removeItem(clave); } catch (e) {}
    if (MOTIVOS_DISCO.includes(fatal)) { it.motivo = fatal; fetch('/api/subida/' + id, { method: 'DELETE' }).catch(() => {}); } // libera lo ocupado
    throw new Error(fatal);
  }
  if (!fin) { // por si el último aviso de "terminado" se perdió
    const r = await fetch('/api/subida/' + id).catch(() => null);
    if (r && r.ok) fin = (await r.json()).nombre;
  }
  if (!fin) throw new Error('incompleta');
  it.estado = 'ok'; it.enviado = f.size; it.tFin = performance.now(); it.nombreFinal = fin; try { localStorage.removeItem(clave); } catch (e) {}
  pintarTransferencias();
  const quitar = () => { const k = envios.indexOf(it); if (k < 0 || it.estado !== 'ok') return; if (it.abierto) { setTimeout(quitar, 10000); return; } envios.splice(k, 1); pintarTransferencias(); };
  setTimeout(quitar, 30000);
}
// Pausa: se guarda lo enviado (en el ordenador y en este móvil) para seguir luego.
// Cancelar: se borra lo enviado en el ordenador.
function terminarParada(it, id, clave) {
  const que = it.parar; it.parar = null;
  if (que === 'cancelar') {
    if (id) fetch('/api/subida/' + id, { method: 'DELETE' }).catch(() => {});
    try { localStorage.removeItem(clave); } catch (e) {}
    const k = envios.indexOf(it); if (k >= 0) envios.splice(k, 1);
    it.estado = 'cancelada';
  } else it.estado = 'pausa';
}
function pararEnvio(it, que) {
  if (que === 'cancelar' && !confirm(T('cancelarSeguro', { n: it.f.name }))) return;
  const k = cola.indexOf(it);
  if (k >= 0 || it.estado === 'pausa' || it.estado === 'mal') { // no se está enviando ahora
    if (k >= 0) cola.splice(k, 1);
    it.parar = que;
    let id = it.idSubida; if (!id) try { id = localStorage.getItem(claveSubida(it.f)); } catch (e) {}
    terminarParada(it, id, it.clave || claveSubida(it.f));
  } else {
    it.parar = que;
    for (const x of it.xhrs || []) x.abort();
  }
  pintarTransferencias(); bombear(); actualizarPrueba();
}
function reanudarEnvio(it) { it.estado = 'cola'; it.parar = null; cola.push(it); pintarTransferencias(); bombear(); }

let avisoLentoDado = false;
function avisoLento(it) {
  if (avisoLentoDado || !estado || estado.local) return;
  const s = (performance.now() - it.t0) / 1000;
  if (s < 8 || it.f.size < 50e6) return;
  if ((it.enviado - it.base) / s < 4e6) { avisoLentoDado = true; aviso(T('lento'), 8000); }
}
const velocidadAhora = it => velocidad(it.muestras || (it.muestras = []), it.enviado);
function textoFila(it) {
  if (it.estado === 'cola') return T('enCola') + ' · ' + fmt(it.f.size);
  if (it.estado === 'ok') { const s = ((it.tFin || performance.now()) - it.t0) / 1000; return `${T('enviado')} · ${fmt(it.f.size)}` + (s > 1 ? ` · ${duracion(s)}` : ''); }
  if (it.estado === 'mal') return it.motivo ? T('motivo-' + it.motivo) : T('fallo');
  if (it.estado === 'espera') return T('reconectando');
  if (it.estado === 'pausa') return `${T('enPausa')} · ${Math.floor(it.enviado / Math.max(1, it.f.size) * 100)}%`;
  if (it.parar) return T(it.parar === 'cancelar' ? 'cancelando' : 'pausando');
  it.vAhora = velocidadAhora(it);
  return `${Math.floor(it.enviado / Math.max(1, it.f.size) * 100)}% · ${fmt(it.vAhora)}/s`;
}
function detalles(it) {
  const s = ((it.tFin || performance.now()) - (it.t0 || performance.now())) / 1000;
  const media = s > .3 ? (it.enviado - (it.base || 0)) / s : 0;
  const filas = [
    [T('dTam'), fmt(it.f.size)],
    [T('dEnviado'), `${fmt(it.enviado || 0)} (${Math.floor((it.enviado || 0) / Math.max(1, it.f.size) * 100)}%)`],
  ];
  if (it.estado !== 'ok' && it.estado !== 'cola') filas.push([T('dAhora'), fmt(it.vAhora || 0) + '/s']);
  if (it.t0) filas.push([T('dMedia'), fmt(media) + '/s'], [T('dTiempo'), duracion(s)]);
  if (it.estado === 'enviando' && it.vAhora > 0) filas.push([T('dQueda'), duracion((it.f.size - it.enviado) / it.vAhora)]);
  if (it.trozosTotal) filas.push([T('dTrozos'), `${it.trozosOk}/${it.trozosTotal} · ${T('dHasta', { n: TROZOS_A_LA_VEZ })}`]);
  if (it.trozosTotal) filas.push([T('dVerif'), it.estado === 'ok' ? T('dVerifOk') : T('dVerifCurso')]);
  if (it.reintentos) filas.push([T('dReint'), String(it.reintentos)]);
  if (it.reanudado) filas.push([T('dReanudado'), T('si')]);
  if (it.nombreFinal && it.nombreFinal !== it.f.name) filas.push([T('dGuardado'), it.nombreFinal]);
  filas.push([T('dConexion'), location.host + (location.protocol === 'https:' ? ' · HTTPS' : '')]);
  return filas;
}
function pintarDetalles(it) {
  const d = it.fila && it.fila.querySelector('.det'); if (!d) return;
  d.innerHTML = ''; for (const [k, v] of detalles(it)) d.append(el('span', {}, k), el('b', {}, v));
}
let ultimoDetalle = 0;
function actualizarFila(it) {
  if (!it.fila) return;
  it.fila.querySelector('.m').textContent = textoFila(it);
  it.fila.querySelector('.barra i').style.width = (it.f.size ? it.enviado / it.f.size * 100 : 100) + '%';
  if (it.abierto && performance.now() - ultimoDetalle > 300) { ultimoDetalle = performance.now(); pintarDetalles(it); }
}
function pintarTransferencias() {
  const c = $('#transf'); c.innerHTML = '';
  for (const it of envios) {
    const extra = it.estado === 'mal' ? el('button', { class: 'btn', type: 'button', style: 'grid-column:1/-1;justify-self:start', onclick: () => { it.estado = 'cola'; it.motivo = null; cola.push(it); bombear(); pintarTransferencias(); } }, T('reintentar')) : null;
    const acc = el('div', { class: 'acc' }, el('button', { type: 'button', 'aria-expanded': String(!!it.abierto), onclick: () => { it.abierto = !it.abierto; pintarTransferencias(); } }, T(it.abierto ? 'ocultarDet' : 'verDet')));
    if (['cola', 'enviando', 'espera'].includes(it.estado) && !it.parar) acc.append(el('button', { type: 'button', onclick: () => pararEnvio(it, 'pausa') }, T('pausar')));
    if (it.estado === 'pausa') acc.append(el('button', { type: 'button', onclick: () => reanudarEnvio(it) }, T('reanudar')));
    if (it.estado !== 'ok' && !it.parar) acc.append(el('button', { type: 'button', class: 'para', onclick: () => pararEnvio(it, 'cancelar') }, T('cancelarEnvio')));
    it.fila = el('div', { class: 'tr ' + it.estado }, el('div', { class: 'n' }, it.f.name), el('div', { class: 'm' }), el('div', { class: 'barra' }, el('i')), acc,
      it.abierto ? el('div', { class: 'det' }) : null, extra);
    c.append(it.fila); actualizarFila(it); if (it.abierto) pintarDetalles(it);
  }
  if (activos && estado && !estado.local) c.append(el('p', { class: 'peq sub', style: 'margin:0' }, T('quedate')));
  actualizarPrueba();
}
