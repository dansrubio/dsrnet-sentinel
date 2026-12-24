// modules/hotspot/validation.go
// Input validation for hotspot configuration, DHCP, bandwidth limits and reservations.
// Used by the UI and the hotspot managers; depends on types.go and the standard library.
package hotspot

import (
	"fmt"
	"net"
	"strings"
	"unicode/utf8"
)

// ValidateSSID checks the 802.11 SSID byte-length and character rules.
func ValidateSSID(ssid string) error {
	if strings.TrimSpace(ssid) == "" {
		return fmt.Errorf("%w: SSID is empty", ErrInvalid)
	}
	if len(ssid) > 32 {
		return fmt.Errorf("%w: SSID exceeds 32 bytes", ErrInvalid)
	}
	if !utf8.ValidString(ssid) {
		return fmt.Errorf("%w: SSID is not valid UTF-8", ErrInvalid)
	}
	for _, r := range ssid {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("%w: SSID contains control characters", ErrInvalid)
		}
	}
	return nil
}

// PasswordWarnings returns security advice for a passphrase. Empty means no warnings.
func PasswordWarnings(ssid, pass string) []string {
	var out []string
	if len(pass) < 12 {
		out = append(out, "La contraseña tiene menos de 12 caracteres.")
	}
	if allDigits(pass) {
		out = append(out, "La contraseña solo contiene dígitos.")
	}
	lower := strings.ToLower(pass)
	if lower == strings.ToLower(ssid) || strings.Contains(lower, strings.ToLower(ssid)) {
		out = append(out, "La contraseña contiene o repite el SSID.")
	}
	for _, weak := range []string{"password", "12345678", "123456789", "hostpos", "wifi", "qwerty", "admin"} {
		if strings.Contains(lower, weak) {
			out = append(out, "La contraseña contiene una palabra común.")
			break
		}
	}
	if strings.TrimSpace(pass) != pass {
		out = append(out, "La contraseña empieza o termina con espacios.")
	}
	return out
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ValidatePassphrase checks the WPA passphrase rules for a security mode.
func ValidatePassphrase(security, ssid, pass string) error {
	if security == SecOpen {
		if pass != "" {
			return fmt.Errorf("%w: an open network must not use a passphrase", ErrInvalid)
		}
		return nil
	}
	if len(pass) < 8 {
		return fmt.Errorf("%w: the passphrase needs at least 8 characters", ErrInvalid)
	}
	if len(pass) > 63 {
		return fmt.Errorf("%w: the passphrase exceeds 63 characters", ErrInvalid)
	}
	for i := 0; i < len(pass); i++ {
		if pass[i] < 0x20 || pass[i] > 0x7e {
			return fmt.Errorf("%w: the passphrase must be printable ASCII", ErrInvalid)
		}
	}
	if security == SecWPA3 && len(pass) < 8 {
		return fmt.Errorf("%w: WPA3 needs at least 8 characters", ErrInvalid)
	}
	_ = ssid
	return nil
}

// ValidateConfig validates a configuration against the adapter and capabilities.
// When apply is true, service and privilege requirements are errors as well.
func ValidateConfig(cfg Config, caps Capabilities, apply bool) ValidationResult {
	var res ValidationResult
	addErr := func(format string, args ...any) {
		res.Errors = append(res.Errors, fmt.Sprintf(format, args...))
	}
	addWarn := func(format string, args ...any) {
		res.Warnings = append(res.Warnings, fmt.Sprintf(format, args...))
	}
	adapter, ok := caps.AdapterByName(cfg.Adapter)
	if !ok {
		if len(caps.Adapters) == 0 {
			addErr("No se ha detectado ningún adaptador WiFi.")
		} else {
			addErr("El adaptador seleccionado (%q) no está disponible.", cfg.Adapter)
		}
	}
	if err := ValidateSSID(cfg.SSID); err != nil {
		addErr("SSID: %v", err)
	}
	switch cfg.Security {
	case SecWPA2, SecWPA3, SecMixed, SecOpen:
	default:
		addErr("Modalidad de seguridad no válida: %q.", cfg.Security)
	}
	if securityInSecurityMode(cfg.Security) {
		if err := ValidatePassphrase(cfg.Security, cfg.SSID, cfg.Passphrase); err != nil {
			addErr("Contraseña: %v", err)
		}
		if cfg.Security == SecOpen {
			addWarn("Red abierta: cualquiera puede conectarse sin contraseña.")
		} else {
			for _, w := range PasswordWarnings(cfg.SSID, cfg.Passphrase) {
				addWarn("%s", w)
			}
			if cfg.Security == SecWPA2 {
				addWarn("WPA2 es compatible, pero WPA3 ofrece mayor protección si el hardware lo permite.")
			}
		}
	}
	if cfg.Security == SecWPA2 || cfg.Security == SecWPA3 || cfg.Security == SecMixed {
		if err := checkAdapterFeature(adapter, ok, caps, cfg.Security, apply); err != nil {
			addErr("%v", err)
		}
	}
	if !cfg.WPSOff {
		addErr("WPS debe permanecer desactivado por seguridad.")
	}
	band := cfg.Band
	switch band {
	case Band24, Band5, BandDual, BandAuto:
	default:
		addErr("Banda WiFi no válida: %q.", band)
	}
	if ok {
		if !adapter.SupportsAP {
			addErr("El adaptador %s no admite modo Access Point.", adapter.Name)
		}
		b24, has24 := adapter.BandCapability(Band24)
		b5, has5 := adapter.BandCapability(Band5)
		switch band {
		case Band24:
			if !has24 {
				addErr("El adaptador no admite la banda de 2.4 GHz.")
			} else {
				checkChannel("2.4 GHz", cfg.Channel24, cfg.Width24, b24, addErr)
			}
			checkStandard(Band24, cfg.Standard, b24.Standards, addErr)
		case Band5:
			if !has5 {
				addErr("El adaptador no admite la banda de 5 GHz.")
			} else {
				checkChannel("5 GHz", cfg.Channel5, cfg.Width5, b5, addErr)
			}
			checkStandard(Band5, cfg.Standard, b5.Standards, addErr)
		case BandDual:
			dualOK := adapter.SupportsDualBand && adapter.Features[FeatDualBand].State != StateUnsupported
			if !dualOK {
				addErr("El adaptador no permite operar en 2.4 GHz y 5 GHz simultáneamente.")
			} else {
				if !has24 {
					addErr("Falta la banda de 2.4 GHz para el modo Dual Band.")
				} else {
					checkChannel("2.4 GHz", cfg.Channel24, cfg.Width24, b24, addErr)
					checkStandard(Band24, cfg.Standard, b24.Standards, addErr)
				}
				if !has5 {
					addErr("Falta la banda de 5 GHz para el modo Dual Band.")
				} else {
					checkChannel("5 GHz", cfg.Channel5, cfg.Width5, b5, addErr)
					checkStandard(Band5, cfg.Standard, b5.Standards, addErr)
				}
			}
		case BandAuto:
			if has24 {
				checkChannel("2.4 GHz", cfg.Channel24, cfg.Width24, b24, addErr)
				checkStandard(Band24, cfg.Standard, b24.Standards, addErr)
			}
			// NetworkManager shared mode uses a single radio; only check the selected band.
			if has5 && (caps.Backend != BackendNetworkManager || (cfg.Channel24 == 0 && cfg.Channel5 != 0)) {
				checkChannel("5 GHz", cfg.Channel5, cfg.Width5, b5, addErr)
			}
		}
		if cfg.TxPower != TxAuto {
			if cfg.TxPower != TxLow && cfg.TxPower != TxMedium && cfg.TxPower != TxHigh {
				addErr("Potencia de transmisión no válida: %q.", cfg.TxPower)
			} else if adapter.Features[FeatTxPower].State == StateUnsupported {
				addErr("Este adaptador no permite regular la potencia de transmisión.")
			}
		}
		if cfg.ClientIsolation && adapter.Features[FeatClientIsolation].State == StateUnsupported {
			addErr("El aislamiento de clientes no está disponible en este sistema.")
		}
	}
	validateNetworkManagerConfig(cfg, caps, apply, addErr, addWarn)
	if cfg.MaxClients < 1 || cfg.MaxClients > MaxClientsLimit {
		addErr("El máximo de clientes debe estar entre 1 y %d.", MaxClientsLimit)
	}
	if cfg.MaxConnectionMinutes < 0 || cfg.MaxConnectionMinutes > 10080 {
		addErr("El tiempo máximo de conexión debe estar entre 0 y 10080 minutos.")
	}
	if cfg.IdleTimeoutMinutes < 0 || cfg.IdleTimeoutMinutes > 10080 {
		addErr("La desconexión por inactividad debe estar entre 0 y 10080 minutos.")
	}
	if cfg.LocalOnly && !cfg.AllowInternet {
		addWarn("Solo red local está activo: el acceso a Internet queda bloqueado.")
	}
	if cfg.LocalOnly && cfg.ClientIsolation {
		addWarn("Solo red local y aislamiento de clientes están activos a la vez.")
	}
	dhcpRes := ValidateDHCP(cfg.DHCP)
	res.Errors = append(res.Errors, dhcpRes.Errors...)
	res.Warnings = append(res.Warnings, dhcpRes.Warnings...)
	bwRes := ValidateBandwidth(cfg.Bandwidth)
	res.Errors = append(res.Errors, bwRes.Errors...)
	res.Warnings = append(res.Warnings, bwRes.Warnings...)
	if apply {
		if caps.Backend == BackendNetworkManager {
			nm := caps.Feature(FeatNetworkManager)
			if err := ErrorForFeature(nm); err != nil {
				addErr("No se puede aplicar: NetworkManager no está disponible (%s).", nm.Detail)
			}
		} else {
			global := caps.Feature(FeatHostapd)
			if err := ErrorForFeature(global); err != nil {
				addErr("No se puede aplicar: hostapd no está disponible (%s).", global.Detail)
			}
			priv := caps.Feature(FeatPrivileges)
			if err := ErrorForFeature(priv); err != nil {
				addErr("No se puede aplicar: %s.", priv.Detail)
			}
		}
	}
	return res
}

// validateNetworkManagerConfig rejects options the shared NetworkManager backend cannot really apply.
func validateNetworkManagerConfig(cfg Config, caps Capabilities, apply bool,
	addErr, addWarn func(string, ...any)) {
	if caps.Backend != BackendNetworkManager {
		return
	}
	addWarn("NetworkManager compartido usa el DNS del sistema; los servidores DNS configurados no se aplican en este modo.")
	if !apply {
		return
	}
	if cfg.Security != SecWPA2 {
		addErr("NetworkManager compartido solo aplica WPA2-PSK; WPA3, mixto y red abierta requieren hostapd.")
	}
	if cfg.Hidden {
		addErr("El SSID oculto requiere el backend hostapd con permisos administrativos.")
	}
	if cfg.Band == BandDual {
		addErr("Dual Band requiere el backend hostapd; NetworkManager compartido configura una radio por interfaz.")
	}
	width := cfg.Width24
	if cfg.Band == Band5 || (cfg.Band == BandAuto && cfg.Channel24 == 0 && cfg.Channel5 != 0) {
		width = cfg.Width5
	}
	if width > 20 {
		addErr("El ancho de canal de %d MHz no está soportado por NetworkManager compartido; usa 20 MHz o hostapd.", width)
	}
	if cfg.Standard != StandardAuto {
		addErr("El estándar WiFi %s requiere el backend hostapd; NetworkManager compartido usa el valor automático.", cfg.Standard)
	}
	if cfg.TxPower != TxAuto {
		addErr("La potencia de transmisión %s requiere hostapd y permisos administrativos.", cfg.TxPower)
	}
	if cfg.MaxClients != 32 {
		addErr("El límite de clientes configurable requiere hostapd; NetworkManager compartido usa su propio límite.")
	}
	if cfg.MaxConnectionMinutes != 0 || cfg.IdleTimeoutMinutes != 0 || cfg.AutoDisconnectUnauth {
		addErr("Los límites de tiempo de conexión y la desconexión automática requieren hostapd.")
	}
}

func securityInSecurityMode(sec string) bool {
	switch sec {
	case SecWPA2, SecWPA3, SecMixed, SecOpen:
		return true
	}
	return false
}

func featureOK(f Feature) bool { return f.State == StateAvailable }

func checkAdapterFeature(adapter Adapter, ok bool, caps Capabilities, security string, apply bool) error {
	key := FeatWPA2
	switch security {
	case SecWPA3:
		key = FeatWPA3
	case SecMixed:
		key = FeatMixed
	}
	if !ok {
		return fmt.Errorf("no se puede comprobar la seguridad %s sin adaptador", security)
	}
	f := AdapterFeature(caps, adapter, key)
	if f.State == StateUnsupported {
		return fmt.Errorf("el adaptador no admite la seguridad %s (%s)", security, f.Detail)
	}
	if apply && !f.Available() {
		detail := f.Detail
		if detail == "" {
			detail = "requiere hostapd y permisos administrativos"
		}
		return fmt.Errorf("el sistema no permite aplicar la seguridad %s: %s", security, detail)
	}
	return nil
}

func checkChannel(bandName string, channel, width int, bc BandCapability, addErr func(string, ...any)) {
	if len(bc.Channels) == 0 {
		addErr("No hay canales disponibles en %s.", bandName)
		return
	}
	if channel != 0 {
		found := false
		for _, ch := range bc.Channels {
			if ch.Number == channel {
				found = true
				if ch.Disabled {
					addErr("El canal %d está deshabilitado en el controlador (%s).", channel, bandName)
				} else if ch.NoIR {
					addErr("El canal %d no permite iniciar radiación (No-IR) en %s.", channel, bandName)
				} else if width > 0 && ch.MaxWidthMHz > 0 && width > ch.MaxWidthMHz {
					addErr("El canal %d solo admite hasta %d MHz en %s.", channel, ch.MaxWidthMHz, bandName)
				}
				break
			}
		}
		if !found {
			addErr("El canal %d no existe en %s.", channel, bandName)
		}
		if channel < 1 || channel > 233 {
			addErr("Canal fuera de rango: %d.", channel)
		}
	}
	if width != 0 && len(bc.WidthsMHz) > 0 {
		valid := false
		for _, w := range bc.WidthsMHz {
			if w == width {
				valid = true
				break
			}
		}
		if !valid {
			addErr("El ancho de canal %d MHz no está soportado en %s.", width, bandName)
		}
	}
}

func checkStandard(bandName, standard string, supported []string, addErr func(string, ...any)) {
	switch standard {
	case StandardAuto, StandardN, StandardAC, StandardAX:
	default:
		addErr("Estándar WiFi no válido: %q.", standard)
		return
	}
	if standard == StandardAuto || len(supported) == 0 {
		return
	}
	for _, s := range supported {
		if s == standard {
			return
		}
	}
	addErr("El estándar %s no está soportado en %s.", standard, bandName)
}

// ValidateDHCP validates gateway, mask, pool ranges, lease and DNS servers.
func ValidateDHCP(d DHCPConfig) ValidationResult {
	var res ValidationResult
	addErr := func(format string, args ...any) {
		res.Errors = append(res.Errors, fmt.Sprintf(format, args...))
	}
	gw, err := ParseIPv4(d.Gateway)
	if err != nil {
		addErr("IP del gateway no válida: %v.", err)
	}
	maskIP := net.ParseIP(strings.TrimSpace(d.SubnetMask))
	if maskIP == nil || maskIP.To4() == nil || !contiguousMask(maskIP.To4()) {
		addErr("Máscara de subred no válida: %q.", d.SubnetMask)
		maskIP = nil
	}
	start, errS := ParseIPv4(d.RangeStart)
	if errS != nil {
		addErr("Inicio del rango DHCP no válido: %v.", errS)
	}
	end, errE := ParseIPv4(d.RangeEnd)
	if errE != nil {
		addErr("Fin del rango DHCP no válido: %v.", errE)
	}
	if errS == nil && errE == nil {
		if !ipLessEq(start, end) {
			addErr("El inicio del rango DHCP debe ser menor o igual que el fin.")
		}
		if gw != nil && (start.Equal(gw) || end.Equal(gw) || ipBetween(gw, start, end)) {
			addErr("El gateway no puede estar dentro del rango DHCP dinámico.")
		}
	}
	if gw != nil && maskIP != nil {
		mask := net.IPMask(maskIP.To4())
		network := gw.Mask(mask)
		broadcast := make(net.IP, 4)
		for i := 0; i < 4; i++ {
			broadcast[i] = network[i] | ^mask[i]
		}
		checks := []struct {
			name string
			ip   net.IP
		}{{"inicio", start}, {"fin", end}}
		for _, c := range checks {
			ip := c.ip
			if ip == nil {
				continue
			}
			if !ip.Mask(mask).Equal(network) {
				addErr("El %s del rango DHCP está fuera de la subred del gateway.", c.name)
			}
			if ip.Equal(network) || ip.Equal(broadcast) {
				addErr("El %s del rango DHCP no puede ser dirección de red o broadcast.", c.name)
			}
		}
		if gw.Equal(network) || gw.Equal(broadcast) {
			addErr("La IP del gateway no puede ser dirección de red o broadcast.")
		}
	}
	if d.LeaseMinutes < 1 || d.LeaseMinutes > 525600 {
		addErr("El tiempo de concesión DHCP debe estar entre 1 y 525600 minutos.")
	}
	if strings.TrimSpace(d.DNS1) == "" {
		addErr("Se necesita al menos un servidor DNS primario.")
	} else if !IsValidIPv4(d.DNS1) {
		addErr("DNS primario no válido: %q.", d.DNS1)
	}
	if strings.TrimSpace(d.DNS2) != "" && !IsValidIPv4(d.DNS2) {
		addErr("DNS secundario no válido: %q.", d.DNS2)
	}
	if d.DNS2 != "" && strings.TrimSpace(d.DNS1) == d.DNS2 {
		res.Warnings = append(res.Warnings, "DNS primario y secundario son iguales.")
	}
	if gw != nil && maskIP != nil && strings.TrimSpace(d.DNS1) == strings.TrimSpace(d.Gateway) {
		res.Warnings = append(res.Warnings, "El DNS primario apunta al propio gateway.")
	}
	return res
}

func contiguousMask(ip net.IP) bool {
	mask := uint32(ip[0])<<24 | uint32(ip[1])<<16 | uint32(ip[2])<<8 | uint32(ip[3])
	if mask == 0 {
		return false
	}
	inv := ^mask
	return inv&(inv+1) == 0
}

func ipLessEq(a, b net.IP) bool {
	a4, b4 := a.To4(), b.To4()
	for i := 0; i < 4; i++ {
		if a4[i] != b4[i] {
			return a4[i] < b4[i]
		}
	}
	return true
}

func ipBetween(ip, start, end net.IP) bool {
	return ipLessEq(start, ip) && ipLessEq(ip, end)
}

// ValidateBandwidth validates global and per-device bandwidth limits.
func ValidateBandwidth(bw BandwidthConfig) ValidationResult {
	var res ValidationResult
	addErr := func(format string, args ...any) {
		res.Errors = append(res.Errors, fmt.Sprintf(format, args...))
	}
	if bw.GlobalDownKbps < 0 || bw.GlobalDownKbps > 100000000 {
		addErr("Límite global de descarga fuera de rango (0..100000000 kbit/s).")
	}
	if bw.GlobalUpKbps < 0 || bw.GlobalUpKbps > 100000000 {
		addErr("Límite global de subida fuera de rango (0..100000000 kbit/s).")
	}
	if bw.GlobalQuotaGiB < 0 || bw.GlobalQuotaGiB > 1000000 {
		addErr("Cuota global de tráfico fuera de rango.")
	}
	for mac, l := range bw.Limits {
		if !IsValidMAC(mac) {
			addErr("MAC de límite individual no válida: %q.", mac)
			continue
		}
		switch l.Profile {
		case ProfileNone, ProfileLow, ProfileNormal, ProfileHigh, ProfileCustom:
		default:
			addErr("Perfil de velocidad no válido para %s: %q.", mac, l.Profile)
		}
		if l.DownKbps < 0 || l.UpKbps < 0 || l.DailyMiB < 0 || l.MonthlyMiB < 0 {
			addErr("Los límites de %s no pueden ser negativos.", mac)
		}
	}
	if bw.Enabled && bw.GlobalDownKbps == 0 && bw.GlobalUpKbps == 0 && len(bw.Limits) == 0 {
		res.Warnings = append(res.Warnings, "La limitación está activada pero no hay ningún límite definido.")
	}
	if bw.GlobalQuotaGiB > 0 {
		res.Warnings = append(res.Warnings, "La cuota global se comprueba en el monitor; al superarla se bloquea Internet.")
	}
	return res
}

// ValidateReservation validates a reservation against the DHCP pool and other reservations.
func ValidateReservation(res Reservation, dhcp DHCPConfig, existing []Reservation) ValidationResult {
	var out ValidationResult
	addErr := func(format string, args ...any) {
		out.Errors = append(out.Errors, fmt.Sprintf(format, args...))
	}
	mac, err := NormalizeMAC(res.MAC)
	if err != nil {
		addErr("MAC no válida: %v.", err)
	}
	ip, err := ParseIPv4(res.IP)
	if err != nil {
		addErr("IP no válida: %v.", err)
		return out
	}
	base := ValidateDHCP(dhcp)
	if !base.OK() {
		addErr("La configuración DHCP básica tiene errores; corrígelos antes de reservar.")
		return out
	}
	gw, _ := ParseIPv4(dhcp.Gateway)
	maskIP, _ := ParseIPv4(dhcp.SubnetMask)
	mask := net.IPMask(maskIP.To4())
	network := gw.Mask(mask)
	broadcast := make(net.IP, 4)
	for i := 0; i < 4; i++ {
		broadcast[i] = network[i] | ^mask[i]
	}
	if !ip.Mask(mask).Equal(network) {
		addErr("La IP reservada %s no pertenece a la subred %s/%s.", res.IP, dhcp.Gateway, dhcp.SubnetMask)
	}
	if ip.Equal(gw) {
		addErr("La IP reservada no puede ser la del gateway.")
	}
	if ip.Equal(network) || ip.Equal(broadcast) {
		addErr("La IP reservada no puede ser dirección de red o broadcast.")
	}
	for _, other := range existing {
		om, _ := NormalizeMAC(other.MAC)
		if om == mac {
			continue
		}
		if strings.TrimSpace(other.IP) == strings.TrimSpace(res.IP) {
			addErr("La IP %s ya está reservada para %s (%s).", res.IP, other.Name, other.MAC)
		}
	}
	return out
}
