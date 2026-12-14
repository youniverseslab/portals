// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Sin emparejar no se ve nada; el propio ordenador sí entra.
func TestAccesoSinEmparejar(t *testing.T) {
	h := preparar(t)
	for _, u := range []string{"/api/estado", "/d/x.jpg", "/api/descargas", "/api/compartida?f=x"} {
		if w := hacer(h, pet{url: u, desde: ipMovil}); w.Code != http.StatusUnauthorized {
			t.Errorf("%s sin emparejar: %d", u, w.Code)
		}
	}
	if w := hacer(h, pet{url: "/api/estado"}); w.Code != 200 {
		t.Errorf("el ordenador no entra: %d", w.Code)
	}
}

// El código del QR sirve una sola vez.
func TestCodigoUnSoloUso(t *testing.T) {
	h := preparar(t)
	cod, _ := codigoActual()
	if c := cookieDe(hacer(h, pet{url: "/?c=" + cod, desde: ipMovil})); c == "" {
		t.Fatal("el código no emparejó")
	}
	w := hacer(h, pet{url: "/?c=" + cod, desde: "192.168.4.77"})
	if cookieDe(w) != "" || !strings.Contains(w.Header().Get("Location"), "caducado") {
		t.Fatal("el mismo código emparejó dos veces")
	}
	// Con el código escrito a mano también es de un solo uso.
	cod, _ = codigoActual()
	if w := hacer(h, pet{metodo: "POST", url: "/api/emparejar", cuerpo: `{"codigo":"` + cod + `"}`, desde: ipMovil}); w.Code != 200 {
		t.Fatalf("código a mano: %d", w.Code)
	}
	if w := hacer(h, pet{metodo: "POST", url: "/api/emparejar", cuerpo: `{"codigo":"` + cod + `"}`, desde: ipMovil}); w.Code == 200 {
		t.Fatal("código a mano usado dos veces")
	}
}

// Demasiados intentos fallidos bloquean un rato.
func TestFuerzaBruta(t *testing.T) {
	h := preparar(t)
	for i := 0; i < 8; i++ {
		hacer(h, pet{metodo: "POST", url: "/api/emparejar", cuerpo: `{"codigo":"000000"}`, desde: ipMovil})
	}
	cod, _ := codigoActual()
	if w := hacer(h, pet{metodo: "POST", url: "/api/emparejar", cuerpo: `{"codigo":"` + cod + `"}`, desde: ipMovil}); w.Code == 200 {
		t.Fatal("no se bloqueó tras muchos intentos")
	}
}

// Ajustes, carpetas y el QR solo desde el ordenador.
func TestSoloOrdenador(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	for _, p := range []pet{
		{metodo: "POST", url: "/api/ajustes", cuerpo: `{"https":true}`},
		{metodo: "POST", url: "/api/carpeta", cuerpo: `{"cual":"recibidos","accion":"abrir"}`},
		{metodo: "POST", url: "/api/salir"},
		{url: "/qr.svg"},
		{metodo: "POST", url: "/api/codigo-nuevo"},
	} {
		p.desde, p.cookie = ipMovil, c
		if w := hacer(h, p); w.Code != http.StatusForbidden {
			t.Errorf("%s %s desde el móvil: %d", p.metodo, p.url, w.Code)
		}
	}
}

// Peticiones que cambian algo desde otra página web: rechazadas.
func TestOrigenAjeno(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	w := hacer(h, pet{metodo: "POST", url: "/api/borrar", cuerpo: `{"nombres":["x"]}`, desde: ipMovil, cookie: c, origen: "http://malo.example"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("origen ajeno: %d", w.Code)
	}
}

// No se puede salir de la carpeta de recibidos ni de las compartidas.
func TestEscapesDeRuta(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	secreto := filepath.Join(dirDatos, "secreto.txt")
	os.WriteFile(secreto, []byte("no"), 0o600)
	comp := filepath.Join(dirDatos, "Compartida")
	mkdir(t, comp)
	os.WriteFile(filepath.Join(comp, "ok.txt"), []byte("sí"), 0o644)
	conAtajo := os.Symlink(secreto, filepath.Join(comp, "atajo.txt")) == nil // en Windows puede no haber permiso
	cfgMu.Lock()
	cfg.Compartidas = []string{comp}
	cfg.NoUnidades = true
	cfgMu.Unlock()
	f := fuentes()[0].ID
	rutas := []string{"/d/..%2Fsecreto.txt", "/d/%2E%2E%2Fsecreto.txt", "/c/" + f + "/../secreto.txt", "/c/" + f + "/..%2Fsecreto.txt", "/d/..%5Csecreto.txt", "/c/" + f + "/..%5Csecreto.txt"}
	if conAtajo {
		rutas = append(rutas, "/c/"+f+"/atajo.txt")
	}
	for _, u := range rutas {
		w := hacer(h, pet{url: u, desde: ipMovil, cookie: c})
		if strings.Contains(w.Body.String(), "no") && w.Code == 200 {
			t.Errorf("%s dejó salir: %d %q", u, w.Code, w.Body)
		}
	}
	if w := hacer(h, pet{url: "/c/" + f + "/ok.txt", desde: ipMovil, cookie: c}); w.Code != 200 || w.Body.String() != "sí" {
		t.Errorf("archivo compartido normal: %d", w.Code)
	}
}

// Lo que podría ejecutar código en el navegador se descarga, no se abre.
func TestHTMLSiempreSeDescarga(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	os.WriteFile(filepath.Join(carpetaRecibidos(), "pagina.html"), []byte("<script>alert(1)</script>"), 0o644)
	w := hacer(h, pet{url: "/v/pagina.html", desde: ipMovil, cookie: c})
	if !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || strings.Contains(w.Header().Get("Content-Type"), "html") {
		t.Fatalf("html servido como página: %v", w.Header())
	}
}

func TestZip(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	os.WriteFile(filepath.Join(carpetaRecibidos(), "a.txt"), []byte("aaa"), 0o644)
	os.WriteFile(filepath.Join(carpetaRecibidos(), "b.jpg"), aleatorios(5000), 0o644)
	w := hacer(h, pet{metodo: "POST", url: "/api/zip", cuerpo: "origen=recibidos&n=a.txt&n=b.jpg&n=..%2Fnada", tipo: "application/x-www-form-urlencoded", desde: ipMovil, cookie: c})
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	nombres := []string{}
	for _, f := range z.File {
		nombres = append(nombres, f.Name)
		r, _ := f.Open()
		io.Copy(io.Discard, r)
	}
	if strings.Join(nombres, ",") != "a.txt,b.jpg" {
		t.Fatalf("contenido del zip: %v", nombres)
	}
}

// Una descarga se ve, se puede pausar, reanudar y cancelar.
func TestDescargaPausaYCancela(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	os.WriteFile(filepath.Join(carpetaRecibidos(), "grande.bin"), aleatorios(48<<20), 0o644) // grande: que no acabe antes de pausarla

	// Un servidor de verdad y un cliente que lee despacio.
	srv := httptest.NewServer(h)
	defer srv.Close()
	// Las peticiones llegan desde 127.0.0.1 (el "ordenador"): la descarga queda a nombre de "pc".
	resp, err := http.Get(srv.URL + "/d/grande.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	// Un lector lento en segundo plano, como el navegador.
	go func() {
		buf := make([]byte, 32<<10)
		for {
			if _, err := resp.Body.Read(buf); err != nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	var d descargaVista
	esperar(t, func() bool { d = primera(listaDescargas("pc")); return d.ID != "" && d.Enviado > 0 })
	if !controlarDescarga("pc", d.ID, "pausar") {
		t.Fatal("no se pudo pausar")
	}
	esperar(t, func() bool { return primera(listaDescargas("pc")).Estado == "pausa" })
	antes := primera(listaDescargas("pc")).Enviado
	time.Sleep(300 * time.Millisecond)
	if primera(listaDescargas("pc")).Enviado != antes {
		t.Fatal("siguió enviando en pausa")
	}
	controlarDescarga("pc", d.ID, "seguir")
	esperar(t, func() bool { return primera(listaDescargas("pc")).Enviado > antes })
	controlarDescarga("pc", d.ID, "cancelar")
	esperar(t, func() bool { return primera(listaDescargas("pc")).Estado == "cancelada" })
	// Otro dispositivo no puede tocar descargas ajenas.
	if controlarDescarga("otro", d.ID, "cancelar") {
		t.Fatal("un dispositivo controló una descarga ajena")
	}
	_ = c
}

func primera(l []descargaVista) descargaVista {
	if len(l) == 0 {
		return descargaVista{}
	}
	return l[0]
}

func esperar(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("tiempo de espera agotado")
}

// No se puede medir la velocidad con algo enviándose.
func TestVelocidadOcupado(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	if w := hacer(h, pet{metodo: "POST", url: "/api/velocidad", cuerpo: "x", desde: ipMovil, cookie: c}); w.Code != 200 {
		t.Fatalf("sin nada en curso: %d", w.Code)
	}
	s, _ := crearSubida("a.bin", 10, 256<<10, "x")
	_ = s
	if w := hacer(h, pet{metodo: "POST", url: "/api/velocidad", cuerpo: "x", desde: ipMovil, cookie: c}); w.Code != http.StatusConflict {
		t.Fatalf("con un envío en curso: %d", w.Code)
	}
}

// El vale para cambiar de conexión: mismo dispositivo, un solo uso.
func TestValeDeSalto(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	vale := valeDe(pet{desde: ipMovil, cookie: c}.req())
	w := hacer(h, pet{url: "/?s=" + vale, desde: ipMovil, a: ipCable})
	nueva := cookieDe(w)
	if nueva == "" {
		t.Fatal("el vale no dio acceso")
	}
	if w := hacer(h, pet{url: "/api/estado", desde: ipMovil, a: ipCable, cookie: nueva}); w.Code != 200 {
		t.Fatalf("con la llave del vale: %d", w.Code)
	}
	if cookieDe(hacer(h, pet{url: "/?s=" + vale, desde: "192.168.4.99", a: ipCable})) != "" {
		t.Fatal("el vale sirvió dos veces")
	}
	if n := len(cfg.Dispositivos); n != 1 {
		t.Fatalf("el salto creó dispositivos: %d", n)
	}
}

// El mismo móvil por Wi‑Fi y luego por cable es un solo dispositivo;
// otro móvil igual por la misma red, no.
func TestMismoAparatoPorOtraConexion(t *testing.T) {
	h := preparar(t)
	c1 := emparejar(t, h, ipWifi)
	hacer(h, pet{url: "/api/estado", desde: ipMovil, a: ipWifi, cookie: c1})
	c2 := emparejarDesde(t, h, "10.76.10.200", ipCable)
	_, d1 := quien(pet{desde: ipMovil, a: ipWifi, cookie: c1}.req())
	_, d2 := quien(pet{desde: "10.76.10.200", a: ipCable, cookie: c2}.req())
	if d1 == nil || d2 == nil || d1.ID != d2.ID || len(cfg.Dispositivos) != 1 {
		t.Fatalf("no se unieron: %d dispositivos", len(cfg.Dispositivos))
	}
	emparejarDesde(t, h, "192.168.4.77", ipWifi) // mismo navegador, otra dirección en la misma red: otro aparato
	if len(cfg.Dispositivos) != 2 {
		t.Fatalf("unió un aparato distinto: %d", len(cfg.Dispositivos))
	}
	// Olvidar quita todas sus llaves.
	olvidarDispositivo(d1.ID)
	if _, d := quien(pet{desde: "10.76.10.200", a: ipCable, cookie: c2}.req()); d != nil {
		t.Fatal("tras olvidarlo, su otra llave sigue valiendo")
	}
}

// La página: versión en los enlaces y todos sus archivos existen.
func TestPagina(t *testing.T) {
	h := preparar(t)
	w := hacer(h, pet{url: "/"})
	html := w.Body.String()
	if strings.Contains(html, "{{v}}") || !strings.Contains(html, "?v="+version) {
		t.Fatal("la versión no se puso en los enlaces")
	}
	if csp := w.Header().Get("Content-Security-Policy"); strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Fatal("la página permite scripts en línea")
	}
	for _, trozo := range strings.Split(html, `src="`)[1:] {
		u := strings.SplitN(trozo, `"`, 2)[0]
		if !strings.HasPrefix(u, "/") {
			continue
		}
		if w := hacer(h, pet{url: u}); w.Code != 200 {
			t.Errorf("%s: %d", u, w.Code)
		}
	}
	if w := hacer(h, pet{url: "/estilos.css?v=" + version}); w.Code != 200 {
		t.Error("estilos.css no se sirve")
	}
	if w := hacer(h, pet{url: "/js/..%2Fmain.go"}); w.Code == 200 {
		t.Error("se puede leer fuera de /js")
	}
}
