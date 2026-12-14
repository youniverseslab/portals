"use strict";
/* ---------------- arranque ---------------- */
aplicarIdioma();
refrescar();
setInterval(() => { if (!document.hidden) refrescar(); }, 2500);
setInterval(tic, 1000);
document.addEventListener('visibilitychange', () => { if (!document.hidden) refrescar(); });
