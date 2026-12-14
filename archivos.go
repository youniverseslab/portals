// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var invalidos = regexp.MustCompile(`[\x00-\x1f<>:"|?*/\\]`)

func nombreSeguro(n string) string {
	n = strings.ReplaceAll(n, "\\", "/")
	if i := strings.LastIndex(n, "/"); i >= 0 {
		n = n[i+1:]
	}
	n = invalidos.ReplaceAllString(n, "_")
	n = strings.TrimSpace(strings.Trim(strings.TrimSpace(n), "."))
	if n == "" {
		return "archivo"
	}
	if len(n) > 200 {
		ext := filepath.Ext(n)
		if len(ext) > 20 {
			ext = ""
		}
		base := n[:200-len(ext)]
		for !utf8.ValidString(base) { // no partir una letra (tildes, emojis) por la mitad
			base = base[:len(base)-1]
		}
		n = base + ext
	}
	// Windows no deja crear archivos con estos nombres, tengan la extensión que tengan.
	base := strings.ToUpper(strings.TrimSuffix(n, filepath.Ext(n)))
	if reservados[base] {
		n = "_" + n
	}
	return n
}

var reservados = map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true}

var nombreMu sync.Mutex

func nombreLibre(dir, n string) string {
	ext := filepath.Ext(n)
	base := strings.TrimSuffix(n, ext)
	cand := n
	for i := 1; ; i++ {
		if _, err := os.Lstat(filepath.Join(dir, cand)); os.IsNotExist(err) {
			return cand
		}
		cand = fmt.Sprintf("%s (%d)%s", base, i, ext)
	}
}

type Archivo struct {
	Nombre string  `json:"nombre"`
	Tam    int64   `json:"tam"`
	T      float64 `json:"t"`
}

func listarRecibidos() []Archivo {
	out := []Archivo{}
	entradas, _ := os.ReadDir(carpetaRecibidos())
	for _, e := range entradas {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") || strings.HasSuffix(n, ".parte") {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		out = append(out, Archivo{n, info.Size(), float64(info.ModTime().UnixMilli()) / 1000})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T > out[j].T })
	return out
}

var tiposExtra = map[string]string{
	".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
	".3gp": "video/3gpp", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".gif": "image/gif", ".webp": "image/webp", ".heic": "image/heic", ".heif": "image/heif",
	".avif": "image/avif", ".pdf": "application/pdf", ".mp3": "audio/mpeg", ".m4a": "audio/mp4",
	".txt": "text/plain; charset=utf-8", ".svg": "image/svg+xml",
}

func tipoDe(n string) string {
	ext := strings.ToLower(filepath.Ext(n))
	if t, ok := tiposExtra[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return "application/octet-stream"
}

func disposicion(adjunto bool, nombre string) string {
	d := "inline"
	if adjunto {
		d = "attachment"
	}
	return d + "; filename*=UTF-8''" + strings.ReplaceAll(url.QueryEscape(nombre), "+", "%20")
}

// servirArchivo envía un archivo con soporte de rangos (vídeos, descargas que se reanudan).
func servirArchivo(w http.ResponseWriter, r *http.Request, ruta string, adjunto bool, alAcabar ...func(estado string)) {
	f, err := os.Open(ruta)
	if err != nil {
		http.Error(w, "No encontrado", 404)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "No encontrado", 404)
		return
	}
	nombre := filepath.Base(ruta)
	tipo := tipoDe(nombre)
	// Por seguridad, lo que podría ejecutar código en el navegador se descarga siempre.
	if strings.HasPrefix(tipo, "text/html") || strings.HasPrefix(tipo, "image/svg") || strings.Contains(tipo, "xml") || strings.Contains(tipo, "javascript") {
		adjunto = true
		tipo = "application/octet-stream"
	}
	w.Header().Set("Content-Type", tipo)
	w.Header().Set("Content-Disposition", disposicion(adjunto, nombre))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !adjunto || r.Method != "GET" {
		http.ServeContent(w, r, nombre, info.ModTime(), f)
		return
	}
	tam := info.Size()
	if r.Header.Get("Range") != "" {
		tam = 0 // reanudación: solo se envía una parte
	}
	e, terminar := seguirDescarga(w, r, nombre, tam, alAcabar...)
	defer terminar()
	http.ServeContent(e, r, nombre, info.ModTime(), f)
}

// ------------------------------------------------------------------ subidas reanudables

type subida struct {
	mu        sync.Mutex
	ID        string
	Nombre    string
	Tam       int64
	Trozo     int64
	Ruta      string
	Origen    string
	Toque     time.Time
	recibidos []bool
	faltan    int
	terminada string
	Para      []string  // dispositivos a los que el ordenador envía este archivo
	Creada    time.Time // para el historial
	archivo   *os.File  // abierto durante todo el envío (evita que el antivirus lo revise con cada trozo)
}

var (
	subidas   = map[string]*subida{}
	subidasMu sync.Mutex
)

// crearSubida prepara un archivo del tamaño final. Los trozos pueden llegar en
// cualquier orden y varios a la vez: cada uno se escribe en su sitio.
func crearSubida(nombre string, tam, trozo int64, origen string, para ...string) (*subida, error) {
	if tam < 0 {
		return nil, errors.New("tamaño no válido")
	}
	if trozo < 256<<10 || trozo > 64<<20 {
		trozo = 8 << 20
	}
	n := int((tam + trozo - 1) / trozo)
	if n == 0 {
		n = 1 // un archivo vacío también se "envía" con un trozo vacío
	}
	id := strings.NewReplacer("-", "x", "_", "y").Replace(aleatorio(12))
	s := &subida{ID: id, Nombre: nombreSeguro(nombre), Tam: tam, Trozo: trozo, Origen: origen, Toque: time.Now(), Para: para, Creada: time.Now(),
		Ruta: filepath.Join(carpetaRecibidos(), ".portals-"+id+".parte"), recibidos: make([]bool, n), faltan: n}
	// La carpeta puede haber desaparecido (p. ej. un disco que se desenchufó).
	if err := os.MkdirAll(carpetaRecibidos(), 0o755); err != nil {
		return nil, errDisco{errSinCarpeta, err}
	}
	f, err := os.Create(s.Ruta)
	if err != nil {
		return nil, errorDeDisco(err)
	}
	if err = f.Truncate(tam); err != nil { // reserva el espacio: si no cabe, se sabe ya
		f.Close()
		os.Remove(s.Ruta)
		return nil, errorDeDisco(err)
	}
	s.archivo = f
	subidasMu.Lock()
	subidas[id] = s
	subidasMu.Unlock()
	return s, nil
}

// cancelarSubida borra lo recibido de un envío que se ha cancelado en el móvil.
func cancelarSubida(id string) {
	subidasMu.Lock()
	s := subidas[id]
	delete(subidas, id)
	subidasMu.Unlock()
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.terminada == "" {
		s.terminada = "-"
		s.archivo.Close()
		os.Remove(s.Ruta)
	}
}

func buscarSubida(id string) *subida {
	subidasMu.Lock()
	defer subidasMu.Unlock()
	return subidas[id]
}

// pendientes devuelve los trozos que aún no han llegado.
func (s *subida) pendientes() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []int{}
	for i, ok := range s.recibidos {
		if !ok {
			out = append(out, i)
		}
	}
	return out
}

// escribirTrozo guarda el trozo i. Devuelve cuántos faltan y, si era el último,
// el nombre definitivo del archivo.
func (s *subida) escribirTrozo(i int, cuerpo io.Reader, huella string) (int, string, error) {
	s.mu.Lock()
	if s.terminada != "" {
		s.mu.Unlock()
		return 0, s.terminada, nil
	}
	if i < 0 || i >= len(s.recibidos) {
		s.mu.Unlock()
		return s.faltan, "", errors.New("trozo no válido")
	}
	s.Toque = time.Now()
	s.mu.Unlock()

	inicio := int64(i) * s.Trozo
	esperado := s.Tam - inicio
	if esperado > s.Trozo {
		esperado = s.Trozo
	}
	if esperado < 0 {
		esperado = 0
	}
	h := crc32.NewIEEE()
	dst := &escritorVigilado{w: io.NewOffsetWriter(s.archivo, inicio)}
	n, err := io.CopyBuffer(dst, io.TeeReader(io.LimitReader(cuerpo, esperado), h), make([]byte, 4<<20))
	if dst.err != nil { // falló el disco, no la red
		return 0, "", errorDeDisco(dst.err)
	}
	if err != nil || n != esperado {
		return 0, "", errors.New("trozo incompleto")
	}
	// El móvil manda la huella (CRC32) de cada trozo: si no coincide, el trozo
	// no se da por recibido y se vuelve a enviar.
	if huella != "" && huella != strconv.FormatUint(uint64(h.Sum32()), 16) {
		return 0, "", errHuella
	}

	s.mu.Lock()
	if !s.recibidos[i] {
		s.recibidos[i] = true
		s.faltan--
	}
	faltan := s.faltan
	if faltan > 0 || s.terminada != "" {
		t := s.terminada
		s.mu.Unlock()
		return faltan, t, nil
	}
	// Era el último: se cierra y se le pone su nombre definitivo.
	s.archivo.Close()
	dir := carpetaRecibidos()
	nombreMu.Lock()
	final := nombreLibre(dir, s.Nombre)
	err = os.Rename(s.Ruta, filepath.Join(dir, final))
	nombreMu.Unlock()
	if err != nil {
		s.mu.Unlock()
		return 0, "", err
	}
	s.terminada = final
	s.mu.Unlock()
	time.AfterFunc(time.Minute, func() { // se olvida un poco después, por si llega un reintento
		subidasMu.Lock()
		delete(subidas, s.ID)
		subidasMu.Unlock()
	})
	if len(s.Para) > 0 { // lo envía el ordenador a otros dispositivos
		entregar(final, s.Tam, s.Para)
	} else {
		avisarRecibido(s.Origen, final)
		if s.Origen != nombrePC() {
			anotar(Registro{Tipo: "recibido", Dispositivo: s.Origen, Nombre: final, Tam: s.Tam, Seg: time.Since(s.Creada).Seconds(), Estado: "ok"})
		}
	}
	return 0, final, nil
}

// escritorVigilado recuerda si el error vino de escribir en el disco.
type escritorVigilado struct {
	w   io.Writer
	err error
}

func (e *escritorVigilado) Write(p []byte) (int, error) {
	n, err := e.w.Write(p)
	if err != nil {
		e.err = err
	}
	return n, err
}

var (
	errPerdida = errors.New("perdida")
	errHuella  = errors.New("huella")
)

func limpiarSubidasViejas() {
	limite := time.Now().Add(-24 * time.Hour)
	subidasMu.Lock()
	for id, s := range subidas {
		if s.Toque.Before(limite) && s.terminada == "" {
			s.archivo.Close()
			os.Remove(s.Ruta)
			delete(subidas, id)
		}
	}
	activas := map[string]bool{}
	for _, s := range subidas {
		if s.terminada == "" {
			activas[s.Ruta] = true
		}
	}
	subidasMu.Unlock()
	entradas, _ := os.ReadDir(carpetaRecibidos())
	for _, e := range entradas {
		n := e.Name()
		if strings.HasPrefix(n, ".portals-") && strings.HasSuffix(n, ".parte") {
			ruta := filepath.Join(carpetaRecibidos(), n)
			if info, err := e.Info(); err == nil && info.ModTime().Before(limite) && !activas[ruta] {
				os.Remove(ruta)
			}
		}
	}
}

// Avisos agrupados: "3 archivos de iPhone" en lugar de tres avisos seguidos.
var avisos = struct {
	sync.Mutex
	pend map[string][]string
}{pend: map[string][]string{}}

func avisarRecibido(origen, nombre string) {
	if origen == nombrePC() { // lo ha subido el propio PC
		return
	}
	avisos.Lock()
	defer avisos.Unlock()
	if len(avisos.pend[origen]) == 0 {
		time.AfterFunc(2500*time.Millisecond, func() {
			avisos.Lock()
			lista := avisos.pend[origen]
			delete(avisos.pend, origen)
			avisos.Unlock()
			if len(lista) == 1 {
				notificar(t("Recibido de ", "Received from ")+origen, lista[0])
			} else if len(lista) > 1 {
				notificar(t("Recibido de ", "Received from ")+origen,
					fmt.Sprintf(t("%d archivos", "%d files"), len(lista)))
			}
		})
	}
	avisos.pend[origen] = append(avisos.pend[origen], nombre)
}

// ------------------------------------------------------------------ carpeta compartida

type Entrada struct {
	Nombre string  `json:"nombre"`
	Tam    int64   `json:"tam"`
	T      float64 `json:"t"`
	Dir    bool    `json:"dir"`
}

func listarFuente(id, rel string) ([]Entrada, error) {
	dir, err := rutaFuente(id, rel)
	if err != nil {
		return nil, err
	}
	entradas, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []Entrada{}
	for _, e := range entradas {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "$") || strings.EqualFold(n, "desktop.ini") || strings.EqualFold(n, "thumbs.db") || strings.EqualFold(n, "System Volume Information") {
			continue
		}
		if e.Type()&fs.ModeSymlink != 0 { // acceso directo: solo si apunta dentro de la carpeta
			if _, err := rutaFuente(id, strings.TrimSuffix(rel, "/")+"/"+n); err != nil {
				continue
			}
		}
		info, err := os.Stat(filepath.Join(dir, n))
		if err != nil {
			continue
		}
		out = append(out, Entrada{n, info.Size(), float64(info.ModTime().UnixMilli()) / 1000, info.IsDir()})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Nombre) < strings.ToLower(out[j].Nombre)
	})
	return out, nil
}

// ------------------------------------------------------------------ ZIP de varios archivos

var yaComprimidos = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true,
	".heic": true, ".heif": true, ".avif": true, ".mp4": true, ".mov": true, ".m4v": true, ".webm": true,
	".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".opus": true, ".zip": true, ".rar": true,
	".7z": true, ".gz": true, ".pdf": true, ".docx": true, ".xlsx": true, ".pptx": true, ".apk": true}

// enviarZip comprime al vuelo. Con fuente == "" son archivos recibidos; si no,
// "base" es una ruta dentro de esa fuente.
func enviarZip(w http.ResponseWriter, r *http.Request, fuente, base string, nombres []string, alAcabar ...func(estado string)) {
	nombreZip := "Portals " + time.Now().Format("2006-01-02 15.04") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", disposicion(true, nombreZip))
	e, terminar := seguirDescarga(w, r, nombreZip, 0, alAcabar...)
	defer terminar()
	zw := zip.NewWriter(e)
	defer zw.Close()
	agregar := func(ruta, dentro string) {
		info, err := os.Stat(ruta)
		if err != nil || !info.Mode().IsRegular() {
			return
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return
		}
		h.Name = dentro
		h.Method = zip.Deflate
		if yaComprimidos[strings.ToLower(filepath.Ext(ruta))] {
			h.Method = zip.Store
		}
		dst, err := zw.CreateHeader(h)
		if err != nil {
			return
		}
		if e.err != nil {
			return
		}
		if f, err := os.Open(ruta); err == nil {
			io.CopyBuffer(dst, f, make([]byte, 1<<20))
			f.Close()
		}
	}
	for _, n := range nombres {
		var ruta string
		if fuente != "" {
			r, err := rutaFuente(fuente, strings.TrimSuffix(base, "/")+"/"+nombreSeguro(n))
			if err != nil {
				continue
			}
			ruta = r
		} else {
			ruta = filepath.Join(base, nombreSeguro(n))
		}
		info, err := os.Stat(ruta)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			agregar(ruta, info.Name())
			continue
		}
		raiz := filepath.Dir(ruta)
		filepath.WalkDir(ruta, func(p string, d fs.DirEntry, err error) error {
			if err != nil || strings.HasPrefix(d.Name(), ".") && p != ruta {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.Type()&fs.ModeSymlink != 0 { // no seguir accesos directos dentro del ZIP
				return nil
			}
			if !d.IsDir() {
				rel, _ := filepath.Rel(raiz, p)
				agregar(p, filepath.ToSlash(rel))
			}
			return nil
		})
	}
}

// ------------------------------------------------------------------ portapapeles

type Texto struct {
	ID    string  `json:"id"`
	Texto string  `json:"texto"`
	T     float64 `json:"t"`
	De    string  `json:"de"`
}

var (
	textos   []Texto
	textosMu sync.Mutex
)

func jsonResp(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func jsonCodigo(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func leerJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v)
}

func atoi64(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return -1
	}
	return n
}
