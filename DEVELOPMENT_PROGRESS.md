# Network Inspector — Development Progress

> Documento central de seguimiento del desarrollo. Se actualiza **siempre** que una
> funcionalidad se comienza, se modifica, se completa o se bloquea. Ninguna
> herramienta se marca como completada sin implementación real probada.

- **Última actualización:** 2026-12-24
- **Fase actual:** Fase 12 — HostPOS WiFi y temas especiales (completada); fases 0–11 completadas
- **Última tarea completada:** Canje de temas especiales uno por uno tras el easter egg y nueve temas nuevos (USA, Cuba, Comunismo, DEXTER, Money, GTA6, JAPON, España y Toxic); corrección del bloqueo inicial de la GUI y optimización de uso
- **Herramienta en desarrollo:** Ninguna (fases 0–11, módulo HostPOS WiFi y temas especiales completados)
- **Próxima acción concreta:** Mantenimiento y correcciones que surjan del uso real; no quedan fases de desarrollo pendientes

---

## 1. Nombre del proyecto

**Network Inspector** (aplicación de escritorio). El repositorio y el motor de
monitorización se llaman **dsrnet-sentinel**: el daemon `sentineld` recoge las
métricas y el CLI `sentinel` las consulta; la aplicación de escritorio
`dsrnet-sentinel-app` las presenta.

## 2. Descripción general

Network Inspector es una herramienta de código abierto orientada a la
inspección, monitorización, diagnóstico y análisis de redes. Reúne diferentes
utilidades de administración y análisis de tráfico en una interfaz modular,
moderna y fácil de utilizar.

El motor (dsrnet-sentinel) ya existe y funciona: un daemon en segundo servicio
(`sentineld`, servicio systemd de usuario) muestrea interfaces, ping, WAN,
dispositivos LAN y geolocalización, y guarda todo en SQLite. La aplicación de
escritorio es de **solo lectura** sobre esa base de datos: nunca inicia ni
detiene el daemon.

## 3. Objetivos principales

1. Una sola aplicación de escritorio que reúna inspección, diagnóstico,
   monitorización y análisis de red (referencias: Wireshark, GlassWire, TCPView).
2. Interfaz moderna por pestañas, con bloques independientes con título,
   descripción, estado y datos reales.
3. Actualización en tiempo real centralizada (1 s por defecto, configurable).
4. Herramientas reales sobre datos reales: nada de datos simulados presentados
   como reales; los estados vacíos se explican en lenguaje claro.
5. Seguridad: sin privilegios root innecesarios, sin comandos arbitrarios,
   entradas validadas y escaneos solo sobre sistemas propios o autorizados.
6. Código modular y mantenible siguiendo las reglas del proyecto (ver `rules.md`).

## 4. Arquitectura del proyecto

```
sentineld (daemon, servicio systemd --user)
   │  escribe
   ▼
SQLite (telemetry.db) ── lectura ──► dashboard  (modelo de lectura compartido)
   ▲                                      │
   └────────────── modules/store ─────────┤
                                          ├─► sentinel tui   (terminal)
                                          └─► Network Inspector (app GTK)
```

- **modules/daemon**: bucle de muestreo y reglas de eventos/alertas.
- **modules/store**: único paquete con SQL; lector de solo lectura para la GUI
  y consultas agregadas (intervalos, grupos por etiqueta, extremos y deltas de
  contadores) para las estadísticas.
- **modules/dashboard**: modelo de lectura compartido (`Snapshot`) que alimenta
  a la TUI y a la GUI; formatea bytes/velocidades.
- **modules/app**: aplicación de escritorio nativa (módulo Go anidado separado).
  - `gtkui/`: binding GTK 4 mínimo escrito a mano (cgo), solo los widgets que
    se usan (incluye transición `GtkStack`, `Avatar` redondeado con recorte y
    giro, `Motif` y `Backdrop` con imagen embebida, degradados y motivos para
    temas extra, `Overlay`, `FrameAdd`, detección del esquema de color del
    sistema y `GtkLinkButton` con hijo). Se descartó gotk4: su primer build
    tardaba >35 min.
  - `main.go`: abre config + store de solo lectura (igual que el CLI).
  - `window.go`: ventana, sidebar/pestañas, refresco central en segundo plano,
    avatar de GitHub, transición entre páginas, CSS y aplicación de temas.
  - `live.go`: recolección concurrente en segundo plano de sockets, procesos,
    rutas, vecinos e interfaces Wi-Fi (timeout de 3 s por fuente), en paralelo
    con la apertura/carga del store; la GUI solo renderiza el snapshot recibido.
  - `sections.go`: builders y actualización de cada sección (widgets reutilizados).
  - `process_chart.go`: agregación pura de procesos por RAM, CPU, red o disco para la gráfica circular (top 8 + «Otros» y porcentajes).
  - `process_usage.go`: cálculo de CPU % por diferencias entre muestras y mezcla de bytes de red por PID.
  - `easter.go`: contador y giro suavizado del easter egg del avatar.
  - `extra_themes.go`: catálogo de 13 temas de cultura popular con su fondo ilustrado, motivo y paleta completa.
  - `assets.go` y `assets/backgrounds/`: fondos JPEG 1280×800 embebidos con `go:embed` y créditos en `assets/CREDITS.md`.
  - `shortcuts.go` y `palette.go`: normalización de teclas, atajos globales, filtrado y navegación de la paleta de comandos y superposición de ayuda de atajos.
  - `profiles.go`: perfiles de apariencia integrados y personalizados, validación/normalización y parseo de umbrales.
  - `chart_export.go`: nombres, tamaños y guardado atómico de PNG de las gráficas en `exports/`.
  - `interact.go`: filtrado de listas por términos, ordenación de procesos y agregación de protocolos para su gráfica circular.
  - `ui_helpers.go`: buscador reutilizable, barra de herramientas y chip de copia.
  - `settings.go`: páginas Configuración (apariencia con bases ordenadas y modo automático, 17 paletas, temas extra, opciones de interfaz, actualización, idioma y origen de datos) y Acerca de (avatar recortado, tarjetas de GitHub/Telegram/Instagram, biografía, funciones, easter egg y banda motif).
  - `avatar.go`: descarga y caché atómica de la foto de perfil de GitHub para
    Acerca de, con marcador neutro si falla.
  - `diagnostics.go`: página Diagnóstico interactivo (9 herramientas reales
    en segundo plano, con copia del resultado).
  - `wifi.go`: página Wi-Fi (enlace actual y escaneo de redes cercanas en
    segundo plano con `gtkui.IdleAdd`).
  - `security.go`: página Seguridad (resumen de sockets, observaciones con
    motivos explícitos y conexiones clasificadas).
  - `stats.go`: página Estadísticas (histórico por intervalo, desglose,
    picos, límites de los datos persistidos y exportación CSV/JSON).
  - `style.go`: hoja de estilos, cinco bases ordenadas por luminosidad (claro,
    sepia, gris, oscuro y OLED), modo automático, 17 paletas con variante para
    cada base, resaltado de opciones seleccionadas, migración de los temas
    antiguos y animaciones CSS de pulsación.
  - `prefs.go`: preferencias del usuario (`gui.json` en el directorio de config).
  - `i18n.go`: catálogo de textos español/inglés.
  - `text.go`: textos según el idioma (fechas relativas, títulos
    de eventos, decimales con coma).
- **modules/diagnostics**: herramientas de diagnóstico de red puras en Go
  (ping, traceroute, DNS, whois, puertos, velocidad, TLS, cabeceras HTTP) con
  dependencias inyectables para pruebas.
- **modules/security**: clasificación pura de sockets y observaciones
  heurísticas con motivos explícitos; nunca afirma que haya una amenaza.
- **modules/stats**: agregación histórica pura sobre el lector del store
  (intervalos minuto/hora/día, desglose por interfaz y destino de pruebas,
  eventos por tipo, picos y exportación CSV/JSON).
- **modules/cmd/sentinel**: CLI (cobra). `sentinel gui` localiza y lanza la app
  de escritorio; `sentinel stats` exporta estadísticas históricas; nunca usa
  E/S de shell fuera de `modules/platform`.
- **modules/platform**: único lugar con acceso al sistema operativo
  (`os/exec`, rutas XDG, `RunForeground`).

### Restricción CGO (decisión técnica registrada)

Los binarios del núcleo (`sentinel`, `sentineld`) se compilan con
`CGO_ENABLED=0` y sin dependencias CGO. La GUI nativa necesita GTK 4 (CGO), así
que vive en un **módulo anidado separado** (`modules/app`) y produce un binario
opcional aparte (`dsrnet-sentinel-app`, `make app`). Excepción documentada en
`rules.md`; el módulo principal no enlaza con CGO.

## 5. Tecnologías utilizadas

| Tecnología | Uso |
|---|---|
| Go 1.26 (`go.mod`) | Lenguaje de todo el proyecto |
| GTK 4 (vía cgo, binding propio mínimo) | GUI de escritorio |
| Bubble Tea / lipgloss | TUI existente (`sentinel tui`) |
| SQLite (modernc, sin CGO) | Persistencia de telemetría |
| cobra | CLI |
| systemd --user | Servicio del daemon |
| netlink / /proc (vía stdlib y paquetes existentes) | Interfaces, rutas, ARP, dispositivos |

No se añaden dependencias sin justificar su utilidad en el commit.

## 6. Estructura de directorios

```
.
├── DEVELOPMENT_PROGRESS.md   # este documento
├── Makefile                  # build / app / gui / install / test / vet / headers / lint
├── README.md / README.es.md
├── rules.md                  # reglas del proyecto (local, gitignoreado)
├── dist/                     # binarios compilados (sentinel, sentineld, dsrnet-sentinel-app)
├── modules/
│   ├── alerts/  app/ (+gtkui)  cmd/  config/  daemon/  diagnostics/
│   ├── dashboard/  devices/  domain/  geo/  hotspot/  netdev/  platform/
│   ├── probe/  report/  security/  stats/  store/  tui/  usage/
│   └── app/go.mod            # módulo anidado (CGO/GTK4 aislado)
├── pkg/
├── scripts/                  # check_headers.sh, etc.
└── testdata/
```

## 7. Lista completa de módulos y herramientas

Estados: `[ ]` no iniciada · `[~]` en desarrollo · `[x]` completada · `[!]` bloqueada ·
`[—]` límite intencional / no aplica.

### Motor dsrnet-sentinel (existente)

| Herramienta | Estado | Descripción |
|---|---|---|
| Daemon `sentineld` | [x] | Muestreo continuo como servicio systemd --user |
| CLI `sentinel` | [x] | status, report, devices, events, speed, daemon, gui, tui… |
| Store SQLite | [x] | Único paquete con SQL; lectura y escritura separadas |
| Uso por día/mes/proyección | [x] | Contabilidad de tráfico (`modules/usage`) |

### TAB 1 — Dashboard

| Herramienta | Estado | Descripción |
|---|---|---|
| Estado general de la conexión | [x] | En vivo / sin datos recientes con resumen del estado, uso de hoy/mes y contadores reales |
| Gráfica de tráfico en tiempo real | [x] | Fase 2: historial de hasta 120 muestras agregadas de todas las interfaces, gráfica Cairo en «Resumen» y «Tráfico»; también historial de latencia (60 muestras) en «Red» |
| IP pública / privada, MAC, gateway, DNS | [x] | IPs pública y locales copiables con un clic en «Resumen»; MAC y gateway reales en «Red»; las resoluciones DNS se consultan en «Diagnóstico» y se agregan en «Estadísticas» (no se duplican en «Red») |
| Latencia / jitter / pérdida (resumen) | [x] | Gráfica de latencia (60 muestras) y filas de ping con RTT, jitter y pérdida del daemon en «Red» |

### TAB 2 — Network

| Herramienta | Estado | Descripción |
|---|---|---|
| Network Interfaces | [x] | Velocidades ↓/↑, estado, MAC, MTU, IP/máscara (CIDR) y gateway predeterminado (IPv4/IPv6) reales |
| Dispositivos LAN | [x] | Hostname/IP/MAC/interfaz/fabricante/modelo (UPnP/mDNS) y botón para copiar todos los datos de cada dispositivo (antes: pestaña propia) |
| Connections Monitor | [x] | Conexiones TCP/UDP con IP/puerto local y remoto, estado, UID, PID y proceso cuando es visible (página «Conexiones»; vivo, sin persistir) |
| Processes Monitor | [x] | Gráfica circular interactiva de memoria por proceso con leyenda lateral y valores simples; lista de procesos con buscador, ordenación, copia y memoria RSS, tiempo de CPU acumulado, hilos y sockets abiertos (página «Procesos»; vivo, sin persistir) |
| Routing Table | [x] | Rutas IPv4/IPv6 con destino CIDR, puerta de enlace, interfaz, métrica y rechazo (página «Rutas»; vivo, sin persistir) |
| ARP / Neighbor Inspector | [x] | Vecinos IPv4/IPv6 con IP, MAC, interfaz y estado (REACHABLE, STALE, INCOMPLETE…), vía netlink y respaldo `/proc/net/arp` (página «Caché ARP / NDP»; vivo, sin persistir) |

### TAB 3 — Traffic

| Herramienta | Estado | Descripción |
|---|---|---|
| Traffic Monitor | [x] | Gráfica de descarga/subida en tiempo real (hasta 120 muestras) y acumulado hoy/mes/proyección real |
| Packet Analyzer | [x] | Captura en vivo por interfaz con socket `AF_PACKET` (root o `CAP_NET_RAW`), búfer de 500 paquetes, lista de los 200 más recientes con resumen decodificado |
| Protocol Statistics | [x] | Gráfica circular interactiva de tráfico por protocolo con leyenda lateral y lista con buscador; reparto por protocolo del búfer actual (paquetes, bytes y porcentaje) con valores simples |
| PCAP Manager | [x] | Guardado atómico y carga en flujo de archivos PCAP clásicos (Ethernet, µs) que conserva solo los 500 paquetes más recientes, con cada registro limitado a 1 MiB |

### TAB 4 — Diagnostics

| Herramienta | Estado | Descripción |
|---|---|---|
| Ping (interactivo y daemon) | [x] | Ping ICMP/TCP interactivo con estadísticas y resumen de latencia/pérdida del daemon |
| Traceroute / Tracepath | [x] | Saltos con IP, host, RTT y timeouts; `traceroute` con alternativa `tracepath` en Linux |
| DNS Lookup | [x] | Registros A/AAAA/CNAME/MX/NS/TXT o PTR con resolver del sistema o servidor opcional |
| Whois | [x] | Consulta TCP/43 con referencias IANA, timeout y límite de tamaño |
| Port Scanner | [x] | TCP connect concurrente con rangos, detección de banners y confirmación de autorización |
| IP Lookup | [x] | Geolocalización/ASN/ISP vía `ipwho.is`; respeta `privacy.geo` |
| Speed Test | [x] | Latencia, jitter, descarga y subida HTTP (Cloudflare, base configurable) |
| SSL/TLS Checker | [x] | Versión, cifrado, cadena, validez, nombres y verificación del certificado |
| HTTP Headers | [x] | Cabeceras, estado, redirecciones, TLS y tiempo de respuesta |

### TAB 5 — Wi-Fi

| Herramienta | Estado | Descripción |
|---|---|---|
| Wi-Fi Analyzer | [x] | Interfaz actual (SSID, BSSID, canal, frecuencia, señal, seguridad, velocidad) y escaneo de redes cercanas con `iw` y alternativa `nmcli`; estados claros sin hardware, sin permisos o interfaz caída |

### TAB 6 — Security

| Herramienta | Estado | Descripción |
|---|---|---|
| Registro de eventos/alertas | [x] | Eventos del motor con motivo legible (antes: pestaña Eventos) |
| Monitor de conexiones entrantes/salientes | [x] | Clasificación de sockets en escucha, entrantes, salientes y locales con proceso/UID |
| Detección de anomalías | [x] | Observaciones heurísticas con motivo explícito (escucha en todas las interfaces, entrante pública, puertos sensibles, muchos destinos, proceso no visible); nunca presenta sospechas como amenazas confirmadas |

### TAB 7 — Statistics

| Herramienta | Estado | Descripción |
|---|---|---|
| Resumen histórico (hoy/mes/proyección y tarjetas actuales) | [x] | Datos reales de `modules/usage` y del snapshot de la app |
| Históricos por minuto/hora/día con gráfica de tráfico | [x] | Presets 1 h/minuto, 24 h/hora, 7 d/día y 30 d/día; intervalos en UTC, el actual puede estar incompleto |
| Desglose por interfaz | [x] | Bytes, media y pico de descarga/subida por interfaz en el rango |
| Destinos de prueba (IP, host, URL) | [x] | Aciertos, latencia media/máxima y pérdida por objetivo de ping, host DNS y URL HTTP |
| Resumen por protocolo de prueba y eventos por tipo | [x] | Ping, DNS y HTTP; eventos agrupados por tipo y severidad |
| Picos | [x] | Velocidad, latencia, pérdida, duración DNS/HTTP e intervalo con más tráfico o eventos |
| Exportación CSV/JSON | [x] | Desde la app (carpeta de destino y escritura atómica) y con `sentinel stats --format csv\|json`; CSV con una fila por intervalo, JSON con el snapshot completo |
| Tráfico histórico por aplicación y protocolo de transporte | [—] | Límite intencional: no se persiste; solo está disponible en vivo en Conexiones, Seguridad, Paquetes y Protocolos, y la página Estadísticas lo explica |

### TAB 8 — Configuration & About

| Herramienta | Estado | Descripción |
|---|---|---|
| About the Project | [x] | Descripción exacta pedida, versión real de build, estado de fases y enlace al repositorio con icono y nombre visible |
| Developer (GitHub/Telegram/Instagram) | [x] | Foto de perfil de GitHub recortada en marco redondeado, tarjetas homogéneas con icono, nombre y usuario; botones de enlace corregidos con selectores `link.social-link`; Instagram añadido; easter egg de 10 pulsaciones con giro y desbloqueo de temas extras ilustrados |
| Application Information | [x] | SO/kernel/arq. reales (`platform.KernelRelease` + runtime) |
| Configuration | [x] | Página única: apariencia primero (automático + Claro/Sepia/Gris/Oscuro/OLED, 17 paletas más sólidas y vivas con círculos reales, resaltado de selección, 13 temas extra ilustrados al desbloquear con fondos embebidos y superficies translúcidas), opciones (interfaz compacta, reducir animaciones, relleno de gráficas, iniciar en pausa), actualización e intervalo (1/2/5/10/30 s, pausa), idioma ES/EN, origen de datos y restablecimiento; sin elementos pendientes |

### Sistema de actualización en tiempo real

| Herramienta | Estado | Descripción |
|---|---|---|
| Refresco central único (sin temporizadores por módulo) | [x] | Tick fijo de 1 s con múltiplos 1/2/5/10/30 s configurables, pausa y refresco ralentizado a 1 de cada 10 ticks con la ventana minimizada; la captura de paquetes sigue drenándose en pausa y tanto la carga del snapshot como las lecturas vivas del host (sockets, procesos, rutas, vecinos y Wi-Fi) corren en segundo plano (single-flight con cancelación, sin bloquear GTK) |
| Historial limitado para gráficas | [x] | Fase 2: `dashboard` lee hasta 120 puntos de tráfico (suma de interfaces por marca de tiempo) y 60 de latencia media desde `metrics` |

### Reorganización de la interfaz (2026-12-21)

Las tablas anteriores conservan la numeración por TAB; en la app los módulos
se muestran ahora en un menú agrupado:

| Grupo | Páginas |
|---|---|
| Monitoreo | Resumen, Red, Conexiones, Dispositivos, Procesos, Rutas, Caché ARP / NDP, Estadísticas |
| Tráfico | Tráfico, Paquetes, Protocolos, PCAP |
| Análisis | Eventos, Seguridad, Diagnóstico, Wi-Fi |
| Aplicación | Configuración (apariencia, temas extra, opciones, actualización, idioma y origen de datos), Acerca de |

- Idiomas español e inglés, con cambio en caliente; preferencias persistentes.
- Todo texto nuevo de la GUI va en `i18n.go` (un test exige ambos idiomas).
- La antigua página Opciones se integró en Configuración; ya no existe como
  página independiente.

## 8. Fases de desarrollo

### Fase 0 — Inspección y planificación

1. **Objetivo:** conocer el estado real del repo antes de tocar código.
2. **Tareas realizadas:** lectura de `rules.md`, Makefile, README, scripts de
   cabeceras, código de `modules/app`, `modules/dashboard` y `modules/store`;
   comprobación de proceso (`sentineld` vía systemd) y de la app en ejecución.
3. **Archivos modificados o creados:** ninguno (solo lectura).
4. **Funcionalidades terminadas:** plan de fases y este documento.
5. **Pruebas realizadas:** `git status` limpio tras el commit `9e5c99f`.
6. **Problemas encontrados:** el comando `sentinel gui` es un lanzador de la app
   nativa; el tema GTK del usuario emite warnings ajenos a la app.
7. **Estado final:** completada al crear este documento.
8. **Próxima fase:** Fase 1.

### Fase 1 — Rediseño de interfaz

1. **Objetivo:** navegación por 8 pestañas con bloques independientes,
   Configuration & About con enlaces del desarrollador, y refresco central.
2. **Tareas realizadas:**
   - Pestañas: Dashboard, Network, Traffic, Diagnostics, Wi-Fi, Security,
     Statistics, Configuration & About (sidebar `GtkStackSidebar` existente).
   - Mapa desde las secciones actuales: Resumen→Dashboard; Red+Dispositivos→Network;
     Uso→Traffic; Eventos→Security; resúmenes→Statistics.
   - Diagnostics y Wi-Fi se presentan como bloques «Pendiente (Fase N)» con su
     descripción: sin datos falsos.
   - Refresco central: tick fijo de 1 s; el intervalo de datos (1/2/5 s) y la
     pausa se controlan desde Configuration; sin recargas duplicadas.
   - Tema claro/oscuro/automático intercambiando el proveedor CSS.
   - Enlaces clicables GitHub/Telegram con `GtkLinkButton`.
   - Título de ventana: «Network Inspector».
   - Binding GTK ampliado: `Frame`, `CheckButton`, `LinkButton`, `Separator`.
3. **Archivos modificados o creados:**
   `modules/app/window.go`, `modules/app/sections.go`, `modules/app/pages.go` (nuevo),
   `modules/app/gtkui/gtkui.go`, `modules/app/main.go` (versión),
   `modules/platform/sysinfo.go` + `sysinfo_test.go` (nuevo, kernel vía platform),
   `README.md`/`README.es.md` (nombre Network Inspector),
   `DEVELOPMENT_PROGRESS.md`, `~/.local/share/applications/dsrnet-sentinel.desktop`.
4. **Funcionalidades terminadas:** navegación por pestañas, About/Developer
   reales, configuración de refresco y tema funcionales.
5. **Pruebas realizadas:** build CGO de la app (`make app` ~15 s), `go vet` y
   `go test` del módulo app, `make headers` (167 archivos), `make vet`,
   `make test` completo con `-race` (17 paquetes), grep `os/exec` fuera de
   `modules/platform` limpio, instalación con `make install`, lanzamiento real
   vía `sentinel gui` en Wayland/niri y capturas del Dashboard y de
   Configuration & About (navegación por teclado hasta la última pestaña).
   `make lint` no ejecutable: `golangci-lint` no está instalado.
6. **Problemas encontrados:**
   - `gtk_link_button_new_with_uri` no existe en GTK 4.24: se usa
     `gtk_link_button_new_with_label` (verificado contra el header del sistema).
   - `syscall.Utsname.Release` es `[]int8`: conversión explícita a bytes.
   - Los warnings de tema GTK del usuario y de Vulkan/liblsfg siguen
     apareciendo al lanzar; son ajenos a la app (ver §12).
7. **Estado final:** completada el 2026-12-21. La app se llama
   «Network Inspector», tiene las 8 pestañas pedidas y Configuration & About real.
8. **Próxima fase:** Fase 2 — sistema de monitorización (interfaces completas,
   conexiones, procesos, rutas, ARP).

### Fase 2 — Sistema de monitorización

- Refresco de 1 s con servicios de recolección sin bloquear la GUI.
- Dashboard completo (IP pública/privada, MAC, gateway, DNS, IPv4/IPv6).
- Network Interfaces completo, Connections Monitor, Processes Monitor,
  Routing Table, ARP/Neighbor Inspector.
- Historial limitado de puntos para la gráfica de tráfico.

Pasos completados:

1. Estado, MAC, MTU y direcciones IP/máscara en Network Interfaces.
2. Gateway por interfaz: `modules/platform/routes_linux.go` lee las rutas
   predeterminadas IPv4 e IPv6 (ordenadas por métrica) y `ListInterfaces` las
   añade a `domain.InterfaceInfo.Gateways`; la GUI muestra «GW …» en el detalle
   de cada interfaz. Stub sin gateways fuera de Linux.
   - Archivos: `modules/domain/netinfo.go`, `modules/platform/netinfo.go`,
     `modules/platform/routes_linux.go`, `modules/platform/routes_other.go`,
     `modules/platform/routes_linux_test.go`,
     `modules/platform/testdata/proc_net_route`,
     `modules/platform/testdata/proc_net_ipv6_route`,
     `modules/app/text.go`, `modules/app/i18n.go`, `modules/app/text_test.go`.
   - Pruebas: parsers con fixtures, casos malformados, `go vet`, `go test -race`
     (18 paquetes), `make headers` (181 archivos), `make build`, build CGO de la
     app, compilación cruzada Windows y comprobación real en el host
     (`enp1s0 → 192.168.1.1`).
   - Se corrigió de paso la compilación cruzada en Windows de
     `platform.KernelRelease` separando la lectura de `uname` en
     `sysinfo_linux.go` / `sysinfo_other.go`.
3. Connections Monitor: `modules/platform/connections_linux.go` lee
   `/proc/net/{tcp,tcp6,udp,udp6}`, decodifica direcciones (IPv4/IPv6 en orden
   de host), traduce el estado (LISTEN, ESTABLISHED, UNCONN…) y asocia cada
   inodo a PID y proceso recorriendo `/proc/<pid>/fd` y `comm`; los procesos de
   otros usuarios quedan sin PID («proceso no visible»). Nueva página
   «Conexiones» en la app con resumen, límite de 200 filas visibles y estado
   vacío/error claros. Stub `ErrNotSupported` fuera de Linux.
   - Archivos: `modules/domain/connections.go`,
     `modules/platform/connections_linux.go`,
     `modules/platform/connections_other.go`,
     `modules/platform/connections_linux_test.go` y fixtures
     `testdata/proc_net_{tcp,tcp6,udp,udp6}`, `modules/app/window.go`,
     `modules/app/sections.go`, `modules/app/text.go`, `modules/app/i18n.go`,
     `modules/app/text_test.go`.
   - Pruebas: parsers con fixtures y casos malformados, árbol `/proc` falso con
     propietario, cancelación y ausencia de tablas; `go test -race` (17
     paquetes del módulo principal), tests y build CGO de la app, `make headers`
     (185 archivos), `make build` y compilación cruzada Windows. Comprobación
     real en el host: 59 conexiones, 12 con proceso visible, ~17 ms por lectura.
4. Processes Monitor: `modules/platform/processes_linux.go` lee
   `/proc/<pid>/stat` (nombre entre paréntesis con posibles espacios, estado,
   hilos, RSS y tiempos de CPU) y cuenta los descriptores `socket:[inodo]` en
   `/proc/<pid>/fd`; los procesos de otros usuarios quedan con conexiones
   «no visibles» (-1). Ordena por memoria residente descendente y PID. Nueva
   página «Procesos» en la app con resumen, límite de 200 filas visibles,
   memoria, CPU acumulada, hilos y conexiones. Stub `ErrNotSupported` fuera
   de Linux.
   - Archivos: `modules/domain/process.go`,
     `modules/platform/processes_linux.go`,
     `modules/platform/processes_other.go`,
     `modules/platform/processes_linux_test.go` y fixture
     `testdata/proc_pid_stat`, `modules/app/window.go`,
     `modules/app/sections.go`, `modules/app/text.go`, `modules/app/i18n.go`,
     `modules/app/text_test.go`.
   - Pruebas: parser con fixture (comm con espacios y paréntesis) y casos
     malformados, árbol `/proc` falso con sockets y permisos, cancelación y raíz
     ausente; `go vet`, `go test -race`, `make headers` (189 archivos), build
     CGO de la app y compilación cruzada Windows.
5. Routing Table: `modules/platform/routes_table_linux.go` lee las tablas
   completas IPv4 (`/proc/net/route`) e IPv6 (`/proc/net/ipv6_route`): destino
   CIDR, puerta de enlace (vacía si es enlace directo), interfaz, métrica y
   marca de rechazo; deduplica entradas idénticas (como el `::/0` repetido de
   `lo`) y ordena IPv4 primero, rutas por defecto primero y luego por métrica.
   Si una tabla falta se devuelve la otra. Nueva página «Rutas» en la app con
   resumen por familia, límite de 200 filas visibles y estados vacío/error.
   Stub `ErrNotSupported` fuera de Linux.
   - Archivos: `modules/domain/routes.go`,
     `modules/platform/routes_table_linux.go`,
     `modules/platform/routes_table_other.go`,
     `modules/platform/routes_table_linux_test.go`, `modules/app/window.go`,
     `modules/app/sections.go`, `modules/app/text.go`, `modules/app/i18n.go`,
     `modules/app/text_test.go`.
   - Pruebas: parsers con fixtures IPv4/IPv6 (incluye rutas directas,
     rechazo y malformadas), árbol `/proc` falso, tabla faltante,
     deduplicación, cancelación y raíz ausente; `go vet`, `go test -race`,
     `make headers` (193 archivos), build CGO de la app y compilación cruzada
     Windows.
6. ARP / Neighbor Inspector: `modules/platform/neighbors_linux.go` consulta
   `RTM_GETNEIGH` por netlink (`NETLINK_ROUTE`) para obtener vecinos IPv4 e
   IPv6 con IP, MAC, interfaz y estado NUD (REACHABLE, STALE, DELAY, PROBE,
   PERMANENT, INCOMPLETE, FAILED); descarta las entradas NOARP de loopback y
   multicast. Si netlink falla, cae a `/proc/net/arp` (solo IPv4). Ordena IPv4
   primero y por IP numérica. Nueva página «Caché ARP / NDP» (antes «Vecinos») en la app con resumen por
   familia, límite de 200 filas visibles y estados vacío/error. Stub
   `ErrNotSupported` fuera de Linux.
   - Archivos: `modules/domain/neighbors.go`,
     `modules/platform/neighbors_linux.go`,
     `modules/platform/neighbors_other.go`,
     `modules/platform/neighbors_linux_test.go`, `modules/app/window.go`,
     `modules/app/sections.go`, `modules/app/text.go`, `modules/app/i18n.go`,
     `modules/app/text_test.go`.
   - Pruebas: mensajes netlink sintéticos IPv4/IPv6 (incluidos INCOMPLETE,
     NOARP filtrado, secuencia ajena y NLMSG_ERROR), estados NUD, fixture
     `/proc/net/arp`, respaldo y ordenación, cancelación; comprobación real en
     el host (vecino `192.168.1.1` en `enp1s0`), `go vet`, `go test -race`,
     `make headers` (197 archivos), build CGO de la app y compilación cruzada
     Windows.
7. Mejoras de interfaz y textos: widget de gráfica propio en `gtkui` (Cairo
   sobre `GtkDrawingArea`, una o dos series con relleno y rejilla) y copia al
   portapapeles (`gdk_clipboard_set_text`); `dashboard.Snapshot` añade
   `PublicIP`, `Traffic` (120 muestras) y `Latency` (60 muestras) leídos de
   `metrics`. En la app: gráfica de tráfico en «Resumen» y «Tráfico», gráfica
   de latencia en «Red», tarjeta de IPs pública/locales con botones de copia
   en «Resumen», barras azules/naranjas para descarga/subida, barra de latencia
   en pings y de memoria en procesos, paleta y CSS renovados, tooltips en el
   menú lateral, subtítulos explicativos por página y «Vecinos» renombrada a
   «Caché ARP / NDP» con explicación del estado de cada entrada.
   - Archivos: `modules/app/gtkui/gtkui.go`, `modules/app/style.go`,
     `modules/app/sections.go`, `modules/app/window.go`, `modules/app/text.go`,
     `modules/app/i18n.go`, `modules/app/text_test.go`,
     `modules/dashboard/dashboard.go`, `modules/dashboard/loaders.go`,
     `modules/dashboard/dashboard_test.go`, `README.md`, `README.es.md`.
   - Pruebas: historial agregado y `PublicIP` en `dashboard_test.go`,
     `hostOnly` y detalles de estados en `text_test.go`, catálogo ES/EN;
     verificado con `go vet`, `go test -race`, `make headers` (197 archivos),
     `make build`, build CGO de la app y compilación cruzada Windows; captura
     real de la app contra la base de datos del equipo.
8. Refinamiento de interfaz: se elimina la cabecera redundante de «Resumen»
   («En directo» y «Última medición»); la ubicación y las direcciones IP
   pública/locales copiables quedan integradas en la tarjeta «Direcciones IP»;
   las gráficas de tráfico y latencia muestran sus valores actuales en bloques
   grandes a la izquierda de la gráfica; el menú lateral y las secciones se
   reordenan por utilidad (Resumen, Red, Tráfico, Conexiones, Dispositivos,
   Procesos, Rutas, Caché ARP / NDP, Estadísticas; Análisis: Eventos,
   Diagnóstico, Wi-Fi) y la cabecera solo muestra avisos cuando los datos están
   obsoletos o hay un error.
   - Archivos: `modules/app/window.go`, `modules/app/sections.go`,
     `modules/app/style.go`, `modules/app/i18n.go`, `DEVELOPMENT_PROGRESS.md`,
     `README.md`, `README.es.md`.
   - Pruebas: `go vet`, `go test` de la app con CGO, `go test -race` del
     módulo raíz, `make headers` (197 archivos), `make build`, build CGO de la
     app, compilación cruzada Windows y captura real de la app.
9. Refinamiento de interfaz y corrección del bloqueo GTK: las direcciones IP de
   «Resumen» se agrupan en tarjetas por red (IP pública y una por interfaz
   local) dentro de un `GtkFlowBox`, de modo que se reordenan y ajustan al
   ancho de la ventana según el número de direcciones; cada dirección se copia
   con un clic y se confirma en la tarjeta. Las tarjetas de gráfica de tráfico
   y latencia se expanden vertical y horizontalmente para aprovechar el tamaño
   de la ventana, con más separación y ejes. Se actualizan los iconos del menú
   lateral y de las páginas por iconos simbólicos de Adwaita más descriptivos
   (red, conexiones, rutas, vecinos, estadísticas, paquetes, protocolos,
   diagnóstico, ajustes, opciones, tráfico, PCAP, eventos, Wi-Fi, procesos,
   dispositivos, etc.). Se corrige el cierre de la app (`GLib-GIO-CRITICAL`
   `g_list_model_get_n_items` y `SIGABRT` en `gtklistitemmanager.c`): el
   desplegable de interfaces liberaba dos veces el modelo (`gtk_drop_down_new`
   toma la propiedad completa y se llamaba además a `g_object_unref`); se
   elimina la liberación extra y el selector se recrea en su contenedor cuando
   cambia la lista de interfaces.
   - Archivos: `modules/app/gtkui/gtkui.go`, `modules/app/sections.go`,
     `modules/app/window.go`, `modules/app/style.go`, `modules/app/text.go`,
     `modules/app/text_test.go`, `modules/app/i18n.go`, `modules/app/capture.go`,
     `DEVELOPMENT_PROGRESS.md`, `README.md`, `README.es.md`.
   - Pruebas: `TestIfaceSummary` y `TestIPHelpers`, `go vet`, `go test` de la
     app con CGO, `go test -race` del módulo raíz, `make headers` (210
     archivos), `make build`, build CGO de la app, compilación cruzada Windows
     y captura real de la app (Resumen y Tráfico) sin errores GLib/GTK.
10. Dispositivos LAN: botón de copia por dispositivo y modelo anunciado. Cada
    tarjeta de dispositivo muestra un botón «Copiar» que copia al portapapeles
    un resumen multilínea (nombre, IP, MAC, modelo, fabricante, interfaz y
    último avistamiento) y confirma la copia en la página; si el escaneo no
    trae interfaz, se deduce por la IP contra las interfaces del snapshot. El
    modelo se obtiene de lo que el dispositivo anuncia en la red local:
    `platform.DeviceInfoDiscoverer` consulta SSDP/UPnP (M-SEARCH y descripción
    XML con `modelName`/`modelNumber`) y, en Linux, también mDNS mediante
    `avahi-browse -a -r -t -p` (claves TXT `model`, `md`, `ty`, `usb_mdl`,
    `product`…), de forma concurrente, con timeouts y sin errores fatales. El
    sampler añade la etiqueta `model` (caché por MAC, refresco cada 6
    escaneos), `dashboard.DeviceRow` la lee y la app la muestra como «Modelo»
    junto al fabricante; el fabricante sigue dependiendo de la opción de
    privacidad `resolve_vendors` (por defecto desactivada).
    - Archivos: `modules/platform/deviceinfo.go`,
      `modules/platform/deviceinfo_linux.go`,
      `modules/platform/deviceinfo_other.go`,
      `modules/platform/deviceinfo_test.go`,
      `modules/platform/deviceinfo_linux_test.go`,
      `modules/platform/interfaces.go`, `modules/platform/registry.go`,
      `modules/platform/registry_linux.go`, `modules/platform/registry_other.go`,
      `modules/platform/registry_windows.go`, `modules/domain/results.go`,
      `modules/devices/sampler.go`, `modules/devices/sampler_test.go`,
      `modules/dashboard/dashboard.go`, `modules/dashboard/loaders.go`,
      `modules/dashboard/dashboard_test.go`, `modules/daemon/daemon.go`,
      `modules/cmd/sentineld/main.go`, `modules/app/sections.go`,
      `modules/app/window.go`, `modules/app/text.go`,
      `modules/app/text_test.go`, `modules/app/i18n.go`, `README.md`,
      `README.es.md`, `DEVELOPMENT_PROGRESS.md`.
    - Pruebas: fixtures de parseo SSDP/UPnP y avahi-browse (sin red), modelo
      en etiquetas del sampler con refresco y tolerancia a errores, modelo en
      el snapshot del dashboard, `TestDeviceTexts` (títulos, detalle, resumen
      de copia e interfaz por IP), `go vet`, `go test -race`, `make headers`
      (215 archivos), `make build`, build CGO de la app, compilación cruzada
      Windows y captura real de la página Dispositivos.

### Fase 3 — Análisis de tráfico

1. **Objetivo:** captura y análisis de tráfico real sin datos simulados, además
   de completar el refresco eficiente de la interfaz.
2. **Tareas realizadas:**
   - Refresco con ventana minimizada: `ApplicationWindow.IsMinimized()` en
     `gtkui` y `shouldRefresh` en la app (1 de cada 10 ticks minimizada,
     independiente del intervalo configurado); la captura de paquetes se
     drena en cada tick aunque la actualización de datos esté en pausa.
   - Paquete puro `modules/packets`: decodificación Ethernet/VLAN/IPv4/IPv6
     (extensiones), TCP/UDP/ICMP/ICMPv6/ARP; lectura y escritura PCAP clásico
     (micro/nanosegundos, little/big endian) y resumen por protocolo.
   - Captura en `modules/platform`: socket `AF_PACKET` en Linux con timeout de
     lectura, cancelación por contexto y mapeo de permisos a
     `ErrCapturePermission`; stub `ErrNotSupported` fuera de Linux.
   - App: grupo «Tráfico» con Packet Analyzer (selector de interfaz, iniciar y
     detener captura, estado y permisos explicados, lista de 200 paquetes),
     Protocol Statistics (barras y porcentaje por protocolo) y PCAP Manager
     (guardado atómico y carga con recorte a 500 paquetes); binding GTK
     ampliado con `DropDown` y `Entry`.
3. **Archivos modificados o creados:** `modules/app/gtkui/gtkui.go`,
   `modules/app/window.go`, `modules/app/window_test.go`,
   `modules/app/capture.go`, `modules/app/capture_test.go`,
   `modules/app/traffic.go`, `modules/app/text.go`, `modules/app/text_test.go`,
   `modules/app/i18n.go`, `modules/app/main.go`, `modules/packets/packet.go`,
   `modules/packets/pcap.go`, `modules/packets/stats.go`,
   `modules/packets/packet_test.go`, `modules/packets/pcap_test.go`,
   `modules/platform/capture.go`, `modules/platform/capture_linux.go`,
   `modules/platform/capture_other.go`, `modules/platform/capture_linux_test.go`,
   `README.md`, `README.es.md`, `DEVELOPMENT_PROGRESS.md`.
4. **Funcionalidades terminadas:** Traffic Monitor (serie temporal), Packet
   Analyzer, Protocol Statistics, PCAP Manager y refresco reducido minimizado.
5. **Pruebas realizadas:** tests sintéticos de decodificación y PCAP, roundtrip
   de guardado/carga, errores y cancelación de captura, `shouldRefresh`,
   catálogo ES/EN y textos de paquetes; `go vet`, `go test -race`, `make
   headers`, `make build`, build CGO de la app y compilación cruzada Windows.
6. **Problemas encontrados:** la captura en vivo requiere root o
   `CAP_NET_RAW`; sin ese permiso la interfaz muestra una explicación clara y
   el resto de la aplicación sigue funcionando. El selector de interfaz se
   recrea en un contenedor cuando cambia la lista de interfaces; la causa real
   del cierre GTK era una doble liberación del modelo del `GtkDropDown`
   (corregida en el refinamiento 9 de la Fase 2).
7. **Estado final:** completada.
8. **Próxima fase:** Fase 4 — Diagnóstico.

### Fase 4 — Diagnóstico

1. **Objetivo:** herramientas de diagnóstico reales e interactivas sobre datos
   reales, ejecutadas a petición del usuario sin bloquear la interfaz y sin
   presentar datos simulados.
2. **Tareas realizadas:**
   - Paquete puro `modules/diagnostics` con implementaciones reales y pruebas
     con fixtures/servidores locales: ping (sobre `platform.ICMPSender`),
     traceroute, DNS (A/AAAA/CNAME/MX/NS/TXT/PTR con resolver del sistema o
     servidor opcional), whois TCP/43 con referencias, escáner TCP concurrente
     con rangos/banners, test de velocidad HTTP, comprobación TLS con cadena y
     verificación, y cabeceras HTTP con redirecciones.
   - `platform.Tracer` con `traceroute` y alternativa `tracepath` en Linux
     (`trace_linux.go`), stub `ErrNotSupported` en el resto (`trace_other.go`);
     registrado en todos los proveedores.
   - App: página Diagnóstico con 9 tarjetas interactivas (Ping, Traceroute,
     DNS Lookup, Whois, Port Scanner, IP Lookup, Speed Test, SSL/TLS Checker y
     HTTP Headers), ejecución en goroutines con contexto cancelable y
     actualización segura de GTK mediante `gtkui.IdleAdd`, botón de copia del
     resultado completo, validación de entradas y confirmación explícita de
     autorización para el escáner de puertos; IP Lookup respeta `privacy.geo`
     (oculta ciudad/coordenadas si está desactivado).
3. **Archivos modificados o creados:** `modules/diagnostics/*.go` (incluye
   pruebas), `modules/domain/results.go`, `modules/platform/interfaces.go`,
   `modules/platform/registry.go`, `modules/platform/registry_linux.go`,
   `modules/platform/registry_other.go`, `modules/platform/registry_windows.go`,
   `modules/platform/stubs.go`, `modules/platform/trace_linux.go`,
   `modules/platform/trace_other.go`, `modules/platform/trace_linux_test.go`,
   `modules/platform/registry_test.go`, `modules/app/gtkui/gtkui.go`,
   `modules/app/main.go`, `modules/app/window.go`, `modules/app/pages.go`,
   `modules/app/diagnostics.go`, `modules/app/diagnostics_test.go`,
   `modules/app/style.go`, `modules/app/text.go`, `modules/app/i18n.go`,
   `README.md`, `README.es.md`, `DEVELOPMENT_PROGRESS.md`.
4. **Funcionalidades terminadas:** las 9 herramientas de la pestaña Diagnostics
   con resultados reales, copia y estados de ejecución/error claros.
5. **Pruebas realizadas:** tests unitarios de todos los motores de diagnóstico
   con fixtures y `httptest`/`net.Pipe`, parsers de traceroute/tracepath,
   formateadores de la app, catálogo ES/EN; `gofmt`, `go vet`, `go test -race`,
   `make headers`, `make build`, compilación cruzada Windows y build CGO de la
   app; captura real de la página Diagnóstico y ejecución de ping en segundo
   plano con actualización por `IdleAdd`.
6. **Problemas encontrados:** el ping puede usar ICMP sin privilegios cuando el
   sistema lo permite (en el equipo funcionó con `icmp-udp`); traceroute usa
   `traceroute`/`tracepath` si están instalados y devuelve un error claro si no
   hay implementación; el escáner de puertos exige marcar la casilla de
   autorización antes de ejecutarse.
7. **Estado final:** completada.
8. **Próxima fase:** Fase 5 — Wi-Fi y seguridad.

### Fase 5 — Wi-Fi y seguridad

1. **Objetivo:** análisis Wi-Fi real según hardware y permisos, y monitor de
   seguridad con motivos explícitos que nunca presente sospechas como amenazas
   confirmadas.
2. **Tareas realizadas:**
   - `modules/domain/wifi.go` con tipos de interfaz, enlace y red escaneada.
   - `platform.WifiInspector` en todos los proveedores: implementación Linux
     (`wifi_linux.go`) que detecta interfaces por sysfs y `/proc/net/wireless`,
     lee el enlace con `iw dev <if> link` y escanea con `iw dev <if> scan` con
     alternativa `nmcli`; errores centinela `ErrWifiPermission` y `ErrWifiDown`;
     stub `ErrNotSupported` en otros sistemas (`wifi_other.go`). Parsers con
     pruebas de fixtures (iw link/scan, nmcli, /proc, sysfs).
   - Paquete puro `modules/security`: clasifica sockets (escucha, entrante,
     saliente, local) usando los puertos en escucha y deriva observaciones
     agregadas con motivos explícitos (escucha TCP en todas las interfaces,
     conexión entrante desde IP pública, puertos remotos sensibles, proceso con
     muchos destinos salientes, sockets sin proceso visible). No realiza E/S ni
     afirma amenazas.
   - App: nueva página Seguridad (contadores, observaciones con severidad
     informativa/aviso y conexiones clasificadas) que reutiliza la lectura de
     sockets de Conexiones; página Wi-Fi real con tarjetas de enlace actual y
     escaneo en segundo plano cancelable con `gtkui.IdleAdd`, fusión por BSSID
     y estados claros de permiso, interfaz caída, sin hardware o sin redes.
     Catálogo ES/EN, textos y pruebas actualizados; Acerca de indica Fase 5
     completada y siguiente Fase 6.
3. **Archivos modificados o creados:** `modules/domain/wifi.go`,
   `modules/platform/interfaces.go`, `modules/platform/registry.go`,
   `modules/platform/registry_linux.go`, `modules/platform/registry_other.go`,
   `modules/platform/registry_windows.go`, `modules/platform/stubs.go`,
   `modules/platform/wifi_linux.go`, `modules/platform/wifi_other.go`,
   `modules/platform/wifi_linux_test.go`, `modules/platform/registry_test.go`,
   `modules/platform/registry_linux_test.go`, `modules/security/security.go`,
   `modules/security/security_test.go`, `modules/app/wifi.go`,
   `modules/app/security.go`, `modules/app/pages.go`, `modules/app/window.go`,
   `modules/app/sections.go`, `modules/app/text.go`, `modules/app/text_test.go`,
   `modules/app/i18n.go`, `README.md`, `README.es.md`,
   `DEVELOPMENT_PROGRESS.md`.
4. **Funcionalidades terminadas:** Wi-Fi Analyzer (enlace actual y redes
   cercanas) y Security Monitor (resumen, observaciones explícitas y
   conexiones clasificadas).
5. **Pruebas realizadas:** tests de parsers Wi-Fi con fixtures y sysfs
   temporal, tests de clasificación/observaciones de seguridad, tests de textos
   ES/EN y catálogo; comprobación manual con `wlan0` caída (estado claro y error
   `ErrWifiDown` al escanear); capturas reales de las páginas Seguridad y
   Wi-Fi; `gofmt`, `go vet`, `go test -race`, `make headers`, `make build`,
   compilación cruzada Windows y build CGO de la app.
6. **Problemas encontrados:** el escaneo Wi-Fi depende de hardware presente y
   de permisos (`CAP_NET_ADMIN` o NetworkManager); en el equipo de prueba
   `wlan0` está caída, por lo que la app muestra el estado y explica que hay que
   activarla antes de escanear. Las observaciones de seguridad son heurísticas
   y se presentan siempre con su motivo, sin calificarlas como amenazas.
7. **Estado final:** completada.
8. **Próxima fase:** Fase 6 — Estadísticas.

### Fase 6 — Estadísticas

1. **Objetivo:** históricos reales por minuto, hora y día de tráfico y pruebas,
   desglose por las dimensiones disponibles (interfaz, destino IP/host/URL,
   protocolo de prueba y eventos), picos y exportación CSV/JSON, sin simular
   datos que el store no persiste.
2. **Tareas realizadas:**
   - `modules/store`: consultas agregadas sobre `metrics` con SQLite/JSON1
     (`MetricBuckets`, `MetricGroups`, `ExtremeMetric`, `CounterBuckets`) con
     validación de etiquetas e intervalo; deltas de contadores que ignoran
     reinicios y el primer valor sin referencia.
   - `modules/stats`: paquete puro que construye un `Snapshot` por intervalo
     (tráfico por interfaz, tasas, ping/DNS/HTTP, eventos), desglose por
     interfaz, destino y protocolo, picos y exportadores CSV/JSON; `Empty()`
     distingue un rango sin datos.
   - CLI `sentinel stats --granularity minute|hour|day --window`: tabla, CSV o
     JSON según `--format`; sale con código 2 si no hay datos.
   - App: página Estadísticas que sustituye el antiguo resumen con tarjeta
     pendiente; mantiene las tarjetas actuales, añade selector de rango,
     gráfica de tráfico por intervalo, tablas de intervalos, picos,
     interfaces, destinos, protocolos y eventos, una tarjeta explícita de
     límites de los datos y exportación CSV/JSON a carpeta con nombre generado
     y escritura atómica. La carga se ejecuta en segundo plano (cancelable, con
     guarda de secuencia y recarga automática cada 15 s mientras la página está
     visible).
   - Catálogo ES/EN, textos y pruebas actualizados; Acerca de indica Fase 6
     completada y siguiente Fase 7.
3. **Archivos modificados o creados:** `modules/store/aggregate.go`,
   `modules/store/aggregate_test.go`, `modules/stats/stats.go`,
   `modules/stats/export.go`, `modules/stats/stats_test.go`,
   `modules/cmd/sentinel/stats.go`, `modules/cmd/sentinel/stats_test.go`,
   `modules/cmd/sentinel/root.go`, `modules/cmd/sentinel/root_test.go`,
   `modules/app/stats.go` (sustituye a `modules/app/pages.go`, eliminado),
   `modules/app/stats_test.go`, `modules/app/text.go`, `modules/app/text_test.go`,
   `modules/app/i18n.go`, `modules/app/window.go`, `README.md`, `README.es.md`,
   `DEVELOPMENT_PROGRESS.md`.
4. **Funcionalidades terminadas:** estadísticas históricas por intervalo,
   desglose por interfaz/destino/protocolo/eventos, picos y exportación
   CSV/JSON (app y `sentinel stats`).
5. **Pruebas realizadas:** tests de consultas agregadas y deltas con store
   temporal; tests de `stats` con fixtures (intervalos, alineación UTC, reinicios
   de contadores, picos, casos vacíos y validación), exportadores CSV/JSON;
   tests de la CLI (`stats` tabla/CSV/JSON, sin datos e flags inválidos); tests
   de la app (ventana de rangos, nombres/rutas de exportación, escritura atómica
   CSV/JSON) y de textos ES/EN; verificación final con `gofmt`, `go vet`,
   `go test -race`, `make headers`, `make build`, compilación cruzada Windows,
   `make app`/CGO de la app, captura de la página Estadísticas y consulta real
   con `sentinel stats`.
6. **Problemas encontrados:** el store no persiste tráfico por aplicación ni
   por protocolo de transporte (TCP/UDP/ICMP); esas dimensiones solo existen en
   vivo en Conexiones, Seguridad, Paquetes y Protocolos. La tarjeta de límites
   de la página lo explica y no se muestran datos inventados. Los contadores
   acumulados no cuentan reinicios ni el primer intervalo del rango, y los
   intervalos están alineados en UTC. Sin diálogo de archivos en GTK, la
   exportación usa una carpeta escrita en un campo y escritura atómica con
   archivo temporal + renombrado.
7. **Estado final:** completada.
8. **Próxima fase:** Fase 7 — Optimización y estabilidad.

### Corrección de UI y temas (2026-12-22)

1. **Problema:** la app se bloqueaba y no respondía al cambio de paneles. La
   carga síncrona de `dashboard.Loader.Load` (~1,3–1,4 s con la DB real) se
   ejecutaba en el hilo GTK en cada tick de 1 s, por lo que el bucle principal
   quedaba ocupado casi todo el tiempo; además la consulta de la métrica más
   reciente escaneaba y ordenaba toda la tabla `metrics` (~150 ms por tick).
2. **Solución de refresco:** `refresh()` ahora ejecuta la apertura y
   `Loader.Load` en una goroutine con single-flight, cancelación al cerrar,
   fusión de peticiones pendientes (`refreshAgain`) y guarda de secuencia; el
   resultado se aplica en el hilo GTK con `gtkui.IdleAdd` (dropeando resultados
   obsoletos y cerrando el store abierto si ya no aplica). Se añadió caché de
   `usage` en `dashboard.Loader` con TTL de 15 s e invalidación explícita al
   pulsar refrescar. La migración `0003_metrics_ts_index.sql` crea el índice
   `idx_metrics_ts` sobre `metrics(ts)` para resolver la métrica más reciente
   por índice (verificado: carga en caché ~37–45 ms en la copia migrada).
3. **Temas:** catálogo de temas en `modules/app/style.go` (`themeSpec` con ID,
   flag oscuro y paleta de 14 colores) con `auto`, `light`, `dark`, `nord`,
   `summer`, `oled-matrix`, `pinky` y `winter`; `auto` resuelve a claro/oscuro
   según el sistema. `prefs.go` valida los nuevos IDs conservando los antiguos,
   `settings.go` muestra un selector envolvente (`FlowBox` + botones
   `nav-item`), `window.go` aplica CSS y colores de gráfica del tema resuelto y
   `i18n.go` añade las etiquetas ES/EN.
4. **Archivos:** `modules/app/style.go`, `modules/app/style_test.go` (nuevo),
   `modules/app/prefs.go`, `modules/app/prefs_test.go`, `modules/app/settings.go`,
   `modules/app/sections.go`, `modules/app/window.go`, `modules/app/i18n.go`,
   `modules/dashboard/dashboard.go`, `modules/dashboard/dashboard_test.go`,
   `modules/store/migrations/0003_metrics_ts_index.sql` (nuevo),
   `modules/store/schema.sql`, `modules/store/migrations_test.go`,
   `modules/store/geo_cache_test.go`, `DEVELOPMENT_PROGRESS.md`, `README.md`,
   `README.es.md`.
5. **Pruebas:** tests de temas (resolución de todos los IDs, paletas de 14
   colores válidos, CSS, colores de gráfica, textos ES/EN, prefs con todos los
   temas), test de caché/invalidación de `usage` con store real temporal, tests
   de migración a esquema 3 e índice, `go vet`/`go test -race` del núcleo y
   tests CGO de la app; comprobación visual de la página Opciones con el
   selector de temas y de la navegación con la app en la DB real migrada.
   Nota: en este entorno GTK/llvmpipe el proceso mantiene CPU de render en
   reposo incluso sin tick; el trabajo de refresco medido es ~45 ms de carga y
   ~35 ms de aplicación por segundo.

### Temas ampliados, animaciones y Acerca de (2026-12-22)

1. **40 temas + automático:** se añadieron OLED, Matrix, Summer, Winter,
   Pinky, Cyberpunk, Dracula, Nord, Tokyo Night, Sunset, Sunrise, Forest,
   Ocean, Lavender, Rose Gold, Cherry, Coffee, Mocha, Mint, Peach, Sakura,
   Amber, Neon, Ghost, Carbon, Arctic, Blood, Royal, Galaxy, Aurora, Desert,
   Tropical, Candy, Plasma, Slate, Lemon, Midnight, Ruby, Sapphire y Peacock,
   además de Automático. Claro y oscuro dejan de ser opciones del selector:
   quedan solo como paletas base que resuelve `auto`. Los valores antiguos de
   `gui.json` se migran al cargar (`light`/`dark` → `auto`, `oled-matrix` →
   `matrix`). Cada botón del selector (`FlowBox` envolvente) muestra el nombre
   y un punto con el color principal del tema.
2. **Animaciones:** CSS con `transition-property`/`duration` para fondos,
   texto y bordes en botones, navegación, chips y enlaces sociales, con estados
   `:active`; `GtkStack` usa un fundido cruzado de 140 ms al cambiar de panel.
3. **Configuración unificada:** se eliminó la página Opciones; Configuración
   reúne actualización automática, intervalo, idioma, selector de temas, origen
   de datos y restablecimiento (conserva el idioma).
4. **Acerca de:** estructura revisada con tarjeta de proyecto y enlace al
   repositorio, bloque de desarrollador con foto de perfil de GitHub grande a
   la izquierda (descarga asíncrona con `net/http`, límite de tamaño,
   validación de tipo de imagen y escritura atómica en la caché; marcador si
   falla) y redes sociales como enlaces con icono y el nombre de la red visible
   (GitHub y Telegram).
5. **Archivos y pruebas:** `modules/app/style.go`, `style_test.go`, `prefs.go`,
   `prefs_test.go`, `settings.go`, `window.go`, `i18n.go`, `sections.go`,
   `gtkui/gtkui.go`, `avatar.go` (nuevo), `avatar_test.go` (nuevo) y
   documentación. Se probaron catálogo de 41 opciones, paletas válidas, puntos
   de color y animaciones en CSS, migración de preferencias, descarga/caché y
   rechazo de respuestas inválidas con servidor local, y compilación CGO de la
   app; `go vet` y tests de la app pasan.

### Fase 7 — Optimización y estabilidad

1. **Objetivo:** optimizar memoria y estabilidad de la app y del lector de
   capturas, completar las pruebas y dejar la documentación final (permisos,
   privacidad, CLI, instalación, README y seguimiento) al día.
2. **Tareas realizadas:**
   - **PCAP en flujo y acotado:** `modules/packets` añade `ReadPCAPTail(r,
     keep)`, que lee el archivo completo descartando los registros antiguos y
     conserva solo los `keep` más recientes en un anillo ordenado, devolviendo
     además el total de paquetes; `keep=0` cuenta sin retener datos. El límite
     por registro baja de 16 MiB a 1 MiB (cubre el snaplen de 256 KiB del
     escritor). `ReadPCAP` mantiene su semántica sobre los mismos helpers.
   - **Carga de PCAP en la app:** `loadPCAPFile` usa `ReadPCAPTail` con
     `maxCaptureFrames=500` y devuelve el total; `loadPCAP` ya no lee todo el
     archivo para truncarlo después y muestra el aviso de truncado con el total
     real.
   - **Lecturas vivas fuera del hilo GTK:** nuevo `modules/app/live.go` con
     `liveSnapshot`, `liveReaders` y `collectLive`, que ejecuta en paralelo
     sockets, procesos, rutas, vecinos e interfaces Wi-Fi con timeout de 3 s por
     fuente. `refresh()` las lanza a la vez que la apertura/carga del store y
     entrega el snapshot vivo a `finishRefresh`/`applyRefresh` en el hilo GTK;
     si un `Loader` ya abierto falla al cargar, se muestra el error sin esperar
     las lecturas. `sections.go` y `wifi.go` consumen el snapshot en lugar de
     bloquear la interfaz con llamadas síncronas.
   - **Guarda de secuencia Wi-Fi:** `wifiScanSeq` y `wifiScanCurrent(seq, btn)`
     invalidan callbacks antiguos al detener el escaneo, cerrar la ventana,
     cambiar de botón o iniciar otro escaneo; `stopWifiScan` incrementa la
     secuencia además de cancelar el contexto.
   - **Documentación final:** `docs/PERMISSIONS.md` documenta permisos de la GUI
     (captura `AF_PACKET` con root/`CAP_NET_RAW`, `iw`/`nmcli` para Wi-Fi,
     diagnósticos bajo demanda, escrituras de usuario y avatar); `docs/PRIVACY.md`
     detalla las peticiones de red de la app (avatar de GitHub, diagnósticos y
     test de velocidad solo al pulsar Ejecutar); `docs/CLI.md` añade `stats` y
     `gui` y actualiza la cabecera; `docs/INSTALL.md` explica la GUI opcional
     (GTK 4, CGO, `make app`, Windows sin GUI); `docs/CONVENTIONS.md` incluye el
     binario opcional; `README.md` y `README.es.md` reflejan fases 0–7, Go 1.26,
     el tercer binario, las mejoras de estabilidad y enlaces de documentación;
     el texto de `sentinel gui --help` se actualiza; Acerca de muestra
     «Fases 0–7 completadas — desarrollo finalizado».
   - **Limpieza del seguimiento:** se eliminaron estados `[~]` obsoletos de la
     sección 7, se documentó el límite intencional del histórico por aplicación
     y protocolo como `[—]`, se actualizaron la reorganización de la interfaz,
     los temas, las decisiones y los próximos pasos.
3. **Archivos modificados o creados:** `modules/packets/pcap.go`,
   `modules/packets/pcap_test.go`, `modules/app/live.go` (nuevo),
   `modules/app/live_test.go` (nuevo), `modules/app/window.go`,
   `modules/app/sections.go`, `modules/app/wifi.go`,
   `modules/app/wifi_test.go` (nuevo), `modules/app/capture.go`,
   `modules/app/capture_test.go`, `modules/app/i18n.go`,
   `modules/cmd/sentinel/gui.go`, `docs/PERMISSIONS.md`, `docs/PRIVACY.md`,
   `docs/CLI.md`, `docs/INSTALL.md`, `docs/CONVENTIONS.md`, `README.md`,
   `README.es.md`, `DEVELOPMENT_PROGRESS.md`.
4. **Funcionalidades terminadas:** carga de PCAP con memoria acotada y cola de
   500 paquetes; refresco de la GUI sin E/S bloqueante en el hilo GTK; escaneo
   Wi-Fi protegido frente a callbacks obsoletos; documentación final de
   permisos, privacidad, CLI e instalación; estado de completado en Acerca de.
5. **Pruebas realizadas:** `gofmt`; `go vet ./...`; `go test -race ./...` (21
   paquetes del núcleo); `cd modules/app && go test -race ./...`; `make headers`
   (258 archivos); `make build`; `make app`; compilación cruzada
   `GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./...` y
   `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...`; cobertura con
   `go test -cover ./...` (`packets` 87.1 %, `cmd/sentinel` 82.0 %). Tests
   nuevos: anillo/tail de PCAP (1200→500, `keep` 0/negativo/mayor que total,
   truncados, registro sobredimensionado, tipo de enlace), cola de la app
   (525→500), lectores vivos concurrentes (éxito, fallo parcial, sin Wi-Fi,
   timeout y cancelación) y guarda de secuencia de escaneo Wi-Fi. No se pudo
   ejecutar `make lint` porque `golangci-lint` no está instalado.
6. **Problemas encontrados:** el lector PCAP ya no puede agotar memoria por
   número de paquetes, pero la lectura y el guardado de PCAP siguen siendo
   síncronos desde el botón; un archivo muy grande puede ocupar el hilo GTK
   mientras se procesa (el streaming acota la memoria, no el tiempo). El
   tráfico histórico por aplicación/protocolo de transporte no se persiste por
   diseño y las resoluciones DNS se muestran en Diagnóstico/Estadísticas, no en
   Red; ambos extremos quedan documentados sin bloques pendientes. Los avisos
   de tema GTK del sistema siguen siendo externos.
7. **Estado final:** completada.
8. **Próxima fase:** ninguna; mantenimiento.

### Rediseño de temas y gráficas (2026-12-22)

1. **Temas simplificados:** `style.go` sustituye el catálogo de 40 temas por
   dos temas base (`light` y `dark`) y 9 paletas de color (azul, turquesa,
   verde, morado, rosa, rojo, naranja, amarillo y gris), cada una con acento y
   color de texto propios para cada base. La interfaz de Configuración separa
   el selector Claro/Oscuro de las combinaciones de color; los valores antiguos
   de `gui.json` se migran al tema nuevo más cercano y los desconocidos caen en
   `light-blue`. Catálogo ES/EN y pruebas actualizados.
2. **Círculos reales:** se añadió `gtkui.ColorDot`, un `GtkDrawingArea` que
   dibuja con Cairo un círculo perfecto y se actualiza al cambiar de tema base;
   los puntos de color de Configuración y la leyenda de la gráfica de procesos
   lo usan en lugar de etiquetas con `border-radius`.
3. **Fuera barras confusas:** Red (rx/tx por interfaz y pings), Procesos
   (memoria), Tráfico (consumo de hoy/mes/proyección) y Protocolos muestran
   valores numéricos claros y alineados en lugar de `GtkProgressBar`; se
   eliminaron los helpers de barras y las fracciones proporcionales.
4. **Gráfica circular por proceso:** nuevo `gtkui.DonutChart` (Cairo) y helper
   puro `process_chart.go`, que agrupa procesos del mismo nombre, ignora los de
   RSS cero, muestra hasta 8 porciones y agrupa el resto en «Otros», con el
   total en el centro. La página Procesos muestra la gráfica con una leyenda
   lateral (círculo, nombre, memoria y porcentaje) y la lista de procesos con
   memoria a la derecha del nombre.
5. **Gráficas de líneas mejoradas:** el `Chart` Cairo dibuja curvas suaves,
   relleno tenue, punto final y rejilla más limpia; conserva su API y los
   colores se actualizan al cambiar de tema.
6. **Archivos:** `modules/app/style.go`, `style_test.go`, `prefs.go`,
   `prefs_test.go`, `settings.go`, `sections.go`, `capture.go`, `traffic.go`,
   `text.go`, `text_test.go`, `window.go`, `i18n.go`, `process_chart.go`
   (nuevo), `process_chart_test.go` (nuevo), `gtkui/gtkui.go`, `README.md`,
   `README.es.md`, `DEVELOPMENT_PROGRESS.md`.
7. **Pruebas:** catálogo de temas base y paletas, colores válidos y CSS,
   migración de todos los identificadores antiguos, preferencias, agregación y
   porcentajes de la gráfica de procesos, textos ES/EN; `go vet` y
   `go test -race` de la app y compilación CGO con `make app`.

### Fase 8 — Interactividad y experiencia de usuario (2026-12-22)

1. **Relleno de gráficas corregido:** el trazado suave de `Chart` reiniciaba el
   subcamino y rompía el polígono de relleno; ahora el área se construye como
   un único camino cerrado, recortado al rectángulo de la gráfica, y la línea
   se traza por separado. Las curvas conservan su suavizado.
2. **Gráficas de líneas interactivas:** al pasar el cursor muestran una guía
   vertical, marcadores y un recuadro con la hora y los valores; un clic fija
   o suelta el punto seleccionado. Tráfico, latencia e histórico usan etiquetas
   horarias y formatos propios (tasas, milisegundos y bytes).
3. **Gráficas circulares interactivas:** el cursor resalta la porción y muestra
   su porcentaje en el centro; se aplica a la memoria por proceso y a una nueva
   gráfica de tráfico por protocolo con leyenda lateral. `gtkui.DonutSliceAt`
   concentra la geometría del anillo en Go puro.
4. **Interacción con listas:** buscadores con filtrado por varios términos en
   Conexiones, Procesos, Rutas, Vecinos, Dispositivos, Eventos, Paquetes,
   Protocolos y Wi-Fi; ordenación de procesos por memoria, CPU o nombre; botón
   de copiar en filas y resultados; pausa/reanudar el refresco desde la
   cabecera; vaciado del búfer de captura; resúmenes y estados sin resultados.
5. **Páginas reorganizadas:** Resumen muestra primero métricas y uso, luego la
   gráfica y las IP; Red coloca interfaces, gráfica de latencia y pings;
   Tráfico pone la gráfica arriba y el uso en fila; Procesos y Protocolos
   muestran su gráfica antes de la lista; Estadísticas agrupa los resúmenes en
   fila y ordena histórico, picos, interfaces, destinos, protocolos, buckets,
   eventos, límites y exportación; Configuración abre con Apariencia.
6. **Textos:** se corrigieron las notas que aún hablaban de barras, se añadió
   la ayuda de interacción de las gráficas y el catálogo ES/EN quedó
   sincronizado; Acerca de indica «Fases 0–8 completadas — interactividad y
   experiencia de usuario».
7. **Archivos:** `modules/app/gtkui/gtkui.go`, `interact.go` (nuevo),
   `interact_test.go` (nuevo), `ui_helpers.go` (nuevo), `window.go`,
   `sections.go`, `capture.go`, `traffic.go`, `stats.go`, `wifi.go`,
   `settings.go`, `security.go`, `style.go`, `i18n.go`, `README.md`,
   `README.es.md`, `DEVELOPMENT_PROGRESS.md`.
8. **Pruebas:** filtrado por consulta, ordenación de procesos, agregación de
   protocolos, etiquetas horarias y geometría `DonutSliceAt`; `go vet`,
   `go test -race` de la app, `make vet test headers build`, compilación de
   la app GTK y compilación cruzada Windows/Linux arm64.

### Fase 9 — Temas, personalización y experiencia (2026-12-22)

1. **Temas ampliados y modo automático:** `style.go` define cinco bases
   ordenadas de más clara a más oscura (Claro blanco, Sepia beige cálido, Gris
   neutro, Oscuro negro/gris y OLED negro puro `#000000`) y un botón
   Automático que sigue el esquema de color del escritorio (`GSettings
   color-scheme` y nombre del tema GTK), sin dejarse engañar por el propio
   `SetPreferDark`. Se añadieron 17 paletas de acento (cian, lima, coral, rosa
   fuerte, magenta, violeta, índigo, marrón...), cada una con su variante clara
   y oscura; las opciones seleccionadas (tema, paleta, métrica, orden, pestaña
   lateral) se resaltan con el color de acento.
2. **Más opciones de interfaz:** `prefs.go` y Configuración añaden interfaz
   compacta, reducir animaciones, relleno bajo las gráficas, iniciar en pausa e
   intervalos de refresco de 1, 2, 5, 10 y 30 segundos, con persistencia en
   `gui.json` y valores por defecto compatibles.
3. **Procesos con RAM, CPU, red y disco:** `domain.Process` incorpora
   `DiskBytes`, `NetBytes` y `CPUPercent`; el lector Linux suma `read_bytes` y
   `write_bytes` de `/proc/<pid>/io`, calcula la CPU % entre muestras y
   atribuye tráfico TCP por PID con un lector opcional basado en `ss -tinp`
   (sin fallar si no está instalado). `process_chart.go` generaliza la donut a
   la métrica elegida (RAM/CPU/Red/Disco), la página permite ordenar por todas
   y cada fila muestra CPU %, red, disco, hilos y sockets. Al pasar el cursor
   por una porción de la donut se resaltan la leyenda y las filas
   correspondientes de la lista, incluyendo el grupo «Otros».
4. **Acerca de corregido y mejorado:** nueva tarjeta de proyecto con estado
   actualizado, avatar dibujado con Cairo en un marco redondeado recortado que
   ya no se sale de su caja, tarjetas homogéneas de GitHub, Telegram e
   Instagram (`https://www.instagram.com/dansrubio/`), biografía, tarjetas de
   funciones destacadas e insignia de temas extras.
5. **Easter egg y temas extra:** pulsar diez veces la foto del desarrollador
   cuenta las pulsaciones, desbloquea de forma persistente diez temas de
   cultura popular (Matrix, Terminal, Evangelion, Berserk, Naruto, One Piece,
   Cyberpunk, Vaporwave, Dragon Ball y Zelda) y gira el avatar una vuelta
   completa con suavizado (salvo con animaciones reducidas). Los temas aparecen
   en Configuración al desbloquearse, con selección resaltada, y aplican su
   paleta completa más una banda `Motif` minimalista dibujada con Cairo en
   Acerca de (lluvia matrix, terminal, anillos, trazos, espiral, olas, sol
   cyberpunk, etc.).
6. **Archivos:** `modules/app/style.go`, `extra_themes.go` (nuevo),
   `easter.go` (nuevo), `process_usage.go` (nuevo), `prefs.go`, `settings.go`,
   `sections.go`, `window.go`, `process_chart.go`, `interact.go`, `live.go`,
   `text.go`, `i18n.go`, `gtkui/gtkui.go`, `modules/domain/process.go`,
   `modules/platform/processes_linux.go`, `processes_other.go`,
   `process_network_linux.go` (nuevo), `README.md`, `README.es.md`,
   `DEVELOPMENT_PROGRESS.md`.
7. **Pruebas:** catálogo de bases/paletas/auto/temas extra, migración y CSS,
   preferencias y desbloqueo, agregación por métrica, CPU % y red, easter egg y
   giro, parser de `/proc/<pid>/io` y de `ss -tinp`, textos ES/EN; `make vet
   test headers build`, `go test -race` de la app, `make app` y compilaciones
   cruzadas Windows amd64/Linux arm64.

### Fase 10 — Temas ilustrados y pulido de Acerca de (2026-12-23)

1. **Botones de enlace de Acerca de corregidos:** `GtkLinkButton` tiene nodo
   CSS `link`, no `button`; se sustituyeron los selectores `button.social-link`
   por `.social-link` / `link.social-link` con estados hover y active, texto
   sin subrayado y tarjetas sociales homogéneas con más relleno. El enlace del
   repositorio queda compacto y alineado a la izquierda.
2. **Fondos ilustrados para temas extra:** cada tema desbloqueable incluye un
   JPEG 1280×800 embebido con `go:embed` (`modules/app/assets/backgrounds/`),
   todos CC0 o de dominio público procedentes de Wikimedia Commons, con
   autores, licencias y enlaces en `modules/app/assets/CREDITS.md`. El nuevo
   `Backdrop` pinta la imagen a ventana completa con velo degradado, brillo
   del acento y emblema procedural; `.extra-theme` vuelve translúcidas la
   barra lateral, la cabecera, las tarjetas y los controles para que el fondo
   se vea sin perder legibilidad. El `Motif` de Acerca de pinta también la
   imagen con degradado y motivo.
3. **Catálogo actualizado:** se retiró Terminal y se añadieron Dark Souls,
   Metal Gear, Call of Duty y Assassin's Creed (13 temas en total), cada uno
   con paleta completa, motivo propio, fondo asignado y etiquetas ES/EN.
4. **Colores más sólidos y vivos:** bases y 17 paletas con bordes y superficies
   más definidos y acentos más saturados; títulos de página, tarjetas y
   secciones usan el color de acento, las tarjetas llevan borde superior de
   acento y las insignias mezclan acento; se mantienen el modo automático, las
   cinco bases ordenadas y OLED en negro puro.
5. **Archivos:** `modules/app/style.go`, `extra_themes.go`, `assets.go`
   (nuevo), `assets/backgrounds/*.jpg` (nuevos), `assets/CREDITS.md` (nuevo),
   `settings.go`, `window.go`, `i18n.go`, `gtkui/gtkui.go`, `style_test.go`,
   `README.md`, `README.es.md`, `DEVELOPMENT_PROGRESS.md`.
6. **Pruebas:** catálogo de 13 temas con identificadores y fondos únicos,
   decodificación JPEG 1280×800 y rechazo de rutas inválidas, resolución de
   `Background`, selectores de enlace `link.social-link`/`.social-link:hover`,
   reglas CSS de transparencia `.extra-theme` y `alpha()`, paridad ES/EN y
   preferencias; `make headers vet test build app`, `go vet`/`go test -race`
   de la app, compilaciones cruzadas y `git diff --check`.
7. **Mantenimiento DNS:** `SystemDNS.Lookup` comprueba también el reloj frente
   a la fecha límite del contexto padre cuando el socket deja de esperar unas
   micras antes de que el temporizador marque `ctx.Done()`, de modo que
   `TestLookupCanceledWhileWaiting` devuelve `context.DeadlineExceeded` de
   forma determinista (100 ejecuciones con `-race` superadas).

### Pulido de gráficas, tarjetas sociales y avatar (2026-12-23)

1. **Margen superior en las gráficas:** `chartAxisMax` (en `sections.go`)
   amplía el techo del eje un 20 % por encima del pico real y rechaza valores
   no positivos o no finitos. Las gráficas de tráfico, latencia y estadísticas
   lo usan al llamar a `SetSeries`; los metadatos siguen mostrando el pico real.
2. **Tarjetas sociales de Acerca de:** `socialButton` y `socialCard` centran
   iconos, nombres y arrobas dentro de los botones; las descripciones ES/EN
   («Ver GitHub del desarrollador», «Ver Telegram del desarrollador», «Ver
   Instagram del desarrollador» y «Ver repositorio del proyecto en GitHub») se
   muestran como tooltip y como etiqueta accesible en lugar de la URL.
3. **Avatar estable:** la animación de giro usa una secuencia (`avatarAnimSeq`)
   y `avatarSpinStep`; una reconstrucción de página o un giro nuevo invalidan
   el callback antiguo sin tocar widgets destruidos, el botón y el avatar se
   mantienen visibles/sensibles y la imagen en caché se recarga al desbloquear.
4. **Pruebas y verificación:** pruebas puras de `chartAxisMax`, `avatarSpinStep`
   y descripciones del catálogo; comprobación visual en GTK 4 (Broadway) de
   gráficas con picos, iconos sociales centrados, clics 3 y 10 sobre el avatar
   y desbloqueo de temas.

### Fase 11 — Experiencia y accesibilidad (2026-12-24)

1. **Atajos y paleta de comandos:** `gtkui.ApplicationWindow.ConnectKeys` añade
   un `GtkEventControllerKey` en fase de captura y entrega nombre de tecla y
   modificadores a `app.onKey`. `Ctrl+K` (o el botón de búsqueda de la cabecera)
   abre una paleta superpuesta con campo de búsqueda, filas reutilizables,
   selección con `↑`/`↓` y ejecución con `Enter`/`Esc`; `F1` muestra la ayuda de
   atajos, `Ctrl+R`/`F5` actualizan y `Ctrl+Shift+P` pausa o reanuda. El filtrado
   ignora mayúsculas y tildes, acepta varios términos y conserva el orden; cada
   fila y control tiene etiqueta accesible. `shortcuts.go` concentra la lógica
   pura (normalización, acciones, selección con envoltura y filtrado).
2. **Perfiles de apariencia:** Configuración ofrece cuatro perfiles integrados
   (predeterminado, claro compacto, oscuro compacto y OLED enfocado) y permite
   guardar la combinación actual de tema, interfaz compacta, animaciones
   reducidas y relleno de gráficas con un nombre; los perfiles personalizados
   se normalizan (espacios, duplicados sin distinguir mayúsculas, máximo 20 y
   40 caracteres), se pueden aplicar o eliminar y se persisten en `gui.json`.
   Aplicar un perfil actualiza de inmediato los controles de la página.
3. **Exportación de gráficas:** las gráficas de tráfico, latencia y
   estadísticas incorporan botones PNG y Copiar imagen. `Chart.ExportPNG`
   renderiza con Cairo sobre una superficie de imagen fuera de pantalla a
   960×340 (tráfico/estadísticas) o 960×260 (latencia), conserva umbral, colores
   y relleno, y `saveChartPNG` escribe de forma atómica en `exports/` dentro del
   directorio de datos; `Chart.CopyPNG` publica la textura en el portapapeles
   mediante `gdk_clipboard_set_texture`. Cada tarjeta muestra el resultado o el
   error y desactiva la acción con un aviso claro si aún no hay datos.
4. **Umbrales visuales configurables:** `prefs.go` guarda
   `traffic_threshold_mib` y `latency_threshold_ms` (0 desactiva; valores no
   finitos o negativos se rechazan y se limitan a topes amplios). Configuración
   los edita en vivo aceptando coma o punto decimal, muestra un aviso si la
   entrada no es válida y el botón de restablecer vuelve a 0. `Chart.SetThreshold`
   dibuja una línea discontinua con etiqueta y color de aviso; el techo de
   escala (`chartDisplayMax`) amplía el eje si el umbral supera el pico para que
   nunca quede fuera de la caja, tanto en pantalla como al exportar.
5. **Archivos:** `modules/app/shortcuts.go`, `shortcuts_test.go`, `palette.go`,
   `profiles.go`, `profiles_test.go`, `chart_export.go`, `chart_export_test.go`
   (nuevos), `window.go`, `sections.go`, `stats.go`, `settings.go`, `prefs.go`,
   `prefs_test.go`, `i18n.go`, `style.go`, `gtkui/gtkui.go`,
   `gtkui/gtkui_test.go` (nuevo), `README.md`, `README.es.md`,
   `DEVELOPMENT_PROGRESS.md`.
6. **Pruebas:** correspondencia de atajos, acciones de navegación de la paleta,
   selección con envoltura, filtrado sin tildes y por varios términos, claves
   del catálogo usadas por la paleta, perfiles (saneado, duplicados, límite,
   alta/baja), umbrales (límites, coma decimal, entradas inválidas), escala con
   umbral `chartDisplayMax`, nombres/tamaños/guardado atómico PNG, preferencias
   inválidas y paridad del catálogo ES/EN; además de `go test -race`, `go vet`,
   `make vet test headers build app` y comprobación visual en GTK 4 (Broadway)
   con datos reales: apertura, filtrado con y sin tildes, navegación y ejecución
   de la paleta, ayuda con `F1`, perfiles integrados y personalizados (aplicar,
   guardar y eliminar), rechazo de umbrales inválidos, línea de umbral a 2 MiB/s
   con eje ampliado en Tráfico, exportación PNG de Tráfico y Estadísticas
   (960×340), copia al portapapeles, y atajos `Ctrl+Shift+P`, `F5` y `Ctrl+R`.

## 9. Estado actual del proyecto

- **HostPOS WiFi completado.** Administración integral de punto de acceso con backend `modules/hotspot`, repositorio SQLite en `hotspot.db`, backend Linux en `modules/platform/hotspot_linux.go` y páginas GTK (`modules/app/hostpos*.go`): dashboard, dispositivos, conexiones, whitelist, blacklist, configuración de seguridad/radio/señal, red y DHCP, velocidad y tráfico, estadísticas, registro de eventos y diagnóstico. No se añadieron dependencias externas.
- **Temas especiales canjeables:** tras los diez toques del avatar se muestra en Configuración un menú de canje; escribir el nombre de un tema desbloquea solo ese tema y lo persiste en `unlocked_themes`. El catálogo tiene 22 temas tras añadir USA, Cuba, Comunismo, DEXTER, Money, GTA6, JAPON, España y Toxic con fondos 1280×800 y motivos Cairo propios.
- **Fases 0–11 completadas.** Motor funcional e instalado: `sentinel`/`sentineld`
  en `~/.local/bin`, servicio systemd --user activo, app de escritorio instalada
  y lanzador de escritorio creado.
- La app muestra datos reales de la DB: interfaces con velocidades, ping,
  dispositivos LAN, uso hoy/mes/proyección y eventos con títulos en español, y
  ofrece diagnóstico interactivo bajo demanda (ping, traceroute, DNS, whois,
  puertos, IP, velocidad, TLS y cabeceras HTTP), análisis Wi-Fi, monitor de
  seguridad con observaciones explícitas y estadísticas históricas con picos y
  exportación CSV/JSON; `sentinel stats` ofrece el mismo histórico en el CLI.
  La carga del snapshot y las lecturas vivas corren fuera del hilo GTK y PCAP se
  carga en flujo con cola de 500 paquetes. La página de procesos muestra CPU %,
  red (sockets TCP visibles vía `ss`) y disco (`/proc/<pid>/io`) además de RAM.
- Confirmado en commit `9e5c99f` («Modified UI and added a dashboard…»).

## 10. Funcionalidades implementadas

- Daemon de muestreo (interfaces, ping, dispositivos, WAN, geo) con eventos.
- CLI completo y TUI.
- App nativa GTK de solo lectura con refresco automático y estados vacíos claros.
- Diagnóstico interactivo en la app: ping, traceroute/tracepath, DNS, whois,
  escáner TCP autorizado, IP/geo, test de velocidad, TLS y cabeceras HTTP.
- Análisis Wi-Fi en la app: enlace actual y escaneo de redes cercanas con
  estados claros según hardware/permisos.
- Monitor de seguridad en la app: sockets clasificados y observaciones
  heurísticas con motivos explícitos, sin afirmar amenazas.
- Estadísticas históricas: intervalos por minuto/hora/día, desglose por
  interfaz y destino de prueba (IP/host/URL), protocolos de prueba, eventos por
  tipo, picos y exportación CSV/JSON desde la app y con `sentinel stats`.
- `sentinel gui` como lanzador; página de escritorio en el menú de aplicaciones.
- Uso contabilizado por día/mes con proyección (`modules/usage`).
- Estabilidad y memoria acotada: PCAP en flujo con cola de 500 paquetes y
  registro máximo de 1 MiB; lecturas vivas del host fuera del hilo GTK en
  paralelo con el store; guarda de secuencia en escaneos Wi-Fi; documentación
  final de permisos y privacidad.
- **HostPOS WiFi:** backend de dominio, persistencia SQLite en `hotspot.db`, backend Linux (`modules/platform/hotspot_linux.go`), GUI completa con pestañas internas y refresco cada 2 s mediante `gtkui.IdleAdd`, validación previa y rollback, política blacklist > whitelist > autenticación normal, reservas DHCP, límites de velocidad y cuota, contabilidad real desde el arranque del módulo, eventos, exportación CSV/JSON y diagnóstico.
- **Temas especiales y estabilidad de la GUI:** canje individual por nombre tras el easter egg, 9 temas nuevos con fondos y motivos, supresión de callbacks de `DropDown` durante actualizaciones programáticas para evitar recursión GTK, y una sola consulta mensual de uso por refresco.

## 11. Funcionalidades pendientes

No quedan funcionalidades pendientes de las fases 0–11 ni del módulo HostPOS WiFi. Únicamente quedan límites intencionales documentados en la sección 7 y en la propia interfaz:

- El histórico persistido no incluye tráfico por aplicación ni por protocolo de
  transporte (solo en vivo en Conexiones, Seguridad, Paquetes y Protocolos).
- Las resoluciones DNS se consultan en Diagnóstico y Estadísticas; la página Red
  muestra IPs, MAC, gateway y latencia, sin duplicar DNS.
- Wi-Fi y captura de paquetes dependen del hardware y de los permisos del
  sistema, con estados claros cuando faltan.
- La carga/guardado de PCAP es síncrona desde el botón (memoria acotada, no así
  el tiempo de proceso de archivos enormes).
- **HostPOS WiFi en el equipo de pruebas:** `hostapd` no está instalado y no hay `sudo` sin contraseña; el AP básico WPA2-PSK + DHCP funciona mediante el backend NetworkManager compartido (`nmcli` + permisos polkit del grupo `wheel`) sin sudo, con validación real. Las funciones avanzadas (WPA3/mixto/abierta/SSID oculto/doble banda, límites tc, política nftables, reservas DHCP, DNS personalizado, límites de clientes/tiempos) siguen requiriendo hostapd/permisos administrativos y se reportan como `needs_config`/`needs_permissions` sin fingir éxito. El adaptador `wlan0` solo admite AP en 2,4 GHz (canales 1–11), 5 GHz está NoIR/deshabilitado, no hay 11ax ni doble banda simultánea.

## 12. Errores conocidos

- Warnings de tema GTK del usuario (`gtk.css` del tema) al lanzar la app;
  ajenos al proyecto, no rompen la interfaz.
- `golangci-lint` no está instalado en esta máquina: `make lint` se omite.
- Sin `loginctl enable-linger`, el servicio `sentineld` se detiene al cerrar
  la sesión (decisión del usuario; se documenta, no es un error de la app).

## 13. Decisiones técnicas importantes

1. **GUI web → GUI nativa:** se eliminó la GUI web experimental; la app GTK es
   el producto visible. El lanzador `sentinel gui` ejecuta la app nativa.
2. **Binding GTK propio mínimo** en vez de gotk4 (build >35 min inviable).
3. **Módulo anidado CGO aislado** para cumplir la regla CGO=0 del núcleo.
4. **Modelo de lectura compartido** `modules/dashboard`: una sola lógica de
   Snapshot para TUI y GUI; cero SQL fuera de `modules/store`.
5. **Sin `os/exec` fuera de `modules/platform`** (ni en comentarios): criterio
   del responsable del proyecto, verificado con grep.
6. **Widgets reutilizados** en la GUI: los refrescos actualizan textos, valores
   y gráficas, nunca reconstruyen el layout.
7. **Read-only estricto:** la app abre la DB con `OpenReadOnly`; si no existe,
   lo explica y sugiere iniciar `sentineld`.
8. **Un solo timer central** (`gtkui.TimeoutAdd` de 1 s): el intervalo de datos
   es múltiplo del tick (1/2/5 s) y se puede pausar; no hay temporizadores por
   módulo ni cargas duplicadas.
9. **Temas por recarga de un único proveedor CSS:** `AddCSS` reutiliza un solo
   `GtkCssProvider`; la apariencia combina una de las cinco bases ordenadas
   (Claro, Sepia, Gris, Oscuro y OLED) o el modo Automático del sistema con 17
   paletas de acento, cada una con variante clara y oscura; los círculos del
   selector son widgets `ColorDot` dibujados con Cairo; los temas extra
   desbloqueables usan paletas completas, fondos JPEG embebidos y motivos
   tanto en `Backdrop` (detrás de superficies translúcidas) como en `Motif`.
   Las bases y paletas usan colores más sólidos y vivos para dar protagonismo
   al acento. Los identificadores antiguos de `gui.json` se migran al cargar
   (`auto` pasa a `auto-blue`, `oled` a `oled-gray` y los 40 nombres
   anteriores a su base más cercana). Las transiciones CSS y el fundido cruzado de 140 ms se mantienen
   sin reconstruir widgets y se desactivan con «Reducir animaciones».
10. **Estados honestos sin bloques pendientes:** las páginas muestran datos
    reales o estados vacíos explicativos; los límites intencionales (histórico
    no persistido, Wi-Fi sin hardware/permisos, captura sin privilegios) se
    explican en la propia UI, sin datos simulados ni bloques «pendiente · Fase N»
    obsoletos.
11. **Diagnóstico bajo demanda:** la app sigue siendo de solo lectura sobre la
    base de datos; las herramientas de Diagnóstico solo hacen peticiones de red
    cuando el usuario pulsa «Ejecutar», se cancelan al salir o cambiar de
    idioma, se actualizan en el hilo de GTK con `gtkui.IdleAdd` y el escáner de
    puertos exige confirmación de autorización.
12. **Seguridad sin alarmismo:** `modules/security` solo clasifica sockets y
    produce observaciones con el motivo explícito; la UI las presenta como
    avisos o información, nunca como amenazas confirmadas, y el monitor de
    conexiones reutiliza la misma lectura de sockets que la página Conexiones.
13. **Wi-Fi según hardware y permisos:** `platform.WifiInspector` devuelve
    listas vacías si no hay hardware, `ErrNotSupported` fuera de Linux y
    errores centinela claros si faltan permisos o la interfaz está caída; el
    escaneo se ejecuta en segundo plano y se cancela al salir o cambiar de
    idioma.
14. **Estadísticas honestas y acotadas a lo persistido:** `modules/stats`
    agrega únicamente las métricas y eventos guardados (interfaces, sondas
    ping/DNS/HTTP, eventos); el tráfico por aplicación y por protocolo de
    transporte no se persiste y se indica en la propia página. Los intervalos
    están alineados en UTC, los contadores ignoran reinicios y el primer
    intervalo del rango, la carga se hace en segundo plano con cancelación y
    guarda de secuencia, y la exportación escribe de forma atómica en la
    carpeta indicada.
15. **Refresco sin bloquear GTK:** `dashboard.Loader.Load` corre fuera del hilo
    de la interfaz en un único vuelo por ventana; los ticks concurrentes se
    fusionan, el cierre cancela la carga y los resultados obsoletos se
    descartan. La caché de `usage` (TTL 15 s, invalidable al refrescar a mano)
    evita repetir tres escaneos por tick, y el índice `idx_metrics_ts`
    (migración 3) hace inmediata la consulta de la métrica más reciente.
16. **Memoria acotada en PCAP:** `ReadPCAPTail` lee el archivo en flujo y retiene
    solo los 500 paquetes más recientes en un anillo (con `ReadPCAP` reutilizando
    los mismos helpers), y cada registro se limita a 1 MiB para que un archivo
    enorme o corrupto no agote la memoria; la app muestra el total real y el
    aviso de truncado.
17. **Lecturas vivas fuera del hilo GTK:** `modules/app/live.go` recolecta
    sockets, procesos, rutas, vecinos e interfaces Wi-Fi en goroutines separadas
    con timeout de 3 s por fuente, en paralelo con la apertura/carga del store;
    la UI solo renderiza el snapshot ya listo y las peticiones fallidas se
    muestran por sección sin bloquear el resto.
18. **Guarda de secuencia en Wi-Fi:** los callbacks de escaneo comprueban
    `wifiScanSeq`, el botón y el cierre de ventana; cancelar o iniciar otro
    escaneo invalida cualquier resultado pendiente.
19. **Permisos y privacidad documentados para la GUI:** captura `AF_PACKET` con
    root/`CAP_NET_RAW`, Wi-Fi vía `iw`/`nmcli` con polkit o `CAP_NET_ADMIN`,
    diagnósticos y avatar solo bajo demanda, escrituras limitadas a directorios
    de usuario y rutas elegidas.
20. **HostPOS WiFi:** dominio en `modules/hotspot`, persistencia en una base
    SQLite separada (`hotspot.db`) administrada por `modules/store`, backend
    Linux en `modules/platform/hotspot_linux.go` con ejecución directa mediante
    argumentos (sin construir órdenes de shell), backend compuesto en
    `modules/platform/hotspot_auto_linux.go` que usa hostapd con `sudo -n` si
    está disponible y, si no, NetworkManager en modo compartido (`nmcli` +
    polkit del grupo `wheel`) para el AP básico WPA2-PSK + DHCP sin sudo.
    Incluye validación y rollback antes de aplicar cambios, prioridad blacklist >
    whitelist > autenticación normal, estadísticas reales solo desde el arranque
    del módulo y detección honesta de capacidades/backend. La GUI expone siete
    páginas independientes en la barra lateral (Dashboard, Dispositivos,
    Conexiones, Control de Acceso, Configuración de WiFi y Red, Velocidad,
    Tráfico y Estadísticas, Registro y Diagnóstico) con refresco real cada 2 s
    vía `gtkui.IdleAdd`.
21. **Temas especiales canjeables y refresco:** el easter egg de diez toques
    persiste `ExtrasUnlocked` y muestra el menú de canje; cada nombre escrito
    desbloquea solo su tema (sin alterar los demás) y `UnlockedThemes` se
    valida al cargar. Los desplegables suprimen sus callbacks durante
    actualizaciones programáticas para evitar señales GTK recursivas, y
    `loadUsage` reutiliza un único escaneo mensual para día, mes y proyección.

## 14. Próximos pasos

1. Las fases 0–11 y el módulo HostPOS WiFi están completados; no quedan fases
   de desarrollo planificadas.
2. Mantenimiento: corregir incidencias del uso real y mantener dependencias y
   documentación cuando cambie el comportamiento.
3. El AP básico funciona con NetworkManager sin sudo. En equipos donde se
   necesiten funciones avanzadas (WPA3/mixto/abierta/SSID oculto, límites tc,
   política nftables, reservas DHCP o DNS personalizado), instalar `hostapd`,
   `hostapd_cli`, `dnsmasq`, `nftables`, `iproute2` e `iw` y configurar
   permisos administrativos acotados (`root` o reglas `sudo -n` específicas;
   HostPOS nunca modifica sudoers ni polkit automáticamente).
4. Actualizar este documento si se modifica o amplía alguna funcionalidad.

