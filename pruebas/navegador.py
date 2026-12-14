# Portals · Copyright (C) 2026 YOUNIVERSES · SPDX-License-Identifier: GPL-3.0-or-later
"""Prueba de punta a punta con un navegador de verdad (Playwright + Chromium).

Arranca Portals en una carpeta temporal y comprueba, como lo haría una persona:
emparejar, enviar archivos (llegan idénticos), pausar, reanudar, cancelar,
portapapeles, idioma y que ninguna página tenga errores.

Uso:  python3 pruebas/navegador.py ruta/al/ejecutable
"""
import hashlib, json, os, shutil, socket, subprocess, sys, tempfile, time, urllib.request, glob
from playwright.sync_api import sync_playwright

exe = os.path.abspath(sys.argv[1])
tmp = tempfile.mkdtemp(prefix="portals-")
shutil.copy(exe, os.path.join(tmp, os.path.basename(exe)))
rec = os.path.join(tmp, "Portals - Recibidos")
proc = subprocess.Popen([os.path.join(tmp, os.path.basename(exe)), "--segundo-plano"], cwd=tmp)
fallos = []


def ok(cond, que):
    print(("  ✓ " if cond else "  ✗ ") + que)
    if not cond:
        fallos.append(que)


def ip_red():
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    try:
        s.connect(("10.255.255.255", 1))
        return s.getsockname()[0]
    finally:
        s.close()


def pc(ruta):
    return json.load(urllib.request.urlopen("http://127.0.0.1:8765" + ruta))


def huella(p):
    return hashlib.sha256(open(p, "rb").read()).hexdigest()


def esperar(cond, seg=30):
    t = time.time()
    while time.time() - t < seg:
        if cond():
            return True
        time.sleep(0.2)
    return False


try:
    for _ in range(50):
        try:
            pc("/api/estado")
            break
        except Exception:
            time.sleep(0.2)
    origen = f"http://{ip_red()}:8765"
    datos = os.path.join(tmp, "datos")
    os.makedirs(datos)
    for nombre, tam in [("video.mp4", 30_000_000), ("foto.jpg", 3_000_000), ("vacío.txt", 0)]:
        with open(os.path.join(datos, nombre), "wb") as f:
            f.write(os.urandom(tam))

    with sync_playwright() as p:
        nav = p.chromium.launch()
        errores = []

        print("Ordenador")
        pagPC = nav.new_page(viewport={"width": 1280, "height": 800})
        pagPC.on("pageerror", lambda e: errores.append("PC: " + str(e)))
        pagPC.goto("http://127.0.0.1:8765/")
        pagPC.wait_for_timeout(1500)
        ok(pagPC.is_visible("#qr"), "muestra el QR")

        print("Móvil")
        ctx = nav.new_context(viewport={"width": 390, "height": 844}, locale="es-ES",
                              user_agent="Mozilla/5.0 (Linux; Android 15) Mobile")
        m = ctx.new_page()
        m.on("pageerror", lambda e: errores.append("Móvil: " + str(e)))
        m.on("dialog", lambda d: d.accept())
        m.goto(origen + "/?c=" + pc("/api/estado")["codigo"])
        m.wait_for_timeout(1500)
        ok(m.is_visible("#vistaApp"), "se empareja con el QR")
        ok(m.is_visible("#btnFoto") and m.is_visible("#btnAudio"), "botones de foto, vídeo y audio")
        ok(m.is_visible("#consejoMovil"), "cartel de primer uso en el móvil")

        m.set_input_files("#entrada", [os.path.join(datos, n) for n in ("video.mp4", "foto.jpg", "vacío.txt")])
        llegaron = esperar(lambda: all(os.path.exists(os.path.join(rec, n)) for n in ("video.mp4", "foto.jpg", "vacío.txt")))
        ok(llegaron and all(huella(os.path.join(rec, n)) == huella(os.path.join(datos, n)) for n in ("video.mp4", "foto.jpg", "vacío.txt")),
           "tres archivos llegan idénticos (también uno vacío)")

        # Envío lento para poder pausarlo y cancelarlo.
        cdp = ctx.new_cdp_session(m)
        cdp.send("Network.enable")
        cdp.send("Network.emulateNetworkConditions", {"offline": False, "latency": 5, "downloadThroughput": -1, "uploadThroughput": 4_000_000})
        os.remove(os.path.join(rec, "video.mp4"))
        m.set_input_files("#entrada", os.path.join(datos, "video.mp4"))
        m.wait_for_timeout(2000)
        ok(m.eval_on_selector("#btnPrueba", "b => b.disabled"), "la prueba de velocidad se bloquea durante un envío")
        m.click("#transf >> text=Pausar")
        m.wait_for_timeout(1000)
        ok("pausa" in m.inner_text("#transf .tr .m").lower(), "se pausa")
        cdp.send("Network.emulateNetworkConditions", {"offline": False, "latency": 0, "downloadThroughput": -1, "uploadThroughput": -1})
        m.click("#transf >> text=Reanudar")
        ok(esperar(lambda: os.path.exists(os.path.join(rec, "video.mp4"))) and huella(os.path.join(rec, "video.mp4")) == huella(os.path.join(datos, "video.mp4")),
           "se reanuda y llega idéntico")

        cdp.send("Network.emulateNetworkConditions", {"offline": False, "latency": 5, "downloadThroughput": -1, "uploadThroughput": 3_000_000})
        m.set_input_files("#entrada", os.path.join(datos, "video.mp4"))
        m.wait_for_timeout(2000)
        m.locator("#transf .tr").first.locator("text=Cancelar").click()
        m.wait_for_timeout(1500)
        ok(not glob.glob(os.path.join(rec, ".portals-*")) and len(glob.glob(os.path.join(rec, "video*"))) == 1, "al cancelar no queda nada a medias")
        cdp.send("Network.emulateNetworkConditions", {"offline": False, "latency": 0, "downloadThroughput": -1, "uploadThroughput": -1})

        # El ordenador sin espacio: el móvil lo explica y no reintenta sin fin.
        m.route("**/api/subida", lambda r: r.fulfill(status=507, content_type="application/json", body='{"error":"sin-espacio"}') if r.request.method == "POST" else r.continue_())
        m.set_input_files("#entrada", os.path.join(datos, "foto.jpg"))
        m.wait_for_timeout(1500)
        ok("espacio" in m.inner_text("#transf .tr .m"), "sin espacio en el ordenador: lo explica")
        m.unroute("**/api/subida")

        m.click("[role=tab][data-tab=texto]")
        m.fill("#nuevoTexto", "hola desde el móvil")
        m.click("#enviarTexto")
        ok(esperar(lambda: any(t["texto"] == "hola desde el móvil" for t in pc("/api/estado")["textos"]), 5), "portapapeles compartido")

        # El ordenador envía al móvil: le aparece y lo guarda con un toque.
        pagPC.wait_for_timeout(2600)
        ok(not pagPC.is_visible("#consejoPC") and pagPC.is_visible("#para"), "el ordenador ofrece enviar al móvil")
        pagPC.set_input_files("#entrada", os.path.join(datos, "foto.jpg"))
        m.wait_for_selector("#entregas .fila", timeout=15000)
        with m.expect_download() as dl:
            m.click("#entregas a")
        ok(huella(dl.value.path()) == huella(os.path.join(datos, "foto.jpg")), "el móvil guarda lo que le envía el ordenador")
        ok(esperar(lambda: not m.is_visible("#entregas"), 8), "el aviso desaparece tras guardarlo")
        ok(not m.is_visible("#consejoMovil"), "el cartel del móvil se va tras el primer envío")
        pagPC.click("#tab-historial")
        pagPC.wait_for_timeout(1200)
        hist = pagPC.inner_text("#listaHist")
        ok(all(any(x in hist for x in par) for par in (("Descargado por Android", "Downloaded by Android"), ("Enviado a Android", "Sent to Android"), ("De Android", "From Android"))),
           "historial en el ordenador")

        m.click("#vistaApp [data-idioma=en]")
        ok(m.inner_text("#enviarTit") == "Send photos and files", "cambio de idioma")

        pagPC.wait_for_timeout(3000)
        ok("Android" in pagPC.inner_text("#dispositivos"), "el ordenador ve el dispositivo")
        ok(not errores, "sin errores en las páginas" + (": " + "; ".join(errores) if errores else ""))
        nav.close()
finally:
    proc.terminate()
    try:
        proc.wait(5)
    except Exception:
        proc.kill()
    shutil.rmtree(tmp, ignore_errors=True)

print("\n" + ("Todo bien." if not fallos else f"{len(fallos)} fallo(s)."))
sys.exit(1 if fallos else 0)
