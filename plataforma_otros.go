// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build !windows

package main

// Mac y Linux: avisos del sistema, arranque al iniciar sesión y selector de carpetas.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

func abrir(destino string) {
	if runtime.GOOS == "darwin" {
		exec.Command("open", destino).Start()
	} else {
		exec.Command("xdg-open", destino).Start()
	}
}

func idiomaSistema() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l := os.Getenv(v); l != "" {
			if strings.HasPrefix(l, "es") {
				return "es"
			}
			return "en"
		}
	}
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			s := strings.TrimLeft(strings.TrimSpace(string(out)), "( \n\"")
			if strings.HasPrefix(s, "es") {
				return "es"
			}
		}
	}
	return "en"
}

func soNombre() string { return runtime.GOOS }

func fallar(msg string) {
	fmt.Fprintln(os.Stderr, "\n  ✗ "+msg)
	if runtime.GOOS == "darwin" {
		exec.Command("osascript", "-e", `display alert "Portals" message `+comillasAS(msg)).Run()
	}
	os.Exit(1)
}

func comillasAS(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func notificar(titulo, texto string) {
	if silencio {
		return
	}
	switch runtime.GOOS {
	case "darwin":
		exec.Command("osascript", "-e", "display notification "+comillasAS(texto)+" with title \"Portals\" subtitle "+comillasAS(titulo)).Start()
	default:
		exec.Command("notify-send", "-a", "Portals", titulo, texto).Start()
	}
}

func iniciarInterfaz() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	salir()
}

func cerrarInterfaz() {}
func idiomaCambiado() {}

// ------------------------------------------------------------------ arranque al iniciar sesión

func rutaInicio() string {
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Library", "LaunchAgents", "com.youniverses.portals.plist")
	}
	return filepath.Join(home, ".config", "autostart", "portals.desktop")
}

func inicioActivado() bool {
	_, err := os.Stat(rutaInicio())
	return err == nil
}

func fijarInicio(activar bool) error {
	ruta := rutaInicio()
	if !activar {
		os.Remove(ruta)
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if strings.Contains(exe, "/AppTranslocation/") {
		return errors.New(t("Mueve Portals a la carpeta Aplicaciones y ábrelo desde ahí.", "Move Portals to the Applications folder and open it from there."))
	}
	os.MkdirAll(filepath.Dir(ruta), 0o755)
	var contenido string
	if runtime.GOOS == "darwin" {
		contenido = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>Label</key><string>com.youniverses.portals</string>
<key>ProgramArguments</key><array><string>` + xmlEsc(exe) + `</string><string>--segundo-plano</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
`
	} else {
		contenido = "[Desktop Entry]\nType=Application\nName=Portals\nExec=\"" + exe + "\" --segundo-plano\nX-GNOME-Autostart-enabled=true\n"
	}
	return os.WriteFile(ruta, []byte(contenido), 0o644)
}

func xmlEsc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// ------------------------------------------------------------------ selector de carpetas

func elegirCarpeta(titulo string) (string, error) {
	var c *exec.Cmd
	if runtime.GOOS == "darwin" {
		c = exec.Command("osascript", "-e", `POSIX path of (choose folder with prompt `+comillasAS(titulo)+`)`)
	} else if p, err := exec.LookPath("zenity"); err == nil {
		c = exec.Command(p, "--file-selection", "--directory", "--title="+titulo)
	} else if p, err := exec.LookPath("kdialog"); err == nil {
		c = exec.Command(p, "--getexistingdirectory", ".", "--title", titulo)
	} else {
		return "", errors.New("sin selector")
	}
	out, err := c.Output()
	if err != nil {
		if _, ok := err.(*exec.ExitError); ok {
			return "", nil // cancelado
		}
		return "", err
	}
	return strings.TrimRight(strings.TrimSpace(string(out)), "/"), nil
}

// ------------------------------------------------------------------ unidades extraíbles

// unidadesExtraibles: en Mac, lo montado en /Volumes (salvo el disco del sistema);
// en Linux, lo montado en /media y /run/media.
func unidadesExtraibles() []Unidad {
	out := []Unidad{}
	var bases []string
	if runtime.GOOS == "darwin" {
		bases = []string{"/Volumes"}
	} else {
		u := os.Getenv("USER")
		bases = []string{"/media/" + u, "/run/media/" + u, "/media"}
	}
	vistas := map[string]bool{}
	for _, b := range bases {
		entradas, err := os.ReadDir(b)
		if err != nil {
			continue
		}
		for _, e := range entradas {
			ruta := filepath.Join(b, e.Name())
			if strings.HasPrefix(e.Name(), ".") || vistas[ruta] {
				continue
			}
			if dst, err := filepath.EvalSymlinks(ruta); err != nil || dst == "/" { // el disco del sistema en Mac
				continue
			}
			if info, err := os.Stat(ruta); err != nil || !info.IsDir() {
				continue
			}
			if runtime.GOOS != "darwin" && b == "/media" && e.Name() == os.Getenv("USER") {
				continue
			}
			vistas[ruta] = true
			out = append(out, Unidad{Ruta: ruta, Etiqueta: e.Name(), Extraible: true})
		}
	}
	return out
}
