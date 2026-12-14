// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"hash/crc32"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func aleatorios(n int) []byte {
	b := make([]byte, n)
	rand.Read(b)
	return b
}

func huella(b []byte) string { return strconv.FormatUint(uint64(crc32.ChecksumIEEE(b)), 16) }

// Un archivo enviado en trozos desordenados (y uno repetido) llega idéntico.
func TestSubidaDesordenada(t *testing.T) {
	preparar(t)
	datos := aleatorios(5*300<<10 + 1234)
	const trozo = 300 << 10
	s, err := crearSubida("vídeo de prueba.mp4", int64(len(datos)), trozo, "Android")
	if err != nil {
		t.Fatal(err)
	}
	n := (len(datos) + trozo - 1) / trozo
	orden := []int{3, 0, 5, 1, 1, 4, 2}
	var final string
	for _, i := range orden {
		fin := min((i+1)*trozo, len(datos))
		parte := datos[i*trozo : fin]
		_, nombre, err := s.escribirTrozo(i, bytes.NewReader(parte), huella(parte))
		if err != nil {
			t.Fatalf("trozo %d: %v", i, err)
		}
		if nombre != "" {
			final = nombre
		}
	}
	if final != "vídeo de prueba.mp4" {
		t.Fatalf("nombre final %q (trozos: %d)", final, n)
	}
	got, _ := os.ReadFile(filepath.Join(carpetaRecibidos(), final))
	if !bytes.Equal(got, datos) {
		t.Fatal("el archivo recibido no es idéntico")
	}
	if p, _ := filepath.Glob(filepath.Join(carpetaRecibidos(), ".portals-*")); len(p) != 0 {
		t.Fatalf("quedan archivos temporales: %v", p)
	}
}

// Un trozo que llega dañado se rechaza y sigue pendiente.
func TestTrozoDanado(t *testing.T) {
	preparar(t)
	datos := aleatorios(1000)
	s, _ := crearSubida("a.bin", 1000, 256<<10, "x")
	malo := append([]byte{}, datos...)
	malo[10] ^= 0xff
	if _, _, err := s.escribirTrozo(0, bytes.NewReader(malo), huella(datos)); err != errHuella {
		t.Fatalf("esperaba errHuella, llegó %v", err)
	}
	if p := s.pendientes(); len(p) != 1 {
		t.Fatalf("el trozo dañado no sigue pendiente: %v", p)
	}
	if _, nombre, err := s.escribirTrozo(0, bytes.NewReader(datos), huella(datos)); err != nil || nombre != "a.bin" {
		t.Fatalf("reenvío: %q %v", nombre, err)
	}
}

// Un trozo cortado (conexión perdida a mitad) no cuenta como recibido.
func TestTrozoIncompleto(t *testing.T) {
	preparar(t)
	s, _ := crearSubida("a.bin", 1000, 256<<10, "x")
	if _, _, err := s.escribirTrozo(0, bytes.NewReader(aleatorios(400)), ""); err == nil {
		t.Fatal("aceptó un trozo incompleto")
	}
	if len(s.pendientes()) != 1 {
		t.Fatal("el trozo incompleto cuenta como recibido")
	}
}

func TestArchivoVacio(t *testing.T) {
	preparar(t)
	s, _ := crearSubida("vacío.txt", 0, 8<<20, "x")
	if _, nombre, err := s.escribirTrozo(0, bytes.NewReader(nil), huella(nil)); err != nil || nombre != "vacío.txt" {
		t.Fatalf("%q %v", nombre, err)
	}
}

// Si ya existe un archivo con el mismo nombre, el nuevo no lo pisa.
func TestNombreRepetido(t *testing.T) {
	preparar(t)
	os.WriteFile(filepath.Join(carpetaRecibidos(), "foto.jpg"), []byte("viejo"), 0o644)
	s, _ := crearSubida("foto.jpg", 3, 8<<20, "x")
	_, nombre, _ := s.escribirTrozo(0, strings.NewReader("new"), "")
	if nombre == "foto.jpg" || !strings.HasPrefix(nombre, "foto") {
		t.Fatalf("nombre %q", nombre)
	}
	if b, _ := os.ReadFile(filepath.Join(carpetaRecibidos(), "foto.jpg")); string(b) != "viejo" {
		t.Fatal("se pisó el archivo existente")
	}
}

// Cancelar borra lo recibido; los trozos que lleguen después se rechazan.
func TestCancelarSubida(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	w := hacer(h, pet{metodo: "POST", url: "/api/subida", cuerpo: `{"nombre":"grande.mov","tam":1000000,"trozo":262144}`, desde: ipMovil, cookie: c})
	if w.Code != 200 {
		t.Fatalf("crear: %d %s", w.Code, w.Body)
	}
	id := between(w.Body.String(), `"id":"`, `"`)
	parte := aleatorios(262144)
	if w := hacer(h, pet{metodo: "PUT", url: "/api/subida/" + id + "?i=0&crc=" + huella(parte), cuerpo: string(parte), desde: ipMovil, cookie: c}); w.Code != 200 {
		t.Fatalf("trozo: %d", w.Code)
	}
	if w := hacer(h, pet{metodo: "DELETE", url: "/api/subida/" + id, desde: ipMovil, cookie: c}); w.Code != 200 {
		t.Fatalf("cancelar: %d", w.Code)
	}
	if p, _ := filepath.Glob(filepath.Join(carpetaRecibidos(), "*")); len(p) != 0 {
		t.Fatalf("quedan archivos tras cancelar: %v", p)
	}
	if w := hacer(h, pet{metodo: "PUT", url: "/api/subida/" + id + "?i=1", cuerpo: string(parte), desde: ipMovil, cookie: c}); w.Code != http.StatusNotFound {
		t.Fatalf("trozo tras cancelar: %d", w.Code)
	}
}

func TestNombreSeguro(t *testing.T) {
	casos := map[string]string{
		"../../etc/passwd":                "passwd",
		`C:\Windows\x.exe`:                "x.exe",
		"con":                             "_con",
		"normal (1).jpg":                  "normal (1).jpg",
		"":                                "archivo",
		"   ":                             "archivo",
		"a<b>c:d|e?f*g.txt":               "a_b_c_d_e_f_g.txt",
		"punto.":                          "punto",
		"nul.txt":                         "_nul.txt",
		strings.Repeat("x", 300) + ".jpg": "",
		strings.Repeat("ñ", 150) + ".jpg": "",
	}
	for in, quiero := range casos {
		got := nombreSeguro(in)
		if strings.ContainsAny(got, `/\`) || got == "" || got == "." || got == ".." {
			t.Errorf("nombreSeguro(%q) = %q: no es seguro", in, got)
		}
		if quiero != "" && got != quiero {
			t.Errorf("nombreSeguro(%q) = %q, quería %q", in, got, quiero)
		}
		if !utf8.ValidString(got) {
			t.Errorf("nombreSeguro(%q…): UTF‑8 roto", in[:10])
		}
		if len(got) > 255 {
			t.Errorf("nombreSeguro: demasiado largo (%d)", len(got))
		}
	}
}

func between(s, a, b string) string {
	i := strings.Index(s, a)
	if i < 0 {
		return ""
	}
	s = s[i+len(a):]
	if j := strings.Index(s, b); j >= 0 {
		return s[:j]
	}
	return s
}

var _ = fmt.Sprint
