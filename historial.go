package main

// Historial de lo que se ha movido, y entregas: archivos que el ordenador ha
// enviado a un dispositivo y que este aún no ha guardado.
// Todo se guarda solo en este ordenador, en portals-historial.json.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

const maxHistorial = 1000

type Registro struct {
	T           time.Time `json:"t"`
	Tipo        string    `json:"tipo"`        // recibido (llegó al ordenador), enviado (el ordenador lo mandó a un dispositivo), descargado
	Dispositivo string    `json:"dispositivo"` // de quién llegó o quién lo descargó
	Nombre      string    `json:"nombre"`
	Tam         int64     `json:"tam"`
	Seg         float64   `json:"seg"`
	Estado      string    `json:"estado"` // ok, cancelada
}

type Entrega struct {
	ID     string    `json:"id"`
	Nombre string    `json:"nombre"` // en la carpeta de recibidos
	Tam    int64     `json:"tam"`
	De     string    `json:"de"`
	Para   string    `json:"-"` // ID del dispositivo
	T      time.Time `json:"t"`
}

var hist = struct {
	sync.Mutex
	Registros   []Registro `json:"registros"`
	Entregas    []Entrega  `json:"entregas"`
	cargado     bool
	guardando   bool
	escribiendo int
}{}

var escrituraHist sync.Mutex

func rutaHistorial() string { return filepath.Join(dirDatos, "portals-historial.json") }

// conHistorial carga el archivo la primera vez y ejecuta f con el candado tomado.
func conHistorial(f func()) {
	hist.Lock()
	defer hist.Unlock()
	if !hist.cargado {
		hist.cargado = true
		var g struct {
			Registros []Registro `json:"registros"`
			Entregas  []Entrega  `json:"entregas"`
		}
		if b, err := os.ReadFile(rutaHistorial()); err == nil && json.Unmarshal(b, &g) == nil {
			hist.Registros, hist.Entregas = g.Registros, g.Entregas
		}
	}
	f()
}

// guardarHistorial escribe en disco un poco después (varios cambios seguidos, una sola escritura).
// Debe llamarse con el candado tomado.
func guardarHistorial() {
	if hist.guardando {
		return
	}
	hist.guardando = true
	time.AfterFunc(500*time.Millisecond, func() {
		hist.Lock()
		hist.guardando = false
		b, _ := json.Marshal(struct {
			Registros []Registro `json:"registros"`
			Entregas  []Entrega  `json:"entregas"`
		}{hist.Registros, hist.Entregas})
		ruta := rutaHistorial()
		hist.escribiendo++
		hist.Unlock()
		escrituraHist.Lock() // dos escrituras nunca a la vez
		if os.WriteFile(ruta+".tmp", b, 0o600) == nil {
			os.Rename(ruta+".tmp", ruta)
		}
		escrituraHist.Unlock()
		hist.Lock()
		hist.escribiendo--
		hist.Unlock()
	})
}

func historialActivo() bool {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	return !cfg.NoHistorial
}

func anotar(r Registro) {
	if !historialActivo() {
		return
	}
	if r.T.IsZero() {
		r.T = time.Now()
	}
	conHistorial(func() {
		hist.Registros = append(hist.Registros, r)
		if n := len(hist.Registros); n > maxHistorial {
			hist.Registros = append([]Registro{}, hist.Registros[n-maxHistorial:]...)
		}
		guardarHistorial()
	})
}

// listaHistorial: lo más reciente primero.
func listaHistorial(max int) []Registro {
	out := []Registro{}
	conHistorial(func() {
		for i := len(hist.Registros) - 1; i >= 0 && len(out) < max; i-- {
			out = append(out, hist.Registros[i])
		}
	})
	return out
}

func borrarHistorial() {
	conHistorial(func() {
		hist.Registros = nil
		guardarHistorial()
	})
}

// ------------------------------------------------------------------ entregas

// entregar avisa a esos dispositivos de que tienen un archivo nuevo del ordenador.
func entregar(nombre string, tam int64, para []string) {
	if len(para) == 0 {
		return
	}
	de := nombrePC()
	nombres, ids := []string{}, []string{}
	for _, id := range para { // primero los nombres: nunca se toma cfgMu dentro del historial
		if n := nombreDeDispositivo(id); n != "" {
			nombres, ids = append(nombres, n), append(ids, id)
		}
	}
	conHistorial(func() {
		for _, id := range ids {
			hist.Entregas = append(hist.Entregas, Entrega{ID: aleatorio(6), Nombre: nombre, Tam: tam, De: de, Para: id, T: time.Now()})
		}
		guardarHistorial()
	})
	for _, n := range nombres {
		anotar(Registro{Tipo: "enviado", Dispositivo: n, Nombre: nombre, Tam: tam, Estado: "ok"})
	}
}

// entregasPara: lo pendiente de guardar en ese dispositivo (si el archivo sigue ahí).
func entregasPara(id string) []Entrega {
	out := []Entrega{}
	conHistorial(func() {
		for _, e := range hist.Entregas {
			if e.Para == id {
				out = append(out, e)
			}
		}
	})
	vivas := out[:0]
	for _, e := range out {
		if _, err := os.Stat(filepath.Join(carpetaRecibidos(), e.Nombre)); err == nil {
			vivas = append(vivas, e)
		}
	}
	sort.Slice(vivas, func(i, j int) bool { return vivas[i].T.Before(vivas[j].T) })
	return vivas
}

// quitarEntregas: ese dispositivo ya guardó (o descartó) esos archivos.
// Con ids, por su ID; con nombres, por el nombre del archivo.
func quitarEntregas(para string, ids, nombres []string) {
	quitar := map[string]bool{}
	for _, x := range append(ids, nombres...) {
		quitar[x] = true
	}
	conHistorial(func() {
		quedan := hist.Entregas[:0]
		cambio := false
		for _, e := range hist.Entregas {
			if e.Para == para && (quitar[e.ID] || quitar[e.Nombre]) {
				cambio = true
				continue
			}
			quedan = append(quedan, e)
		}
		hist.Entregas = quedan
		if cambio {
			guardarHistorial()
		}
	})
}

// olvidarEntregas: al olvidar un dispositivo.
func olvidarEntregas(para string) {
	conHistorial(func() {
		quedan := hist.Entregas[:0]
		for _, e := range hist.Entregas {
			if e.Para != para {
				quedan = append(quedan, e)
			}
		}
		hist.Entregas = quedan
		guardarHistorial()
	})
}

func nombreDeDispositivo(id string) string {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	for _, l := range [][]Dispositivo{cfg.Dispositivos, temporales} {
		for _, d := range l {
			if d.ID == id {
				return d.Nombre
			}
		}
	}
	return ""
}

// firmaHistorial cambia cada vez que se añade o borra algo (para que la página recargue).
func firmaHistorial() string {
	f := ""
	conHistorial(func() {
		if n := len(hist.Registros); n > 0 {
			f = hist.Registros[n-1].T.Format(time.RFC3339Nano)
		}
		f += "|" + strconv.Itoa(len(hist.Registros))
	})
	return f
}
