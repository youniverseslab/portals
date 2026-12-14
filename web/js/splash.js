// Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
"use strict";
// El logo de Portals, en un solo sitio para toda la página. Va en línea (no como
// imagen) para poder animar el anillo y la línea mientras se envía algo.
function logoSVG(tam, etiqueta) {
  return `<svg class="logo" width="${tam}" height="${tam}" viewBox="0 0 120 120" ${etiqueta ? `role="img" aria-label="${etiqueta}"` : 'aria-hidden="true"'}>
    <rect width="120" height="120" rx="30" fill="#12162A"/><rect x="20" y="24" width="36" height="72" rx="18" fill="#6C5CE7"/>
    <rect class="anillo" x="66" y="27" width="34" height="66" rx="17" fill="none" stroke="#22D3EE" stroke-width="6"/>
    <rect class="linea" x="40" y="57" width="42" height="6" rx="3" fill="#ECEEF7"/></svg>`;
}
function ponerLogos(raiz) {
  raiz.querySelectorAll('[data-logo]').forEach(h => { h.outerHTML = logoSVG(h.dataset.logo, h.dataset.etiqueta); });
}

// La animación de entrada, solo al abrir Portals (no al recargar la página).
ponerLogos(document.getElementById('splash'));
try { if (!sessionStorage.getItem('portals:abierto')) { document.getElementById('splash').classList.remove('oculto'); sessionStorage.setItem('portals:abierto', '1'); } } catch (e) {}
