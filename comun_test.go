// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Utilidades compartidas por las pruebas: un Portals de mentira en una carpeta
// temporal, y peticiones que parecen llegar desde un móvil de la red.

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	ipMovil = "192.168.4.50"  // el móvil, visto desde el ordenador
	ipWifi  = "192.168.4.164" // el ordenador en el Wi‑Fi
	ipCable = "10.76.10.126"  // el ordenador en el cable USB
	uaMovil = "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 Chrome/131 Mobile Safari/537.36"
)

// preparar deja Portals limpio, con su configuración y su carpeta de recibidos
// en una carpeta temporal. Devuelve el manejador HTTP completo.
func preparar(t *testing.T) http.Handler {
	t.Helper()
	dir := t.TempDir()
	dirDatos, dirApp = dir, dir
	puerto = 8765
	cfgMu.Lock()
	cfg = Config{Puerto: 8765, Recibidos: filepath.Join(dir, "Recibidos"), Dispositivos: []Dispositivo{}}
	temporales = nil
	cfgMu.Unlock()
	subidasMu.Lock()
	subidas = map[string]*subida{}
	subidasMu.Unlock()
	descargasMu.Lock()
	descargas = map[string]*descarga{}
	descargasMu.Unlock()
	hist.Lock()
	hist.Registros, hist.Entregas, hist.cargado = nil, nil, false
	hist.Unlock()
	emp.Lock()
	emp.codigo, emp.fallos, emp.bloqueo = "", 0, time.Time{}
	emp.Unlock()
	saltos.Lock()
	saltos.m = map[string]salto{}
	saltos.Unlock()
	mkdir(t, carpetaRecibidos())
	// Cerrar los envíos que queden a medias: en Windows no se borra un archivo abierto.
	t.Cleanup(func() {
		esperarHistorial()
		subidasMu.Lock()
		defer subidasMu.Unlock()
		for _, s := range subidas {
			s.archivo.Close()
		}
	})
	return cabeceras(rutas())
}

// pet es una petición desde la red. desde == "" significa el propio ordenador.
type pet struct {
	metodo, url, cuerpo string
	desde, a            string // IP del que pide y IP del ordenador por la que llega
	cookie, ua, origen  string
	tipo                string
}

func (p pet) req() *http.Request {
	if p.metodo == "" {
		p.metodo = "GET"
	}
	if p.url == "" {
		p.url = "/"
	}
	var cuerpo io.Reader
	if p.cuerpo != "" {
		cuerpo = strings.NewReader(p.cuerpo)
	}
	r := httptest.NewRequest(p.metodo, p.url, cuerpo)
	if p.desde == "" {
		r.RemoteAddr = "127.0.0.1:50000"
	} else {
		r.RemoteAddr = p.desde + ":50000"
	}
	if p.a == "" {
		p.a = ipWifi
	}
	if p.ua == "" {
		p.ua = uaMovil
	}
	r.Header.Set("User-Agent", p.ua)
	if p.cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieNombre, Value: p.cookie})
	}
	if p.origen != "" {
		r.Header.Set("Origin", p.origen)
	}
	if p.tipo != "" {
		r.Header.Set("Content-Type", p.tipo)
	} else if strings.HasPrefix(p.cuerpo, "{") {
		r.Header.Set("Content-Type", "application/json")
	}
	local, _ := net.ResolveTCPAddr("tcp", p.a+":8765")
	return r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, local))
}

func hacer(h http.Handler, p pet) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, p.req())
	return w
}

func cookieDe(w *httptest.ResponseRecorder) string {
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieNombre {
			return c.Value
		}
	}
	return ""
}

// emparejar hace lo mismo que escanear el QR y devuelve la llave del móvil.
func emparejar(t *testing.T, h http.Handler, a string) string {
	t.Helper()
	return emparejarDesde(t, h, ipMovil, a)
}

func emparejarDesde(t *testing.T, h http.Handler, desde, a string) string {
	t.Helper()
	cod, _ := codigoActual()
	w := hacer(h, pet{url: "/?c=" + cod, desde: desde, a: a})
	if w.Code != http.StatusSeeOther {
		t.Fatalf("emparejar: código %d", w.Code)
	}
	c := cookieDe(w)
	if c == "" {
		t.Fatal("emparejar: sin cookie")
	}
	return c
}

func mkdir(t *testing.T, d string) {
	t.Helper()
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
}

// esperarHistorial: el historial se guarda en disco medio segundo después.
func esperarHistorial() {
	for i := 0; i < 200; i++ {
		hist.Lock()
		ocupado := hist.guardando || hist.escribiendo > 0
		hist.Unlock()
		if !ocupado {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestMain(m *testing.M) {
	silencio = true // sin avisos del sistema durante las pruebas
	os.Exit(m.Run())
}
