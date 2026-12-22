// modules/app/diagnostics.go
// Interactive diagnostics page: forms, background jobs and result formatting for the Phase 4 tools.
// Used by window.go; depends on sections.go helpers, gtkui, modules/diagnostics, modules/geo and modules/domain.
package main

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dansrubio/dsrnet-sentinel/modules/app/gtkui"
	"github.com/dansrubio/dsrnet-sentinel/modules/dashboard"
	"github.com/dansrubio/dsrnet-sentinel/modules/diagnostics"
	"github.com/dansrubio/dsrnet-sentinel/modules/domain"
	"github.com/dansrubio/dsrnet-sentinel/modules/geo"
)

const diagTimeout = 2 * time.Minute

// diagTool is the widget set and run state of one interactive diagnostic.
type diagTool struct {
	id         string
	inputs     []*gtkui.Entry
	check      *gtkui.CheckButton
	runBtn     *gtkui.Button
	copyBtn    *gtkui.Button
	status     *gtkui.Label
	result     *gtkui.Label
	auth       bool
	running    bool
	cancel     context.CancelFunc
	resultText string
}

type diagInputSpec struct {
	key, placeholder, value string
}

type diagToolSpec struct {
	id, titleKey, descKey string
	inputs                []diagInputSpec
	auth                  bool
}

// buildDiagnostics builds one card per Phase 4 tool with its inputs and result area.
func (a *app) buildDiagnostics() *gtkui.Box {
	box := a.page("diagnostics")
	box.Append(newWrapLabel(a.tr("diag.intro"), "dim"))
	a.diagTools = make(map[string]*diagTool)
	specs := []diagToolSpec{
		{
			id: "ping", titleKey: "diag.title.ping", descKey: "diag.ping",
			inputs: []diagInputSpec{{"diag.target", "1.1.1.1", "1.1.1.1"}},
		},
		{
			id: "traceroute", titleKey: "diag.title.traceroute", descKey: "diag.traceroute",
			inputs: []diagInputSpec{{"diag.target", "1.1.1.1", "1.1.1.1"}},
		},
		{
			id: "dns", titleKey: "diag.title.dns", descKey: "diag.dns",
			inputs: []diagInputSpec{
				{"diag.host", "example.com", "example.com"},
				{"diag.dnsServer", "1.1.1.1", ""},
			},
		},
		{
			id: "whois", titleKey: "diag.title.whois", descKey: "diag.whois",
			inputs: []diagInputSpec{{"diag.target", "example.com", "example.com"}},
		},
		{
			id: "ports", titleKey: "diag.title.ports", descKey: "diag.ports", auth: true,
			inputs: []diagInputSpec{
				{"diag.host", "127.0.0.1", "127.0.0.1"},
				{"diag.portSpec", "22,80,443", "22,80,443"},
			},
		},
		{
			id: "ip", titleKey: "diag.title.ip", descKey: "diag.ip",
			inputs: []diagInputSpec{{"diag.ipTarget", "8.8.8.8", ""}},
		},
		{id: "speed", titleKey: "diag.title.speed", descKey: "diag.speed"},
		{
			id: "tls", titleKey: "diag.title.tls", descKey: "diag.tls",
			inputs: []diagInputSpec{{"diag.target", "example.com", "example.com"}},
		},
		{
			id: "http", titleKey: "diag.title.http", descKey: "diag.http",
			inputs: []diagInputSpec{{"diag.url", "example.com", "example.com"}},
		},
	}
	for _, spec := range specs {
		box.Append(a.buildDiagTool(spec))
	}
	return box
}

func (a *app) buildDiagTool(spec diagToolSpec) *gtkui.Box {
	block := titledCard(a.tr(spec.titleKey))
	block.Append(newWrapLabel(a.tr(spec.descKey), "dim"))
	tool := &diagTool{id: spec.id, auth: spec.auth}
	for _, in := range spec.inputs {
		block.Append(newLabel(a.tr(in.key), "input-label"))
		entry := gtkui.NewEntry(in.value)
		entry.SetPlaceholder(in.placeholder)
		entry.SetHExpand(true)
		block.Append(entry)
		tool.inputs = append(tool.inputs, entry)
	}
	if spec.auth {
		tool.check = gtkui.NewCheckButtonWithLabel(a.tr("diag.portsAuth"))
		block.Append(tool.check)
	}
	row := gtkui.NewBox(false, 10)
	tool.runBtn = gtkui.NewButtonWithLabel(a.tr("diag.run"))
	tool.runBtn.ConnectClicked(func() { a.runDiag(tool) })
	row.Append(tool.runBtn)
	tool.copyBtn = gtkui.NewButtonWithLabel(a.tr("diag.copy"))
	tool.copyBtn.AddCSSClass("copy-chip")
	tool.copyBtn.SetVisible(false)
	tool.copyBtn.ConnectClicked(func() { a.copyDiag(tool) })
	row.Append(tool.copyBtn)
	tool.status = newWrapLabel("", "dim")
	tool.status.SetHExpand(true)
	tool.status.SetVisible(false)
	row.Append(tool.status)
	block.Append(row)
	tool.result = newWrapLabel("", "result-text")
	tool.result.SetSelectable(true)
	tool.result.SetVisible(false)
	block.Append(tool.result)
	a.diagTools[spec.id] = tool
	return block
}

// stopDiagnostics cancels every running diagnostic; their callbacks become no-ops
// once the page widgets are rebuilt.
func (a *app) stopDiagnostics() {
	for _, tool := range a.diagTools {
		if tool.cancel != nil {
			tool.cancel()
			tool.cancel = nil
		}
		tool.running = false
	}
}

func (a *app) diagStatus(tool *diagTool, text string, bad bool) {
	tool.status.SetText(text)
	tool.status.SetVisible(true)
	tool.status.RemoveCSSClass("ok")
	if bad {
		tool.status.RemoveCSSClass("dim")
		tool.status.AddCSSClass("bad")
		return
	}
	tool.status.RemoveCSSClass("bad")
	tool.status.AddCSSClass("dim")
}

func (a *app) runDiag(tool *diagTool) {
	if tool == nil || tool.running {
		return
	}
	if tool.auth && (tool.check == nil || !tool.check.GetActive()) {
		a.diagStatus(tool, a.tr("diag.portsAuthRequired"), true)
		return
	}
	inputs := make([]string, len(tool.inputs))
	for i, entry := range tool.inputs {
		inputs[i] = strings.TrimSpace(entry.GetText())
	}
	if tool.id != "speed" && tool.id != "ip" && (len(inputs) == 0 || inputs[0] == "") {
		a.diagStatus(tool, a.tr("diag.emptyInput"), true)
		return
	}
	if tool.id == "ports" && (len(inputs) < 2 || inputs[1] == "") {
		a.diagStatus(tool, a.tr("diag.emptyInput"), true)
		return
	}
	l := a.prefs.Language
	ctx, cancel := context.WithTimeout(context.Background(), diagTimeout)
	tool.cancel = cancel
	tool.running = true
	tool.resultText = ""
	tool.runBtn.SetSensitive(false)
	tool.copyBtn.SetVisible(false)
	tool.result.SetVisible(false)
	a.diagStatus(tool, a.tr("diag.running"), false)
	go func() {
		text, err := a.execDiag(ctx, l, tool.id, inputs)
		cancel()
		gtkui.IdleAdd(func() {
			if a.diagTools == nil || a.diagTools[tool.id] != tool {
				return
			}
			tool.running = false
			tool.cancel = nil
			tool.runBtn.SetSensitive(true)
			if err != nil {
				a.diagStatus(tool, a.tr("diag.error", err.Error()), true)
				return
			}
			tool.status.SetVisible(false)
			tool.status.SetText("")
			tool.resultText = text
			tool.result.SetText(clipText(text, 16000))
			tool.result.SetVisible(true)
			tool.copyBtn.SetVisible(true)
		})
	}()
}

func (a *app) copyDiag(tool *diagTool) {
	if tool == nil || tool.resultText == "" {
		return
	}
	a.win.CopyText(tool.resultText)
	a.diagStatus(tool, a.tr("diag.copied"), false)
}

func (a *app) execDiag(ctx context.Context, l lang, id string, inputs []string) (string, error) {
	switch id {
	case "ping":
		stats, err := diagnostics.NewPinger(a.prov.ICMP).Ping(ctx, inputs[0], 4)
		if err != nil {
			return "", err
		}
		return l.pingResult(stats), nil
	case "traceroute":
		res, err := diagnostics.NewTracer(a.prov.Tracer).Trace(ctx, inputs[0], 30)
		if err != nil {
			return "", err
		}
		return l.traceResult(res), nil
	case "dns":
		resolver := diagnostics.ResolverForServer(inputs[1])
		res, err := diagnostics.NewDNSLookup(resolver).Lookup(ctx, inputs[0], inputs[1])
		if err != nil {
			return "", err
		}
		return l.dnsResult(res), nil
	case "whois":
		res, err := diagnostics.NewWhoisClient().Lookup(ctx, inputs[0])
		if err != nil {
			return "", err
		}
		return l.whoisResult(res), nil
	case "ports":
		scanner := diagnostics.NewPortScanner()
		scanner.Banner = true
		res, err := scanner.Scan(ctx, inputs[0], inputs[1])
		if err != nil {
			return "", err
		}
		return l.portsResult(res), nil
	case "ip":
		provider := geo.NewIPWhoisProvider(geo.Options{
			BaseURL: a.cfg.Geo.BaseURL,
			Timeout: a.cfg.Geo.Timeout.Std(),
		})
		info, err := provider.Lookup(ctx, inputs[0])
		if err != nil {
			return "", err
		}
		return l.geoResult(info, a.cfg.Privacy.Geo), nil
	case "speed":
		res, err := diagnostics.NewSpeedTester().Run(ctx)
		if err != nil {
			return "", err
		}
		return l.speedResult(res), nil
	case "tls":
		res, err := diagnostics.NewTLSChecker().Check(ctx, inputs[0])
		if err != nil {
			return "", err
		}
		return l.tlsResult(res), nil
	case "http":
		res, err := diagnostics.NewHTTPHeaderChecker().Check(ctx, inputs[0])
		if err != nil {
			return "", err
		}
		return l.httpResult(res), nil
	default:
		return "", fmt.Errorf("diagnostics: unknown tool %q", id)
	}
}

// clipText limits the text shown in a label; the copy button keeps the full result.
func clipText(text string, maxRunes int) string {
	r := []rune(text)
	if len(r) <= maxRunes {
		return text
	}
	return string(r[:maxRunes]) + "\n…"
}

func (l lang) durationMS(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	return l.decimalN(float64(d)/float64(time.Millisecond), 1) + " ms"
}

func (l lang) pingResult(s domain.PingStats) string {
	method := s.Method
	if method == "" {
		method = "—"
	}
	return l.t("diag.pingSummary", s.Sent, s.Received, l.decimal(s.LossPercent),
		l.durationMS(s.RTTMin), l.durationMS(s.RTTMean), l.durationMS(s.RTTMax),
		l.durationMS(s.Jitter), method)
}

func (l lang) traceResult(res domain.TraceResult) string {
	reached := l.t("diag.no")
	if res.Reached {
		reached = l.t("diag.yes")
	}
	lines := []string{l.t("diag.traceSummary", res.Target, len(res.Hops), reached)}
	for _, hop := range res.Hops {
		if hop.Timeout || (hop.Address == "" && hop.Host == "") {
			lines = append(lines, fmt.Sprintf("%d. %s", hop.TTL, l.t("diag.timeout")))
			continue
		}
		addr := hop.Address
		if hop.Host != "" && hop.Host != hop.Address {
			if addr != "" {
				addr = hop.Host + " (" + addr + ")"
			} else {
				addr = hop.Host
			}
		}
		line := fmt.Sprintf("%d. %s", hop.TTL, addr)
		if hop.RTT > 0 {
			line = joinNonEmpty(" · ", line, l.durationMS(hop.RTT))
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (l lang) dnsResult(res diagnostics.DNSResult) string {
	server := res.Server
	if server == "" {
		server = l.t("diag.system")
	}
	lines := []string{l.t("diag.dnsSummary", res.Host, server, l.durationMS(res.Duration))}
	for _, rec := range res.Records {
		lines = append(lines, fmt.Sprintf("%-5s %s", rec.Type, rec.Value))
	}
	return strings.Join(lines, "\n")
}

func (l lang) whoisResult(res diagnostics.WhoisResult) string {
	return l.t("diag.whoisSummary", res.Query, res.Server, strings.TrimSpace(res.Text))
}

func (l lang) portsResult(res diagnostics.PortScanResult) string {
	lines := []string{l.t("diag.portsSummary", res.Host, len(res.Ports), res.Open, l.durationMS(res.Duration))}
	if res.Open == 0 {
		return strings.Join(append(lines, l.t("diag.portsNone")), "\n")
	}
	for _, p := range res.Ports {
		if !p.Open {
			continue
		}
		line := fmt.Sprintf("%d/tcp  %s", p.Port, p.Service)
		if p.Banner != "" {
			line = joinNonEmpty(" · ", line, p.Banner)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func (l lang) speedResult(res diagnostics.SpeedResult) string {
	return l.t("diag.speedSummary",
		l.decimalN(res.DownloadMbps, 2), l.decimalN(res.UploadMbps, 2),
		l.durationMS(res.Latency), l.durationMS(res.Jitter),
		dashboard.FormatBytes(uint64(max(res.DownloadBytes, int64(0)))),
		dashboard.FormatBytes(uint64(max(res.UploadBytes, int64(0)))),
		l.durationMS(res.Duration))
}

func (l lang) tlsResult(res diagnostics.TLSResult) string {
	verified := l.t("diag.no")
	if res.Verified {
		verified = l.t("diag.yes")
	}
	lines := []string{l.t("diag.tlsSummary", res.Host, res.Address, res.Version, res.Cipher,
		verified, l.durationMS(res.Duration))}
	if res.VerifyError != "" {
		lines = append(lines, l.t("diag.tlsVerifyError", res.VerifyError))
	}
	for i, cert := range res.Certificates {
		lines = append(lines, "", l.t("diag.tlsCert", i+1, cert.Subject))
		if cert.Issuer != "" {
			lines = append(lines, l.t("diag.tlsIssuer", cert.Issuer))
		}
		lines = append(lines, l.t("diag.tlsValidity",
			l.dateTime(cert.NotBefore), l.dateTime(cert.NotAfter), cert.DaysLeft))
		if len(cert.DNSNames) > 0 {
			lines = append(lines, l.t("diag.tlsNames", strings.Join(cert.DNSNames, ", ")))
		}
		ca := l.t("diag.no")
		if cert.IsCA {
			ca = l.t("diag.yes")
		}
		lines = append(lines, l.t("diag.tlsDetails", cert.SignatureAlgorithm, ca))
	}
	return strings.Join(lines, "\n")
}

func (l lang) httpResult(res diagnostics.HTTPHeaderResult) string {
	tlsOn := l.t("diag.no")
	if res.TLS {
		tlsOn = l.t("diag.yes")
	}
	lines := []string{l.t("diag.httpSummary", res.Proto, strconv.Itoa(res.Status), res.StatusText,
		l.durationMS(res.Duration), res.FinalURL, tlsOn)}
	for _, redirect := range res.Redirects {
		lines = append(lines, l.t("diag.httpRedirect", redirect))
	}
	lines = append(lines, "")
	keys := make([]string, 0, len(res.Headers))
	for key := range res.Headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		for _, value := range res.Headers[key] {
			lines = append(lines, key+": "+value)
		}
	}
	return strings.Join(lines, "\n")
}

func (l lang) geoResult(info geo.GeoInfo, full bool) string {
	g := info.Redact(full)
	lines := []string{g.IP}
	add := func(key, value string) {
		if value != "" {
			lines = append(lines, l.t(key, value))
		}
	}
	add("diag.geoType", g.Type)
	add("diag.geoCity", g.City)
	add("diag.geoRegion", g.Region)
	add("diag.geoCountry", strings.TrimSpace(g.Country+" "+g.CountryCode))
	asn := g.ASN
	if asn == "" && g.Connection.ASN != 0 {
		asn = "AS" + strconv.Itoa(g.Connection.ASN)
	}
	add("diag.geoASN", asn)
	org := g.Org
	if org == "" {
		org = g.Connection.Org
	}
	add("diag.geoOrg", org)
	isp := g.ISP
	if isp == "" {
		isp = g.Connection.ISP
	}
	add("diag.geoISP", isp)
	tz := g.Timezone.ID
	if tz == "" {
		tz = g.Timezone.UTCOffset
	}
	add("diag.geoTimezone", tz)
	if full && (g.Latitude != 0 || g.Longitude != 0) {
		lines = append(lines, l.t("diag.geoCoords", l.decimalN(g.Latitude, 4), l.decimalN(g.Longitude, 4)))
	}
	if !full {
		lines = append(lines, "", l.t("diag.geoHidden"))
	}
	return strings.Join(lines, "\n")
}
