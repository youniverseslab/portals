// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bufio"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"io/fs"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func rutas() http.Handler {
	m := http.NewServeMux()
	estaticos, _ := fs.Sub(web, "web")

	// Sin protección: página, fuentes, icono, ping y emparejar.
	m.HandleFunc("GET /{$}", paginaPrincipal)
	for _, f := range []string{"geist.woff2", "geist-mono.woff2", "icono.png", "icono-192.png", "icono-512.png", "icono-maskable.png"} {
		f := f
		m.HandleFunc("GET /"+f, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=604800")
			http.ServeFileFS(w, r, estaticos, f)
		})
	}
	// Estilos y código de la página (la versión va en el enlace, así que se pueden guardar en caché).
	m.HandleFunc("GET /estilos.css", estatico(estaticos, "estilos.css"))
	m.HandleFunc("GET /js/{f}", func(w http.ResponseWriter, r *http.Request) {
		f := r.PathValue("f")
		if !strings.HasSuffix(f, ".js") || strings.ContainsAny(f, "/\\") {
			http.NotFound(w, r)
			return
		}
		estatico(estaticos, "js/"+f)(w, r)
	})
	m.HandleFunc("GET /apple-touch-icon.png", func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, estaticos, "icono.png") })
	m.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, estaticos, "icono.png") })
	m.HandleFunc("GET /manifest.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/manifest+json")
		w.Write([]byte(`{"name":"Portals","short_name":"Portals","description":"Pasa archivos entre tus dispositivos","start_url":"/","scope":"/","display":"standalone","background_color":"#0A0C16","theme_color":"#0A0C16","icons":[{"src":"/icono-192.png","sizes":"192x192","type":"image/png"},{"src":"/icono-512.png","sizes":"512x512","type":"image/png"},{"src":"/icono-maskable.png","sizes":"512x512","type":"image/png","purpose":"maskable"}]}`))
	})
	m.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("portals")) })
	m.HandleFunc("POST /api/emparejar", apiEmparejar)

	// Dispositivos emparejados y el propio PC.
	m.HandleFunc("GET /api/estado", conAcceso(apiEstado))
	m.HandleFunc("GET /d/{nombre}", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		nombre, yo := nombreSeguro(r.PathValue("nombre")), idQuien(r)
		servirArchivo(w, r, filepath.Join(carpetaRecibidos(), nombre), true, func(estado string) {
			if estado == "ok" { // ya lo tiene: fuera de sus entregas pendientes
				quitarEntregas(yo, nil, []string{nombre})
			}
		})
	}))
	m.HandleFunc("GET /v/{nombre}", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		servirArchivo(w, r, filepath.Join(carpetaRecibidos(), nombreSeguro(r.PathValue("nombre"))), false)
	}))
	m.HandleFunc("POST /api/borrar", conAcceso(apiBorrar))
	m.HandleFunc("POST /api/subida", conAcceso(apiCrearSubida))
	m.HandleFunc("GET /api/subida/{id}", conAcceso(apiEstadoSubida))
	m.HandleFunc("PUT /api/subida/{id}", conAcceso(apiTrozo))
	m.HandleFunc("DELETE /api/subida/{id}", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		cancelarSubida(r.PathValue("id"))
		jsonResp(w, map[string]bool{"ok": true})
	}))
	m.HandleFunc("GET /api/descargas", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		jsonResp(w, map[string]any{"descargas": listaDescargas(idQuien(r))})
	}))
	m.HandleFunc("POST /api/descargas", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		var d struct{ ID, Accion string }
		if leerJSON(r, &d) != nil || !controlarDescarga(idQuien(r), d.ID, d.Accion) {
			jsonErr(w, 404, "no-existe")
			return
		}
		jsonResp(w, map[string]bool{"ok": true})
	}))
	m.HandleFunc("POST /api/entregas", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		var d struct{ IDs []string }
		if leerJSON(r, &d) != nil {
			jsonErr(w, 400, "json")
			return
		}
		quitarEntregas(idQuien(r), d.IDs, nil)
		jsonResp(w, map[string]bool{"ok": true})
	}))
	m.HandleFunc("GET /api/historial", soloPC(func(w http.ResponseWriter, r *http.Request) {
		jsonResp(w, map[string]any{"historial": listaHistorial(maxHistorial)})
	}))
	m.HandleFunc("DELETE /api/historial", soloPC(func(w http.ResponseWriter, r *http.Request) {
		borrarHistorial()
		jsonResp(w, map[string]bool{"ok": true})
	}))
	m.HandleFunc("POST /api/salto", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		v := crearSalto(r)
		if v == "" {
			jsonErr(w, 400, "sin-cookie")
			return
		}
		jsonResp(w, map[string]string{"url": origenElegido() + "/?s=" + v})
	}))
	m.HandleFunc("GET /api/compartida", conAcceso(apiCompartida))
	m.HandleFunc("GET /c/{f}/{ruta...}", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		ruta, err := rutaFuente(r.PathValue("f"), r.PathValue("ruta"))
		if err != nil {
			http.Error(w, "No encontrado", 404)
			return
		}
		servirArchivo(w, r, ruta, r.URL.Query().Get("ver") == "")
	}))
	m.HandleFunc("GET /mini/{f}/{ruta...}", conAcceso(apiMiniatura))
	m.HandleFunc("POST /api/zip", conAcceso(apiZip))
	m.HandleFunc("POST /api/velocidad", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		if hayTransferencias() {
			io.Copy(io.Discard, r.Body)
			jsonErr(w, 409, "ocupado")
			return
		}
		ini := time.Now()
		n, _ := io.CopyBuffer(io.Discard, r.Body, make([]byte, 1<<20))
		jsonResp(w, map[string]any{"bytes": n, "ms": time.Since(ini).Milliseconds()})
	}))
	m.HandleFunc("GET /api/velocidad", conAcceso(func(w http.ResponseWriter, r *http.Request) {
		if hayTransferencias() {
			jsonErr(w, 409, "ocupado")
			return
		}
		const total = 64 << 20
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(total))
		w.Header().Set("Cache-Control", "no-store")
		buf := make([]byte, 1<<20)
		rand.Read(buf)
		for i := 0; i < total/len(buf); i++ {
			if _, err := w.Write(buf); err != nil {
				return
			}
		}
	}))
	m.HandleFunc("POST /api/texto", conAcceso(apiTexto))
	m.HandleFunc("POST /api/texto/borrar", conAcceso(apiBorrarTexto))

	// Solo desde el propio PC.
	m.HandleFunc("GET /qr.svg", soloPC(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte(qrSVG(urlEmparejar())))
	}))
	m.HandleFunc("POST /api/codigo-nuevo", soloPC(func(w http.ResponseWriter, r *http.Request) {
		emp.Lock()
		nuevoCodigo()
		emp.Unlock()
		jsonResp(w, map[string]bool{"ok": true})
	}))
	m.HandleFunc("POST /api/dispositivo", soloPC(apiDispositivo))
	m.HandleFunc("POST /api/ajustes", soloPC(apiAjustes))
	m.HandleFunc("POST /api/carpeta", soloPC(apiCarpeta))
	m.HandleFunc("POST /api/salir", soloPC(func(w http.ResponseWriter, r *http.Request) {
		jsonResp(w, map[string]bool{"ok": true})
		go func() { time.Sleep(300 * time.Millisecond); salir() }()
	}))

	return cabeceras(m)
}

func estatico(fsys fs.FS, nombre string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := fs.Stat(fsys, nombre); err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=604800")
		http.ServeFileFS(w, r, fsys, nombre)
	}
}

func cabeceras(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		// Con el cifrado activado, lo que llega sin cifrar desde la red se redirige.
		cfgMu.Lock()
		https := cfg.HTTPS
		cfgMu.Unlock()
		if https && r.TLS == nil && !esLocal(r) && r.Method == "GET" {
			http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusTemporaryRedirect)
			return
		}
		// Peticiones que cambian algo: solo desde nuestra propia página.
		if r.Method != "GET" && r.Method != "HEAD" {
			if o := r.Header.Get("Origin"); o != "" && !strings.HasSuffix(o, "://"+r.Host) {
				http.Error(w, "Origen no permitido", 403)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

func conAcceso(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		local, d := quien(r)
		if !local && d == nil {
			jsonErr(w, 401, "sin-acceso")
			return
		}
		h(w, r)
	}
}

func soloPC(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !esLocal(r) {
			jsonErr(w, 403, "solo-pc")
			return
		}
		h(w, r)
	}
}

func paginaPrincipal(w http.ResponseWriter, r *http.Request) {
	if v := r.URL.Query().Get("s"); v != "" { // llega desde la otra conexión del mismo dispositivo
		if tok := usarSalto(v); tok != "" {
			ponerCookie(w, tok, dispositivoGuardado(tok))
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if c := r.URL.Query().Get("c"); c != "" {
		if local, d := quien(r); local || d != nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if consumirCodigo(c) {
			alta(w, r)
			http.Redirect(w, r, "/", http.StatusSeeOther)
		} else {
			http.Redirect(w, r, "/?caducado=1", http.StatusSeeOther)
		}
		return
	}
	b, _ := web.ReadFile("web/index.html")
	b = bytes.ReplaceAll(b, []byte("{{v}}"), []byte(version)) // la versión en los enlaces evita archivos viejos en caché
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; manifest-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; font-src 'self'; connect-src 'self' "+strings.Join(salidas(), " ")+"; frame-ancestors 'none'")
	w.Write(b)
}

func apiEmparejar(w http.ResponseWriter, r *http.Request) {
	var d struct{ Codigo string }
	if leerJSON(r, &d) != nil || !consumirCodigo(d.Codigo) {
		jsonErr(w, 403, "codigo")
		return
	}
	nombre := alta(w, r)
	jsonResp(w, map[string]string{"nombre": nombre})
}

func apiEstado(w http.ResponseWriter, r *http.Request) {
	local, d := quien(r)
	textosMu.Lock()
	tx := append([]Texto{}, textos...)
	textosMu.Unlock()
	out := map[string]any{
		"version": version, "pc": nombrePC(), "local": local, "idioma": idiomaElegido(), "carpeta": filepath.Base(carpetaRecibidos()),
		"archivos": listarRecibidos(), "textos": tx, "fuentes": fuentes(),
		"descargas": listaDescargas(idQuien(r)), "ocupado": hayTransferencias(), "origen": origenElegido(),
	}
	if d != nil {
		out["yo"] = d.Nombre
		out["entregas"] = entregasPara(d.ID)
		out["salidas"] = salidas()
		out["vale"] = valeDe(r)
	}
	if local {
		codigo, caduca := codigoActual()
		cfgMu.Lock()
		out["ajustes"] = map[string]any{
			"recordar": !cfg.NoRecordar, "https": cfg.HTTPS, "recibidos": cfg.Recibidos,
			"compartidas": append([]string{}, cfg.Compartidas...), "unidades": !cfg.NoUnidades, "historial": !cfg.NoHistorial, "inicio": inicioActivado(), "so": soNombre(),
		}
		cfgMu.Unlock()
		out["codigo"] = codigo
		out["caduca"] = int(time.Until(caduca).Seconds())
		out["url"] = urlEmparejar()
		out["dispositivos"] = listaDispositivos()
		out["redes"] = redes()
		out["historialN"] = firmaHistorial()
		out["red"] = redActiva()
	}
	jsonResp(w, out)
}

func apiBorrar(w http.ResponseWriter, r *http.Request) {
	var d struct{ Nombres []string }
	if leerJSON(r, &d) != nil {
		jsonErr(w, 400, "json")
		return
	}
	for _, n := range d.Nombres {
		os.Remove(filepath.Join(carpetaRecibidos(), nombreSeguro(n)))
	}
	jsonResp(w, map[string]bool{"ok": true})
}

func apiCrearSubida(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Nombre string
		Tam    int64
		Trozo  int64
		Para   []string // solo desde el ordenador: a qué dispositivos se lo envía
	}
	if leerJSON(r, &d) != nil {
		jsonErr(w, 400, "json")
		return
	}
	if !esLocal(r) {
		d.Para = nil
	}
	s, err := crearSubida(d.Nombre, d.Tam, d.Trozo, nombreOrigen(r), d.Para...)
	if err != nil {
		jsonErr(w, codigoHTTP(err), motivoDe(err))
		return
	}
	jsonResp(w, map[string]any{"id": s.ID, "trozo": s.Trozo, "pendientes": s.pendientes()})
}

func apiEstadoSubida(w http.ResponseWriter, r *http.Request) {
	s := buscarSubida(r.PathValue("id"))
	if s == nil {
		jsonErr(w, 404, "no-existe")
		return
	}
	jsonResp(w, map[string]any{"trozo": s.Trozo, "pendientes": s.pendientes(), "nombre": s.terminada})
}

func apiTrozo(w http.ResponseWriter, r *http.Request) {
	s := buscarSubida(r.PathValue("id"))
	if s == nil {
		jsonErr(w, 404, "no-existe")
		return
	}
	i := int(atoi64(r.URL.Query().Get("i")))
	faltan, nombre, err := s.escribirTrozo(i, r.Body, r.URL.Query().Get("crc"))
	if err == errPerdida {
		jsonErr(w, 404, "no-existe")
		return
	}
	var disco errDisco
	if errors.As(err, &disco) {
		jsonErr(w, codigoHTTP(err), disco.motivo)
		return
	}
	if err != nil {
		jsonCodigo(w, 500, map[string]any{"error": err.Error()})
		return
	}
	jsonResp(w, map[string]any{"faltan": faltan, "fin": nombre != "", "nombre": nombre})
}

func apiCompartida(w http.ResponseWriter, r *http.Request) {
	id, rel := r.URL.Query().Get("f"), r.URL.Query().Get("ruta")
	f, ok := buscarFuente(id)
	if !ok {
		jsonErr(w, 404, "no-disponible")
		return
	}
	lista, err := listarFuente(id, rel)
	if err != nil {
		jsonErr(w, 404, "no-disponible")
		return
	}
	jsonResp(w, map[string]any{"fuente": f, "ruta": rel, "entradas": lista})
}

func apiMiniatura(w http.ResponseWriter, r *http.Request) {
	var ruta string
	if f := r.PathValue("f"); f == "_r" {
		ruta = filepath.Join(carpetaRecibidos(), nombreSeguro(r.PathValue("ruta")))
	} else {
		var err error
		if ruta, err = rutaFuente(f, r.PathValue("ruta")); err != nil {
			http.Error(w, "No encontrado", 404)
			return
		}
	}
	b, ok := miniatura(ruta)
	if !ok {
		http.Error(w, "Sin miniatura", 404)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(b)
}

func apiZip(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	nombres := r.Form["n"]
	if r.Form.Get("origen") == "compartida" {
		enviarZip(w, r, r.Form.Get("f"), r.Form.Get("ruta"), nombres)
	} else {
		yo := idQuien(r)
		enviarZip(w, r, "", carpetaRecibidos(), nombres, func(estado string) {
			if estado == "ok" {
				quitarEntregas(yo, nil, nombres)
			}
		})
	}
}

func apiTexto(w http.ResponseWriter, r *http.Request) {
	var d struct{ Texto string }
	if leerJSON(r, &d) != nil || strings.TrimSpace(d.Texto) == "" {
		jsonErr(w, 400, "texto")
		return
	}
	if len(d.Texto) > 200_000 {
		d.Texto = d.Texto[:200_000]
	}
	textosMu.Lock()
	textos = append([]Texto{{aleatorio(6), d.Texto, float64(time.Now().UnixMilli()) / 1000, nombreOrigen(r)}}, textos...)
	if len(textos) > 30 {
		textos = textos[:30]
	}
	textosMu.Unlock()
	jsonResp(w, map[string]bool{"ok": true})
}

func apiBorrarTexto(w http.ResponseWriter, r *http.Request) {
	var d struct{ ID string }
	leerJSON(r, &d)
	textosMu.Lock()
	nuevos := textos[:0]
	for _, x := range textos {
		if x.ID != d.ID {
			nuevos = append(nuevos, x)
		}
	}
	textos = nuevos
	textosMu.Unlock()
	jsonResp(w, map[string]bool{"ok": true})
}

func apiDispositivo(w http.ResponseWriter, r *http.Request) {
	var d struct{ ID, Nombre, Accion string }
	if leerJSON(r, &d) != nil {
		jsonErr(w, 400, "json")
		return
	}
	switch d.Accion {
	case "renombrar":
		if !renombrarDispositivo(d.ID, d.Nombre) {
			jsonErr(w, 400, "nombre")
			return
		}
	case "olvidar":
		olvidarDispositivo(d.ID)
		olvidarEntregas(d.ID)
	}
	jsonResp(w, map[string]bool{"ok": true})
}

func apiAjustes(w http.ResponseWriter, r *http.Request) {
	var d struct {
		Recordar  *bool
		HTTPS     *bool
		Inicio    *bool
		Idioma    *string
		Red       *string
		Unidades  *bool
		Historial *bool
	}
	if leerJSON(r, &d) != nil {
		jsonErr(w, 400, "json")
		return
	}
	if d.Inicio != nil {
		if err := fijarInicio(*d.Inicio); err != nil {
			jsonErr(w, 500, err.Error())
			return
		}
	}
	cfgMu.Lock()
	if d.Recordar != nil {
		cfg.NoRecordar = !*d.Recordar
	}
	if d.HTTPS != nil {
		cfg.HTTPS = *d.HTTPS
	}
	if d.Red != nil {
		cfg.Red = *d.Red
	}
	if d.Unidades != nil {
		cfg.NoUnidades = !*d.Unidades
	}
	if d.Historial != nil {
		cfg.NoHistorial = !*d.Historial
	}
	if d.Idioma != nil && (*d.Idioma == "es" || *d.Idioma == "en") {
		cfg.Idioma = *d.Idioma
	}
	guardarConfig()
	cfgMu.Unlock()
	if d.Idioma != nil {
		idiomaCambiado()
	}
	jsonResp(w, map[string]bool{"ok": true})
}

func apiCarpeta(w http.ResponseWriter, r *http.Request) {
	var d struct{ Cual, Accion, Ruta string }
	if leerJSON(r, &d) != nil || (d.Cual != "recibidos" && d.Cual != "compartida") {
		jsonErr(w, 400, "json")
		return
	}
	switch d.Accion {
	case "abrir":
		destino := carpetaRecibidos()
		if d.Cual == "compartida" {
			destino = d.Ruta
		}
		if destino != "" {
			abrir(destino)
		}
		jsonResp(w, map[string]bool{"ok": true})
		return
	case "quitar":
		cfgMu.Lock()
		nuevas := []string{}
		for _, c := range cfg.Compartidas {
			if c != d.Ruta {
				nuevas = append(nuevas, c)
			}
		}
		cfg.Compartidas = nuevas
		guardarConfig()
		cfgMu.Unlock()
		jsonResp(w, map[string]bool{"ok": true})
		return
	case "elegir":
		ruta, err := elegirCarpeta(t("Elige una carpeta para Portals", "Choose a folder for Portals"))
		if err != nil {
			jsonErr(w, 501, "sin-dialogo")
			return
		}
		if ruta == "" {
			jsonResp(w, map[string]bool{"cancelado": true})
			return
		}
		d.Ruta = ruta
	}
	ruta := strings.TrimSpace(d.Ruta)
	if ruta == "" || !filepath.IsAbs(ruta) {
		jsonErr(w, 400, "ruta")
		return
	}
	if v := filepath.VolumeName(ruta); v != "" && len(ruta) == len(v) {
		ruta += string(filepath.Separator) // "E:" -> "E:\"
	}
	ruta = filepath.Clean(ruta)
	if d.Cual == "recibidos" {
		if err := os.MkdirAll(ruta, 0o755); err != nil || !esEscribible(ruta) {
			jsonErr(w, 400, "ruta")
			return
		}
	} else if info, err := os.Stat(ruta); err != nil || !info.IsDir() {
		jsonErr(w, 400, "ruta")
		return
	}
	cfgMu.Lock()
	if d.Cual == "recibidos" {
		cfg.Recibidos = ruta
	} else {
		ya := false
		for _, c := range cfg.Compartidas {
			ya = ya || strings.EqualFold(c, ruta)
		}
		if !ya {
			cfg.Compartidas = append(cfg.Compartidas, ruta)
		}
	}
	guardarConfig()
	cfgMu.Unlock()
	jsonResp(w, map[string]any{"ok": true, "ruta": ruta})
}

// ------------------------------------------------------------------ HTTP y HTTPS en el mismo puerto

type conexionLeida struct {
	net.Conn
	r *bufio.Reader
}

func (c *conexionLeida) Read(p []byte) (int, error) { return c.r.Read(p) }

type muxListener struct {
	net.Listener
	ch chan net.Conn
}

func (m *muxListener) Accept() (net.Conn, error) {
	c, ok := <-m.ch
	if !ok {
		return nil, net.ErrClosed
	}
	return c, nil
}

var tlsConfig = &tls.Config{GetCertificate: certificado, MinVersion: tls.VersionTLS12}

// nuevoMuxListener mira el primer byte de cada conexión: si es el saludo de
// TLS la trata como HTTPS; si no, como HTTP normal.
func nuevoMuxListener(ln net.Listener) net.Listener {
	m := &muxListener{Listener: ln, ch: make(chan net.Conn)}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				close(m.ch)
				return
			}
			go func() {
				c.SetReadDeadline(time.Now().Add(15 * time.Second))
				br := bufio.NewReader(c)
				b, err := br.Peek(1)
				c.SetReadDeadline(time.Time{})
				if err != nil {
					c.Close()
					return
				}
				pc := &conexionLeida{c, br}
				if b[0] == 0x16 {
					m.ch <- tls.Server(pc, tlsConfig)
				} else {
					m.ch <- pc
				}
			}()
		}
	}()
	return m
}

var cert struct {
	sync.Mutex
	c  *tls.Certificate
	ip string
}

// certificado crea (y guarda) un certificado propio. Se rehace si cambia la IP.
// direccionesPropias: la IP elegida y las de todas las redes del ordenador.
func direccionesPropias() []string {
	out := []string{ipElegida()}
	for _, r := range redes() {
		if r.IP != out[0] {
			out = append(out, r.IP)
		}
	}
	sort.Strings(out[1:])
	return out
}

func ipsDe(l []string) []net.IP {
	out := []net.IP{}
	for _, s := range l {
		if ip := net.ParseIP(s); ip != nil {
			out = append(out, ip)
		}
	}
	return out
}

func certificado(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	cert.Lock()
	defer cert.Unlock()
	// Un solo certificado para todas las direcciones del ordenador (Wi‑Fi, cable…),
	// así cambiar de conexión no obliga a aceptar otro aviso del navegador.
	ips := direccionesPropias()
	ip := strings.Join(ips, ",")
	if cert.c != nil && cert.ip == ip {
		return cert.c, nil
	}
	rc, rk := filepath.Join(dirDatos, "portals-cert.pem"), filepath.Join(dirDatos, "portals-clave.pem")
	if c, err := tls.LoadX509KeyPair(rc, rk); err == nil {
		if x, err := x509.ParseCertificate(c.Certificate[0]); err == nil && x.NotAfter.After(time.Now()) {
			tiene := map[string]bool{}
			for _, i := range x.IPAddresses {
				tiene[i.String()] = true
			}
			todas := true
			for _, i := range ips {
				todas = todas && tiene[i]
			}
			if todas {
				cert.c, cert.ip = &c, ip
				return cert.c, nil
			}
		}
	}
	clave, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serie, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	host := nombrePC()
	tpl := &x509.Certificate{
		SerialNumber: serie,
		Subject:      pkix.Name{CommonName: "Portals " + host, Organization: []string{"Portals"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{host, host + ".local", "localhost"},
		IPAddresses:  ipsDe(append(ips, "127.0.0.1")),
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &clave.PublicKey, clave)
	if err != nil {
		return nil, err
	}
	kb, _ := x509.MarshalECPrivateKey(clave)
	os.WriteFile(rc, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	os.WriteFile(rk, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600)
	c := tls.Certificate{Certificate: [][]byte{der}, PrivateKey: clave}
	cert.c, cert.ip = &c, ip
	return cert.c, nil
}
