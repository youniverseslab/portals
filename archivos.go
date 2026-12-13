package main

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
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
		n = n[:200-len(ext)] + ext
	}
	return n
}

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
func servirArchivo(w http.ResponseWriter, r *http.Request, ruta string, adjunto bool) {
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
	http.ServeContent(w, r, nombre, info.ModTime(), f)
}

// ------------------------------------------------------------------ subidas reanudables

type subida struct {
	mu     sync.Mutex
	ID     string
	Nombre string
	Tam    int64
	Ruta   string
	Origen string
	Toque  time.Time
}

var (
	subidas   = map[string]*subida{}
	subidasMu sync.Mutex
)

func crearSubida(nombre string, tam int64, origen string) (*subida, error) {
	if tam < 0 {
		return nil, errors.New("tamaño no válido")
	}
	id := strings.NewReplacer("-", "x", "_", "y").Replace(aleatorio(12))
	s := &subida{ID: id, Nombre: nombreSeguro(nombre), Tam: tam, Origen: origen, Toque: time.Now(),
		Ruta: filepath.Join(carpetaRecibidos(), ".portals-"+id+".parte")}
	f, err := os.Create(s.Ruta)
	if err != nil {
		return nil, err
	}
	f.Close()
	subidasMu.Lock()
	subidas[id] = s
	subidasMu.Unlock()
	return s, nil
}

func buscarSubida(id string) *subida {
	subidasMu.Lock()
	defer subidasMu.Unlock()
	return subidas[id]
}

func (s *subida) recibido() int64 {
	if info, err := os.Stat(s.Ruta); err == nil {
		return info.Size()
	}
	return -1
}

// escribir añade un trozo empezando en offset. Devuelve el nuevo offset y,
// si ha terminado, el nombre definitivo del archivo.
func (s *subida) escribir(offset int64, cuerpo io.Reader) (int64, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Toque = time.Now()
	actual := s.recibido()
	if actual < 0 {
		return 0, "", errors.New("perdida")
	}
	if offset != actual {
		return actual, "", errDesfase
	}
	f, err := os.OpenFile(s.Ruta, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return actual, "", err
	}
	restante := s.Tam - actual
	n, err := io.CopyBuffer(f, io.LimitReader(cuerpo, restante), make([]byte, 1<<20))
	f.Close()
	actual += n
	if err != nil {
		return actual, "", err
	}
	if actual < s.Tam {
		return actual, "", nil
	}
	// Terminado: se le pone su nombre definitivo.
	dir := carpetaRecibidos()
	nombreMu.Lock()
	final := nombreLibre(dir, s.Nombre)
	err = os.Rename(s.Ruta, filepath.Join(dir, final))
	nombreMu.Unlock()
	if err != nil {
		return actual, "", err
	}
	subidasMu.Lock()
	delete(subidas, s.ID)
	subidasMu.Unlock()
	avisarRecibido(s.Origen, final)
	return actual, final, nil
}

var errDesfase = errors.New("desfase")

func limpiarSubidasViejas() {
	limite := time.Now().Add(-24 * time.Hour)
	subidasMu.Lock()
	for id, s := range subidas {
		if s.Toque.Before(limite) {
			os.Remove(s.Ruta)
			delete(subidas, id)
		}
	}
	activas := map[string]bool{}
	for _, s := range subidas {
		activas[s.Ruta] = true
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

// rutaCompartida resuelve una ruta relativa dentro de la carpeta compartida
// sin dejar salir de ella (ni con "..", ni con accesos directos).
func rutaCompartida(rel string) (string, error) {
	raiz := carpetaCompartida()
	if raiz == "" {
		return "", errors.New("sin carpeta compartida")
	}
	raizReal, err := filepath.EvalSymlinks(raiz)
	if err != nil {
		return "", err
	}
	limpia := strings.TrimLeft(filepath.Clean(string(filepath.Separator)+filepath.FromSlash(rel)), `/\`)
	real, err := filepath.EvalSymlinks(filepath.Join(raizReal, limpia))
	if err != nil {
		return "", err
	}
	r, err := filepath.Rel(raizReal, real)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", errors.New("fuera de la carpeta")
	}
	return real, nil
}

type Entrada struct {
	Nombre string  `json:"nombre"`
	Tam    int64   `json:"tam"`
	T      float64 `json:"t"`
	Dir    bool    `json:"dir"`
}

func listarCompartida(rel string) ([]Entrada, error) {
	dir, err := rutaCompartida(rel)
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
		if strings.HasPrefix(n, ".") || strings.EqualFold(n, "desktop.ini") || strings.EqualFold(n, "thumbs.db") {
			continue
		}
		if e.Type()&fs.ModeSymlink != 0 { // acceso directo: solo si apunta dentro de la carpeta
			if _, err := rutaCompartida(strings.TrimSuffix(rel, "/") + "/" + n); err != nil {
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

func enviarZip(w http.ResponseWriter, base string, nombres []string, compartida bool) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", disposicion(true, "Portals "+time.Now().Format("2006-01-02 15.04")+".zip"))
	zw := zip.NewWriter(w)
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
		if f, err := os.Open(ruta); err == nil {
			io.CopyBuffer(dst, f, make([]byte, 1<<20))
			f.Close()
		}
	}
	for _, n := range nombres {
		var ruta string
		if compartida {
			r, err := rutaCompartida(strings.TrimSuffix(base, "/") + "/" + nombreSeguro(n))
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
