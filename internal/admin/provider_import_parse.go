package admin

import (
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/braedonsaunders/ether/internal/config"
)

const (
	providerImportBytes = 1 << 20
	providerImportRows  = 64
)

var (
	errImportFormat = errors.New("invalid provider configuration")
	errImportSize   = errors.New("provider configuration exceeds the import limit")
)

type importProvider struct {
	debrid  *config.DebridProvider
	usenet  *config.UsenetProvider
	problem string
}

func (p importProvider) priority() int {
	if p.debrid != nil {
		return p.debrid.Priority
	}
	return p.usenet.Priority
}

func parseDecypharr(data []byte) ([]importProvider, error) {
	// Decypharr v2.7.2, internal/config/{config,debrid,usenet}.go.
	var raw struct {
		Debrids []struct {
			Provider string `json:"provider"`
			Name     string `json:"name"`
			APIKey   string `json:"api_key"`
		} `json:"debrids"`
		Usenet struct {
			Providers []struct {
				Host        string `json:"host"`
				Port        int    `json:"port"`
				Username    string `json:"username"`
				Password    string `json:"password"`
				Backbone    string `json:"backbone"`
				Connections int    `json:"max_connections"`
				SSL         bool   `json:"ssl"`
				Priority    int    `json:"priority"`
				Backup      bool   `json:"backup"`
			} `json:"providers"`
		} `json:"usenet"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, errImportFormat
	}
	if len(raw.Debrids)+len(raw.Usenet.Providers) > providerImportRows {
		return nil, errImportSize
	}
	var rows []importProvider
	for i, d := range raw.Debrids {
		kind := strings.ToLower(strings.TrimSpace(d.Provider))
		if kind == "" {
			// Decypharr resolves an omitted provider from name.
			kind = strings.ToLower(strings.TrimSpace(d.Name))
		}
		name := strings.TrimSpace(d.Name)
		if name == "" {
			name = kind
		}
		p := config.DebridProvider{Kind: kind, Name: name, APIKey: strings.TrimSpace(d.APIKey), Priority: i, Enabled: true}
		row := importProvider{debrid: &p}
		switch {
		case !slices.Contains(config.DebridKinds, kind):
			row.problem = "unsupported"
		case p.APIKey == "" || isRedacted(p.APIKey):
			row.problem = "key"
		}
		rows = append(rows, row)
	}
	for i, u := range raw.Usenet.Providers {
		if u.Port == 0 {
			u.Port = 119
		}
		if u.Connections == 0 {
			u.Connections = 20
		}
		if u.Priority == 0 {
			u.Priority = i + 1
		}
		p := config.UsenetProvider{
			Host: u.Host, Port: u.Port, TLS: u.SSL || u.Port == 563 || u.Port == 443,
			Username: u.Username, Password: u.Password, Backbone: strings.TrimSpace(u.Backbone),
			Connections: u.Connections, Priority: u.Priority, Backfill: u.Backup, Enabled: true,
		}
		rows = append(rows, usenetImportRow(p))
	}
	return rows, nil
}

// configOption is also the object shape returned by NZBGet's config RPC.
type configOption struct {
	Name  string
	Value string
}

func parseNZBGetFile(data string) []configOption {
	var options []configOption
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(strings.ToLower(line), "server") {
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok {
			options = append(options, configOption{strings.TrimSpace(key), strings.TrimSpace(value)})
		}
	}
	return options
}

func parseNZBGet(options []configOption, rpc bool) ([]importProvider, error) {
	servers := make(map[int]map[string]string)
	for _, option := range options {
		prefix, field, ok := strings.Cut(strings.ToLower(option.Name), ".")
		number, server := strings.CutPrefix(prefix, "server")
		if !ok || !server {
			continue
		}
		n, err := strconv.Atoi(number)
		if err != nil || n < 1 {
			continue
		}
		if servers[n] == nil {
			if len(servers) == providerImportRows {
				return nil, errImportSize
			}
			servers[n] = make(map[string]string)
		}
		servers[n][field] = option.Value
	}
	order := make([]int, 0, len(servers))
	for n := range servers {
		order = append(order, n)
	}
	slices.Sort(order)
	var rows []importProvider
	for _, n := range order {
		s := servers[n]
		// NZBGet can include empty server slots and unrelated ServerN options.
		if strings.TrimSpace(s["host"]) == "" {
			continue
		}
		port, portOK := importInt(s, "port", 119)
		connections, connectionsOK := importInt(s, "connections", 1)
		level, levelOK := importInt(s, "level", 0)
		tls, tlsOK := importBool(s, "encryption", false)
		active, activeOK := importBool(s, "active", true)
		p := config.UsenetProvider{
			Name: s["name"], Host: s["host"], Port: port, TLS: tls, Username: s["username"],
			Password: s["password"], Connections: connections, Enabled: active, Priority: level, Backfill: level > 0,
		}
		row := usenetImportRow(p)
		if !portOK || !connectionsOK || !levelOK || level < 0 || !tlsOK || !activeOK {
			row.problem = "settings"
		}
		if rpc && p.Password == "***" {
			row.problem = "masked"
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func parseSABnzbd(data string) ([]importProvider, error) {
	var rows []importProvider
	var server map[string]string
	var name string
	finish := func() {
		if server == nil {
			return
		}
		port, portOK := importInt(server, "port", 119)
		connections, connectionsOK := importInt(server, "connections", 1)
		priority, priorityOK := importInt(server, "priority", 0)
		tls, tlsOK := importBool(server, "ssl", false)
		enabled, enabledOK := importBool(server, "enable", true)
		optional, optionalOK := importBool(server, "optional", false)
		backup, backupOK := importBool(server, "backup", optional)
		password, passwordOK := sabPassword(server["password"])
		p := config.UsenetProvider{
			Name: server["displayname"], Host: server["host"], Port: port, TLS: tls,
			Username: server["username"], Password: password, Connections: connections,
			Priority: priority, Backfill: backup, Enabled: enabled,
		}
		if p.Name == "" {
			p.Name = name
		}
		row := usenetImportRow(p)
		if !portOK || !connectionsOK || !priorityOK || priority < 0 || !tlsOK || !enabledOK || !optionalOK || !backupOK || !passwordOK {
			row.problem = "settings"
		}
		rows = append(rows, row)
	}

	inServers := false
	var multiline string
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		if multiline != "" {
			if strings.Contains(line, multiline) {
				multiline = ""
			}
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if section, ok := strings.CutPrefix(line, "[["); ok {
			if !inServers {
				continue
			}
			finish()
			if len(rows) >= providerImportRows {
				return nil, errImportSize
			}
			title, _, ok := strings.Cut(section, "]]")
			if !ok || strings.HasPrefix(title, "[") {
				return nil, errImportFormat
			}
			name = sabValue(title)
			server = make(map[string]string)
			continue
		}
		if section, ok := strings.CutPrefix(line, "["); ok {
			finish()
			server = nil
			title, _, _ := strings.Cut(section, "]")
			inServers = strings.EqualFold(strings.TrimSpace(title), "servers")
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		// ConfigObj can also emit triple-quoted multiline values in other
		// sections. Ignore that content, even if it looks like a header.
		if len(value) >= 3 && (strings.HasPrefix(value, "\"\"\"") || strings.HasPrefix(value, "'''")) {
			if !strings.Contains(value[3:], value[:3]) {
				multiline = value[:3]
			}
			if server != nil && (key == "password" || key == "username") {
				// Embedded newlines cannot be represented in NNTP AUTHINFO.
				server[key] = "\n"
			}
			continue
		}
		if server != nil {
			server[key] = sabValue(value)
		}
	}
	finish()
	return rows, nil
}

func sabValue(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 1 && (value[0] == '"' || value[0] == '\'') {
		if end := strings.IndexByte(value[1:], value[0]); end >= 0 {
			return value[1 : end+1]
		}
	}
	value, _, _ = strings.Cut(value, "#")
	return strings.TrimSpace(value)
}

func sabPassword(value string) (string, bool) {
	encoded, ok := strings.CutPrefix(value, "!!!encoded!!!")
	if !ok {
		return value, true
	}
	if len(encoded)%2 != 0 {
		return "", false
	}
	var out strings.Builder
	for i := 0; i < len(encoded); i += 2 {
		n, err := strconv.ParseUint(strings.TrimSpace(encoded[i:i+2]), 16, 8)
		if err != nil {
			return "", false
		}
		// SABnzbd decodes each hex pair as a Unicode code point, not UTF-8.
		out.WriteRune(rune(n))
	}
	return out.String(), true
}

func importInt(options map[string]string, key string, fallback int) (int, bool) {
	v, ok := options[key]
	if !ok {
		return fallback, true
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	return n, err == nil
}

func importBool(options map[string]string, key string, fallback bool) (bool, bool) {
	v, ok := options[key]
	if !ok {
		return fallback, true
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	}
	return false, false
}

func usenetImportRow(p config.UsenetProvider) importProvider {
	// INI fields can be slices of the entire uploaded document. Keep only
	// these mapped values alive for the duration of a preview.
	p.Host = strings.Clone(strings.TrimSpace(p.Host))
	p.Name = strings.Clone(p.Name)
	p.Username = strings.Clone(p.Username)
	p.Password = strings.Clone(p.Password)
	p.Backbone = strings.Clone(p.Backbone)
	if p.Name == "" {
		p.Name = p.Host
	}
	row := importProvider{usenet: &p}
	switch {
	case p.Host == "" || strings.ContainsAny(p.Host, "/@?#") || strings.ContainsFunc(p.Host, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}):
		row.problem = "host"
	case strings.ContainsAny(p.Host, "[]:"):
		if ip, err := netip.ParseAddr(strings.Trim(p.Host, "[]")); err != nil || !ip.Is6() {
			row.problem = "host"
		} else {
			p.Host = ip.String()
		}
	}
	if row.problem == "" {
		switch {
		case p.Port < 1 || p.Port > 65535:
			row.problem = "port"
		case p.Connections < 0 || p.Connections > 500:
			row.problem = "connections"
		case strings.ContainsAny(p.Username, "\r\n\x00") || strings.ContainsAny(p.Password, "\r\n\x00") || (p.Username == "" && p.Password != ""):
			row.problem = "credentials"
		}
	}
	return row
}
