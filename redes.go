// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Redes del ordenador: Wi‑Fi, cable de red y la red que crea el móvil por USB
// ("anclaje de USB"). Se elige por cuál conectan los dispositivos.

import (
	"fmt"
	"net"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

type Red struct {
	Nombre string `json:"nombre"`
	IP     string `json:"ip"`
	Tipo   string `json:"tipo"` // wifi | cable | otra
}

var redesVirtuales = []string{"vethernet", "virtualbox", "vmware", "hyper-v", "docker", "wsl", "vbox", "utun", "awdl",
	"llw", "bridge", "tailscale", "zerotier", "loopback", "teredo", "isatap", "bluetooth", "vpn", "tap-", "tun", "anpi", "gif", "stf"}

func tipoDeRed(nombre string) string {
	n := strings.ToLower(nombre)
	if strings.Contains(n, "*") { // adaptadores virtuales de Windows (zona con cobertura, Wi‑Fi Direct)
		return "otra"
	}
	switch {
	case strings.Contains(n, "wi-fi"), strings.Contains(n, "wifi"), strings.Contains(n, "wlan"), strings.Contains(n, "wireless"),
		strings.Contains(n, "inalámbrica"), strings.HasPrefix(n, "wl"), runtime.GOOS == "darwin" && n == "en0":
		return "wifi"
	case strings.Contains(n, "ethernet"), strings.HasPrefix(n, "eth"), strings.HasPrefix(n, "en"), strings.HasPrefix(n, "usb"),
		strings.Contains(n, "rndis"), strings.Contains(n, "conexión de área local"), strings.Contains(n, "local area connection"):
		return "cable"
	}
	return "otra"
}

// redes devuelve las redes reales activas del ordenador, con su IP.
func redes() []Red {
	out := []Red{}
	ifs, err := net.Interfaces()
	if err != nil {
		return out
	}
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		bajo := strings.ToLower(i.Name)
		virtual := false
		for _, v := range redesVirtuales {
			if strings.Contains(bajo, v) {
				virtual = true
				break
			}
		}
		if virtual {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipn.IP.To4()
			if ip == nil || ip.IsLinkLocalUnicast() || ip.IsLoopback() {
				continue
			}
			out = append(out, Red{Nombre: i.Name, IP: ip.String(), Tipo: tipoDeRed(i.Name)})
			break
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Tipo == "wifi" && out[b].Tipo != "wifi" })
	return out
}

// ipElegida es la IP de la red elegida para conectar; si no hay ninguna
// elegida (o ya no existe), la de la conexión principal.
func ipElegida() string {
	cfgMu.Lock()
	elegida := cfg.Red
	cfgMu.Unlock()
	if elegida != "" {
		for _, r := range redes() {
			if r.Nombre == elegida {
				return r.IP
			}
		}
	}
	return ipSalida()
}

// redActiva devuelve el nombre de la red por la que se está conectando ahora.
func redActiva() string {
	ip := ipElegida()
	for _, r := range redes() {
		if r.IP == ip {
			return r.Nombre
		}
	}
	return ""
}

// origenElegido es la dirección (esquema, IP y puerto) por la que el ordenador
// prefiere que se conecten los dispositivos.
func origenElegido() string { return origenDe(ipElegida()) }

func origenDe(ip string) string {
	esq := "http"
	cfgMu.Lock()
	if cfg.HTTPS {
		esq = "https"
	}
	cfgMu.Unlock()
	return fmt.Sprintf("%s://%s", esq, net.JoinHostPort(ip, strconv.Itoa(puerto)))
}

// salidas: todas las direcciones por las que se puede llegar a este ordenador,
// la elegida primero.
func salidas() []string {
	out := []string{origenElegido()}
	for _, r := range redes() {
		if o := origenDe(r.IP); o != out[0] {
			out = append(out, o)
		}
	}
	return out
}
