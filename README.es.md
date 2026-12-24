<!-- README.es.md -->
<!-- README en español de dsrnet-sentinel, herramienta de observabilidad de red para Linux. -->
<!-- Enlazado con README.md; mantener ambos sincronizados. -->

# dsrnet-sentinel

Español · [English](README.md)

**dsrnet-sentinel** es una herramienta independiente de observabilidad de red
para Linux: un demonio en segundo plano que recoge métricas y evalúa reglas de
alerta de forma continua, un almacén SQLite que conserva el historial y los
eventos, y una CLI para consultar, generar informes y exportar.

Es un rediseño desde cero del plugin de DMS `dsr-network-analyzer`,
desacoplado de cualquier entorno de escritorio. El producto no es la interfaz,
sino el motor.

## Estado

**Fases 0–11 completadas (motor, GUI nativa, análisis de tráfico, diagnóstico,
Wi-Fi, seguridad, estadísticas, optimización y estabilidad, interactividad y
experiencia de usuario, temas y personalización, temas ilustrados y pulido de
Acerca de, experiencia y accesibilidad).** El demonio, el CLI y la aplicación
de escritorio funcionan con datos reales. La fase 9 añadió cinco bases
ordenadas por luminosidad con modo automático del sistema, 17 paletas de acento,
más opciones de interfaz, gráfica de procesos por RAM/CPU/red/disco con
resaltado enlazado, tarjetas de Acerca de con Instagram y el easter egg del
avatar. La fase 10 corrigió los botones de enlace y las tarjetas sociales de
Acerca de (estilo de `GtkLinkButton`), añadió fondos ilustrados libres de
derechos con degradados de transparencia y motivos Cairo a los 13 temas extra
de cultura popular, retiró Terminal, sumó Dark Souls, Metal Gear, Call of Duty
y Assassin's Creed, y dio colores más sólidos y vivos en todos los temas. La
fase 11 añade paleta de comandos y atajos de teclado, perfiles de apariencia
integrados y personalizados, exportación de gráficas en PNG y al portapapeles,
umbrales visuales configurables en las gráficas de tráfico y latencia, y filas
y controles de exportación accesibles.

El módulo HostPOS WiFi (fase 12) añade administración completa de punto de acceso dentro de la misma aplicación, con integración real con las herramientas del sistema, políticas de acceso, DHCP, límites de velocidad, estadísticas y diagnóstico, y estados honestos de capacidad cuando faltan hardware, herramientas o permisos.
El sistema de temas especiales amplía el catálogo a 22 temas con USA, Cuba, Comunismo, DEXTER, Money, GTA6, JAPON, España y Toxic, y añade un menú de canje en Configuración tras el easter egg del avatar: escribir el nombre de un tema desbloquea solo ese tema y lo guarda en `gui.json`.

## Qué hace

- **Monitorización de tráfico**: tasas de rx/tx por interfaz desde
  `/proc/net/dev`, filtrado de interfaces virtuales, detección de
  intermitencias (*flapping*) e historial.
- **Diagnóstico de conectividad**: ping ICMP (con alternativa TCP), tiempo de
  resolución DNS, comprobaciones HTTP(S) e inspección de rutas y puerta de
  enlace.
- **Diagnóstico interactivo**: ping, traceroute/tracepath, consulta DNS, whois,
  escáner de puertos TCP (con confirmación expresa de autorización), IP/geo,
  test de velocidad, comprobación SSL/TLS y cabeceras HTTP desde la aplicación
  de escritorio, con ejecución en segundo plano y resultados copiables.
- **Análisis Wi-Fi**: estado del enlace inalámbrico (SSID, BSSID, canal,
  frecuencia, señal, seguridad y velocidad) y escaneo de redes cercanas con
  `iw` y alternativa `nmcli`; la disponibilidad depende del hardware y de los
  permisos.
- **HostPOS WiFi (administración de punto de acceso)**: páginas separadas en
  la barra lateral: Dashboard, Dispositivos, Conexiones, Control de Acceso
  (Blacklist y Whitelist), Configuración de WiFi y Red, Velocidad, Tráfico y
  Estadísticas y Registro y Diagnóstico. El AP compartido WPA2-PSK + DHCP
  básico funciona con NetworkManager (`nmcli` y permisos polkit del grupo
  `wheel`) sin `hostapd` ni `sudo` sin contraseña; las funciones avanzadas usan
  hostapd, dnsmasq, nftables, tc e iw reales cuando están disponibles y con
  permisos. Declara con honestidad el backend y los estados `available`,
  `needs_config`, `needs_permissions`, `unsupported` o `unavailable` cuando
  faltan herramientas, permisos o hardware.
- **Monitor de seguridad**: clasifica los sockets abiertos (escucha, entrantes,
  salientes, locales) y genera observaciones heurísticas con motivos
  explícitos; nunca presenta sospechas como amenazas confirmadas.
- **Estadísticas históricas**: intervalos por minuto/hora/día de tráfico de
  interfaz y resultados de pruebas, desglose por interfaz y por destino
  (IP/host/URL), picos, eventos y exportación CSV/JSON desde la app y con
  `sentinel stats`. El tráfico histórico por aplicación y por protocolo de
  transporte no se persiste; las páginas en vivo Conexiones, Seguridad,
  Paquetes y Protocolos cubren ese desglose.
- **Descubrimiento en la LAN**: escaneo ARP con alternativas (`ip neigh`,
  `/proc/net/arp`), eventos de aparición y desaparición de dispositivos y
  Wake-on-LAN.
- **Registro de eventos**: eventos discretos con inicio y fin, severidad,
  etiquetas, correlación y deduplicación.
- **Motor de alertas**: reglas declarativas en TOML con periodos de enfriamiento
  y de silencio; notificadores intercambiables (stdout, webhook, notify-send).
- **Contabilidad de consumo**: consumo diario y mensual por interfaz y
  proyecciones, resistente a reinicios mediante `boot_id`.
- **Informes**: informe unificado en Markdown o JSON; `/metrics` de Prometheus
  opcional.
- **Geolocalización e IP pública**: enriquecimiento opcional (desactivado por
  defecto).
- **Operación**: integración con `systemd --user`, modo en primer plano para
  contenedores y alternativas documentadas con `CAP_NET_RAW` y
  `ping_group_range`.

## Arquitectura

Dos binarios del núcleo comparten un mismo conjunto de paquetes; un tercer
binario opcional añade la GUI nativa de escritorio:

| Binario               | Función                                                       |
|-----------------------|---------------------------------------------------------------|
| `sentineld`           | Demonio: recoge métricas, evalúa reglas y las almacena.       |
| `sentinel`            | CLI: consulta, genera informes y exporta.                     |
| `dsrnet-sentinel-app` | GUI nativa GTK 4 opcional (`make app`; CGO).                  |

```text
modules/
  cmd/        puntos de entrada (sentinel, sentineld)
  domain/     tipos centrales, sin E/S
  platform/   acceso al sistema operativo
  netdev/     tráfico de interfaces
  probe/      diagnóstico de conectividad
  diagnostics/ herramientas interactivas de diagnóstico de red
  security/   clasificación de sockets y observaciones explícitas de seguridad
  stats/      estadísticas históricas y exportación CSV/JSON
  devices/    descubrimiento en la LAN
  store/      persistencia en SQLite
  alerts/     reglas y notificadores
  usage/      contabilidad de consumo
  report/     informes y exportación
  config/     carga de configuración
  cmdutil/    utilidades compartidas por los comandos
  tui/        interfaz de terminal
  dashboard/  modelo de lectura compartido por las interfaces
  hotspot/    gestión de hotspot HostPOS WiFi y políticas
  app/        GUI nativa de escritorio (GTK) (make app; sentinel gui)
pkg/          paquetes públicos
docs/         documentación
scripts/      comprobaciones del repositorio
testdata/     datos de prueba
```

## Compilar desde el código

Requisitos: Go 1.26 o posterior y GNU Make (Git Bash en Windows).
`make test` necesita además un compilador de C; `make app` necesita los archivos
de desarrollo de GTK 4 y un compilador de C; `make lint`, golangci-lint v2.

```bash
make build
./dist/sentinel
./dist/sentineld
```

| Objetivo       | Acción                                 |
|----------------|----------------------------------------|
| `make build`   | Compila ambos binarios del núcleo en `dist/`. |
| `make app`     | Compila la GUI nativa (necesita GTK 4 y CGO). |
| `make gui`     | Compila todo y abre la GUI nativa.     |
| `make test`    | Ejecuta las pruebas con `-race`.       |
| `make vet`     | Ejecuta `go vet`.                      |
| `make lint`    | Ejecuta golangci-lint.                 |
| `make headers` | Comprueba las cabeceras de archivo.    |
| `make clean`   | Elimina `dist/`.                       |

La GUI nativa es **Network Inspector**, un binario opcional separado
(`dist/dsrnet-sentinel-app`), compilado con CGO contra GTK 4; los binarios
`sentinel` y `sentineld` siguen siendo `CGO_ENABLED=0`. Ábrela con
`sentinel gui` o ejecuta el binario directamente. El menú lateral se agrupa en
Monitoreo (Resumen, Red, Conexiones, Dispositivos, Procesos, Rutas,
Caché ARP / NDP, Estadísticas), Tráfico (Tráfico, Paquetes, Protocolos, PCAP),
Análisis (Eventos, Seguridad, Diagnóstico, Wi-Fi) y Aplicación
(Configuración, Acerca de). Incluye gráficas de tráfico y latencia expandibles, tarjetas de
direcciones IP agrupadas con copia en un clic, tarjetas de dispositivos con
botón de copia y el modelo que cada dispositivo anuncia por UPnP/mDNS (el
fabricante aparece si se activa `resolve_vendors`), captura y análisis de
paquetes en vivo (socket `AF_PACKET`; requiere
root o `CAP_NET_RAW`), estadísticas por protocolo, gestión de archivos PCAP
clásicos y diagnóstico interactivo (ping, traceroute/tracepath, DNS, whois,
escáner de puertos, IP/geo, test de velocidad, TLS y cabeceras HTTP) con
resultados copiables; la consulta de IP respeta `privacy.geo`, una página
Wi-Fi con enlaces actuales y escaneo en segundo plano, y una página Seguridad
con clasificación de sockets y observaciones explícitas. La página
Estadísticas muestra el histórico por minuto/hora/día con gráfica de tráfico,
desglose por interfaz y destino, picos, una nota explícita sobre los límites
de los datos persistidos y exportación CSV/JSON. Una única página
Configuración reúne apariencia, opciones, actualización e idioma: cinco bases
ordenadas por luminosidad (Claro, Sepia, Gris, Oscuro y OLED negro puro) más
un modo Automático que sigue el esquema de color del sistema, cada una con 17
paletas de acento, círculos de color reales y opciones seleccionadas resaltadas
con el color de acento. Entre las opciones nuevas están la interfaz compacta,
reducir animaciones, relleno bajo las gráficas, iniciar en pausa e intervalos
de refresco de 1, 2, 5, 10 o 30 segundos. Red, Procesos y Tráfico sustituyen
las barras proporcionales por valores numéricos claros, y la página de procesos
añade una gráfica circular interactiva seleccionable por RAM, CPU, red o disco
con leyenda al lado; al pasar el cursor por una porción se resaltan en la lista
los procesos correspondientes y cada fila muestra CPU %, red y disco. Las gráficas de líneas usan curvas suaves con relleno corregido, margen
superior proporcional para que los picos y las líneas de cuadrícula no se
salgan de la caja y datos interactivos al pasar el cursor o fijar con un clic,
y las circulares resaltan la porción bajo el cursor. Las gráficas de tráfico,
latencia y estadísticas ofrecen exportación PNG a la carpeta `exports/` del
directorio de datos de la aplicación (el tooltip de PNG muestra la ruta exacta)
y copia al portapapeles; Configuración permite dibujar líneas de referencia
discontinuas opcionales de tráfico (MiB/s) y latencia (ms), ampliando la escala
vertical si hace falta para que el umbral siga visible. `Ctrl+K` abre una
paleta de comandos para saltar a cualquier página o ejecutar actualizar, pausar
y ayuda; `F1` muestra la referencia de atajos de teclado. Configuración incluye
cuatro perfiles de apariencia integrados y permite guardar el tema y las
opciones actuales como perfiles personalizados con nombre, todos persistidos en
`gui.json`. Las páginas se reorganizan en torno a los bloques
más útiles, con buscador en conexiones, procesos, rutas, vecinos,
dispositivos, eventos, paquetes, protocolos y redes Wi-Fi, ordenación de
procesos, botones de copia, pausa/reanudar en la cabecera y vaciado del búfer.
Protocolos añade una gráfica circular de tráfico con leyenda lateral. La
página Acerca de muestra la foto de perfil de GitHub recortada en un marco
redondeado, tarjetas homogéneas de GitHub, Telegram e Instagram con iconos y
texto centrados y descripciones accesibles, biografía y tarjetas de funciones;
pulsar diez veces la foto del desarrollador la hace girar una vuelta sin
ocultarla y desbloquea un menú de canje y 22 temas ilustrados de cultura
popular (Matrix, Evangelion, Berserk, Naruto, One Piece, Cyberpunk, Vaporwave,
Dragon Ball, Zelda, Dark Souls, Metal Gear, Call of Duty, Assassin's Creed,
USA, Cuba, Comunismo, DEXTER, Money, GTA6, JAPON, España y Toxic). En
Configuración, escribir el nombre de un tema en la tarjeta de canje desbloquea
solo ese tema y lo guarda. Cada tema
extra pinta su fondo ilustrado libre de derechos tras superficies
translúcidas, con degradados de transparencia y motivos procedurales Cairo,
tanto a ventana completa como en la banda de Acerca de; las fuentes y
licencias están en [créditos de recursos](modules/app/assets/CREDITS.md). La
interfaz está en español e inglés y las preferencias se
guardan en `gui.json` junto a `config.toml`. Los snapshots y las lecturas vivas
del host (sockets, procesos, rutas, vecinos e interfaces Wi-Fi) se ejecutan
fuera del hilo GTK y en paralelo con la carga del almacén para que la interfaz
siga respondiendo al cambiar de panel; una caché de uso y un índice por marca
de tiempo aceleran los refrescos periódicos. La carga de PCAP lee el archivo en
flujo y retiene solo los 500 paquetes más recientes en memoria, con cada
registro limitado a 1 MiB, para que las capturas grandes no agoten la memoria.
Los resultados de los escaneos Wi-Fi están protegidos por una guarda de
secuencia que descarta callbacks obsoletos. El avance se sigue en
`DEVELOPMENT_PROGRESS.md`.

El módulo **HostPOS WiFi** se divide en páginas independientes en la barra
lateral: Dashboard, Dispositivos, Conexiones, Control de Acceso (Blacklist y
Whitelist), Configuración de WiFi y Red, Velocidad, Tráfico y Estadísticas, y
Registro y Diagnóstico. Usa herramientas reales del host y muestra estados
honestos (`available`, `needs_config`, `needs_permissions`, `unsupported`,
`unavailable`) cuando falta hardware, herramientas o permisos; nunca inventa
datos ni simula un AP activo. Si NetworkManager autoriza `wifi.share.protected`
y `settings.modify.system` (normalmente al grupo `wheel` vía polkit) y existe
`nmcli`, HostPOS crea un perfil AP compartido (`hostpos-wifi-<adaptador>`) sin
necesitar `hostapd` ni `sudo` sin contraseña: funcionan WPA2-PSK, SSID, canal,
gateway/subred/pool DHCP/concesión; el DNS personalizado usa el DNS del sistema
y las reservas DHCP se rechazan con un mensaje claro. Funciones avanzadas
(WPA3, mixto, red abierta, SSID oculto, doble banda, anchos >20 MHz, límites de
velocidad, control de acceso/aislamiento con nftables, DNS personalizado,
reservas) requieren la ruta opcional hostapd + dnsmasq + nftables + iproute2 con
root o `sudo` sin contraseña, y se informa cuando no está disponible. El
historial y las estadísticas se guardan en una base SQLite propia del módulo
(`hotspot.db`).

Linux es la plataforma objetivo. Los binarios de Windows se compilan para
mantener el código portable.

## Documentación

- [Reglas del proyecto](rules.md)
- [Convenciones](docs/CONVENTIONS.md)
- [Instalación](docs/INSTALL.md)
- [Permisos](docs/PERMISSIONS.md)
- [Referencia del CLI](docs/CLI.md)
- [Interfaz de terminal](docs/TUI.md)
- [Descubrimiento en la LAN](docs/LAN.md)
- [Privacidad](docs/PRIVACY.md)
- [Créditos de fondos de temas](modules/app/assets/CREDITS.md)

## Licencia

[MIT](LICENSE)
