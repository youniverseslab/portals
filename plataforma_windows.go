// Portals · Copyright (C) 2026 YOUNIVERSES
// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windows

package main

// Windows: icono en la bandeja (junto al reloj), avisos nativos, arranque con
// Windows y selector de carpetas. Solo usa las librerías del propio sistema.

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassExW         = user32.NewProc("RegisterClassExW")
	pCreateWindowExW          = user32.NewProc("CreateWindowExW")
	pDefWindowProcW           = user32.NewProc("DefWindowProcW")
	pGetMessageW              = user32.NewProc("GetMessageW")
	pTranslateMessage         = user32.NewProc("TranslateMessage")
	pDispatchMessageW         = user32.NewProc("DispatchMessageW")
	pPostMessageW             = user32.NewProc("PostMessageW")
	pCreatePopupMenu          = user32.NewProc("CreatePopupMenu")
	pAppendMenuW              = user32.NewProc("AppendMenuW")
	pTrackPopupMenu           = user32.NewProc("TrackPopupMenu")
	pDestroyMenu              = user32.NewProc("DestroyMenu")
	pSetForegroundWindow      = user32.NewProc("SetForegroundWindow")
	pGetCursorPos             = user32.NewProc("GetCursorPos")
	pLoadImageW               = user32.NewProc("LoadImageW")
	pGetSystemMetrics         = user32.NewProc("GetSystemMetrics")
	pMessageBoxW              = user32.NewProc("MessageBoxW")
	pRegisterWindowMessageW   = user32.NewProc("RegisterWindowMessageW")
	pSetMenuDefaultItem       = user32.NewProc("SetMenuDefaultItem")
	pShellNotifyIconW         = shell32.NewProc("Shell_NotifyIconW")
	pShellExecuteW            = shell32.NewProc("ShellExecuteW")
	pSHBrowseForFolderW       = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW     = shell32.NewProc("SHGetPathFromIDListW")
	pSetWindowPos             = user32.NewProc("SetWindowPos")
	pSendMessageW             = user32.NewProc("SendMessageW")
	pAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
	ole32                     = syscall.NewLazyDLL("ole32.dll")
	pCoInitializeEx           = ole32.NewProc("CoInitializeEx")
	pCoUninitialize           = ole32.NewProc("CoUninitialize")
	pCoTaskMemFree            = ole32.NewProc("CoTaskMemFree")
	pCoCreateInstance         = ole32.NewProc("CoCreateInstance")
	pSHCreateItemFromParsing  = shell32.NewProc("SHCreateItemFromParsingName")
	pShowWindow               = user32.NewProc("ShowWindow")
	pDestroyWindow            = user32.NewProc("DestroyWindow")
	pGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	pGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	pAttachThreadInput        = user32.NewProc("AttachThreadInput")
	pGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
	pGetLogicalDrives         = kernel32.NewProc("GetLogicalDrives")
	pGetDriveTypeW            = kernel32.NewProc("GetDriveTypeW")
	pGetVolumeInformationW    = kernel32.NewProc("GetVolumeInformationW")
	pSetErrorMode             = kernel32.NewProc("SetErrorMode")
	pBringWindowToTop         = user32.NewProc("BringWindowToTop")
	pGetModuleHandleW         = kernel32.NewProc("GetModuleHandleW")
	pGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")
)

const (
	wmCommand  = 0x0111
	wmClose    = 0x0010
	wmApp      = 0x8000
	wmBandeja  = wmApp + 1
	wmAviso    = wmApp + 2
	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4
	nifInfo    = 0x10
	niifUser   = 0x4
	niifLarge  = 0x20

	idAbrir   = 1
	idCarpeta = 2
	idInicio  = 3
	idSalir   = 4
)

type notifyIconData struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type msgW struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

var bandeja struct {
	sync.Mutex
	hwnd        uintptr
	iconoPeq    uintptr
	iconoGrande uintptr
	lista       bool
	pendientes  [][2]string
	msgCreada   uint32
}

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func copiar(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}

func ocultar(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// abrir muestra una carpeta en el Explorador o abre un enlace en el navegador.
func abrir(destino string) {
	pAllowSetForegroundWindow.Call(^uintptr(0))                                                                             // ASFW_ANY: que la ventana nueva pueda ponerse delante
	r, _, _ := pShellExecuteW.Call(0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(destino))), 0, 0, 1) // SW_SHOWNORMAL
	if r <= 32 {                                                                                                            // si falla, como último recurso
		if strings.HasPrefix(destino, "http") {
			exec.Command("rundll32", "url.dll,FileProtocolHandler", destino).Start()
		} else {
			exec.Command("explorer", destino).Start()
		}
	}
}

func idiomaSistema() string {
	l, _, _ := pGetUserDefaultUILanguage.Call()
	if l&0x3ff == 0x0a { // LANG_SPANISH
		return "es"
	}
	return "en"
}

func soNombre() string { return "windows" }

func fallar(msg string) {
	pMessageBoxW.Call(0, uintptr(unsafe.Pointer(u16(msg))), uintptr(unsafe.Pointer(u16("Portals"))), 0x10)
	os.Exit(1)
}

// ------------------------------------------------------------------ bandeja

func datosIcono() notifyIconData {
	var nid notifyIconData
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = bandeja.hwnd
	nid.UID = 1
	return nid
}

func anadirIcono() {
	nid := datosIcono()
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmBandeja
	nid.HIcon = bandeja.iconoPeq
	copiar(nid.SzTip[:], "Portals")
	pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func mostrarAviso(titulo, texto string) {
	nid := datosIcono()
	nid.UFlags = nifInfo
	copiar(nid.SzInfoTitle[:], titulo)
	copiar(nid.SzInfo[:], texto)
	nid.DwInfoFlags = niifUser | niifLarge
	nid.HBalloonIcon = bandeja.iconoGrande
	pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

// notificar muestra un aviso de Windows con el icono de Portals.
func notificar(titulo, texto string) {
	if silencio {
		return
	}
	bandeja.Lock()
	defer bandeja.Unlock()
	if !bandeja.lista {
		bandeja.pendientes = append(bandeja.pendientes, [2]string{titulo, texto})
		return
	}
	bandeja.pendientes = append(bandeja.pendientes, [2]string{titulo, texto})
	pPostMessageW.Call(bandeja.hwnd, wmAviso, 0, 0)
}

func menu() {
	m, _, _ := pCreatePopupMenu.Call()
	pAppendMenuW.Call(m, 0, idAbrir, uintptr(unsafe.Pointer(u16(t("Abrir Portals", "Open Portals")))))
	pAppendMenuW.Call(m, 0, idCarpeta, uintptr(unsafe.Pointer(u16(t("Abrir carpeta de recibidos", "Open received folder")))))
	pAppendMenuW.Call(m, 0x800, 0, 0) // separador
	flags := uintptr(0)
	if inicioActivado() {
		flags = 0x8 // marcado
	}
	pAppendMenuW.Call(m, flags, idInicio, uintptr(unsafe.Pointer(u16(t("Arrancar con Windows", "Start with Windows")))))
	pAppendMenuW.Call(m, 0x800, 0, 0)
	pAppendMenuW.Call(m, 0, idSalir, uintptr(unsafe.Pointer(u16(t("Salir", "Quit")))))
	pSetMenuDefaultItem.Call(m, idAbrir, 0)
	var pt struct{ X, Y int32 }
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	pSetForegroundWindow.Call(bandeja.hwnd)
	cmd, _, _ := pTrackPopupMenu.Call(m, 0x100|0x2|0x8, uintptr(pt.X), uintptr(pt.Y), 0, bandeja.hwnd, 0) // RETURNCMD|RIGHTBUTTON|BOTTOMALIGN
	pPostMessageW.Call(bandeja.hwnd, 0, 0, 0)
	pDestroyMenu.Call(m)
	accion(int(cmd))
}

func accion(id int) {
	switch id {
	case idAbrir:
		abrir(urlLocal())
	case idCarpeta:
		abrir(carpetaRecibidos())
	case idInicio:
		fijarInicio(!inicioActivado())
	case idSalir:
		salir()
	}
}

func procVentana(hwnd, msg, wparam, lparam uintptr) uintptr {
	switch uint32(msg) {
	case wmBandeja:
		switch uint32(lparam) & 0xffff {
		case 0x202, 0x203: // clic izquierdo / doble clic
			abrir(urlLocal())
		case 0x205, 0x7b: // clic derecho / menú contextual
			menu()
		case 0x405: // clic en el aviso
			abrir(carpetaRecibidos())
		}
		return 0
	case wmAviso:
		bandeja.Lock()
		p := bandeja.pendientes
		bandeja.pendientes = nil
		bandeja.Unlock()
		if len(p) > 0 {
			ult := p[len(p)-1]
			mostrarAviso(ult[0], ult[1])
		}
		return 0
	case wmClose:
		return 0
	}
	if bandeja.msgCreada != 0 && uint32(msg) == bandeja.msgCreada { // el Explorador se reinició
		anadirIcono()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

func iniciarInterfaz() {
	runtime.LockOSThread()
	inst, _, _ := pGetModuleHandleW.Call(0)
	cx, _, _ := pGetSystemMetrics.Call(49) // SM_CXSMICON
	bandeja.iconoPeq, _, _ = pLoadImageW.Call(inst, 1, 1, cx, cx, 0)
	bandeja.iconoGrande, _, _ = pLoadImageW.Call(inst, 1, 1, 64, 64, 0)
	bandeja.msgCreada = 0
	if r, _, _ := pRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(u16("TaskbarCreated")))); r != 0 {
		bandeja.msgCreada = uint32(r)
	}

	clase := u16("PortalsBandeja")
	wc := wndClassEx{LpfnWndProc: syscall.NewCallback(procVentana), HInstance: inst, LpszClassName: clase, HIcon: bandeja.iconoGrande, HIconSm: bandeja.iconoPeq}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(clase)), uintptr(unsafe.Pointer(u16("Portals"))), 0, 0, 0, 0, 0, 0, 0, inst, 0)

	bandeja.Lock()
	bandeja.hwnd = hwnd
	anadirIcono()
	bandeja.lista = true
	if len(bandeja.pendientes) > 0 {
		pPostMessageW.Call(hwnd, wmAviso, 0, 0)
	}
	bandeja.Unlock()

	var m msgW
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func cerrarInterfaz() {
	if bandeja.hwnd != 0 {
		nid := datosIcono()
		pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	}
}

func idiomaCambiado() {} // el menú se construye al abrirlo, ya con el idioma nuevo

// ------------------------------------------------------------------ arranque con Windows

const claveRun = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func inicioActivado() bool {
	c := exec.Command("reg", "query", claveRun, "/v", "Portals")
	ocultar(c)
	out, err := c.Output()
	if err != nil {
		return false
	}
	exe, _ := os.Executable()
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(exe))
}

func fijarInicio(activar bool) error {
	var c *exec.Cmd
	if activar {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		c = exec.Command("reg", "add", claveRun, "/v", "Portals", "/t", "REG_SZ", "/d", `"`+exe+`" --segundo-plano`, "/f")
	} else {
		c = exec.Command("reg", "delete", claveRun, "/v", "Portals", "/f")
	}
	ocultar(c)
	if err := c.Run(); err != nil && activar {
		return errors.New("no se pudo cambiar el arranque")
	}
	return nil
}

// ------------------------------------------------------------------ selector de carpetas

type browseInfo struct {
	HwndOwner      uintptr
	PidlRoot       uintptr
	PszDisplayName *uint16
	LpszTitle      *uint16
	UlFlags        uint32
	Lpfn           uintptr
	LParam         uintptr
	IImage         int32
}

var (
	carpetaInicial  string
	selectorMu      sync.Mutex
	callbackCarpeta = syscall.NewCallback(func(hwnd, msg, lparam, data uintptr) uintptr {
		if msg == 1 { // BFFM_INITIALIZED: delante de todo y en la carpeta actual
			pSetWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x40) // HWND_TOPMOST, NOSIZE|NOMOVE|SHOWWINDOW
			pSetForegroundWindow.Call(hwnd)
			if carpetaInicial != "" {
				pSendMessageW.Call(hwnd, 0x400+103, 1, uintptr(unsafe.Pointer(u16(carpetaInicial)))) // BFFM_SETSELECTIONW
			}
		}
		return 0
	})
)

type guid struct {
	D1 uint32
	D2 uint16
	D3 uint16
	D4 [8]byte
}

var (
	clsidFileOpenDialog = guid{0xDC1C5A9C, 0xE88A, 0x4DDE, [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidFileOpenDialog   = guid{0xD57C7288, 0xD4AD, 0x4768, [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidShellItem        = guid{0x43826D1E, 0xE718, 0x42EE, [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

// metodo llama al método número i de un objeto COM.
func metodo(obj unsafe.Pointer, i int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, i*int(unsafe.Sizeof(uintptr(0)))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// ventanaDueña crea una ventanita invisible "siempre encima" en el centro de
// la pantalla. Lo que se abra colgando de ella sale delante de todo.
func ventanaDueña() uintptr {
	inst, _, _ := pGetModuleHandleW.Call(0)
	w, _, _ := pGetSystemMetrics.Call(0)
	h, _, _ := pGetSystemMetrics.Call(1)
	hwnd, _, _ := pCreateWindowExW.Call(0x80|0x8, uintptr(unsafe.Pointer(u16("STATIC"))), uintptr(unsafe.Pointer(u16("Portals"))),
		0x80000000, w/2, h/3, 1, 1, 0, 0, inst, 0) // WS_EX_TOOLWINDOW|WS_EX_TOPMOST, WS_POPUP
	if hwnd == 0 {
		return 0
	}
	pShowWindow.Call(hwnd, 5) // SW_SHOW
	// Para que Windows nos deje pasar al primer plano, nos unimos un momento
	// a la ventana que lo tiene ahora (el navegador).
	if fg, _, _ := pGetForegroundWindow.Call(); fg != 0 {
		suyo, _, _ := pGetWindowThreadProcessId.Call(fg, 0)
		mio, _, _ := pGetCurrentThreadId.Call()
		if suyo != 0 && suyo != mio {
			pAttachThreadInput.Call(mio, suyo, 1)
			defer pAttachThreadInput.Call(mio, suyo, 0)
		}
	}
	pSetForegroundWindow.Call(hwnd)
	pBringWindowToTop.Call(hwnd)
	return hwnd
}

// elegirCarpeta abre el selector de carpetas de Windows. Devuelve "" si se cancela.
func elegirCarpeta(titulo string) (string, error) {
	selectorMu.Lock()
	defer selectorMu.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED
	defer pCoUninitialize.Call()

	dueña := ventanaDueña()
	if dueña != 0 {
		defer pDestroyWindow.Call(dueña)
	}

	var dlg unsafe.Pointer
	hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, 1, uintptr(unsafe.Pointer(&iidFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
	if int32(hr) < 0 || dlg == nil {
		return elegirCarpetaClasico(titulo, dueña)
	}
	defer metodo(dlg, 2) // Release

	var opts uint32
	metodo(dlg, 10, uintptr(unsafe.Pointer(&opts)))                                               // GetOptions
	metodo(dlg, 9, uintptr(opts|0x20|0x40|0x800))                                                 // SetOptions: PICKFOLDERS|FORCEFILESYSTEM|PATHMUSTEXIST
	metodo(dlg, 17, uintptr(unsafe.Pointer(u16(titulo))))                                         // SetTitle
	metodo(dlg, 18, uintptr(unsafe.Pointer(u16(t("Elegir esta carpeta", "Choose this folder"))))) // SetOkButtonLabel
	var inicial unsafe.Pointer
	if r, _, _ := pSHCreateItemFromParsing.Call(uintptr(unsafe.Pointer(u16(carpetaRecibidos()))), 0, uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&inicial))); int32(r) >= 0 && inicial != nil {
		metodo(dlg, 12, uintptr(inicial)) // SetFolder
		metodo(inicial, 2)
	}

	hr = metodo(dlg, 3, dueña)    // Show
	if uint32(hr) == 0x800704C7 { // cancelado por la persona
		return "", nil
	}
	if int32(hr) < 0 {
		return elegirCarpetaClasico(titulo, dueña)
	}
	var item unsafe.Pointer
	if r := metodo(dlg, 20, uintptr(unsafe.Pointer(&item))); int32(r) < 0 || item == nil { // GetResult
		return "", errors.New("sin resultado")
	}
	defer metodo(item, 2)
	var texto *uint16
	if r := metodo(item, 5, 0x80058000, uintptr(unsafe.Pointer(&texto))); int32(r) < 0 || texto == nil { // GetDisplayName(SIGDN_FILESYSPATH)
		return "", errors.New("carpeta no válida")
	}
	defer pCoTaskMemFree.Call(uintptr(unsafe.Pointer(texto)))
	return utf16Ptr(texto), nil
}

func utf16Ptr(p *uint16) string {
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// elegirCarpetaClasico: el selector antiguo en árbol, por si el moderno no está disponible.
func elegirCarpetaClasico(titulo string, dueña uintptr) (string, error) {
	carpetaInicial = carpetaRecibidos()
	nombre := make([]uint16, 260)
	bi := browseInfo{
		HwndOwner:      dueña,
		PszDisplayName: &nombre[0],
		LpszTitle:      u16(titulo),
		UlFlags:        0x1 | 0x10 | 0x40,
		Lpfn:           callbackCarpeta,
	}
	pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", nil
	}
	defer pCoTaskMemFree.Call(pidl)
	ruta := make([]uint16, 32768)
	if r, _, _ := pSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&ruta[0]))); r == 0 {
		return "", errors.New("carpeta no válida")
	}
	return syscall.UTF16ToString(ruta), nil
}

// ------------------------------------------------------------------ unidades extraíbles

// unidadesExtraibles: tarjetas SD, pendrives y lectores (unidades "extraíbles"
// de Windows). Los discos externos se comparten eligiéndolos a mano.
func unidadesExtraibles() []Unidad {
	out := []Unidad{}
	pSetErrorMode.Call(0x0001) // SEM_FAILCRITICALERRORS: sin avisos de "inserte un disco"
	mapa, _, _ := pGetLogicalDrives.Call()
	for i := 0; i < 26; i++ {
		if mapa&(1<<uint(i)) == 0 {
			continue
		}
		raiz := string(rune('A'+i)) + `:\`
		tipo, _, _ := pGetDriveTypeW.Call(uintptr(unsafe.Pointer(u16(raiz))))
		if tipo != 2 { // DRIVE_REMOVABLE
			continue
		}
		etiqueta := make([]uint16, 261)
		r, _, _ := pGetVolumeInformationW.Call(uintptr(unsafe.Pointer(u16(raiz))), uintptr(unsafe.Pointer(&etiqueta[0])), 261, 0, 0, 0, 0, 0)
		if r == 0 { // lector sin tarjeta
			continue
		}
		out = append(out, Unidad{Ruta: raiz, Etiqueta: syscall.UTF16ToString(etiqueta), Extraible: true})
	}
	return out
}
