// La animación de entrada solo al abrir Portals, no al recargar la página.
try { if (!sessionStorage.getItem('portals:abierto')) { document.getElementById('splash').classList.remove('oculto'); sessionStorage.setItem('portals:abierto', '1'); } } catch (e) {}
