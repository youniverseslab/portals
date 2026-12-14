// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"errors"
	"io/fs"
	"runtime"
	"syscall"
)

// Motivos de error que la página sabe explicar.
const (
	errSinEspacio = "sin-espacio"
	errSinCarpeta = "sin-carpeta"
	errSinPermiso = "sin-permiso"
	errEscritura  = "escritura"
)

// errDisco es un error al guardar en el ordenador, con su motivo.
type errDisco struct {
	motivo string
	err    error
}

func (e errDisco) Error() string { return e.motivo + ": " + e.err.Error() }
func (e errDisco) Unwrap() error { return e.err }

// motivoDisco traduce un error del sistema a un motivo comprensible.
func motivoDisco(err error) string {
	var en syscall.Errno
	switch {
	case errors.Is(err, syscall.ENOSPC):
		return errSinEspacio
	case runtime.GOOS == "windows" && errors.As(err, &en) && (en == 112 || en == 39): // disco lleno
		return errSinEspacio
	case errors.Is(err, fs.ErrNotExist):
		return errSinCarpeta
	case errors.Is(err, fs.ErrPermission):
		return errSinPermiso
	}
	return errEscritura
}

func errorDeDisco(err error) error {
	m := motivoDisco(err)
	if m == errSinEspacio {
		notificar(t("No queda espacio en el ordenador", "The computer is out of space"), carpetaRecibidos())
	}
	return errDisco{m, err}
}

// codigoHTTP: 507 si falta espacio, 500 en el resto.
func codigoHTTP(err error) int {
	var d errDisco
	if errors.As(err, &d) && d.motivo == errSinEspacio {
		return 507
	}
	return 500
}

func motivoDe(err error) string {
	var d errDisco
	if errors.As(err, &d) {
		return d.motivo
	}
	return errEscritura
}
