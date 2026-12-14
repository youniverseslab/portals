// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Fuentes: carpetas y discos compartidos por la persona, más las tarjetas SD y
// pendrives que se conectan al ordenador (aparecen solos). Todo de solo lectura.

import (
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Fuente struct {
	ID     string `json:"id"`
	Nombre string `json:"nombre"`
	Tipo   string `json:"tipo"` // carpeta | disco | sd | camara
	Ruta   string `json:"-"`
}

type Unidad struct {
	Ruta      string
	Etiqueta  string
	Extraible bool
}

func idDeRuta(prefijo, ruta string) string {
	h := sha1.Sum([]byte(strings.ToLower(ruta)))
	return prefijo + hex.EncodeToString(h[:4])
}

func esRaizDeUnidad(ruta string) bool {
	limpia := filepath.Clean(ruta)
	return filepath.Dir(limpia) == limpia || strings.HasPrefix(limpia, "/Volumes/") && filepath.Dir(limpia) == "/Volumes"
}

func tieneDCIM(ruta string) bool {
	info, err := os.Stat(filepath.Join(ruta, "DCIM"))
	return err == nil && info.IsDir()
}

func fuentes() []Fuente {
	cfgMu.Lock()
	comps := append([]string{}, cfg.Compartidas...)
	auto := !cfg.NoUnidades
	cfgMu.Unlock()

	out := []Fuente{}
	vistas := map[string]bool{}
	for _, c := range comps {
		info, err := os.Stat(c)
		if err != nil || !info.IsDir() {
			continue
		}
		tipo, nombre := "carpeta", filepath.Base(c)
		if esRaizDeUnidad(c) {
			tipo, nombre = "disco", c
			if tieneDCIM(c) {
				tipo = "camara"
			}
		}
		vistas[strings.ToLower(filepath.Clean(c))] = true
		out = append(out, Fuente{ID: idDeRuta("c", c), Nombre: nombre, Tipo: tipo, Ruta: c})
	}
	if auto {
		for _, u := range unidadesExtraibles() {
			if vistas[strings.ToLower(filepath.Clean(u.Ruta))] {
				continue
			}
			tipo := "sd"
			if tieneDCIM(u.Ruta) {
				tipo = "camara"
			}
			nombre := u.Etiqueta
			if nombre == "" {
				nombre = filepath.Base(u.Ruta)
			}
			if v := filepath.VolumeName(u.Ruta); v != "" {
				nombre = strings.TrimSpace(u.Etiqueta + " (" + v + ")")
			}
			out = append(out, Fuente{ID: idDeRuta("u", u.Ruta), Nombre: nombre, Tipo: tipo, Ruta: u.Ruta})
		}
	}
	return out
}

func buscarFuente(id string) (Fuente, bool) {
	for _, f := range fuentes() {
		if f.ID == id {
			return f, true
		}
	}
	return Fuente{}, false
}

// rutaFuente resuelve una ruta relativa dentro de una fuente sin dejar salir
// de ella (ni con "..", ni con accesos directos).
func rutaFuente(id, rel string) (string, error) {
	f, ok := buscarFuente(id)
	if !ok {
		return "", errors.New("fuente no disponible")
	}
	raizReal, err := filepath.EvalSymlinks(f.Ruta)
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

// ------------------------------------------------------------------ miniaturas de cámara

var extRaw = map[string]bool{".cr2": true, ".nef": true, ".arw": true, ".dng": true, ".orf": true, ".rw2": true, ".pef": true, ".srw": true}

// miniatura devuelve la imagen pequeña que las cámaras guardan dentro de sus
// fotos (JPEG, RAW tipo TIFF como CR2/NEF/ARW/DNG, y CR3 de Canon).
func miniatura(ruta string) ([]byte, bool) {
	f, err := os.Open(ruta)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	ext := strings.ToLower(filepath.Ext(ruta))
	switch {
	case ext == ".jpg" || ext == ".jpeg":
		return miniaturaJPEG(f)
	case extRaw[ext]:
		return miniaturaTIFF(f, 0)
	case ext == ".cr3":
		return miniaturaCR3(f)
	}
	return nil, false
}

func miniaturaJPEG(f *os.File) ([]byte, bool) {
	cab := make([]byte, 4)
	if _, err := f.ReadAt(cab[:2], 0); err != nil || cab[0] != 0xFF || cab[1] != 0xD8 {
		return nil, false
	}
	pos := int64(2)
	for i := 0; i < 32; i++ {
		if _, err := f.ReadAt(cab, pos); err != nil || cab[0] != 0xFF {
			return nil, false
		}
		marca, largo := cab[1], int64(binary.BigEndian.Uint16(cab[2:]))
		if marca == 0xE1 {
			exif := make([]byte, 6)
			if _, err := f.ReadAt(exif, pos+4); err == nil && string(exif) == "Exif\x00\x00" {
				return miniaturaTIFF(f, pos+10)
			}
		}
		if marca == 0xDA || largo < 2 { // empiezan los datos de la imagen
			return nil, false
		}
		pos += 2 + largo
	}
	return nil, false
}

// miniaturaTIFF lee la miniatura del IFD1 de una estructura TIFF que empieza en base.
func miniaturaTIFF(f *os.File, base int64) ([]byte, bool) {
	cab := make([]byte, 8)
	if _, err := f.ReadAt(cab, base); err != nil {
		return nil, false
	}
	var bo binary.ByteOrder
	switch string(cab[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return nil, false
	}
	u16 := func(off int64) (uint16, bool) {
		b := make([]byte, 2)
		if _, err := f.ReadAt(b, base+off); err != nil {
			return 0, false
		}
		return bo.Uint16(b), true
	}
	u32 := func(off int64) (uint32, bool) {
		b := make([]byte, 4)
		if _, err := f.ReadAt(b, base+off); err != nil {
			return 0, false
		}
		return bo.Uint32(b), true
	}
	ifd := int64(bo.Uint32(cab[4:]))
	// Recorre los IFD encadenados buscando una miniatura JPEG (etiquetas 0x0201/0x0202).
	for paso := 0; paso < 4 && ifd > 0; paso++ {
		n, ok := u16(ifd)
		if !ok || n > 500 {
			return nil, false
		}
		var off, largo uint32
		for k := int64(0); k < int64(n); k++ {
			e := ifd + 2 + k*12
			tag, _ := u16(e)
			v, _ := u32(e + 8)
			switch tag {
			case 0x0201:
				off = v
			case 0x0202:
				largo = v
			}
		}
		if off > 0 && largo > 100 && largo < 2<<20 {
			buf := make([]byte, largo)
			if _, err := f.ReadAt(buf, base+int64(off)); err == nil && buf[0] == 0xFF && buf[1] == 0xD8 {
				return buf, true
			}
		}
		sig, ok := u32(ifd + 2 + int64(n)*12)
		if !ok {
			return nil, false
		}
		ifd = int64(sig)
	}
	return nil, false
}

// miniaturaCR3 busca la caja THMB de los RAW CR3 de Canon (una JPEG de 160×120).
func miniaturaCR3(f *os.File) ([]byte, bool) {
	buf := make([]byte, 1<<20)
	n, err := f.ReadAt(buf, 0)
	if err != nil && err != io.EOF {
		return nil, false
	}
	buf = buf[:n]
	p := bytes.Index(buf, []byte("THMB"))
	if p < 0 {
		return nil, false
	}
	ini := bytes.Index(buf[p:min(len(buf), p+64)], []byte{0xFF, 0xD8, 0xFF})
	if ini < 0 {
		return nil, false
	}
	ini += p
	fin := bytes.Index(buf[ini:min(len(buf), ini+400<<10)], []byte{0xFF, 0xD9})
	if fin < 0 {
		return nil, false
	}
	return buf[ini : ini+fin+2], true
}
