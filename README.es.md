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

**Fase 1 (modelo de dominio e interfaces de plataforma).** Los binarios todavía
solo muestran su versión y terminan. Las funciones siguientes describen el
alcance previsto, no lo que ya funciona.

## Qué hace

- **Monitorización de tráfico**: tasas de rx/tx por interfaz desde
  `/proc/net/dev`, filtrado de interfaces virtuales, detección de
  intermitencias (*flapping*) e historial.
- **Diagnóstico de conectividad**: ping ICMP (con alternativa TCP), tiempo de
  resolución DNS, comprobaciones HTTP(S) e inspección de rutas y puerta de
  enlace.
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

Dos binarios comparten un mismo conjunto de paquetes:

| Binario     | Función                                                  |
|-------------|----------------------------------------------------------|
| `sentineld` | Demonio: recoge métricas, evalúa reglas y las almacena.  |
| `sentinel`  | CLI: consulta, genera informes y exporta.                |

```text
modules/
  cmd/        puntos de entrada (sentinel, sentineld)
  domain/     tipos centrales, sin E/S
  platform/   acceso al sistema operativo
  netdev/     tráfico de interfaces
  probe/      diagnóstico de conectividad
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

Requisitos: Go 1.22 o posterior y GNU Make (Git Bash en Windows).
`make test` necesita además un compilador de C; `make lint`, golangci-lint v2.

```bash
make build
./dist/sentinel
./dist/sentineld
```

| Objetivo       | Acción                                 |
|----------------|----------------------------------------|
| `make build`   | Compila ambos binarios en `dist/`.     |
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
`sentinel gui` o ejecuta el binario directamente. Sus ocho pestañas
(Dashboard, Network, Traffic, Diagnostics, Wi-Fi, Security, Statistics,
Configuration & About) se siguen en `DEVELOPMENT_PROGRESS.md`.

Linux es la plataforma objetivo. Los binarios de Windows se compilan para
mantener el código portable.

## Documentación

- [Reglas del proyecto](rules.md)
- [Convenciones](docs/CONVENTIONS.md)
- [Instalación](docs/INSTALL.md)
- [Permisos](docs/PERMISSIONS.md)

## Licencia

[MIT](LICENSE)
