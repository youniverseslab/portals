// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"net/http"
	"sync"
	"time"
)

// ------------------------------------------------------------------ cambio de conexión
//
// Si el ordenador prefiere otra conexión (p. ej. el cable USB) y el móvil sigue
// en la dirección del Wi‑Fi, la página salta sola a la nueva dirección. Como
// las cookies van por dirección, se pasa la del dispositivo con un vale de un
// solo uso que caduca en un minuto.

var saltos = struct {
	sync.Mutex
	m map[string]salto
}{m: map[string]salto{}}

type salto struct {
	cookie string
	caduca time.Time
}

func crearSalto(r *http.Request) string {
	c, err := r.Cookie(cookieNombre)
	if err != nil {
		return ""
	}
	v := aleatorio(18)
	saltos.Lock()
	for k, s := range saltos.m {
		if time.Now().After(s.caduca) {
			delete(saltos.m, k)
		}
	}
	saltos.m[v] = salto{c.Value, time.Now().Add(time.Minute)}
	saltos.Unlock()
	return v
}

// valeDe da al dispositivo un vale guardado de antemano, para poder saltar a
// otra conexión aunque la actual ya no funcione (p. ej. si se apaga el Wi‑Fi).
func valeDe(r *http.Request) string {
	c, err := r.Cookie(cookieNombre)
	if err != nil {
		return ""
	}
	saltos.Lock()
	defer saltos.Unlock()
	for k, s := range saltos.m {
		if s.cookie == c.Value && time.Until(s.caduca) > 5*time.Minute {
			return k
		}
	}
	v := aleatorio(18)
	saltos.m[v] = salto{c.Value, time.Now().Add(15 * time.Minute)}
	return v
}

func usarSalto(v string) string {
	saltos.Lock()
	defer saltos.Unlock()
	s, ok := saltos.m[v]
	delete(saltos.m, v)
	if !ok || time.Now().After(s.caduca) {
		return ""
	}
	return s.cookie
}
