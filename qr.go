// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

package main

// Generador de QR integrado (modo byte, corrección L, versiones 1-5: hasta 106 bytes).

import (
	"fmt"
	"strings"
)

func rsEC(datos []byte, n int) []byte {
	var exp [512]int
	var lg [256]int
	x := 1
	for i := 0; i < 255; i++ {
		exp[i] = x
		lg[x] = i
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11D
		}
	}
	for i := 255; i < 512; i++ {
		exp[i] = exp[i-255]
	}
	g := []int{1}
	for i := 0; i < n; i++ {
		ng := make([]int, len(g)+1)
		for j, c := range g {
			ng[j] ^= c
			if c != 0 {
				ng[j+1] ^= exp[lg[c]+i]
			}
		}
		g = ng
	}
	res := make([]int, len(datos)+n)
	for i, b := range datos {
		res[i] = int(b)
	}
	for i := range datos {
		c := res[i]
		if c != 0 {
			for j := 1; j < len(g); j++ {
				if g[j] != 0 {
					res[i+j] ^= exp[lg[g[j]]+lg[c]]
				}
			}
		}
	}
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(res[len(datos)+i])
	}
	return out
}

func qrMatriz(texto string) [][]bool {
	datos := []byte(texto)
	tabla := [][2]int{{19, 7}, {34, 10}, {55, 15}, {80, 20}, {108, 26}}
	ver := 0
	for v, t := range tabla {
		if t[0]-2 >= len(datos) {
			ver = v + 1
			break
		}
	}
	if ver == 0 {
		ver = 5
		datos = datos[:106]
	}
	ndat, nec := tabla[ver-1][0], tabla[ver-1][1]

	var bits strings.Builder
	bits.WriteString("0100")
	bits.WriteString(fmt.Sprintf("%08b", len(datos)))
	for _, b := range datos {
		bits.WriteString(fmt.Sprintf("%08b", b))
	}
	s := bits.String()
	if pad := ndat*8 - len(s); pad > 0 {
		s += strings.Repeat("0", min(4, pad))
	}
	for len(s)%8 != 0 {
		s += "0"
	}
	cw := []byte{}
	for i := 0; i < len(s); i += 8 {
		var b byte
		for _, ch := range s[i : i+8] {
			b = b<<1 | byte(ch-'0')
		}
		cw = append(cw, b)
	}
	for i := 0; len(cw) < ndat; i++ {
		cw = append(cw, []byte{0xEC, 0x11}[i%2])
	}
	todo := append(append([]byte{}, cw...), rsEC(cw, nec)...)

	n := 17 + 4*ver
	m := make([][]bool, n)
	res := make([][]bool, n)
	for i := range m {
		m[i] = make([]bool, n)
		res[i] = make([]bool, n)
	}
	set := func(r, c int, v bool) { m[r][c] = v; res[r][c] = true }

	buscador := func(r, c int) {
		for i := -1; i <= 7; i++ {
			for j := -1; j <= 7; j++ {
				if r+i >= 0 && r+i < n && c+j >= 0 && c+j < n {
					dentro := i >= 0 && i <= 6 && j >= 0 && j <= 6
					set(r+i, c+j, dentro && (i == 0 || i == 6 || j == 0 || j == 6 || (i >= 2 && i <= 4 && j >= 2 && j <= 4)))
				}
			}
		}
	}
	buscador(0, 0)
	buscador(0, n-7)
	buscador(n-7, 0)
	for i := 8; i < n-8; i++ {
		set(6, i, i%2 == 0)
		set(i, 6, i%2 == 0)
	}
	if ver > 1 {
		a := n - 7
		for i := -2; i <= 2; i++ {
			for j := -2; j <= 2; j++ {
				set(a+i, a+j, max(abs8(i), abs8(j)) != 1)
			}
		}
	}
	set(n-8, 8, true)

	formato := [][2]int{}
	for i := 0; i < 6; i++ {
		formato = append(formato, [2]int{i, 8})
	}
	formato = append(formato, [2]int{7, 8}, [2]int{8, 8}, [2]int{8, 7})
	for i := 9; i < 15; i++ {
		formato = append(formato, [2]int{8, 14 - i})
	}
	formato2 := [][2]int{}
	for i := 0; i < 8; i++ {
		formato2 = append(formato2, [2]int{8, n - 1 - i})
	}
	for i := 8; i < 15; i++ {
		formato2 = append(formato2, [2]int{n - 15 + i, 8})
	}
	for _, p := range append(append([][2]int{}, formato...), formato2...) {
		set(p[0], p[1], false)
	}

	k, total := 0, len(todo)*8
	subir := true
	for c := n - 1; c > 0; c -= 2 {
		if c == 6 {
			c--
		}
		for v := 0; v < n; v++ {
			r := v
			if subir {
				r = n - 1 - v
			}
			for _, cc := range []int{c, c - 1} {
				if !res[r][cc] {
					bit := false
					if k < total {
						bit = todo[k/8]>>(7-k%8)&1 == 1
					}
					k++
					m[r][cc] = bit != ((r+cc)%2 == 0) // máscara 0
				}
			}
		}
		subir = !subir
	}

	f := 0b01 << 3 // corrección L, máscara 0
	v := f << 10
	for i := 14; i >= 10; i-- {
		if v>>i&1 == 1 {
			v ^= 0x537 << (i - 10)
		}
	}
	f = ((f << 10) | v) ^ 0x5412
	for i, p := range formato {
		m[p[0]][p[1]] = f>>i&1 == 1
	}
	for i, p := range formato2 {
		m[p[0]][p[1]] = f>>i&1 == 1
	}
	return m
}

func abs8(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

func qrSVG(texto string) string {
	m := qrMatriz(texto)
	n, mod, margen := len(m), 6, 4
	t := (n + 2*margen) * mod
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="#fff"/><g fill="#000">`, t, t, t, t)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			if m[r][c] {
				fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d"/>`, (c+margen)*mod, (r+margen)*mod, mod, mod)
			}
		}
	}
	b.WriteString("</g></svg>")
	return b.String()
}
