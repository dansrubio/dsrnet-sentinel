// modules/app/i18n.go
// Message catalog of the native GUI in Spanish and English, and language detection.
// Used by every GUI file; depends only on the standard library.
package main

import (
	"fmt"
	"strings"
)

// lang is a user interface language code.
type lang string

const (
	langES lang = "es"
	langEN lang = "en"
)

// languages lists the selectable languages, each with its own native name.
var languages = []struct {
	code lang
	name string
}{{langES, "Español"}, {langEN, "English"}}

// detectLang picks the initial language from the POSIX locale variables, in
// their precedence order. Spanish, the original language, is the fallback.
func detectLang(getenv func(string) string) lang {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(key); v != "" {
			if strings.HasPrefix(v, "en") {
				return langEN
			}
			return langES
		}
	}
	return langES
}

// t returns the message for key in l, formatted with args when given. An
// unknown key is returned as is, so a missing entry is visible.
func (l lang) t(key string, args ...any) string {
	m, ok := catalog[key]
	if !ok {
		return key
	}
	s := m[0]
	if l == langEN {
		s = m[1]
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// catalog maps a message key to its {Spanish, English} texts.
var catalog = map[string][2]string{
	// Navigation and header.
	"group.monitor":  {"MONITOREO", "MONITORING"},
	"group.traffic":  {"TRÁFICO", "TRAFFIC"},
	"group.analysis": {"ANÁLISIS", "ANALYSIS"},
	"group.app":      {"APLICACIÓN", "APPLICATION"},
	"group.hostpos":  {"HOSTPOS WIFI", "HOSTPOS WIFI"},
	"nav.hostpos":    {"HostPOS WiFi", "HostPOS WiFi"},
	"nav.hostpos-dashboard": {
		"Dashboard",
		"Dashboard",
	},
	"nav.hostpos-devices": {
		"Dispositivos",
		"Devices",
	},
	"nav.hostpos-connections": {
		"Conexiones",
		"Connections",
	},
	"nav.hostpos-access": {
		"Control de Acceso (Blacklist y Whitelist)",
		"Access Control (Blacklist & Whitelist)",
	},
	"nav.hostpos-config": {
		"Configuración de WiFi y Red",
		"WiFi & Network Settings",
	},
	"nav.hostpos-traffic": {
		"Velocidad, Tráfico y Estadísticas",
		"Speed, Traffic & Statistics",
	},
	"nav.hostpos-registry": {
		"Registro y Diagnóstico",
		"Log & Diagnostics",
	},
	"nav.overview":      {"Resumen", "Overview"},
	"nav.network":       {"Red", "Network"},
	"nav.connections":   {"Conexiones", "Connections"},
	"nav.processes":     {"Procesos", "Processes"},
	"nav.routes":        {"Rutas", "Routes"},
	"nav.neighbors":     {"Caché ARP / NDP", "ARP / NDP cache"},
	"nav.devices":       {"Dispositivos", "Devices"},
	"nav.traffic":       {"Tráfico", "Traffic"},
	"nav.packets":       {"Paquetes", "Packets"},
	"nav.protocols":     {"Protocolos", "Protocols"},
	"nav.pcap":          {"PCAP", "PCAP"},
	"nav.statistics":    {"Estadísticas", "Statistics"},
	"nav.events":        {"Eventos", "Events"},
	"nav.security":      {"Seguridad", "Security"},
	"nav.wifi":          {"Wi-Fi", "Wi-Fi"},
	"nav.diagnostics":   {"Diagnóstico", "Diagnostics"},
	"nav.settings":      {"Configuración", "Settings"},
	"nav.about":         {"Acerca de", "About"},
	"header.refresh":    {"Actualizar ahora", "Refresh now"},
	"header.palette":    {"Paleta de comandos", "Command palette"},
	"header.paletteTip": {"Abrir la paleta de comandos (Ctrl+K)", "Open the command palette (Ctrl+K)"},

	// Sidebar tooltips.
	"tip.overview": {"Estado general, direcciones IP y consumo reciente", "Overview, IP addresses and recent usage"},
	"tip.hostpos":  {"Administrador profesional de Hotspot y redes WiFi", "Professional WiFi hotspot and network manager"},
	"tip.hostpos-dashboard": {
		"Estado general del hotspot, indicadores, velocidad y consumo",
		"Hotspot status, indicators, speed and usage overview",
	},
	"tip.hostpos-devices": {
		"Equipos detectados, búsqueda, etiquetas y bloqueo manual",
		"Detected devices, search, labels and manual blocking",
	},
	"tip.hostpos-connections": {
		"Clientes conectados ahora mismo y política de conexión",
		"Currently connected clients and connection policy",
	},
	"tip.hostpos-access": {
		"Blacklist de bloqueos y Whitelist de dispositivos autorizados",
		"Blacklist of blocked devices and Whitelist of authorised ones",
	},
	"tip.hostpos-config": {
		"Configuración WiFi, radio, seguridad, red y servidor DHCP",
		"WiFi, radio, security, network and DHCP server settings",
	},
	"tip.hostpos-traffic": {
		"Límites de velocidad, consumo, tráfico y estadísticas históricas",
		"Bandwidth limits, usage, traffic and historical statistics",
	},
	"tip.hostpos-registry": {
		"Registro de eventos y diagnóstico del sistema",
		"Event log and system diagnostics",
	},
	"tip.network":     {"Interfaces, velocidades y pruebas de ping", "Interfaces, rates and ping checks"},
	"tip.connections": {"Conexiones TCP y UDP abiertas ahora mismo", "TCP and UDP sockets open right now"},
	"tip.processes":   {"Procesos en ejecución y su consumo", "Running processes and their usage"},
	"tip.routes":      {"Tabla de rutas IPv4 e IPv6 del sistema", "System IPv4 and IPv6 routing table"},
	"tip.neighbors":   {"Caché ARP/NDP: pares IP y MAC de la red local", "ARP/NDP cache: IP and MAC pairs on the LAN"},
	"tip.devices":     {"Equipos detectados en la red local", "Hosts found on the local network"},
	"tip.traffic":     {"Gráfica de velocidad y consumo acumulado", "Rate chart and accumulated usage"},
	"tip.packets":     {"Captura paquetes en vivo y examina cada uno", "Capture live packets and inspect each one"},
	"tip.protocols":   {"Cuántos paquetes y bytes usa cada protocolo", "How many packets and bytes each protocol uses"},
	"tip.pcap":        {"Guarda la captura en un archivo PCAP o carga uno existente", "Save the capture to a PCAP file or load an existing one"},
	"tip.statistics": {
		"Históricos por minuto/hora/día, picos y exportación CSV/JSON",
		"Minute/hour/day history, peaks and CSV/JSON export",
	},
	"tip.events": {"Avisos y alertas de las últimas 24 horas", "Events and alerts from the last 24 hours"},
	"tip.security": {
		"Conexiones entrantes, salientes y puertos en escucha",
		"Inbound/outbound connections and listening ports",
	},
	"tip.wifi": {
		"Interfaces inalámbricas detectadas y redes cercanas",
		"Detected wireless interfaces and nearby networks",
	},
	"tip.diagnostics": {"Herramientas de diagnóstico de red", "Network diagnostic tools"},
	"tip.settings": {
		"Actualización, idioma, tema y origen de datos",
		"Refresh, language, theme and data source",
	},
	"tip.about": {"Información del proyecto, enlaces y entorno", "Project information, links and environment"},

	// Page subtitles.
	"sub.overview": {
		"Estado general de la red, direcciones IP para copiar, tráfico reciente y consumo del día.",
		"Network status, IP addresses to copy, recent traffic and today's usage.",
	},
	"sub.network": {
		"Interfaces de red con sus direcciones, puerta de enlace, velocidad actual e historial de latencia.",
		"Network interfaces with addresses, gateway, current speed and latency history.",
	},
	"sub.connections": {
		"Conexiones TCP y UDP abiertas en este equipo, con el proceso responsable cuando el sistema lo permite.",
		"TCP and UDP sockets open on this machine, with the owning process when the system allows it.",
	},
	"sub.processes": {
		"Procesos en ejecución ordenados por memoria, con CPU acumulada, hilos y conexiones abiertas.",
		"Running processes ordered by memory, with accumulated CPU, threads and open connections.",
	},
	"sub.routes": {
		"Por dónde sale el tráfico del equipo: rutas IPv4 e IPv6, destino, puerta de enlace, interfaz y métrica.",
		"Where traffic leaves this machine: IPv4 and IPv6 routes, destination, gateway, interface and metric.",
	},
	"sub.neighbors": {
		"Caché ARP (IPv4) y NDP (IPv6): pares de dirección IP y MAC que el equipo conoce de la red local.",
		"ARP (IPv4) and NDP (IPv6) cache: IP and MAC address pairs this machine knows on the local network.",
	},
	"sub.devices": {
		"Equipos descubiertos en la red local por sentineld, con IP, MAC, interfaz, fabricante y modelo cuando el dispositivo lo anuncia.",
		"Hosts discovered on the local network by sentineld, with IP, MAC, interface, vendor and model when the device advertises it.",
	},
	"sub.traffic": {
		"Historial visual de descarga y subida, y consumo acumulado de hoy, del mes y la proyección.",
		"Visual download and upload history, plus today's, monthly and projected usage.",
	},
	"sub.packets": {
		"Captura tráfico de una interfaz y muestra cada paquete con protocolo, direcciones y puertos; requiere root o CAP_NET_RAW.",
		"Capture traffic on one interface and list each packet with protocol, addresses and ports; requires root or CAP_NET_RAW.",
	},
	"sub.protocols": {
		"Reparto por protocolo de los paquetes retenidos en el búfer: cantidad, bytes y porcentaje del total.",
		"Breakdown by protocol of the packets held in the buffer: count, bytes and share of the total.",
	},
	"sub.pcap": {
		"Exporta los paquetes capturados a formato PCAP clásico o carga un archivo para analizarlo en esta ventana.",
		"Export captured packets to classic PCAP format or load a file to analyze it in this window.",
	},
	"sub.statistics": {
		"Histórico por intervalo, desglose por interfaz y destino, picos y exportación CSV/JSON.",
		"History by bucket, per-interface and per-destination breakdowns, peaks and CSV/JSON export.",
	},
	"sub.events": {
		"Avisos generados por sentineld en las últimas 24 horas, con gravedad, estado y duración.",
		"Events raised by sentineld in the last 24 hours, with severity, state and duration.",
	},
	"sub.wifi": {
		"Interfaces inalámbricas, enlace actual y escaneo de redes cercanas.",
		"Wireless interfaces, current link and nearby network scan.",
	},
	"sub.hostpos": {
		"Administrador profesional de Hotspot y redes WiFi conectado al sistema.",
		"Professional hotspot and WiFi network administrator connected to the system.",
	},
	"sub.hostpos-dashboard": {
		"Estado general del hotspot, indicadores principales, controles rápidos y consumo real.",
		"Hotspot overview, key indicators, quick controls and real usage.",
	},
	"sub.hostpos-devices": {
		"Dispositivos detectados en el hotspot, búsqueda, etiquetas, autorizaciones y bloqueos.",
		"Devices detected on the hotspot, search, labels, authorisations and blocks.",
	},
	"sub.hostpos-connections": {
		"Clientes conectados en este momento, señal, tráfico y política de conexión.",
		"Currently connected clients, signal, traffic and connection policy.",
	},
	"sub.hostpos-access": {
		"Control de acceso: Blacklist de dispositivos bloqueados y Whitelist de autorizados.",
		"Access control: Blacklist of blocked devices and Whitelist of authorised ones.",
	},
	"sub.hostpos-config": {
		"Configuración de WiFi, seguridad inalámbrica, radio, red y servidor DHCP del hotspot.",
		"WiFi, wireless security, radio, network and hotspot DHCP server settings.",
	},
	"sub.hostpos-traffic": {
		"Velocidad, límites de ancho de banda, tráfico por dispositivo y estadísticas históricas.",
		"Speed, bandwidth limits, per-device traffic and historical statistics.",
	},
	"sub.hostpos-registry": {
		"Registro de eventos del hotspot y diagnóstico de hardware, permisos y servicios.",
		"Hotspot event log and hardware, permission and service diagnostics.",
	},
	"sub.security": {
		"Clasificación de sockets y observaciones con motivos explícitos.",
		"Socket classification and observations with explicit reasons.",
	},
	"sub.diagnostics": {
		"Herramientas de diagnóstico de red (ping, traceroute, DNS, puertos, TLS y más).",
		"Network diagnostic tools (ping, traceroute, DNS, ports, TLS and more).",
	},
	"sub.settings": {
		"Actualización automática, intervalo de refresco, idioma, tema y base de datos de solo lectura.",
		"Automatic refresh, refresh interval, language, theme and the read-only database.",
	},
	"sub.about": {
		"Información del proyecto, redes del desarrollador y entorno de ejecución.",
		"Project information, developer networks and runtime environment.",
	},

	// Status.
	"status.stale":     {"Datos sin actualizar", "Data is stale"},
	"status.none":      {"Sin datos", "No data"},
	"status.readError": {"Error de lectura", "Read error"},
	"status.saveError": {"No se guardaron las preferencias", "Preferences were not saved"},
	"error.noDB":       {"no se encontró la base de datos en %s", "no database found at %s"},
	"error.open": {
		"No se pudo abrir la base de datos:\n%s\n\nInicia el servicio con «sentineld» (o ejecútalo con --foreground) y los datos aparecerán aquí automáticamente en unos segundos.",
		"Could not open the database:\n%s\n\nStart the service with \"sentineld\" (or run it with --foreground) and data will show up here within a few seconds.",
	},
	"error.read": {
		"No se pudieron leer los datos: %s\nSe reintentará en unos segundos; los valores mostrados pueden estar desactualizados.",
		"Could not read the data: %s\nRetrying in a few seconds; the values shown may be out of date.",
	},

	// Overview.
	"overview.location":   {"Ubicación aproximada: %s", "Approximate location: %s"},
	"overview.interfaces": {"Interfaces", "Interfaces"},
	"overview.devices":    {"Dispositivos detectados", "Detected devices"},
	"overview.events":     {"Eventos abiertos", "Open events"},
	"overview.dayRx":      {"Descargado hoy", "Downloaded today"},
	"overview.dayTx":      {"Subido hoy", "Uploaded today"},
	"overview.ips":        {"Direcciones IP", "IP addresses"},
	"overview.ipsHint": {
		"Haz clic en una dirección para copiarla al portapapeles.",
		"Click an address to copy it to the clipboard.",
	},
	"overview.ipsEmpty": {
		"Todavía no hay direcciones IP disponibles. Aparecerán cuando sentineld registre interfaces o la IP pública.",
		"No IP addresses available yet. They will appear once sentineld records interfaces or the public IP.",
	},
	"overview.publicNetwork": {"Red pública", "Public network"},
	"overview.publicSub": {
		"Dirección IP visible desde internet",
		"IP address visible from the internet",
	},
	"overview.copyTooltip": {"Copiar %s al portapapeles", "Copy %s to clipboard"},
	"overview.copied":      {"Copiada al portapapeles: %s", "Copied to clipboard: %s"},

	// Charts.
	"chart.trafficTitle": {"Tráfico de red", "Network traffic"},
	"chart.trafficSub": {
		"Velocidad de descarga y subida sumada de todas las interfaces.",
		"Combined download and upload speed across all interfaces.",
	},
	"chart.latencyTitle": {"Historial de latencia", "Latency history"},
	"chart.latencySub": {
		"Tiempo medio de respuesta de las pruebas de ping en cada medición.",
		"Average response time of ping checks at each sample.",
	},
	"chart.legendRx":      {"Descarga", "Download"},
	"chart.legendTx":      {"Subida", "Upload"},
	"chart.legendLatency": {"Latencia media", "Average latency"},
	"chart.empty": {
		"Aún no hay historial suficiente para dibujar la gráfica. Espera unos segundos mientras sentineld recoge muestras.",
		"Not enough history to draw the chart yet. Wait a few seconds while sentineld collects samples.",
	},
	"chart.trafficMeta": {"%d muestras · pico ↓ %s · pico ↑ %s", "%d samples · peak ↓ %s · peak ↑ %s"},
	"chart.latencyMeta": {"%d muestras · máximo %s ms", "%d samples · max %s ms"},
	"chart.hint": {
		"Pasa el cursor por la gráfica para ver cada valor; haz clic para fijarlo.",
		"Hover the chart to inspect each value; click to pin it.",
	},
	"chart.thresholdTraffic": {"Umbral %s", "Threshold %s"},
	"chart.thresholdLatency": {"Umbral %s", "Threshold %s"},
	"chart.exportPNG":        {"PNG", "PNG"},
	"chart.exportPNGTip": {
		"Guardar esta gráfica como PNG en %s",
		"Save this chart as PNG to %s",
	},
	"chart.copyPNG":    {"Copiar imagen", "Copy image"},
	"chart.copyPNGTip": {"Copiar la gráfica al portapapeles como imagen", "Copy the chart to the clipboard as an image"},
	"chart.exported":   {"Gráfica guardada en %s", "Chart saved to %s"},
	"chart.exportError": {
		"No se pudo exportar la gráfica: %s",
		"Could not export the chart: %s",
	},
	"chart.exportNoData": {"La gráfica aún no tiene datos.", "The chart has no data yet."},
	"chart.copied":       {"Gráfica copiada al portapapeles", "Chart copied to clipboard"},
	"chart.copyError": {
		"No se pudo copiar la gráfica: %s",
		"Could not copy the chart: %s",
	},

	// Network and devices.
	"network.interfaces": {"Interfaces de red", "Network interfaces"},
	"network.ifaceEmpty": {
		"Todavía no hay datos de red. Las interfaces aparecerán aquí cuando sentineld las mida.",
		"No network data yet. Interfaces will appear here once sentineld measures them.",
	},
	"network.ping":          {"Pruebas de conexión (ping)", "Connection checks (ping)"},
	"network.pingEmpty":     {"Todavía no hay resultados de ping.", "No ping results yet."},
	"network.pingOK":        {"Funciona · %s ms", "Working · %s ms"},
	"network.pingFail":      {"Sin respuesta", "No response"},
	"network.pingInfo":      {"Pérdida %s%% · comprobado %s", "Loss %s%% · checked %s"},
	"iface.up":              {"Activa", "Up"},
	"iface.noLink":          {"Sin enlace", "No link"},
	"iface.down":            {"Desactivada", "Down"},
	"iface.gateway":         {"GW", "GW"},
	"connections.summary":   {"%d conexiones abiertas", "%d open connections"},
	"connections.truncated": {"mostrando las primeras %d", "showing the first %d"},
	"connections.empty": {
		"No se han encontrado conexiones TCP/UDP abiertas.",
		"No open TCP/UDP connections were found.",
	},
	"connections.error":      {"No se pudieron leer las conexiones: %s", "Could not read connections: %s"},
	"connections.noProcess":  {"proceso no visible", "process not visible"},
	"processes.summary":      {"%d procesos visibles", "%d visible processes"},
	"processes.truncated":    {"mostrando los primeros %d", "showing the first %d"},
	"processes.empty":        {"No se han encontrado procesos legibles.", "No readable processes were found."},
	"processes.error":        {"No se pudieron leer los procesos: %s", "Could not read processes: %s"},
	"processes.title":        {"%s · PID %d", "%s · PID %d"},
	"processes.cpu":          {"CPU %s s", "CPU %s s"},
	"processes.threads":      {"%d hilos", "%d threads"},
	"processes.conns":        {"%d conexiones", "%d connections"},
	"processes.connsUnknown": {"conexiones no visibles", "connections not visible"},
	"processes.chartTitle":   {"Consumo por proceso", "Usage by process"},
	"processes.chartSub": {
		"RAM, CPU, red y disco. Pasa el cursor por la gráfica para resaltar el proceso en la lista.",
		"RAM, CPU, network and disk. Hover the chart to highlight the process in the list.",
	},
	"processes.metricLabel": {"Métrica", "Metric"},
	"processes.metricRAM":   {"RAM", "RAM"},
	"processes.metricCPU":   {"CPU", "CPU"},
	"processes.metricNet":   {"Red", "Network"},
	"processes.metricDisk":  {"Disco", "Disk"},
	"processes.cpuUsage":    {"CPU %s %% · %s s", "CPU %s %% · %s s"},
	"processes.net":         {"Red %s", "Network %s"},
	"processes.disk":        {"Disco %s", "Disk %s"},
	"processes.other":       {"Otros", "Others"},
	"processes.chartValue":  {"%s · %s %%", "%s · %s %%"},
	"processes.sort":        {"Ordenar por", "Sort by"},
	"processes.sortMemory":  {"RAM", "RAM"},
	"processes.sortCPU":     {"CPU %", "CPU %"},
	"processes.sortNet":     {"Red", "Network"},
	"processes.sortDisk":    {"Disco", "Disk"},
	"processes.sortName":    {"Nombre", "Name"},
	"routes.summary":        {"%d rutas · IPv4 %d · IPv6 %d", "%d routes · IPv4 %d · IPv6 %d"},
	"routes.truncated":      {"mostrando las primeras %d", "showing the first %d"},
	"routes.empty":          {"No se han encontrado rutas IPv4/IPv6.", "No IPv4/IPv6 routes were found."},
	"routes.error":          {"No se pudieron leer las rutas: %s", "Could not read routes: %s"},
	"routes.metric":         {"métrica %d", "metric %d"},
	"routes.gateway":        {"puerta de enlace", "gateway"},
	"routes.direct":         {"enlace directo", "on-link"},
	"routes.reject":         {"rechazo", "reject"},
	"neighbors.summary":     {"%d entradas · IPv4 %d · IPv6 %d", "%d entries · IPv4 %d · IPv6 %d"},
	"neighbors.truncated":   {"mostrando las primeras %d", "showing the first %d"},
	"neighbors.empty": {
		"No hay entradas en la caché ARP/NDP. Aparecerán cuando el equipo intercambie tráfico con otros dispositivos de la red local.",
		"No ARP/NDP cache entries. They will appear once this machine exchanges traffic with other devices on the local network.",
	},
	"neighbors.error":   {"No se pudo leer la caché ARP/NDP: %s", "Could not read the ARP/NDP cache: %s"},
	"neighbors.noMAC":   {"MAC desconocida", "MAC unknown"},
	"devices.seen":      {"visto %s", "seen %s"},
	"devices.seenField": {"Visto", "Seen"},
	"devices.model":     {"Modelo", "Model"},
	"devices.vendor":    {"Fabricante", "Vendor"},
	"devices.iface":     {"Interfaz", "Interface"},
	"devices.fieldIP":   {"IP", "IP"},
	"devices.copy":      {"Copiar", "Copy"},
	"devices.copyTooltip": {
		"Copiar los datos de %s al portapapeles", "Copy %s data to clipboard",
	},
	"devices.copied":  {"Datos de %s copiados al portapapeles", "Copied %s data to clipboard"},
	"devices.unknown": {"Dispositivo sin identificar", "Unidentified device"},
	"devices.hint": {
		"El modelo y el fabricante aparecen cuando el dispositivo los anuncia (UPnP/mDNS) o cuando el escaneo ARP los conoce.",
		"Model and vendor appear when the device advertises them (UPnP/mDNS) or when the ARP scan knows them.",
	},
	"devices.empty": {
		"No se han detectado dispositivos. Aparecerán aquí cuando sentineld escanee la red local.",
		"No devices found. They will appear here once sentineld scans the local network.",
	},

	// Traffic and statistics.
	"usage.today":      {"Hoy", "Today"},
	"usage.month":      {"Este mes", "This month"},
	"usage.projection": {"Proyección a fin de mes", "End-of-month projection"},
	"usage.note": {
		"La proyección estima el consumo total del mes al ritmo actual. Cada tarjeta muestra la descarga y la subida en números claros.",
		"The projection estimates the month total at the current pace. Each card shows download and upload as clear numbers.",
	},
	"stats.usage":  {"Consumo de datos", "Data usage"},
	"stats.events": {"Eventos", "Events"},
	"stats.ping":   {"Latencia (ping)", "Latency (ping)"},
	"stats.usageBody": {
		"Hoy: ↓ %s · ↑ %s\nEste mes: ↓ %s · ↑ %s\nProyección a fin de mes: ↓ %s · ↑ %s",
		"Today: ↓ %s · ↑ %s\nThis month: ↓ %s · ↑ %s\nEnd-of-month projection: ↓ %s · ↑ %s",
	},
	"stats.eventsBody": {"Abiertos: %d · En las últimas 24 horas: %d", "Open: %d · In the last 24 hours: %d"},
	"stats.noPing":     {"Todavía no hay mediciones de latencia.", "No latency measurements yet."},
	"stats.pingBody": {
		"Mejor: %s ms · Promedio: %s ms · Peor: %s ms (sobre %d objetivos)",
		"Best: %s ms · Average: %s ms · Worst: %s ms (across %d targets)",
	},
	"stats.range1h":  {"1 h · minuto", "1 h · minute"},
	"stats.range24h": {"24 h · hora", "24 h · hour"},
	"stats.range7d":  {"7 d · día", "7 d · day"},
	"stats.range30d": {"30 d · día", "30 d · day"},
	"stats.history":  {"Historial", "History"},
	"stats.historySub": {
		"Tráfico, pruebas y eventos por intervalo. Intervalos alineados en UTC; el intervalo actual puede estar incompleto.",
		"Traffic, probes and events per bucket. Buckets aligned to UTC; the current bucket may be incomplete.",
	},
	"stats.reload":    {"Actualizar historial", "Reload history"},
	"stats.loading":   {"Cargando historial…", "Loading history…"},
	"stats.loadedAt":  {"Actualizado: %s", "Updated: %s"},
	"stats.loadError": {"No se pudo cargar el historial: %s", "Could not load history: %s"},
	"stats.noHistory": {"Aún no hay datos históricos en este intervalo.", "No historical data in this range yet."},
	"stats.noTraffic": {"Sin tráfico de interfaz en este intervalo.", "No interface traffic in this range."},
	"stats.chartMeta": {
		"Total ↓ %s · ↑ %s en %d intervalos",
		"Total ↓ %s · ↑ %s across %d buckets",
	},
	"stats.bucketsTitle":     {"Intervalos", "Buckets"},
	"stats.bucketsSummary":   {"%d intervalos · más reciente primero", "%d buckets · newest first"},
	"stats.bucketsTruncated": {"Mostrando los %d más recientes de %d", "Showing the %d most recent of %d"},
	"stats.bucketsEmpty":     {"Sin intervalos en este rango.", "No buckets in this range."},
	"stats.ratePeak":         {"pico ↓ %s · pico ↑ %s", "peak ↓ %s · peak ↑ %s"},
	"stats.pingPart":         {"ping %d/%d · %s ms", "ping %d/%d · %s ms"},
	"stats.pingLossPart":     {"pérdida máx %s%%", "max loss %s%%"},
	"stats.dnsPart":          {"DNS %d/%d · %s ms", "DNS %d/%d · %s ms"},
	"stats.httpPart":         {"HTTP %d/%d · %s ms", "HTTP %d/%d · %s ms"},
	"stats.eventsCount":      {"eventos: %d", "events: %d"},
	"stats.inProgress":       {"en curso", "in progress"},
	"stats.peaksTitle":       {"Picos", "Peaks"},
	"stats.peaksEmpty":       {"Sin picos registrados en este intervalo.", "No peaks recorded in this range."},
	"stats.peakRxRate":       {"Pico de descarga", "Peak download"},
	"stats.peakTxRate":       {"Pico de subida", "Peak upload"},
	"stats.peakPingRTT":      {"Pico de latencia (ping)", "Peak latency (ping)"},
	"stats.peakPingLoss":     {"Pico de pérdida (ping)", "Peak packet loss (ping)"},
	"stats.peakDNS":          {"Pico de duración DNS", "Peak DNS duration"},
	"stats.peakHTTP":         {"Pico de duración HTTP", "Peak HTTP duration"},
	"stats.peakBusiest":      {"Intervalo de mayor tráfico", "Busiest bucket"},
	"stats.peakMostEvents":   {"Intervalo con más eventos", "Bucket with most events"},
	"stats.msValue":          {"%s ms", "%s ms"},
	"stats.percentValue":     {"%s %%", "%s%%"},
	"stats.interfacesTitle":  {"Interfaces", "Interfaces"},
	"stats.interfacesEmpty":  {"Sin tráfico por interfaz en este intervalo.", "No per-interface traffic in this range."},
	"stats.ifaceDetail": {
		"↓ %s · ↑ %s · media ↓ %s · máx ↓ %s · media ↑ %s · máx ↑ %s",
		"↓ %s · ↑ %s · avg ↓ %s · max ↓ %s · avg ↑ %s · max ↑ %s",
	},
	"stats.destTitle": {"Destinos de las pruebas (IP, host, URL)", "Probe destinations (IP, host, URL)"},
	"stats.destEmpty": {"Sin pruebas registradas en este intervalo.", "No probes recorded in this range."},
	"stats.destCount": {"%d destinos", "%d destinations"},
	"stats.destDetail": {
		"%d pruebas · %d correctas (%s%%) · media %s ms · máx %s ms",
		"%d probes · %d ok (%s%%) · avg %s ms · max %s ms",
	},
	"stats.destLoss":   {"pérdida media %s%% · máx %s%%", "avg loss %s%% · max %s%%"},
	"stats.truncated":  {"se muestran los primeros %d", "showing the first %d"},
	"stats.protoTitle": {"Pruebas por protocolo", "Probes by protocol"},
	"stats.protoEmpty": {"Sin pruebas registradas en este intervalo.", "No probes recorded in this range."},
	"stats.protoDetail": {
		"%d pruebas · %d correctas (%s%%) · media %s ms · máx %s ms",
		"%d probes · %d ok (%s%%) · avg %s ms · max %s ms",
	},
	"stats.eventTitle":  {"Eventos por tipo", "Events by type"},
	"stats.eventEmpty":  {"Sin eventos registrados en este intervalo.", "No events recorded in this range."},
	"stats.eventDetail": {"%s · eventos: %d", "%s · events: %d"},
	"stats.limitsTitle": {"Datos disponibles y límites", "Available data and limits"},
	"stats.limitsBody": {
		"El histórico persistido contiene tráfico por interfaz, resultados de las pruebas (ping, DNS y HTTP), eventos y dispositivos. No se guarda tráfico histórico por aplicación ni por protocolo de transporte: el desglose por aplicación y protocolo (TCP/UDP/ICMP) solo está disponible en vivo en las páginas Conexiones, Seguridad, Paquetes y Protocolos.",
		"Persisted history contains per-interface traffic, probe results (ping, DNS and HTTP), events and devices. Historical per-application and transport-protocol traffic is not stored: the per-application and protocol breakdown (TCP/UDP/ICMP) is only available live on the Connections, Security, Packets and Protocols pages.",
	},
	"stats.note": {
		"Los bytes se calculan a partir de los contadores acumulados; los reinicios y el primer intervalo del rango no se cuentan. Los intervalos están alineados en UTC.",
		"Bytes are computed from cumulative counters; resets and the first bucket of the range are not counted. Buckets are aligned to UTC.",
	},
	"stats.export": {"Exportación", "Export"},
	"stats.exportBody": {
		"CSV contiene una fila por intervalo (tráfico, tasas, pruebas y eventos). JSON incluye además interfaces, destinos, protocolos, eventos y picos.",
		"CSV has one row per bucket (traffic, rates, probes and events). JSON also includes interfaces, destinations, protocols, events and peaks.",
	},
	"stats.exportDir":       {"Carpeta de destino", "Destination folder"},
	"stats.exportCSV":       {"Exportar CSV", "Export CSV"},
	"stats.exportJSON":      {"Exportar JSON", "Export JSON"},
	"stats.exportNote":      {"El nombre del archivo se genera con la hora de exportación.", "The file name is generated from the export time."},
	"stats.exportEmptyPath": {"Escribe una carpeta de destino.", "Enter a destination folder."},
	"stats.exportNoData":    {"El historial aún se está cargando; inténtalo de nuevo en un momento.", "History is still loading; try again in a moment."},
	"stats.exported":        {"Guardado en %s", "Saved to %s"},
	"stats.exportError":     {"No se pudo exportar: %s", "Could not export: %s"},

	// Traffic group: Packet Analyzer, Protocol Statistics and PCAP Manager.
	"packets.intro": {
		"La captura en vivo lee tramas Ethernet de la interfaz elegida. El análisis se hace en tu equipo y el búfer conserva los últimos 500 paquetes.",
		"Live capture reads Ethernet frames from the chosen interface. Analysis runs on your machine and the buffer keeps the last 500 packets.",
	},
	"packets.controls":     {"Controles de captura", "Capture controls"},
	"packets.interface":    {"Interfaz de red", "Network interface"},
	"packets.start":        {"Iniciar captura", "Start capture"},
	"packets.stop":         {"Detener", "Stop"},
	"packets.running":      {"Capturando en %s…", "Capturing on %s…"},
	"packets.idle":         {"Captura detenida", "Capture stopped"},
	"packets.summary":      {"%d paquetes en el búfer · %d totales", "%d packets in buffer · %d total"},
	"packets.summaryEmpty": {"Aún no hay paquetes capturados", "No packets captured yet"},
	"packets.truncated":    {"se conservan los últimos %d", "keeping the last %d"},
	"packets.empty": {
		"Inicia una captura o carga un archivo PCAP para ver paquetes aquí.",
		"Start a capture or load a PCAP file to see packets here.",
	},
	"packets.error": {"Error de captura: %s", "Capture error: %s"},
	"packets.permission": {
		"Sin permisos para capturar tráfico. Ejecuta la aplicación como root o concede CAP_NET_RAW al binario (sudo setcap cap_net_raw+ep …).",
		"No permission to capture traffic. Run the application as root or grant CAP_NET_RAW to the binary (sudo setcap cap_net_raw+ep …).",
	},
	"packets.unsupported": {"La captura de paquetes solo está disponible en Linux.", "Packet capture is only available on Linux."},
	"packets.privileges": {
		"La captura usa un socket AF_PACKET y necesita root o CAP_NET_RAW; sin ese permiso el resto de la aplicación funciona con normalidad.",
		"Capture uses an AF_PACKET socket and needs root or CAP_NET_RAW; without that permission the rest of the application works normally.",
	},
	"packets.clear":     {"Vaciar búfer", "Clear buffer"},
	"packets.clearDone": {"Búfer vaciado", "Buffer cleared"},
	"packets.interfaceEmpty": {
		"No hay interfaces disponibles; espera a que sentineld registre datos.",
		"No interfaces available; wait for sentineld to record data.",
	},
	"packets.arpRequest": {"ARP · petición · ¿quién tiene %s? lo dice %s", "ARP · request · who has %s? tell %s"},
	"packets.arpReply":   {"ARP · respuesta · %s está en %s", "ARP · reply · %s is at %s"},
	"packets.bytes":      {"%d bytes", "%d bytes"},
	"packets.icmpType":   {"ICMP tipo %d, código %d", "ICMP type %d, code %d"},

	"protocols.intro": {
		"Cada paquete se clasifica por su protocolo principal (TCP, UDP, ICMP, ARP, etc.). La gráfica circular y su leyenda muestran cuántos bytes aporta cada uno.",
		"Each packet is classified by its main protocol (TCP, UDP, ICMP, ARP, etc.). The donut chart and its legend show how many bytes each one contributes.",
	},
	"protocols.chartTitle": {"Tráfico por protocolo", "Traffic by protocol"},
	"protocols.chartSub": {
		"Reparto de los bytes capturados; pasa el cursor por la gráfica para ver el porcentaje.",
		"Share of captured bytes; hover the chart to see the percentage.",
	},
	"protocols.other":        {"Otros", "Others"},
	"protocols.summary":      {"%d paquetes · %s en total", "%d packets · %s total"},
	"protocols.summaryEmpty": {"Sin paquetes que resumir", "No packets to summarize"},
	"protocols.empty": {
		"Cuando haya paquetes en el búfer verás aquí el reparto por protocolos.",
		"Once the buffer has packets you will see the protocol breakdown here.",
	},
	"protocols.row": {"%d paquetes · %s · %s%% del total", "%d packets · %s · %s%% of total"},

	"pcap.intro": {
		"Guarda el búfer actual en un archivo .pcap para abrirlo con Wireshark o tcpdump, o carga una captura existente para revisarla en Paquetes y Protocolos.",
		"Save the current buffer to a .pcap file for Wireshark or tcpdump, or load an existing capture to review it in Packets and Protocols.",
	},
	"pcap.file":            {"Archivo y acciones", "File and actions"},
	"pcap.path":            {"Ruta del archivo", "File path"},
	"pcap.save":            {"Guardar captura", "Save capture"},
	"pcap.load":            {"Cargar PCAP", "Load PCAP"},
	"pcap.saved":           {"Guardados %d paquetes en %s", "Saved %d packets to %s"},
	"pcap.loaded":          {"Cargados %d paquetes desde %s", "Loaded %d packets from %s"},
	"pcap.loadedTruncated": {"Cargados %d paquetes; se conservan los últimos 500", "Loaded %d packets; keeping the last 500"},
	"pcap.empty":           {"El búfer está vacío; no hay nada que guardar.", "The buffer is empty; there is nothing to save."},
	"pcap.emptyPath":       {"Escribe una ruta de archivo.", "Enter a file path."},
	"pcap.error":           {"No se pudo completar la operación: %s", "Could not complete the operation: %s"},
	"pcap.note": {
		"Formato PCAP clásico (Ethernet, marcas de tiempo en microsegundos). La carga mantiene 500 paquetes en memoria; los archivos más grandes se recortan por el principio.",
		"Classic PCAP format (Ethernet, microsecond timestamps). Loading keeps 500 packets in memory; larger files are trimmed from the start.",
	},
	"pcap.summary": {"Búfer actual: %d paquetes · %s", "Current buffer: %d packets · %s"},

	// Events.
	"events.summary": {"%d abiertos · %d en las últimas 24 horas", "%d open · %d in the last 24 hours"},
	"events.empty": {
		"Sin eventos en las últimas 24 horas. Todo tranquilo.",
		"No events in the last 24 hours. All quiet.",
	},
	"events.open":     {"Abierto", "Open"},
	"events.closed":   {"Cerrado", "Closed"},
	"events.since":    {"desde %s", "since %s"},
	"events.duration": {"duración %s", "duration %s"},

	// Wi-Fi.
	"wifi.intro": {
		"Estado del enlace inalámbrico y redes cercanas. La disponibilidad depende del hardware y de los permisos.",
		"Wireless link status and nearby networks. Availability depends on hardware and permissions.",
	},
	"wifi.interfaces": {"Interfaces inalámbricas", "Wireless interfaces"},
	"wifi.empty": {
		"No se han detectado interfaces inalámbricas. Si el equipo tiene Wi-Fi, aparecerán aquí con su estado.",
		"No wireless interfaces detected. If this machine has Wi-Fi, they will appear here with their status.",
	},
	"wifi.unsupported": {
		"La inspección Wi-Fi no está disponible en este sistema.",
		"Wi-Fi inspection is not available on this system.",
	},
	"wifi.interfacesError": {
		"No se pudieron leer las interfaces inalámbricas: %s",
		"Could not read wireless interfaces: %s",
	},
	"wifi.noHardware": {
		"No hay interfaces inalámbricas disponibles para escanear.",
		"No wireless interfaces available to scan.",
	},
	"wifi.state.connected":    {"Conectada", "Connected"},
	"wifi.state.disconnected": {"Sin conexión", "Not connected"},
	"wifi.state.down":         {"Interfaz caída", "Interface down"},
	"wifi.ssid":               {"SSID: %s", "SSID: %s"},
	"wifi.bssid":              {"BSSID: %s", "BSSID: %s"},
	"wifi.channelFreq":        {"Canal %d · %d MHz", "Channel %d · %d MHz"},
	"wifi.frequency":          {"%d MHz", "%d MHz"},
	"wifi.signal":             {"Señal %d dBm · %d%%", "Signal %d dBm · %d%%"},
	"wifi.signalQuality":      {"Señal %d%%", "Signal %d%%"},
	"wifi.signalDBM":          {"Señal %d dBm", "Signal %d dBm"},
	"wifi.securityLine":       {"Seguridad: %s", "Security: %s"},
	"wifi.bitrateLine":        {"Velocidad: %s Mb/s", "Rate: %s Mb/s"},
	"wifi.macLine":            {"MAC: %s", "MAC: %s"},
	"wifi.ratesLine":          {"Tráfico actual ↓ %s · ↑ %s", "Current traffic ↓ %s · ↑ %s"},
	"wifi.hiddenSSID":         {"(SSID oculto)", "(hidden SSID)"},
	"wifi.networkConnected":   {"%s · conectada", "%s · connected"},
	"wifi.sec.open":           {"Abierta", "Open"},
	"wifi.sec.wep":            {"WEP", "WEP"},
	"wifi.sec.wpa":            {"WPA", "WPA"},
	"wifi.sec.wpa2":           {"WPA2", "WPA2"},
	"wifi.sec.wpa3":           {"WPA3", "WPA3"},
	"wifi.sec.wpa2wpa3":       {"WPA2/WPA3", "WPA2/WPA3"},
	"wifi.sec.owe":            {"OWE", "OWE"},
	"wifi.sec.enterprise":     {"Empresarial (802.1X)", "Enterprise (802.1X)"},
	"wifi.scanTitle":          {"Redes cercanas", "Nearby networks"},
	"wifi.scanHint": {
		"El escaneo puede tardar unos segundos y requiere permisos o NetworkManager.",
		"Scanning can take a few seconds and needs permissions or NetworkManager.",
	},
	"wifi.scan":          {"Escanear", "Scan"},
	"wifi.scanning":      {"Escaneando redes…", "Scanning networks…"},
	"wifi.scanEmptyHint": {"Pulsa Escanear para buscar redes cercanas.", "Press Scan to look for nearby networks."},
	"wifi.scanNone":      {"No se han detectado redes.", "No networks found."},
	"wifi.scanSummary":   {"%d redes detectadas", "%d networks found"},
	"wifi.truncated":     {"mostrando las primeras %d", "showing the first %d"},
	"wifi.needPermission": {
		"El escaneo necesita permisos (CAP_NET_ADMIN o NetworkManager).",
		"Scanning needs permissions (CAP_NET_ADMIN or NetworkManager).",
	},
	"wifi.ifaceDown": {
		"La interfaz inalámbrica está caída; actívala para escanear.",
		"The wireless interface is down; bring it up to scan.",
	},
	"wifi.scanTimeout": {"El escaneo tardó demasiado.", "The scan took too long."},
	"wifi.scanError":   {"No se pudo escanear: %s", "Could not scan: %s"},

	// Security.
	"security.intro": {
		"Observaciones heurísticas sobre los sockets abiertos ahora mismo, con el motivo de cada una. " +
			"No confirman amenazas ni sustituyen a un análisis de seguridad.",
		"Heuristic observations about the sockets open right now, with the explicit reason for each one. " +
			"They do not confirm threats or replace a security audit.",
	},
	"security.summary":       {"%d sockets analizados", "%d sockets analysed"},
	"security.listen":        {"En escucha", "Listening"},
	"security.inbound":       {"Entrantes", "Inbound"},
	"security.outbound":      {"Salientes", "Outbound"},
	"security.local":         {"Locales", "Local"},
	"security.findingsTitle": {"Observaciones", "Observations"},
	"security.noFindings": {
		"No se han detectado patrones que requieran atención con estas reglas.",
		"No patterns requiring attention were detected with these rules.",
	},
	"security.connectionsTitle": {"Conexiones clasificadas", "Classified connections"},
	"security.connEmpty":        {"No hay conexiones que clasificar.", "No connections to classify."},
	"security.dir.listen":       {"Escucha", "Listening"},
	"security.dir.inbound":      {"Entrante", "Inbound"},
	"security.dir.outbound":     {"Saliente", "Outbound"},
	"security.dir.local":        {"Local", "Local"},
	"security.dir.other":        {"Otro", "Other"},
	"security.finding.wildcard_listener": {
		"Escucha en todas las interfaces", "Listening on all interfaces",
	},
	"security.finding.inbound_public": {
		"Conexión entrante desde Internet", "Inbound connection from the Internet",
	},
	"security.finding.sensitive_port": {
		"Puerto remoto sensible", "Sensitive remote port",
	},
	"security.finding.many_destinations": {
		"Muchos destinos salientes", "Many outbound destinations",
	},
	"security.finding.unknown_owner": {
		"Sockets sin proceso visible", "Sockets without a visible process",
	},
	"security.detail.wildcard_listener": {
		"%d socket(s) TCP escuchan en cualquier interfaz (0.0.0.0 o ::). Ejemplos: %s",
		"%d TCP socket(s) listen on any interface (0.0.0.0 or ::). Examples: %s",
	},
	"security.detail.inbound_public": {
		"%d conexión(es) entrante(s) desde direcciones públicas: %s",
		"%d inbound connection(s) from public addresses: %s",
	},
	"security.detail.sensitive_port": {
		"%d conexión(es) saliente(s) hacia puertos sensibles (%s). Ejemplos: %s",
		"%d outbound connection(s) to sensitive ports (%s). Examples: %s",
	},
	"security.detail.many_destinations": {
		"%s mantiene %d conexiones hacia %d destinos distintos.",
		"%s keeps %d connections to %d distinct destinations.",
	},
	"security.detail.unknown_owner": {
		"%d socket(s) no muestran proceso porque pertenecen a otro usuario o al sistema; no implica actividad maliciosa.",
		"%d socket(s) show no process because they belong to another user or the system; " +
			"this does not imply malicious activity.",
	},

	// Diagnostics.
	"diag.intro": {
		"Herramientas interactivas con datos reales. Las consultas se ejecutan en segundo plano y no bloquean la interfaz.",
		"Interactive tools with real data. Queries run in the background and do not block the interface.",
	},
	"diag.title.ping":       {"Ping", "Ping"},
	"diag.title.traceroute": {"Traceroute / Tracepath", "Traceroute / Tracepath"},
	"diag.title.dns":        {"Resolución DNS", "DNS Lookup"},
	"diag.title.whois":      {"Whois", "Whois"},
	"diag.title.ports":      {"Escáner de puertos", "Port Scanner"},
	"diag.title.ip":         {"Información de IP", "IP Lookup"},
	"diag.title.speed":      {"Prueba de velocidad", "Speed Test"},
	"diag.title.tls":        {"Comprobador SSL/TLS", "SSL / TLS Checker"},
	"diag.title.http":       {"Cabeceras HTTP", "HTTP Headers"},
	"diag.target":           {"Objetivo", "Target"},
	"diag.host":             {"Host o IP", "Host or IP"},
	"diag.dnsServer":        {"Servidor DNS (opcional)", "DNS server (optional)"},
	"diag.portSpec":         {"Puertos (ej. 22,80,443,8000-8010)", "Ports (e.g. 22,80,443,8000-8010)"},
	"diag.portsAuth": {
		"Confirmo que este sistema es mío o tengo autorización para escanearlo",
		"I confirm this system is mine or I am authorised to scan it",
	},
	"diag.portsAuthRequired": {
		"Confirma la autorización antes de escanear.",
		"Confirm authorisation before scanning.",
	},
	"diag.ipTarget":   {"IP (vacío para tu IP pública)", "IP (empty for your public IP)"},
	"diag.url":        {"URL", "URL"},
	"diag.run":        {"Ejecutar", "Run"},
	"diag.copy":       {"Copiar", "Copy"},
	"diag.copied":     {"Resultado copiado al portapapeles", "Result copied to clipboard"},
	"diag.running":    {"Ejecutando…", "Running…"},
	"diag.error":      {"Error: %s", "Error: %s"},
	"diag.emptyInput": {"Introduce un valor antes de ejecutar.", "Enter a value before running."},
	"diag.timeout":    {"sin respuesta", "no response"},
	"diag.system":     {"sistema", "system"},
	"diag.yes":        {"sí", "yes"},
	"diag.no":         {"no", "no"},
	"diag.pingSummary": {
		"Enviados: %d · Recibidos: %d · Pérdida: %s %%\nMín: %s · Media: %s · Máx: %s · Jitter: %s · Método: %s",
		"Sent: %d · Received: %d · Loss: %s %%\nMin: %s · Mean: %s · Max: %s · Jitter: %s · Method: %s",
	},
	"diag.traceSummary": {
		"Objetivo: %s · Saltos: %d · Alcanzado: %s",
		"Target: %s · Hops: %d · Reached: %s",
	},
	"diag.dnsSummary": {
		"Host: %s · Servidor: %s · Tiempo: %s",
		"Host: %s · Server: %s · Time: %s",
	},
	"diag.whoisSummary": {"Consulta: %s · Servidor: %s\n%s", "Query: %s · Server: %s\n%s"},
	"diag.portsSummary": {
		"Host: %s · Puertos escaneados: %d · Abiertos: %d · Tiempo: %s",
		"Host: %s · Ports scanned: %d · Open: %d · Time: %s",
	},
	"diag.portsNone": {"Sin puertos TCP abiertos.", "No open TCP ports."},
	"diag.speedSummary": {
		"Descarga: %s Mbps · Subida: %s Mbps\nLatencia: %s · Jitter: %s\nDescargado: %s · Subido: %s · Tiempo: %s",
		"Download: %s Mbps · Upload: %s Mbps\nLatency: %s · Jitter: %s\nDownloaded: %s · Uploaded: %s · Time: %s",
	},
	"diag.tlsSummary": {
		"Objetivo: %s (%s) · %s · %s\nVerificado: %s · Tiempo: %s",
		"Target: %s (%s) · %s · %s\nVerified: %s · Time: %s",
	},
	"diag.tlsCert":        {"Certificado %d: %s", "Certificate %d: %s"},
	"diag.tlsIssuer":      {"Emisor: %s", "Issuer: %s"},
	"diag.tlsValidity":    {"Validez: %s → %s (%d días)", "Validity: %s → %s (%d days)"},
	"diag.tlsNames":       {"Nombres DNS: %s", "DNS names: %s"},
	"diag.tlsDetails":     {"Firma: %s · CA: %s", "Signature: %s · CA: %s"},
	"diag.tlsVerifyError": {"Error de verificación: %s", "Verification error: %s"},
	"diag.httpSummary": {
		"%s %s · %s · Tiempo: %s\nURL final: %s\nTLS: %s",
		"%s %s · %s · Time: %s\nFinal URL: %s\nTLS: %s",
	},
	"diag.httpRedirect": {"Redirección: %s", "Redirect: %s"},
	"diag.geoType":      {"Tipo: %s", "Type: %s"},
	"diag.geoCity":      {"Ciudad: %s", "City: %s"},
	"diag.geoRegion":    {"Región: %s", "Region: %s"},
	"diag.geoCountry":   {"País: %s", "Country: %s"},
	"diag.geoASN":       {"ASN: %s", "ASN: %s"},
	"diag.geoOrg":       {"Organización: %s", "Organisation: %s"},
	"diag.geoISP":       {"ISP: %s", "ISP: %s"},
	"diag.geoTimezone":  {"Zona horaria: %s", "Timezone: %s"},
	"diag.geoCoords":    {"Coordenadas: %s, %s", "Coordinates: %s, %s"},
	"diag.geoHidden": {
		"Ubicación oculta: privacy.geo está desactivado en la configuración.",
		"Location hidden: privacy.geo is disabled in the configuration.",
	},
	"diag.ping": {
		"Latencia, pérdida de paquetes, estadísticas e historial por objetivo. Los datos del demonio ya se ven en la página Red.",
		"Latency, packet loss, statistics and history per target. The daemon's data is already on the Network page.",
	},
	"diag.traceroute": {
		"Saltos de red: IP de cada salto, latencia y tiempo de respuesta.",
		"Network hops: IP of each hop, latency and response time.",
	},
	"diag.dns": {
		"Registros A, AAAA, MX, TXT, NS y CNAME, con tiempo de resolución.",
		"A, AAAA, MX, TXT, NS and CNAME records, with resolution time.",
	},
	"diag.whois": {
		"Información de dominios e IP: registrador y ASN cuando esté disponible.",
		"Domain and IP information: registrar and ASN when available.",
	},
	"diag.ports": {
		"Escaneo de puertos TCP/UDP con detección de servicios. Solo sobre sistemas propios o autorizados.",
		"TCP/UDP port scan with service detection. Only on your own or authorised systems.",
	},
	"diag.ip": {
		"Información de una IP: ASN, organización y ubicación aproximada.",
		"IP information: ASN, organisation and approximate location.",
	},
	"diag.speed": {
		"Velocidad de descarga, de subida, latencia y jitter.",
		"Download speed, upload speed, latency and jitter.",
	},
	"diag.tls": {
		"Certificados, caducidad, emisor, versión TLS e información de seguridad.",
		"Certificates, expiry, issuer, TLS version and security information.",
	},
	"diag.http": {
		"Cabeceras HTTP, código de respuesta, servidor y redirecciones.",
		"HTTP headers, response code, server and redirects.",
	},

	// Settings and options.
	"settings.refresh":  {"Actualización de datos", "Data refresh"},
	"settings.auto":     {"Actualización automática de datos", "Refresh data automatically"},
	"settings.interval": {"Intervalo de actualización", "Refresh interval"},
	"settings.source":   {"Origen de los datos", "Data source"},
	"settings.database": {"Base de datos (solo lectura)", "Database (read only)"},
	"settings.note": {
		"Los cambios de idioma, tema y actualización se guardan automáticamente en tu equipo. La exportación del historial está en Estadísticas.",
		"Language, theme and refresh changes are saved automatically on your machine. History export lives in Statistics.",
	},
	"reset":               {"Restablecer valores predeterminados", "Restore defaults"},
	"settings.language":   {"Idioma", "Language"},
	"settings.theme":      {"Apariencia", "Appearance"},
	"settings.themeBase":  {"Tema", "Theme"},
	"settings.themeColor": {"Color", "Color"},
	"settings.extras":     {"Temas extras desbloqueados", "Unlocked extra themes"},
	"settings.extrasHint": {
		"Elige entre tus temas especiales desbloqueados, cada uno con su fondo ilustrado, degradado y motivo.",
		"Pick from your unlocked special themes, each with its own illustrated wallpaper, gradient and motif.",
	},
	"settings.extrasEmpty": {
		"Aún no has canjeado ningún tema especial. Escribe su nombre en el menú de canje.",
		"You have not redeemed any special theme yet. Enter its name in the redeem menu.",
	},
	"settings.redeemTitle": {"Canjear tema especial", "Redeem special theme"},
	"settings.redeemHint": {
		"Escribe el nombre de un tema especial para desbloquearlo. Cada nombre desbloquea un solo tema.",
		"Enter the name of a special theme to unlock it. Each name unlocks a single theme.",
	},
	"settings.redeemPlaceholder": {"Nombre del tema (p. ej. Matrix)", "Theme name (e.g. Matrix)"},
	"settings.redeemButton":      {"Canjear", "Redeem"},
	"settings.redeemUnlocked":    {"Tema desbloqueado: %s", "Theme unlocked: %s"},
	"settings.redeemAlready":     {"%s ya estaba desbloqueado.", "%s was already unlocked."},
	"settings.redeemUnknown": {
		"No se reconoce ese tema. Escribe el nombre de un tema especial.",
		"That theme is not recognized. Enter the name of a special theme.",
	},
	"settings.redeemEmpty":  {"Escribe el nombre de un tema especial.", "Enter the name of a special theme."},
	"settings.options":      {"Opciones de la interfaz", "Interface options"},
	"settings.compact":      {"Interfaz compacta", "Compact interface"},
	"settings.reduceMotion": {"Reducir animaciones", "Reduce motion"},
	"settings.chartFill":    {"Relleno bajo las gráficas", "Fill under charts"},
	"settings.profiles":     {"Perfiles de apariencia", "Appearance profiles"},
	"settings.profilesHint": {
		"Aplica un perfil integrado o guarda la combinación actual de tema y opciones con un nombre.",
		"Apply a built-in profile or save the current theme and options combination under a name.",
	},
	"settings.profilePlaceholder": {"Nombre del nuevo perfil", "New profile name"},
	"settings.profileSave":        {"Guardar apariencia actual", "Save current appearance"},
	"settings.profileApplyTip":    {"Aplicar el perfil %s", "Apply profile %s"},
	"settings.profileApplied":     {"Perfil aplicado: %s", "Profile applied: %s"},
	"settings.profileDeleted":     {"Perfil eliminado: %s", "Profile deleted: %s"},
	"settings.profileDelete":      {"Eliminar el perfil %s", "Delete profile %s"},
	"settings.profileNeedName":    {"Escribe un nombre para guardar el perfil.", "Enter a name to save the profile."},
	"settings.profileSaved":       {"Perfil guardado: %s", "Profile saved: %s"},
	"profile.default":             {"Predeterminado", "Default"},
	"profile.lightCompact":        {"Claro compacto", "Light compact"},
	"profile.darkCompact":         {"Oscuro compacto", "Dark compact"},
	"profile.oledFocus":           {"OLED enfocado", "OLED focus"},
	"settings.thresholds":         {"Umbrales visuales en las gráficas", "Visual thresholds on charts"},
	"settings.thresholdsHint": {
		"Dibuja una línea de referencia en las gráficas de tráfico y latencia. Escribe 0 para desactivarla; un valor alto amplía el eje para mostrarla.",
		"Draw a reference line on traffic and latency charts. Enter 0 to disable it; a high value expands the axis to keep it visible.",
	},
	"settings.thresholdTraffic": {"Umbral de tráfico (MiB/s)", "Traffic threshold (MiB/s)"},
	"settings.thresholdLatency": {"Umbral de latencia (ms)", "Latency threshold (ms)"},
	"settings.thresholdInvalid": {"Usa un número positivo o 0.", "Use a positive number or 0."},
	"settings.startPaused":      {"Iniciar con la actualización en pausa", "Start with refresh paused"},
	"theme.auto":                {"Automático", "Automatic"},
	"theme.light":               {"Claro", "Light"},
	"theme.sepia":               {"Sepia", "Sepia"},
	"theme.gray":                {"Gris", "Gray"},
	"theme.dark":                {"Oscuro", "Dark"},
	"theme.oled":                {"OLED", "OLED"},
	"palette.blue":              {"Azul", "Blue"},
	"palette.teal":              {"Turquesa", "Teal"},
	"palette.cyan":              {"Cian", "Cyan"},
	"palette.green":             {"Verde", "Green"},
	"palette.lime":              {"Lima", "Lime"},
	"palette.yellow":            {"Amarillo", "Yellow"},
	"palette.orange":            {"Naranja", "Orange"},
	"palette.coral":             {"Coral", "Coral"},
	"palette.red":               {"Rojo", "Red"},
	"palette.rose":              {"Rosa fuerte", "Rose"},
	"palette.pink":              {"Rosa", "Pink"},
	"palette.magenta":           {"Magenta", "Magenta"},
	"palette.purple":            {"Morado", "Purple"},
	"palette.violet":            {"Violeta", "Violet"},
	"palette.indigo":            {"Índigo", "Indigo"},
	"palette.gray":              {"Gris", "Gray"},
	"palette.brown":             {"Marrón", "Brown"},
	"extra.matrix":              {"Matrix", "Matrix"},
	"extra.evangelion":          {"Evangelion", "Evangelion"},
	"extra.berserk":             {"Berserk", "Berserk"},
	"extra.naruto":              {"Naruto", "Naruto"},
	"extra.onepiece":            {"One Piece", "One Piece"},
	"extra.cyberpunk":           {"Cyberpunk", "Cyberpunk"},
	"extra.vaporwave":           {"Vaporwave", "Vaporwave"},
	"extra.dragonball":          {"Dragon Ball", "Dragon Ball"},
	"extra.zelda":               {"Zelda", "Zelda"},
	"extra.darksouls":           {"Dark Souls", "Dark Souls"},
	"extra.metalgear":           {"Metal Gear", "Metal Gear"},
	"extra.callofduty":          {"Call of Duty", "Call of Duty"},
	"extra.assassinscreed":      {"Assassin's Creed", "Assassin's Creed"},
	"extra.usa":                 {"USA", "USA"},
	"extra.cuba":                {"Cuba", "Cuba"},
	"extra.comunismo":           {"Comunismo", "Communism"},
	"extra.dexter":              {"DEXTER", "DEXTER"},
	"extra.money":               {"Money", "Money"},
	"extra.gta6":                {"GTA6", "GTA6"},
	"extra.japon":               {"JAPÓN", "JAPON"},
	"extra.espana":              {"España", "Spain"},
	"extra.toxic":               {"Toxic", "Toxic"},
	"extra.tip":                 {"Tema extra: %s", "Extra theme: %s"},

	// Shared interactive controls.
	"header.pause":     {"Pausar", "Pause"},
	"header.resume":    {"Reanudar", "Resume"},
	"header.pauseTip":  {"Pausar la actualización automática", "Pause automatic refresh"},
	"header.resumeTip": {"Reanudar la actualización automática", "Resume automatic refresh"},
	"header.paused":    {"Actualización en pausa", "Refresh paused"},
	"search.placeholder": {
		"Buscar…", "Search…",
	},
	"list.noMatches": {"Sin resultados para «%s».", "No matches for \"%s\"."},
	"list.filtered":  {"%d de %d", "%d of %d"},
	"row.copy":       {"Copiar", "Copy"},
	"row.copyTip":    {"Copiar %s al portapapeles", "Copy %s to clipboard"},
	"row.copied":     {"Copiado al portapapeles", "Copied to clipboard"},

	// Command palette and keyboard shortcuts.
	"palette.title":       {"Paleta de comandos", "Command palette"},
	"palette.placeholder": {"Escribe un comando o una página…", "Type a command or a page…"},
	"palette.hint":        {"↑↓ para moverte · Enter para ejecutar · Esc para cerrar", "↑↓ to move · Enter to run · Esc to close"},
	"palette.noResults":   {"Sin comandos para «%s».", "No commands for \"%s\"."},
	"palette.count":       {"%d comandos", "%d commands"},
	"palette.cmd.refresh": {"Recarga los datos ahora", "Reload the data now"},
	"palette.cmd.pause":   {"Pausa o reanuda la actualización automática", "Pause or resume automatic refresh"},
	"palette.cmd.help":    {"Muestra esta lista de atajos", "Show this shortcut list"},
	"help.title":          {"Atajos de teclado", "Keyboard shortcuts"},
	"help.close":          {"Cerrar", "Close"},
	"help.hint":           {"Pulsa Esc o F1 para cerrar.", "Press Esc or F1 to close."},
	"help.linePalette":    {"Ctrl+K — abrir la paleta de comandos", "Ctrl+K — open the command palette"},
	"help.lineHelp":       {"F1 — mostrar u ocultar esta ayuda", "F1 — show or hide this help"},
	"help.lineRefresh":    {"Ctrl+R o F5 — actualizar los datos ahora", "Ctrl+R or F5 — refresh data now"},
	"help.linePause":      {"Ctrl+Shift+P — pausar o reanudar la actualización", "Ctrl+Shift+P — pause or resume refresh"},
	"help.lineNavigate":   {"↑ / ↓ y Enter — moverte y ejecutar en la paleta", "↑ / ↓ and Enter — move and run in the palette"},
	"help.lineEscape":     {"Esc — cerrar la paleta o la ayuda", "Esc — close the palette or help"},

	// About.
	"about.project": {"Sobre el proyecto", "About the project"},
	"about.description": {
		"Network Inspector es una herramienta de código abierto orientada a la inspección, monitorización, diagnóstico y análisis de redes. Reúne diferentes utilidades de administración y análisis de tráfico en una interfaz modular, moderna y fácil de utilizar.",
		"Network Inspector is an open source tool for network inspection, monitoring, diagnostics and analysis. It brings together administration and traffic analysis utilities in a modular, modern and easy to use interface.",
	},
	"about.name":      {"Nombre del proyecto", "Project name"},
	"about.nameValue": {"Network Inspector (motor dsrnet-sentinel)", "Network Inspector (dsrnet-sentinel engine)"},
	"about.version":   {"Versión", "Version"},
	"about.status":    {"Estado de desarrollo", "Development status"},
	"about.statusText": {
		"Fases 0–11 completadas — temas ilustrados, personalización, accesibilidad y experiencia",
		"Phases 0–11 complete — illustrated themes, customisation, accessibility and experience",
	},
	"about.platform":   {"Plataforma principal", "Main platform"},
	"about.tech":       {"Tecnologías utilizadas", "Technologies"},
	"about.author":     {"Autor / desarrollador", "Author / developer"},
	"about.repo":       {"Repositorio en GitHub", "GitHub repository"},
	"about.openRepo":   {"Ver repositorio del proyecto en GitHub", "View the project repository on GitHub"},
	"about.openGithub": {"Ver GitHub del desarrollador", "View the developer's GitHub"},
	"about.openTelegram": {
		"Ver Telegram del desarrollador", "View the developer's Telegram",
	},
	"about.openInstagram": {
		"Ver Instagram del desarrollador", "View the developer's Instagram",
	},
	"about.developer": {"Desarrollador", "Developer"},
	"about.role":      {"Desarrollador de Network Inspector", "Network Inspector developer"},
	"about.telegram":  {"Telegram", "Telegram"},
	"about.github":    {"GitHub", "GitHub"},
	"about.instagram": {"Instagram", "Instagram"},
	"about.avatar":    {"Foto de perfil de GitHub", "GitHub profile photo"},
	"about.bio": {
		"Desarrollador de software y creador de herramientas de red abiertas y cuidadas al detalle.",
		"Software developer building open, carefully crafted network tools.",
	},
	"about.extrasUnlocked": {
		"Menú de canje desbloqueado: consigue temas especiales en Configuración",
		"Redeem menu unlocked: get special themes in Settings",
	},
	"about.features":      {"Lo más útil de la aplicación", "What makes the app useful"},
	"about.featureCharts": {"Gráficas interactivas", "Interactive charts"},
	"about.featureChartsText": {
		"Pasa el cursor por las gráficas para ver valores, fija un punto con un clic y resalta procesos desde su gráfica circular.",
		"Hover charts for values, click to pin a sample and highlight processes from the donut chart.",
	},
	"about.featureDiag": {"Diagnóstico y tráfico en vivo", "Live diagnostics and traffic"},
	"about.featureDiagText": {
		"sockets, procesos, Wi-Fi, captura de paquetes, PCAP y herramientas de red en segundo plano sin bloquear la interfaz.",
		"sockets, processes, Wi-Fi, packet capture, PCAP and network tools running in the background without freezing the UI.",
	},
	"about.featureLocal": {"Privacidad y control", "Privacy and control"},
	"about.featureLocalText": {
		"Los datos se guardan en tu equipo; la interfaz, los temas y los filtros funcionan en local.",
		"Your data stays on your machine; the interface, themes and filters work locally.",
	},
	"about.app":      {"Información de la aplicación", "Application information"},
	"about.python":   {"Versión de Python", "Python version"},
	"about.noPython": {"no aplica (aplicación en Go)", "not applicable (Go application)"},
	"about.os":       {"Sistema operativo", "Operating system"},
	"about.kernel":   {"Kernel", "Kernel"},
	"about.arch":     {"Arquitectura", "Architecture"},
	"about.deps":     {"Dependencias principales", "Main dependencies"},
}
