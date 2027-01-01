# Shir o Khorshid — Escritorio (Linux + Windows) — v33

[English](README.md) · [فارسی](README.fa.md) · [Русский](README.ru.md) · [中文](README.zh.md)

Versión de escritorio en Go + Gio de la aplicación Android
[Shir o Khorshid](https://github.com/shirokhorshid/shirokhorshid-android)
(cliente no oficial de Psiphon, GPL-3.0). Un binario independiente por
sistema operativo: el núcleo de túnel de Psiphon
([shirokhorshid/psiphon-tunnel-core](https://github.com/shirokhorshid/psiphon-tunnel-core))
y [zeptun](https://github.com/Noisemux/zeptun) están integrados en el
binario y se extraen a la carpeta de configuración en el primer inicio.
No hace falta instalación aparte.

Ruta de conexión: **núcleo Psiphon → SOCKS5 local → zeptun (TUN) → VPN para todo el sistema**.
Un segundo modo, **Solo proxy**, expone el proxy SOCKS5/HTTP local sin
cambiar las rutas del sistema y sin derechos de administrador.

La interfaz, los valores predeterminados y el comportamiento de conexión
siguen la aplicación Android: conexión con un clic con los valores
predeterminados de Android, servidores fijados e historial, preajustes de
protocolo de conexión (Automático / Directo / CDN Fronting / Conduit /
Personalizado), modo Beast con intentos en paralelo, reserva de Conduit y
rechazo de proxies en países censurados. El idioma de la interfaz es inglés
por defecto; persa, ruso, chino y español se pueden elegir en
Opciones → Más opciones → Idioma.

## Novedades de v31

- Proxy ascendente corregido: ahora acepta `host:port`,
  `user:pass@host:port`, `host:port:user:pass` y URL
  `http://` / `socks5://` / `socks4a://` (sin prefijo es HTTP, como
  en la app Android de referencia). Las credenciales con caracteres
  especiales se codifican automáticamente, un valor no válido se
  avisa antes de conectar en vez de fallar en silencio, y el registro
  muestra solo `scheme://host:port`, sin credenciales.

## Ejecutar

```
# Linux (ejecuta sin sudo; la contraseña de administrador para zeptun se pide al conectar)
./shir-o-khorshid-linux-amd64
# Windows: clic derecho → Ejecutar como administrador (Wintun + rutas)
shir-o-khorshid-windows-amd64.exe
```

Modos sin GUI para pruebas: `--version`, `--check` (elementos del núcleo que
faltan), `--print-core-config` (configuración del núcleo generada en JSON).
Ajustes: `~/.config/shir-o-khorshid/settings.json` (Linux) /
`%APPDATA%\ShirOKhorshid\settings.json` (Windows), modo 0600.
Registro: `~/.config/shir-o-khorshid/shir-o-khorshid.log`
(Windows: `%APPDATA%\ShirOKhorshid\shir-o-khorshid.log`).

En Linux la aplicación instala su archivo desktop y su icono en
`~/.local/share` para que la barra de tareas/el dock muestre el icono en
GNOME, MATE, KDE, XFCE y otros, tanto en Wayland como en X11. Si el
escritorio no tiene bandeja del sistema, la aplicación funciona sin ella.

## Actualizaciones

Al iniciar, la aplicación comprueba la última versión de
[FossilizedProgrammer/shirokhorshid-pc](https://github.com/FossilizedProgrammer/shirokhorshid-pc)
en GitHub y te avisa en la aplicación si hay una versión más nueva; el botón
"Descargar actualización" abre la página de la versión. La comprobación
manual está en Opciones → Buscar actualizaciones. La aplicación nunca
descarga ni instala nada por sí misma.

## Compilar desde el código fuente

Requiere Go 1.26+; en Linux, para Gio:
`libwayland-dev libx11-dev libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libffi-dev libxcursor-dev libvulkan-dev gcc pkg-config`

```
sh scripts/fetch-engines.sh   # compila el núcleo desde el código + zeptun oficial
sh scripts/build.sh           # dist/shir-o-khorshid-{linux,windows}-amd64
```

O usa GitHub Actions (`.github/workflows/build.yml`). El zip de la versión
contiene binarios listos; el código fuente dentro del zip omite
`assets/bin` (tamaño): el script anterior los recompila/descarga.

## Licencia

Este proyecto es un derivado **GPL-3.0** (ver LICENSE), basado en
Shir o Khorshid y Psiphon (ambos GPL-3.0). zeptun tiene licencia MIT;
wintun.dll tiene su propia licencia. Las fuentes Noto Sans Arabic y
Noto Sans SC (subconjunto) están bajo la SIL Open Font License 1.1.

## Probado / no probado

Probado: pruebas unitarias de Go, compilaciones de ambos binarios, GUI de
Linux bajo Xvfb, `--version` / `--check` y conexiones reales en redes con
filtrado fuerte (desde v23). No probado aquí: ejecutar el binario de Windows
en una máquina Windows real (solo compilación cruzada y comprobación PE).
