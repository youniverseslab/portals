// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func TestTipoDeRed(t *testing.T) {
	casos := map[string]string{
		"Wi-Fi": "wifi", "WLAN": "wifi", "wlan0": "wifi", "Conexión de red inalámbrica": "wifi",
		"Ethernet": "cable", "Ethernet 3": "cable", "eth0": "cable", "usb0": "cable", "rndis0": "cable", "enp3s0": "cable",
		"Conexión de área local* 10": "otra", "Local Area Connection* 2": "otra",
		"docker0": "otra", "lo": "otra",
	}
	if runtime.GOOS == "darwin" {
		casos["en0"] = "wifi"
	}
	for n, quiero := range casos {
		if got := tipoDeRed(n); got != quiero {
			t.Errorf("tipoDeRed(%q) = %q, quería %q", n, got, quiero)
		}
	}
}

// El QR tiene el tamaño correcto y sus tres cuadros de las esquinas.
func TestQR(t *testing.T) {
	for _, texto := range []string{"http://10.76.10.126:8765/?c=123456", "https://192.168.100.200:65535/?c=999999"} {
		m := qrMatriz(texto)
		n := len(m)
		if n < 21 || (n-17)%4 != 0 {
			t.Fatalf("tamaño de QR imposible: %d", n)
		}
		for _, esq := range [][2]int{{0, 0}, {0, n - 7}, {n - 7, 0}} {
			for i := 0; i < 7; i++ {
				for j := 0; j < 7; j++ {
					borde := i == 0 || i == 6 || j == 0 || j == 6
					centro := i >= 2 && i <= 4 && j >= 2 && j <= 4
					if m[esq[0]+i][esq[1]+j] != (borde || centro) {
						t.Fatalf("cuadro de esquina mal en %v", esq)
					}
				}
			}
		}
	}
}

// Cada texto que usa la página existe en español y en inglés.
func TestTextos(t *testing.T) {
	b, _ := web.ReadFile("web/js/textos.js")
	src := string(b)
	i, j := strings.Index(src, "es: {"), strings.Index(src, "en: {")
	if i < 0 || j < 0 {
		t.Fatal("no encuentro los bloques es/en")
	}
	clave := regexp.MustCompile(`(?m)(?:^\s*|[{,]\s*)(\w+):\s*(?:['\x60({]|\w+\s*=>)`)
	leer := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, x := range clave.FindAllStringSubmatch(s, -1) {
			if x[1] != "es" && x[1] != "en" {
				m[x[1]] = true
			}
		}
		return m
	}
	es, en := leer(src[i:j]), leer(src[j:])
	var faltan []string
	for k := range es {
		if !en[k] {
			faltan = append(faltan, "en:"+k)
		}
	}
	for k := range en {
		if !es[k] {
			faltan = append(faltan, "es:"+k)
		}
	}
	// Textos usados en el código y en la página.
	usados := regexp.MustCompile(`\bT\('(\w+)'|data-t(?:-title|-aria)?="(\w+)"|TXT\[lang\]\.(\w+)`)
	archivos, _ := web.ReadDir("web/js")
	fuentes := []string{"web/index.html"}
	for _, a := range archivos {
		fuentes = append(fuentes, "web/js/"+a.Name())
	}
	for _, f := range fuentes {
		b, _ := web.ReadFile(f)
		for _, x := range usados.FindAllStringSubmatch(string(b), -1) {
			k := x[1] + x[2] + x[3]
			if !es[k] {
				faltan = append(faltan, f+" usa "+k)
			}
		}
	}
	sort.Strings(faltan)
	if len(faltan) > 0 {
		t.Fatalf("textos que faltan:\n%s", strings.Join(faltan, "\n"))
	}
}
