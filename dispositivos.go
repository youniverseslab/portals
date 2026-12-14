// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Emparejamiento: escanear el QR (o escribir el código de 6 cifras) es el
// único paso. Cada aparato recibe su propia llave y queda recordado; el código
// caduca a los 5 minutos y cambia cada vez que se usa.

import (
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const cookieNombre = "portals"

var emp struct {
	sync.Mutex
	codigo  string
	caduca  time.Time
	fallos  int
	bloqueo time.Time
}

func nuevoCodigo() {
	emp.codigo = digitos(6)
	emp.caduca = time.Now().Add(5 * time.Minute)
}

func codigoActual() (string, time.Time) {
	emp.Lock()
	defer emp.Unlock()
	if emp.codigo == "" || time.Now().After(emp.caduca) {
		nuevoCodigo()
	}
	return emp.codigo, emp.caduca
}

// consumirCodigo comprueba el código y, si vale, lo gasta.
func consumirCodigo(c string) bool {
	emp.Lock()
	defer emp.Unlock()
	now := time.Now()
	if now.Before(emp.bloqueo) {
		return false
	}
	c = strings.ReplaceAll(strings.TrimSpace(c), " ", "")
	if emp.codigo != "" && now.Before(emp.caduca) && subtle.ConstantTimeCompare([]byte(c), []byte(emp.codigo)) == 1 {
		nuevoCodigo()
		emp.fallos = 0
		return true
	}
	emp.fallos++
	if emp.fallos >= 8 { // demasiados intentos: código nuevo y pausa
		nuevoCodigo()
		emp.fallos = 0
		emp.bloqueo = now.Add(30 * time.Second)
	}
	return false
}

func urlEmparejar() string {
	c, _ := codigoActual()
	return origenElegido() + "/?c=" + c
}

// ponerCookie deja en el navegador la llave del dispositivo. Si se recuerdan
// los dispositivos, dura años; si no, hasta cerrar el navegador.
func ponerCookie(w http.ResponseWriter, token string, recordar bool) {
	c := &http.Cookie{Name: cookieNombre, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if recordar {
		c.MaxAge = 10 * 365 * 24 * 3600
	}
	http.SetCookie(w, c)
}

func nombreDeUA(ua string) string {
	switch {
	case strings.Contains(ua, "iPhone"):
		return "iPhone"
	case strings.Contains(ua, "iPad"):
		return "iPad"
	case strings.Contains(ua, "Android") && strings.Contains(ua, "Mobile"):
		return "Android"
	case strings.Contains(ua, "Android"):
		return "Tablet Android"
	case strings.Contains(ua, "Windows"):
		return "PC Windows"
	case strings.Contains(ua, "Macintosh"):
		return "Mac"
	case strings.Contains(ua, "CrOS"):
		return "Chromebook"
	case strings.Contains(ua, "Linux"):
		return "Linux"
	}
	return t("Dispositivo", "Device")
}

// alta crea el dispositivo y deja la cookie puesta. Devuelve su nombre.
func alta(w http.ResponseWriter, r *http.Request) string {
	token := aleatorio(24)
	base := nombreDeUA(r.UserAgent())
	cfgMu.Lock()
	// ¿Es el mismo aparato, que se acaba de emparejar por otra conexión (p. ej.
	// el cable USB después del Wi‑Fi)? Entonces se une al que ya existe.
	if d := mismoAparato(r); d != nil {
		d.Otros = append(d.Otros, hashToken(token))
		d.Visto = time.Now()
		d.ViaIP = ipDeLlegada(r)
		d.anotar(r)
		nombre, recordar := d.Nombre, !d.Temporal
		if recordar {
			guardarConfig()
		}
		cfgMu.Unlock()
		ponerCookie(w, token, recordar)
		return nombre
	}
	nombre := base
	for n := 2; nombreUsado(nombre); n++ {
		nombre = fmt.Sprintf("%s %d", base, n)
	}
	d := Dispositivo{ID: aleatorio(6), Nombre: nombre, Hash: hashToken(token), Alta: time.Now(), Visto: time.Now(), UA: r.UserAgent(), ViaIP: ipDeLlegada(r)}
	d.anotar(r)
	recordar := !cfg.NoRecordar
	if recordar {
		cfg.Dispositivos = append(cfg.Dispositivos, d)
		guardarConfig()
	} else {
		d.Temporal = true
		temporales = append(temporales, d)
	}
	cfgMu.Unlock()

	ponerCookie(w, token, recordar)
	notificar(t("Nuevo dispositivo conectado", "New device connected"), nombre)
	return nombre
}

// nombreUsado necesita cfgMu tomado.
func nombreUsado(n string) bool {
	for _, d := range cfg.Dispositivos {
		if d.Nombre == n {
			return true
		}
	}
	for _, d := range temporales {
		if d.Nombre == n {
			return true
		}
	}
	return false
}

func esLocal(r *http.Request) bool {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// quien identifica la petición: el propio PC o un dispositivo emparejado.
func quien(r *http.Request) (local bool, d *Dispositivo) {
	if esLocal(r) {
		return true, nil
	}
	c, err := r.Cookie(cookieNombre)
	if err != nil || c.Value == "" {
		return false, nil
	}
	h := hashToken(c.Value)
	cfgMu.Lock()
	defer cfgMu.Unlock()
	via := ipDeLlegada(r)
	for _, lista := range [][]Dispositivo{cfg.Dispositivos, temporales} {
		for i := range lista {
			if esSuyo(&lista[i], h) {
				lista[i].Visto = time.Now()
				lista[i].ViaIP = via
				lista[i].anotar(r)
				cp := lista[i]
				return false, &cp
			}
		}
	}
	return false, nil
}

func nombreOrigen(r *http.Request) string {
	local, d := quien(r)
	if local || d == nil {
		return nombrePC()
	}
	return d.Nombre
}

type dispVista struct {
	ID       string    `json:"id"`
	Nombre   string    `json:"nombre"`
	Visto    time.Time `json:"visto"`
	Temporal bool      `json:"temporal"`
	Via      string    `json:"via"`
}

func listaDispositivos() []dispVista {
	rs := redes()
	cfgMu.Lock()
	defer cfgMu.Unlock()
	out := []dispVista{}
	for _, d := range append(append([]Dispositivo{}, cfg.Dispositivos...), temporales...) {
		out = append(out, dispVista{d.ID, d.Nombre, d.Visto, d.Temporal, viaDe(d.ViaIP, rs)})
	}
	return out
}

func renombrarDispositivo(id, nombre string) bool {
	nombre = strings.TrimSpace(nombre)
	if nombre == "" || len(nombre) > 60 {
		return false
	}
	cfgMu.Lock()
	defer cfgMu.Unlock()
	for i := range cfg.Dispositivos {
		if cfg.Dispositivos[i].ID == id {
			cfg.Dispositivos[i].Nombre = nombre
			guardarConfig()
			return true
		}
	}
	for i := range temporales {
		if temporales[i].ID == id {
			temporales[i].Nombre = nombre
			return true
		}
	}
	return false
}

func olvidarDispositivo(id string) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	nuevos := cfg.Dispositivos[:0]
	for _, d := range cfg.Dispositivos {
		if d.ID != id {
			nuevos = append(nuevos, d)
		}
	}
	cfg.Dispositivos = nuevos
	tmp := temporales[:0]
	for _, d := range temporales {
		if d.ID != id {
			tmp = append(tmp, d)
		}
	}
	temporales = tmp
	guardarConfig()
}

// dispositivoGuardado: el token es de un dispositivo recordado (no temporal).
func dispositivoGuardado(token string) bool {
	h := hashToken(token)
	cfgMu.Lock()
	defer cfgMu.Unlock()
	for _, d := range cfg.Dispositivos {
		if subtle.ConstantTimeCompare([]byte(d.Hash), []byte(h)) == 1 {
			return true
		}
	}
	return false
}

func esSuyo(d *Dispositivo, h string) bool {
	if subtle.ConstantTimeCompare([]byte(d.Hash), []byte(h)) == 1 {
		return true
	}
	for _, o := range d.Otros {
		if subtle.ConstantTimeCompare([]byte(o), []byte(h)) == 1 {
			return true
		}
	}
	return false
}

// ipDeLlegada: la dirección del ordenador a la que ha llegado la petición.
func ipDeLlegada(r *http.Request) string {
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		if h, _, err := net.SplitHostPort(a.String()); err == nil {
			return h
		}
	}
	return ""
}

// mismoAparato (con cfgMu tomado): un dispositivo con el mismo navegador que
// se ha usado hace muy poco por otra conexión del ordenador.
func mismoAparato(r *http.Request) *Dispositivo {
	ua, via := r.UserAgent(), ipDeLlegada(r)
	if ua == "" {
		return nil
	}
	var mejor *Dispositivo
	for _, lista := range [][]Dispositivo{cfg.Dispositivos, temporales} {
		for i := range lista {
			d := &lista[i]
			// Si por esta misma red ya llegó desde otra dirección, es otro aparato.
			otraDireccion := d.desde[via] != "" && d.desde[via] != ipRemota(r)
			if d.UA == ua && d.ViaIP != "" && d.ViaIP != via && time.Since(d.Visto) < 3*time.Minute && !otraDireccion {
				if mejor != nil { // dos candidatos: mejor no adivinar
					return nil
				}
				mejor = d
			}
		}
	}
	return mejor
}

// viaDe: "wifi", "cable" u "otra" según la red del ordenador con esa dirección.
func viaDe(ip string, rs []Red) string {
	for _, r := range rs {
		if r.IP == ip {
			return r.Tipo
		}
	}
	return ""
}

// anotar recuerda desde qué dirección llega el aparato por cada red del ordenador.
func (d *Dispositivo) anotar(r *http.Request) {
	if d.desde == nil {
		d.desde = map[string]string{}
	}
	d.desde[ipDeLlegada(r)] = ipRemota(r)
}

func ipRemota(r *http.Request) string {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return h
}
