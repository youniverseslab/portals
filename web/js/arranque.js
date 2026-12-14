"use strict";
// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
/* ---------------- arranque ---------------- */
aplicarIdioma();
refrescar();
setInterval(() => { if (!document.hidden) refrescar(); }, 2500);
setInterval(tic, 1000);
document.addEventListener('visibilitychange', () => { if (!document.hidden) refrescar(); });
