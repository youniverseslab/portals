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

func abrir(destino string) {
	var c *exec.Cmd
	if strings.HasPrefix(destino, "http") {
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", destino)
	} else {
		c = exec.Command("explorer", destino)
	}
	ocultar(c)
	c.Start()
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

func elegirCarpeta(titulo string) (string, error) {
	script := `Add-Type -AssemblyName System.Windows.Forms; ` +
		`$o = New-Object System.Windows.Forms.Form -Property @{TopMost=$true; ShowInTaskbar=$false}; ` +
		`$f = New-Object System.Windows.Forms.FolderBrowserDialog; $f.Description = $env:PORTALS_TITULO; $f.ShowNewFolderButton = $true; ` +
		`if ($f.ShowDialog($o) -eq 'OK') { [Console]::OutputEncoding = [Text.Encoding]::UTF8; [Console]::Write($f.SelectedPath) }`
	c := exec.Command("powershell", "-NoProfile", "-STA", "-NonInteractive", "-Command", script)
	c.Env = append(os.Environ(), "PORTALS_TITULO="+titulo)
	ocultar(c)
	out, err := c.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
