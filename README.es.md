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

**Fases 0–8 completadas (motor, GUI nativa, análisis de tráfico, diagnóstico,
Wi-Fi, seguridad, estadísticas, optimización y estabilidad, interactividad y
experiencia de usuario).** El demonio, el CLI y la aplicación de escritorio
funcionan con datos reales; la fase 8 añadió gráficas interactivas con cursor
y fijado, barras de búsqueda y ordenación, acciones de copia, pausa del
refresco y páginas reorganizadas.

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
Configuración reúne actualización, idioma y apariencia: un tema base Claro u
Oscuro y nueve combinaciones de color sencillas (Azul, Turquesa, Verde,
Morado, Rosa, Rojo, Naranja, Amarillo y Gris), cada una con un círculo de
color dibujado de verdad, respuesta breve al pulsar y transiciones de fundido
entre paneles. Red, Procesos y Tráfico sustituyen las barras proporcionales
por valores numéricos claros, y la página de procesos añade una gráfica
circular de memoria con leyenda al lado y números simples; las gráficas de
líneas usan curvas suaves con relleno corregido y datos interactivos al pasar
el cursor o fijar con un clic, y las circulares resaltan la porción bajo el
cursor. Las páginas se reorganizan en torno a los bloques más útiles, con
buscador en conexiones, procesos, rutas, vecinos, dispositivos, eventos,
paquetes, protocolos y redes Wi-Fi, ordenación de procesos, botones de copia,
pausa/reanudar en la cabecera y vaciado del búfer. Protocolos añade una
gráfica circular de tráfico con leyenda lateral. La página Acerca de muestra
la foto de perfil de GitHub del desarrollador y enlaces con icono y el nombre
de la red. La interfaz está en español e inglés y las preferencias se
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

## Licencia

[MIT](LICENSE)
