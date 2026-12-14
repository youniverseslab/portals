"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- foto, vídeo y audio ---------------- */
// Foto, vídeo y audio al momento. "capture" abre directamente la cámara o la grabadora del móvil.
for (const [b, i] of [['#btnFoto', '#entFoto'], ['#btnVideo', '#entVideo'], ['#btnAudio', '#entAudio']]) {
  const inp = $(i); inp.onchange = () => { if (inp.files.length) encolar(inp.files); inp.value = ''; };
  if (b !== '#btnAudio') $(b).onclick = () => inp.click();
}
// El audio se graba en la propia página cuando el navegador lo permite (conexión
// cifrada); si no, se abre la grabadora del móvil.
$('#btnAudio').onclick = () => {
  if (window.MediaRecorder && navigator.mediaDevices && navigator.mediaDevices.getUserMedia) grabarAudio();
  else $('#entAudio').click();
};
async function grabarAudio() {
  let flujo;
  try { flujo = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: false, noiseSuppression: false, autoGainControl: false } }); }
  catch (e) { if (e && e.name === 'NotAllowedError') aviso(T('sinMicro'), 5000); else $('#entAudio').click(); return; }
  const tipo = ['audio/mp4;codecs=mp4a.40.2', 'audio/mp4', 'audio/webm;codecs=opus', 'audio/webm', 'audio/ogg;codecs=opus'].find(t => MediaRecorder.isTypeSupported(t)) || '';
  const rec = new MediaRecorder(flujo, tipo ? { mimeType: tipo, audioBitsPerSecond: 192000 } : {});
  const partes = []; let enviar = false;
  rec.ondataavailable = e => { if (e.data.size) partes.push(e.data); };
  const caja = $('#grabadora'); caja.classList.remove('oculto');
  const t0 = performance.now();
  let ctx = null, an = null, datos = null;
  try { ctx = new AudioContext(); an = ctx.createAnalyser(); an.fftSize = 512; ctx.createMediaStreamSource(flujo).connect(an); datos = new Uint8Array(an.fftSize); } catch (e) {}
  let candado = null; if (navigator.wakeLock) navigator.wakeLock.request('screen').then(l => candado = l).catch(() => {});
  const reloj = setInterval(() => {
    const s = Math.floor((performance.now() - t0) / 1000);
    $('#grabTiempo').textContent = `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
    if (an) { an.getByteTimeDomainData(datos); let m = 0; for (const v of datos) m = Math.max(m, Math.abs(v - 128)); $('#grabNivel').style.width = Math.min(100, m / 1.1) + '%'; }
  }, 100);
  rec.onstop = () => {
    clearInterval(reloj); flujo.getTracks().forEach(t => t.stop()); if (ctx) ctx.close().catch(() => {}); if (candado) candado.release().catch(() => {});
    caja.classList.add('oculto'); $('#grabTiempo').textContent = '0:00'; $('#grabNivel').style.width = '0';
    if (!enviar || !partes.length) return;
    const mime = (rec.mimeType || tipo || 'audio/webm').split(';')[0];
    const ext = mime.includes('mp4') ? 'm4a' : mime.includes('ogg') ? 'ogg' : 'webm';
    const d = new Date(), z = n => String(n).padStart(2, '0');
    const nombre = `Audio ${d.getFullYear()}-${z(d.getMonth() + 1)}-${z(d.getDate())} ${z(d.getHours())}.${z(d.getMinutes())}.${z(d.getSeconds())}.${ext}`;
    encolar([new File(partes, nombre, { type: mime, lastModified: Date.now() })]);
  };
  $('#grabParar').onclick = () => { enviar = true; rec.stop(); };
  $('#grabDescartar').onclick = () => { enviar = false; rec.stop(); };
  rec.start(1000);
  $('#grabParar').focus();
}
