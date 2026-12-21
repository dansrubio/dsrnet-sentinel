# Network Inspector — Development Progress

> Documento central de seguimiento del desarrollo. Se actualiza **siempre** que una
> funcionalidad se comienza, se modifica, se completa o se bloquea. Ninguna
> herramienta se marca como completada sin implementación real probada.

- **Última actualización:** 2026-12-21
- **Fase actual:** Fase 1 completada; siguiente: Fase 2 — Sistema de monitorización
- **Última tarea completada:** rediseño de la interfaz a 8 pestañas + Configuration & About, verificada en pantalla real (Wayland/niri)
- **Herramienta en desarrollo:** ninguna (entre fases)
- **Próxima acción concreta:** servicios de recolección de la Fase 2 (interfaces completas, conexiones, procesos, rutas, ARP)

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
- **modules/store**: único paquete con SQL; lector de solo lectura para la GUI.
- **modules/dashboard**: modelo de lectura compartido (`Snapshot`) que alimenta
  a la TUI y a la GUI; formatea bytes/velocidades.
- **modules/app**: aplicación de escritorio nativa (módulo Go anidado separado).
  - `gtkui/`: binding GTK 4 mínimo escrito a mano (cgo), solo los widgets que
    se usan. Se descartó gotk4: su primer build tardaba >35 min.
  - `main.go`: abre config + store de solo lectura (igual que el CLI).
  - `window.go`: ventana, sidebar/pestañas, refresco central, CSS.
  - `sections.go`: builders y actualización de cada sección (widgets reutilizados).
  - `text_es.go`: textos en español para el usuario (fechas relativas, títulos
    de eventos, decimales con coma).
- **modules/cmd/sentinel**: CLI (cobra). `sentinel gui` localiza y lanza la app
  de escritorio; nunca usa E/S de shell fuera de `modules/platform`.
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
│   ├── alerts/  app/ (+gtkui)  cmd/  cmdutil/  config/  daemon/
│   ├── dashboard/  devices/  domain/  geo/  netdev/  platform/
│   ├── probe/  report/  store/  tui/  usage/
│   └── app/go.mod            # módulo anidado (CGO/GTK4 aislado)
├── pkg/
├── scripts/                  # check_headers.sh, etc.
└── testdata/
```

## 7. Lista completa de módulos y herramientas

Estados: `[ ]` no iniciada · `[~]` en desarrollo · `[x]` completada · `[!]` bloqueada.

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
| Estado general de la conexión | [~] | En vivo / sin datos recientes (se amplía en Fase 1) |
| Gráfica de tráfico en tiempo real | [ ] | Fase 2 (historial incremental + barra histórica) |
| IP pública / privada, MAC, gateway, DNS | [ ] | Fase 2: provienen de interfaces y rutas del sistema |
| Latencia / jitter / pérdida (resumen) | [~] | Ya visibles en la pestaña Network (ping) |

### TAB 2 — Network

| Herramienta | Estado | Descripción |
|---|---|---|
| Network Interfaces | [~] | Listado con velocidades ↓/↑ real; faltan IP/MAC/MTU/UP-DOWN |
| Dispositivos LAN | [x] | Hostname/IP/MAC/interfaz/fabricante (antes: pestaña propia) |
| Connections Monitor | [ ] | Fase 2: TCP/UDP, puertos, PID/proceso (netlink) |
| Processes Monitor | [ ] | Fase 2: consumo y conexiones por proceso |
| Routing Table | [ ] | Fase 2: rutas IPv4/IPv6 vía netlink |
| ARP / Neighbor Inspector | [ ] | Fase 2 (los dispositivos LAN ya usan ARP/neighbor) |

### TAB 3 — Traffic

| Herramienta | Estado | Descripción |
|---|---|---|
| Traffic Monitor | [~] | Acumulado hoy/mes/proyección real; faltan serie temporal |
| Packet Analyzer | [ ] | Fase 3 (requiere captura; permisos a evaluar) |
| Protocol Statistics | [ ] | Fase 3 |
| PCAP Manager | [ ] | Fase 3 |

### TAB 4 — Diagnostics

| Herramienta | Estado | Descripción |
|---|---|---|
| Ping (existente como dato) | [~] | Latencia/pérdida por objetivo desde el daemon |
| Traceroute / Tracepath | [ ] | Fase 4 |
| DNS Lookup | [ ] | Fase 4 |
| Whois | [ ] | Fase 4 |
| Port Scanner | [ ] | Fase 4 (solo sistemas propios o autorizados) |
| IP Lookup | [ ] | Fase 4 (geo/ASN ya parcialmente en el motor) |
| Speed Test | [ ] | Fase 4 |
| SSL/TLS Checker | [ ] | Fase 4 |
| HTTP Headers | [ ] | Fase 4 |

### TAB 5 — Wi-Fi

| Herramienta | Estado | Descripción |
|---|---|---|
| Wi-Fi Analyzer | [ ] | Fase 5; depende del hardware y permisos (iw/netlink) |

### TAB 6 — Security

| Herramienta | Estado | Descripción |
|---|---|---|
| Registro de eventos/alertas | [x] | Eventos del motor con motivo legible (antes: pestaña Eventos) |
| Monitor de conexiones entrantes/salientes | [ ] | Fase 5 |
| Detección de anomalías | [ ] | Fase 5; nunca presentar sospechas como amenazas confirmadas |

### TAB 7 — Statistics

| Herramienta | Estado | Descripción |
|---|---|---|
| Resumen histórico (hoy/mes/proyección) | [~] | Datos reales de `modules/usage`; faltan gráficas/exportación |
| Exportación CSV/JSON | [ ] | Fase 6 |

### TAB 8 — Configuration & About

| Herramienta | Estado | Descripción |
|---|---|---|
| About the Project | [x] | Descripción exacta pedida, versión real de build, repo enlazado (verificado en pantalla) |
| Developer (Telegram/GitHub) | [x] | Enlaces clicables GtkLinkButton a t.me/dansrubio y github.com/dansrubio |
| Application Information | [x] | SO/kernel/arq. reales (`platform.KernelRelease` + runtime) |
| Configuration | [~] | Intervalo de refresco (1 s defecto, 2/5 s, pausa) y tema claro/oscuro/automático funcionales; resto declarado pendiente en la propia UI |

### Sistema de actualización en tiempo real

| Herramienta | Estado | Descripción |
|---|---|---|
| Refresco central único (sin temporizadores por módulo) | [~] | Tick fijo de 1 s con múltiplos 1/2/5 s configurables y pausa implementados; pendiente reducir la actividad con la ventana minimizada |
| Historial limitado para gráficas | [ ] | Fase 2 |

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

### Fase 3 — Análisis de tráfico

Traffic Monitor con serie temporal, Packet Analyzer, Protocol Statistics, PCAP Manager.

### Fase 4 — Diagnóstico

Ping interactivo, Traceroute/Tracepath, DNS Lookup, Whois, Port Scanner
(solo sistemas propios/autorizados), IP Lookup, Speed Test, SSL/TLS Checker, HTTP Headers.

### Fase 5 — Wi-Fi y seguridad

Wi-Fi Analyzer según hardware/permisos; Security Monitor con motivos explícitos.

### Fase 6 — Estadísticas

Históricos por minuto/hora/día, por aplicación/interfaz/protocolo/IP, picos,
exportación CSV/JSON.

### Fase 7 — Optimización y estabilidad

Pruebas completas, memoria, permisos, documentación final.

## 9. Estado actual del proyecto

- Motor funcional e instalado: `sentinel`/`sentineld` en `~/.local/bin`,
  servicio systemd --user activo, app de escritorio instalada y lanzador de escritorio creado.
- La app muestra datos reales de la DB: interfaces con velocidades, ping,
  dispositivos LAN, uso hoy/mes/proyección y eventos con títulos en español.
- Confirmado en commit `9e5c99f` («Modified UI and added a dashboard…»).

## 10. Funcionalidades implementadas

- Daemon de muestreo (interfaces, ping, dispositivos, WAN, geo) con eventos.
- CLI completo y TUI.
- App nativa GTK de solo lectura con refresco automático y estados vacíos claros.
- `sentinel gui` como lanzador; página de escritorio en el menú de aplicaciones.
- Uso contabilizado por día/mes con proyección (`modules/usage`).

## 11. Funcionalidades pendientes

Todas las marcadas `[ ]`/`[~]` en la sección 7 de este documento.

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
6. **Widgets reutilizados** en la GUI: los refrescos actualizan textos/barras,
   nunca reconstruyen el layout.
7. **Read-only estricto:** la app abre la DB con `OpenReadOnly`; si no existe,
   lo explica y sugiere iniciar `sentineld`.
8. **Un solo timer central** (`gtkui.TimeoutAdd` de 1 s): el intervalo de datos
   es múltiplo del tick (1/2/5 s) y se puede pausar; no hay temporizadores por
   módulo ni cargas duplicadas.
9. **Tema por recarga de un único proveedor CSS:** `AddCSS` reutiliza un solo
   `GtkCssProvider`; claro/oscuro/automático cambian solo los colores de estado.
10. **Páginas futuras honestas:** Diagnostics, Wi-Fi (análisis), Security
    (monitor de conexiones) y las exportaciones se muestran como bloques
    «pendiente · Fase N», nunca con datos simulados.

## 14. Próximos pasos

1. Fase 2: servicios de recolección para Interfaces completas (IP/MAC/MTU/
   UP-DOWN/gateway/máscara), Connections Monitor (TCP/UDP con PID y proceso) y
   Processes Monitor (netlink/`/proc`), Routing Table y ARP/Neighbor Inspector.
2. Gráfica de tráfico del Dashboard con historial incremental limitado
   (sin reconstruir widgets en cada refresco).
3. Reducir la actividad de refresco con la ventana minimizada (pendiente Fase 1).
4. Actualizar este documento tras cada avance.
