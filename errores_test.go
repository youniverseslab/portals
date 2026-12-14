// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestMotivoDisco(t *testing.T) {
	casos := map[error]string{
		&fs.PathError{Op: "write", Err: syscall.ENOSPC}:  errSinEspacio,
		&fs.PathError{Op: "open", Err: fs.ErrNotExist}:   errSinCarpeta,
		&fs.PathError{Op: "open", Err: fs.ErrPermission}: errSinPermiso,
		&fs.PathError{Op: "write", Err: syscall.EIO}:     errEscritura,
	}
	for err, quiero := range casos {
		if got := motivoDisco(err); got != quiero {
			t.Errorf("motivoDisco(%v) = %q, quería %q", err, got, quiero)
		}
	}
	if codigoHTTP(errDisco{errSinEspacio, syscall.ENOSPC}) != 507 {
		t.Error("sin espacio debería ser 507")
	}
}

// Si la carpeta de recibidos no se puede usar, el móvil recibe el motivo.
func TestCarpetaRecibidosImposible(t *testing.T) {
	h := preparar(t)
	c := emparejar(t, h, ipWifi)
	archivo := filepath.Join(dirDatos, "soy-un-archivo")
	os.WriteFile(archivo, nil, 0o644)
	cfgMu.Lock()
	cfg.Recibidos = filepath.Join(archivo, "Recibidos") // dentro de un archivo: imposible
	cfgMu.Unlock()
	w := hacer(h, pet{metodo: "POST", url: "/api/subida", cuerpo: `{"nombre":"a.jpg","tam":10,"trozo":262144}`, desde: ipMovil, cookie: c})
	if w.Code == http.StatusOK || !strings.Contains(w.Body.String(), errSinCarpeta) {
		t.Fatalf("esperaba %q: %d %s", errSinCarpeta, w.Code, w.Body)
	}
}

// Si la carpeta de recibidos desaparece (disco desenchufado y vuelto a
// enchufar, o borrada), se vuelve a crear.
func TestCarpetaRecibidosSeRecrea(t *testing.T) {
	preparar(t)
	os.RemoveAll(carpetaRecibidos())
	if _, err := crearSubida("a.bin", 5, 256<<10, "x"); err != nil {
		t.Fatalf("no recreó la carpeta: %v", err)
	}
}
