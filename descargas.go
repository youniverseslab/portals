package main

import (
	"errors"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"
)

// ------------------------------------------------------------------ descargas en curso
//
// El navegador del móvil guarda las descargas por su cuenta, así que Portals las
// sigue desde el ordenador: cuánto se ha enviado, a qué velocidad, y permite
// pausarlas (se deja de enviar sin cortar la conexión) o cancelarlas.

type descarga struct {
	mu       sync.Mutex
	cond     *sync.Cond
	ID       string    `json:"id"`
	Nombre   string    `json:"nombre"`
	Tam      int64     `json:"tam"` // 0 si no se sabe (ZIP)
	Enviado  int64     `json:"enviado"`
	Estado   string    `json:"estado"` // bajando, pausa, ok, cancelada, cortada
	Inicio   time.Time `json:"-"`
	Fin      time.Time `json:"-"`
	quien    string
	cancelar bool
	pausa    bool
}

var (
	descargas    = map[string]*descarga{}
	descargasMu  sync.Mutex
	errCancelada = errors.New("cancelada")
)

func idQuien(r *http.Request) string {
	local, d := quien(r)
	if local || d == nil {
		return "pc"
	}
	return d.ID
}

// seguirDescarga envuelve la respuesta para contar lo enviado y obedecer a
// pausar/cancelar. Llamar a terminar() al acabar.
func seguirDescarga(w http.ResponseWriter, r *http.Request, nombre string, tam int64) (*escritorSeguido, func()) {
	d := &descarga{ID: aleatorio(6), Nombre: nombre, Tam: tam, Estado: "bajando", Inicio: time.Now(), quien: idQuien(r)}
	d.cond = sync.NewCond(&d.mu)
	descargasMu.Lock()
	descargas[d.ID] = d
	descargasMu.Unlock()
	e := &escritorSeguido{ResponseWriter: w, d: d}
	return e, func() {
		d.mu.Lock()
		switch {
		case d.cancelar:
			d.Estado = "cancelada"
		case d.Tam > 0 && d.Enviado >= d.Tam, d.Tam == 0 && e.err == nil:
			d.Estado = "ok"
		default:
			d.Estado = "cortada"
		}
		d.Fin = time.Now()
		poco := d.Estado == "cortada" && d.Enviado < 1<<20 // el navegador a veces tantea y vuelve a pedir
		d.mu.Unlock()
		espera := 30 * time.Second
		if poco {
			espera = 0
		}
		time.AfterFunc(espera, func() {
			descargasMu.Lock()
			delete(descargas, d.ID)
			descargasMu.Unlock()
		})
	}
}

type escritorSeguido struct {
	http.ResponseWriter
	d   *descarga
	err error
}

func (e *escritorSeguido) Write(p []byte) (int, error) {
	d := e.d
	d.mu.Lock()
	for d.pausa && !d.cancelar {
		d.Estado = "pausa"
		d.cond.Wait()
	}
	if d.cancelar {
		d.mu.Unlock()
		e.err = errCancelada
		return 0, errCancelada
	}
	d.Estado = "bajando"
	d.mu.Unlock()
	// En trozos de 1 MB para que la pausa y la velocidad respondan rápido.
	escritos := 0
	for len(p) > 0 {
		n := len(p)
		if n > 1<<20 {
			n = 1 << 20
		}
		m, err := e.ResponseWriter.Write(p[:n])
		escritos += m
		d.mu.Lock()
		d.Enviado += int64(m)
		parar := d.cancelar || d.pausa
		d.mu.Unlock()
		if err != nil {
			e.err = err
			return escritos, err
		}
		p = p[n:]
		if parar && len(p) > 0 {
			k, err := e.Write(p) // espera en la pausa o corta si se canceló
			return escritos + k, err
		}
	}
	return escritos, nil
}

// ReadFrom con un búfer grande (más rápido que el de 32 KB por defecto).
func (e *escritorSeguido) ReadFrom(r io.Reader) (int64, error) {
	return io.CopyBuffer(struct{ io.Writer }{e}, r, make([]byte, 1<<20))
}

func (e *escritorSeguido) Flush() {
	if f, ok := e.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

type descargaVista struct {
	ID      string  `json:"id"`
	Nombre  string  `json:"nombre"`
	Tam     int64   `json:"tam"`
	Enviado int64   `json:"enviado"`
	Estado  string  `json:"estado"`
	Seg     float64 `json:"seg"`
}

func listaDescargas(quienID string) []descargaVista {
	descargasMu.Lock()
	defer descargasMu.Unlock()
	out := []descargaVista{}
	for _, d := range descargas {
		if d.quien != quienID {
			continue
		}
		d.mu.Lock()
		fin := d.Fin
		if fin.IsZero() {
			fin = time.Now()
		}
		if !(d.Estado == "cortada" && d.Enviado < 1<<20) {
			out = append(out, descargaVista{d.ID, d.Nombre, d.Tam, d.Enviado, d.Estado, fin.Sub(d.Inicio).Seconds()})
		}
		d.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func controlarDescarga(quienID, id, accion string) bool {
	descargasMu.Lock()
	d := descargas[id]
	descargasMu.Unlock()
	if d == nil || d.quien != quienID {
		return false
	}
	d.mu.Lock()
	switch accion {
	case "pausar":
		d.pausa = true
	case "seguir":
		d.pausa = false
	case "cancelar":
		d.cancelar = true
	}
	d.cond.Broadcast()
	d.mu.Unlock()
	return true
}

// hayTransferencias: algo se está enviando ahora mismo (para no medir la
// velocidad a la vez, que daría un resultado falso).
func hayTransferencias() bool {
	descargasMu.Lock()
	for _, d := range descargas {
		d.mu.Lock()
		activa := d.Estado == "bajando"
		d.mu.Unlock()
		if activa {
			descargasMu.Unlock()
			return true
		}
	}
	descargasMu.Unlock()
	subidasMu.Lock()
	defer subidasMu.Unlock()
	for _, s := range subidas {
		s.mu.Lock()
		activa := s.terminada == "" && time.Since(s.Toque) < 4*time.Second
		s.mu.Unlock()
		if activa {
			return true
		}
	}
	return false
}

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
