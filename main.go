// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

// Portals: pasa fotos, vídeos y archivos entre tus dispositivos por tu red.
// Sin nube y sin cuentas. Un solo ejecutable, sin dependencias.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const version = "4.9.0"

// silencio desactiva los avisos del sistema (en las pruebas automáticas).
var silencio bool

//go:embed web/*
var web embed.FS

type Dispositivo struct {
	ID       string            `json:"id"`
	Nombre   string            `json:"nombre"`
	Hash     string            `json:"hash"`
	Alta     time.Time         `json:"alta"`
	Visto    time.Time         `json:"visto"`
	Temporal bool              `json:"-"`
	Otros    []string          `json:"otros,omitempty"` // el mismo aparato emparejado por otra conexión
	UA       string            `json:"ua,omitempty"`
	ViaIP    string            `json:"-"` // dirección del ordenador por la que llegó la última vez
	desde    map[string]string // por cada dirección del ordenador, desde qué dirección llegó
}

type Config struct {
	Puerto       int           `json:"puerto"`
	Recibidos    string        `json:"recibidos,omitempty"`
	Compartida   string        `json:"compartida,omitempty"` // versiones anteriores (una sola carpeta)
	Compartidas  []string      `json:"compartidas,omitempty"`
	NoUnidades   bool          `json:"noUnidades,omitempty"`
	NoRecordar   bool          `json:"noRecordar,omitempty"`
	HTTPS        bool          `json:"https,omitempty"`
	Red          string        `json:"red,omitempty"`
	Idioma       string        `json:"idioma,omitempty"`
	NoHistorial  bool          `json:"noHistorial,omitempty"`
	Dispositivos []Dispositivo `json:"dispositivos"`
}

var (
	cfg        Config
	cfgMu      sync.Mutex
	temporales []Dispositivo
	dirApp     string // donde está el ejecutable
	dirDatos   string // configuración y certificados
	puerto     int
)

// ------------------------------------------------------------------ utilidades

func aleatorio(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func digitos(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		d, _ := rand.Int(rand.Reader, big.NewInt(10))
		s += d.String()
	}
	return s
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// ipSalida: la IP con la que este ordenador sale a la red (si no se ha elegido otra).
func ipSalida() string {
	c, err := net.Dial("udp", "10.255.255.255:1")
	if err != nil {
		return "127.0.0.1"
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

func nombrePC() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "PC"
	}
	return strings.TrimSuffix(h, ".local")
}

func esEscribible(dir string) bool {
	f, err := os.CreateTemp(dir, ".portals-prueba-*")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

func idioma() string {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if cfg.Idioma != "" {
		return cfg.Idioma
	}
	return idiomaSistema()
}

// idiomaElegido es el idioma que la persona eligió en Portals ("" si nunca eligió).
func idiomaElegido() string {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return cfg.Idioma
}

// t devuelve el texto en el idioma de la app (avisos y menú de bandeja).
func t(es, en string) string {
	if idioma() == "en" {
		return en
	}
	return es
}

// ------------------------------------------------------------------ configuración

func rutaConfig() string { return filepath.Join(dirDatos, "portals-config.json") }

func cargarConfig() {
	if b, err := os.ReadFile(rutaConfig()); err == nil {
		json.Unmarshal(b, &cfg)
	}
	if cfg.Puerto == 0 {
		cfg.Puerto = 8765
	}
	if cfg.Recibidos == "" {
		cfg.Recibidos = carpetaRecibidosPorDefecto()
	}
	if cfg.Dispositivos == nil {
		cfg.Dispositivos = []Dispositivo{}
	}
	if cfg.Compartida != "" { // de una carpeta compartida a varias
		cfg.Compartidas = append(cfg.Compartidas, cfg.Compartida)
		cfg.Compartida = ""
	}
}

// guardarConfig debe llamarse con cfgMu tomado.
func guardarConfig() {
	b, _ := json.MarshalIndent(cfg, "", "  ")
	tmp := rutaConfig() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		os.Rename(tmp, rutaConfig())
	}
}

func carpetaRecibidos() string {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return cfg.Recibidos
}

func prepararRutas() {
	exe, err := os.Executable()
	if err == nil {
		if r, err := filepath.EvalSymlinks(exe); err == nil {
			exe = r
		}
		dirApp = filepath.Dir(exe)
	} else {
		dirApp, _ = os.Getwd()
	}
	// Portable (junto al ejecutable) salvo en Mac o si no se puede escribir ahí.
	if runtime.GOOS != "darwin" && esEscribible(dirApp) {
		dirDatos = dirApp
		return
	}
	base, err := os.UserConfigDir()
	if err != nil {
		base = os.TempDir()
	}
	dirDatos = filepath.Join(base, "Portals")
	os.MkdirAll(dirDatos, 0o700)
}

func carpetaRecibidosPorDefecto() string {
	if dirDatos == dirApp {
		return filepath.Join(dirApp, "Portals - Recibidos")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Downloads", "Portals")
}

// ------------------------------------------------------------------ arranque

func yaFunciona(p int) bool {
	c := http.Client{Timeout: time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", p))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
	return string(b) == "portals"
}

func urlLocal() string { return fmt.Sprintf("http://127.0.0.1:%d/", puerto) }

func main() {
	segundoPlano := flag.Bool("segundo-plano", false, "no abrir el navegador al arrancar")
	flag.Parse()

	prepararRutas()
	cargarConfig()
	if err := os.MkdirAll(carpetaRecibidos(), 0o755); err != nil {
		fallar(t("No puedo crear la carpeta ", "Can't create the folder ") + carpetaRecibidos())
	}

	if yaFunciona(cfg.Puerto) {
		if !*segundoPlano {
			abrir(fmt.Sprintf("http://127.0.0.1:%d/", cfg.Puerto))
		}
		return
	}

	var ln net.Listener
	var err error
	for p := cfg.Puerto; p < cfg.Puerto+20; p++ {
		if ln, err = net.Listen("tcp", fmt.Sprintf(":%d", p)); err == nil {
			puerto = p
			break
		}
	}
	if ln == nil {
		fallar(t("No encontré un puerto libre.", "No free port found."))
	}

	limpiarSubidasViejas()
	go mantenimiento()

	srv := &http.Server{
		Handler:           rutas(),
		ReadHeaderTimeout: 30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		if err := srv.Serve(nuevoMuxListener(ln)); err != nil && err != http.ErrServerClosed {
			fallar(err.Error())
		}
	}()

	fmt.Printf("\n  Portals %s\n  Carpeta: %s\n  En este equipo: %s\n  Para cerrar: Ctrl+C o el botón Salir de la página.\n\n",
		version, carpetaRecibidos(), urlLocal())

	if !*segundoPlano {
		go func() {
			time.Sleep(400 * time.Millisecond)
			abrir(urlLocal())
		}()
	}
	iniciarInterfaz() // bandeja en Windows; en otros sistemas, espera
}

func salir() {
	cfgMu.Lock()
	guardarConfig()
	cfgMu.Unlock()
	cerrarInterfaz()
	os.Exit(0)
}

// mantenimiento: guarda "visto por última vez" y limpia subidas abandonadas.
func mantenimiento() {
	for range time.Tick(10 * time.Minute) {
		cfgMu.Lock()
		guardarConfig()
		cfgMu.Unlock()
		limpiarSubidasViejas()
	}
}
