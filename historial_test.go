// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// subirDesde sube un archivo pequeño en un solo trozo.
func subirDesde(t *testing.T, h http.Handler, p pet, nombre, contenido string, para []string) {
	t.Helper()
	cuerpo, _ := json.Marshal(map[string]any{"nombre": nombre, "tam": len(contenido), "trozo": 262144, "para": para})
	p.metodo, p.url, p.cuerpo = "POST", "/api/subida", string(cuerpo)
	w := hacer(h, p)
	if w.Code != 200 {
		t.Fatalf("crear subida: %d %s", w.Code, w.Body)
	}
	id := between(w.Body.String(), `"id":"`, `"`)
	p.metodo, p.url, p.cuerpo = "PUT", "/api/subida/"+id+"?i=0", contenido
	p.tipo = "application/octet-stream"
	if w := hacer(h, p); w.Code != 200 {
		t.Fatalf("trozo: %d %s", w.Code, w.Body)
	}
}

func estadoDe(t *testing.T, h http.Handler, p pet) map[string]any {
	t.Helper()
	p.url = "/api/estado"
	var out map[string]any
	json.Unmarshal(hacer(h, p).Body.Bytes(), &out)
	return out
}

func idDe(t *testing.T, cookie string) string {
	_, d := quien(pet{desde: ipMovil, cookie: cookie}.req())
	if d == nil {
		t.Fatal("dispositivo desconocido")
	}
	return d.ID
}

// El ordenador envía un archivo a un móvil: le aparece, lo guarda y desaparece.
func TestEnviarAlMovil(t *testing.T) {
	h := preparar(t)
	c1 := emparejarDesde(t, h, ipMovil, ipWifi)
	c2 := emparejarDesde(t, h, "192.168.4.77", ipWifi)
	movil := pet{desde: ipMovil, cookie: c1}
	otro := pet{desde: "192.168.4.77", cookie: c2}

	subirDesde(t, h, pet{}, "foto.jpg", "contenido de la foto", []string{idDe(t, c1)})

	ent, _ := estadoDe(t, h, movil)["entregas"].([]any)
	if len(ent) != 1 || !strings.Contains(toJSON(ent), "foto.jpg") {
		t.Fatalf("el móvil no ve la entrega: %s", toJSON(ent))
	}
	if ent, _ := estadoDe(t, h, otro)["entregas"].([]any); len(ent) != 0 {
		t.Fatal("otro dispositivo ve una entrega que no es suya")
	}
	// Lo descarga: deja de estar pendiente.
	movil.url = "/d/foto.jpg"
	if w := hacer(h, movil); w.Code != 200 || w.Body.String() != "contenido de la foto" {
		t.Fatalf("descarga: %d", w.Code)
	}
	if ent, _ := estadoDe(t, h, movil)["entregas"].([]any); len(ent) != 0 {
		t.Fatal("sigue pendiente tras guardarlo")
	}
	// Historial: enviado y descargado.
	tipos := []string{}
	for _, r := range listaHistorial(10) {
		tipos = append(tipos, r.Tipo+":"+r.Dispositivo)
	}
	if strings.Join(tipos, ",") != "descargado:Android,enviado:Android" {
		t.Fatalf("historial: %v", tipos)
	}
}

// Descartar una entrega; un móvil no puede enviar a otros dispositivos.
func TestDescartarYPermisos(t *testing.T) {
	h := preparar(t)
	c1 := emparejar(t, h, ipWifi)
	movil := pet{desde: ipMovil, cookie: c1}
	subirDesde(t, h, pet{}, "a.txt", "a", []string{idDe(t, c1)})
	ent := estadoDe(t, h, movil)["entregas"].([]any)
	id := ent[0].(map[string]any)["id"].(string)
	movil.metodo, movil.url, movil.cuerpo = "POST", "/api/entregas", `{"ids":["`+id+`"]}`
	hacer(h, movil)
	movil.metodo, movil.cuerpo = "", ""
	if ent, _ := estadoDe(t, h, movil)["entregas"].([]any); len(ent) != 0 {
		t.Fatal("no se descartó")
	}
	// Un móvil que intenta "enviar a" otro: se ignora y queda como recibido normal.
	subirDesde(t, h, pet{desde: ipMovil, cookie: c1}, "b.txt", "b", []string{idDe(t, c1)})
	if ent, _ := estadoDe(t, h, movil)["entregas"].([]any); len(ent) != 0 {
		t.Fatal("un móvil pudo crear entregas")
	}
	if r := listaHistorial(1); len(r) != 1 || r[0].Tipo != "recibido" {
		t.Fatalf("historial: %+v", r)
	}
	// El historial solo lo ve y lo borra el ordenador.
	for _, m := range []string{"GET", "DELETE"} {
		if w := hacer(h, pet{metodo: m, url: "/api/historial", desde: ipMovil, cookie: c1}); w.Code != http.StatusForbidden {
			t.Errorf("%s historial desde el móvil: %d", m, w.Code)
		}
	}
}

// Con el historial apagado no se anota nada; y se guarda en disco.
func TestHistorialApagadoYGuardado(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	subirDesde(t, h, pet{desde: ipMovil, cookie: c}, "uno.txt", "1", nil)
	esperarHistorial()
	if _, err := os.Stat(filepath.Join(dirDatos, "portals-historial.json")); err != nil {
		t.Fatal("el historial no se guardó en disco")
	}
	hist.Lock()
	hist.cargado, hist.Registros = false, nil // como al volver a abrir Portals
	hist.Unlock()
	if len(listaHistorial(10)) != 1 {
		t.Fatal("el historial no se cargó del disco")
	}
	hacer(h, pet{metodo: "POST", url: "/api/ajustes", cuerpo: `{"historial":false}`})
	subirDesde(t, h, pet{desde: ipMovil, cookie: c}, "dos.txt", "2", nil)
	if len(listaHistorial(10)) != 1 {
		t.Fatal("anotó con el historial apagado")
	}
	hacer(h, pet{metodo: "DELETE", url: "/api/historial"})
	if len(listaHistorial(10)) != 0 {
		t.Fatal("no se borró")
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

// "Recibir aquí": lo que envía el móvil llega directamente a la carpeta compartida.
func TestRecibirEnCompartida(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	comp := filepath.Join(dirDatos, "Fotos")
	mkdir(t, comp)
	hacer(h, pet{metodo: "POST", url: "/api/carpeta", cuerpo: `{"cual":"compartida","accion":"fijar","ruta":` + toJSON(comp) + `}`})
	if w := hacer(h, pet{metodo: "POST", url: "/api/carpeta", cuerpo: `{"cual":"recibidos","accion":"fijar","ruta":` + toJSON(comp) + `}`}); w.Code != 200 {
		t.Fatalf("fijar recibidos: %d %s", w.Code, w.Body)
	}
	subirDesde(t, h, pet{desde: ipMovil, cookie: c}, "playa.jpg", "foto", nil)
	if b, err := os.ReadFile(filepath.Join(comp, "playa.jpg")); err != nil || string(b) != "foto" {
		t.Fatal("no llegó a la carpeta compartida")
	}
	if e := estadoDe(t, h, pet{desde: ipMovil, cookie: c}); e["carpeta"] != "Fotos" {
		t.Fatalf("el móvil no sabe dónde se guarda: %v", e["carpeta"])
	}
}
