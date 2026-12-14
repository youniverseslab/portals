# Portals

**Abre un portal entre tus dispositivos.** Pasa fotos, vídeos y archivos del móvil al ordenador, y al revés, incluso sin Wi‑Fi ni internet. Sin nube, sin cuentas y sin instalar nada en el móvil. Gratis.

*Open a portal between your devices. Move photos, videos and files from your phone to your computer, and back, even without Wi‑Fi or internet. No cloud, no accounts and nothing to install on your phone. Free.*

👉 **https://youniversesvideo.github.io/portals/**

## Descargar

| Sistema | Archivo |
|---|---|
| Windows | [Portals.exe](https://github.com/youniversesvideo/portals/releases/latest/download/Portals.exe) |
| Mac y Linux | [Portals-todos-los-sistemas.zip](https://github.com/youniversesvideo/portals/releases/latest/download/Portals-todos-los-sistemas.zip) |

Cada versión incluye también `SHA256SUMS.txt`, con la huella de cada archivo para comprobar que la descarga está completa y sin alterar. En Windows: `certutil -hashfile Portals.exe SHA256`; en Mac y Linux: `shasum -a 256 Portals.exe`. El resultado debe coincidir con el de `SHA256SUMS.txt`.

No hace falta instalarlo: es un solo archivo. En el móvil no hay que instalar nada, porque se usa desde el navegador.

La primera vez, Windows puede mostrar el aviso **"Windows protegió su PC"**. Sale porque el programa es nuevo y no tiene firma de pago. Pulsa **Más información** y luego **Ejecutar de todas formas**. Solo pasa una vez en cada ordenador.

## Cómo funciona

1. **Abre Portals** en el ordenador. Aparece su icono junto al reloj y una página con un código QR.
2. **Escanea el QR** con el móvil, conectado a la misma Wi‑Fi o por cable. Ese móvil queda recordado.
3. **Envía** archivos desde cualquiera de los dos.

## Qué incluye

- Archivos de cualquier tipo y tamaño, sin compresión, enviando varios trozos a la vez. Cada trozo se comprueba al llegar (CRC32) y se reenvía si algo no cuadra, así que el archivo llega idéntico.
- Por Wi‑Fi, por el punto de acceso del móvil o por cable USB (Android), lo más rápido: más de 40 MB/s. Eliges la conexión en el ordenador y escaneas su QR (cada conexión tiene el suyo); si el móvil ya tenía Portals abierto, se pasa solo.
- Tarjetas SD y pendrives: aparecen solos en tus dispositivos, con miniaturas de las fotos de cámara (JPG y RAW de Canon CR2/CR3).
- Botones de Foto, Vídeo y Audio en el móvil: haz la foto, graba el vídeo o una nota de voz y se envía al momento.
- Pausa, reanuda o cancela cualquier envío o descarga, con detalles en directo (velocidad, tiempo restante, trozos verificados).
- Envíos que se reanudan si se corta la conexión. Si se apaga el Wi‑Fi y el móvil está conectado por cable, cambia sola a la otra conexión.
- Envía desde el ordenador al móvil: le aparece un aviso para guardarlo con un toque.
- Historial de lo enviado y recibido, guardado solo en tu ordenador.
- Descarga de varios archivos a la vez en un ZIP.
- Carpetas y discos compartidos opcionales, de solo lectura, o para recibir en ellos directamente lo que envíes.
- Portapapeles compartido entre dispositivos.
- Avisos del sistema al recibir algo.
- En Windows, opción de arrancar con el sistema.
- En español e inglés.

## Privacidad

- Los archivos van directamente de un dispositivo a otro por tu red. No pasan por internet ni por ningún servidor.
- Cada código QR vale una sola vez y caduca a los 5 minutos.
- Cada dispositivo tiene su propia llave, y se puede olvidar en cualquier momento.
- Hay una opción de conexión cifrada (HTTPS) para redes Wi‑Fi públicas.
- La cámara y el micrófono solo se usan cuando pulsas Foto, Vídeo o Audio.

## Preguntas frecuentes

**¿Necesita internet o Wi‑Fi?** Ninguno de los dos. Basta con que el móvil y el ordenador estén conectados entre sí: por tu Wi‑Fi, o conectando el ordenador al punto de acceso del móvil. Los archivos no salen a internet, así que no gastan datos.

**¿Tiene que estar encendido el ordenador?** Sí. Portals no guarda nada en ningún servidor, así que el ordenador tiene que estar encendido y con Portals abierto.

**¿Funciona con varios dispositivos?** Sí. Se pueden conectar todos los que quieras.

**¿Puedo grabar un audio?** Sí, con el botón Audio del móvil. Con la conexión cifrada activada se graba dentro de Portals; si no, se abre la grabadora del móvil.

## Código

Portals está escrito en Go, sin dependencias externas, y la interfaz es una página web (carpeta `web/`) incluida dentro del propio programa. Para compilarlo hace falta Go 1.24 o superior:

```
go build -trimpath -ldflags "-s -w" .
```

Pruebas automáticas (se ejecutan en Windows, Mac y Linux con cada cambio):

```
go test ./...
python3 pruebas/navegador.py ./portals   # de punta a punta, con Playwright
```

## Licencia

Portals es software libre: puedes usarlo, estudiarlo, modificarlo y compartirlo bajo los términos de la [GNU General Public License, versión 3 o posterior](LICENSE). Si distribuyes una versión modificada, también debe ser software libre bajo la misma licencia y con su código disponible.

Copyright © 2026 YOUNIVERSES. Tipografías Geist y Geist Mono (SIL Open Font License).

Más información en [Privacidad y términos](https://youniversesvideo.github.io/portals/legal.html).

---

Portals forma parte de [YOUNIVERSES](https://youniversesvideo.github.io/).
