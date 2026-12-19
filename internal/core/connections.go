package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// ConnectionMetadata is a subset of mihomo connection metadata.
type ConnectionMetadata struct {
	Network         string `json:"network,omitempty"`
	Type            string `json:"type,omitempty"`
	SourceIP        string `json:"sourceIP,omitempty"`
	DestinationIP   string `json:"destinationIP,omitempty"`
	SourcePort      string `json:"sourcePort,omitempty"`
	DestinationPort string `json:"destinationPort,omitempty"`
	Host            string `json:"host,omitempty"`
	ProcessPath     string `json:"processPath,omitempty"`
}

// Connection is one active tunnel from mihomo /connections.
type Connection struct {
	ID          string             `json:"id"`
	Metadata    ConnectionMetadata `json:"metadata"`
	Upload      int64              `json:"upload"`
	Download    int64              `json:"download"`
	Start       time.Time          `json:"start"`
	Chains      []string           `json:"chains,omitempty"`
	Rule        string             `json:"rule,omitempty"`
	RulePayload string             `json:"rulePayload,omitempty"`
}

// ConnectionsSnapshot is the GET /connections JSON body.
type ConnectionsSnapshot struct {
	DownloadTotal int64        `json:"downloadTotal"`
	UploadTotal   int64        `json:"uploadTotal"`
	Memory        uint64       `json:"memory"`
	Connections   []Connection `json:"connections"`
}

// FetchConnections returns the current connection snapshot.
func FetchConnections(ctx context.Context, c Controller) (*ConnectionsSnapshot, error) {
	res, err := API(ctx, c, http.MethodGet, "/connections", nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("connections: HTTP %d %s", res.StatusCode, strings.TrimSpace(string(body)))
	}
	redacted, err := redactConnectionsJSON(body)
	if err != nil {
		return nil, err
	}
	var snap ConnectionsSnapshot
	if err := json.Unmarshal(redacted, &snap); err != nil {
		return nil, err
	}
	sanitizeConnectionsSnapshot(&snap)
	if snap.Connections == nil {
		snap.Connections = []Connection{}
	}
	return &snap, nil
}

// redactConnectionsJSON strips proxy authentication fields that mihomo may include
// on /connections (inboundUser, username, password, user) and removes full
// addresses and process paths before the snapshot is returned to API clients.
func redactConnectionsJSON(body []byte) ([]byte, error) {
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	stripConnectionSecrets(raw)
	sanitizeConnectionsJSON(raw)
	return json.Marshal(raw)
}

func stripConnectionSecrets(v any) {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if connectionSecretKey(k) {
				delete(t, k)
				continue
			}
			stripConnectionSecrets(child)
		}
	case []any:
		for _, child := range t {
			stripConnectionSecrets(child)
		}
	}
}

func sanitizeConnectionsJSON(v any) {
	root, ok := v.(map[string]any)
	if !ok {
		return
	}
	conns, ok := root["connections"].([]any)
	if !ok {
		return
	}
	for _, item := range conns {
		conn, ok := item.(map[string]any)
		if !ok {
			continue
		}
		meta, _ := conn["metadata"].(map[string]any)
		if meta == nil {
			continue
		}
		sanitizeConnectionMetadataMap(meta)
	}
}

func sanitizeConnectionMetadataMap(meta map[string]any) {
	host, _ := meta["host"].(string)
	dest, _ := stringField(meta, "destinationIP", "destinationIp", "destination_ip")
	if strings.TrimSpace(host) == "" {
		host = dest
	}
	if masked, ok := maskConnectionHost(host); ok {
		meta["host"] = masked
	} else if strings.TrimSpace(host) != "" {
		meta["host"] = host
	}
	for _, k := range []string{
		"sourceIP", "sourceIp", "source_ip",
		"destinationIP", "destinationIp", "destination_ip",
		"processPath", "process_path", "process",
	} {
		delete(meta, k)
	}
}

func stringField(m map[string]any, keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := m[k].(string); ok {
			return v, true
		}
	}
	return "", false
}

func sanitizeConnectionsSnapshot(snap *ConnectionsSnapshot) {
	if snap == nil {
		return
	}
	for i := range snap.Connections {
		sanitizeConnection(&snap.Connections[i])
	}
}

func sanitizeConnection(conn *Connection) {
	if conn == nil {
		return
	}
	meta := &conn.Metadata
	host := strings.TrimSpace(meta.Host)
	if host == "" {
		host = strings.TrimSpace(meta.DestinationIP)
	}
	if masked, ok := maskConnectionHost(host); ok {
		meta.Host = masked
	} else {
		meta.Host = host
	}
	meta.SourceIP = ""
	meta.DestinationIP = ""
	meta.ProcessPath = ""
}

// maskConnectionHost redacts a host value when it is a full IP. Hostnames stay unchanged.
func maskConnectionHost(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	trimmed := strings.Trim(raw, "[]")
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		return raw, false
	}
	return maskConnAddr(addr), true
}

func maskConnAddr(addr netip.Addr) string {
	if addr.Is4In6() {
		addr = addr.Unmap()
	}
	addr = addr.WithZone("")
	bits := 48
	if addr.Is4() {
		bits = 24
	}
	p, err := addr.Prefix(bits)
	if err != nil {
		return "[redacted-ip]"
	}
	return p.String()
}

func connectionSecretKey(k string) bool {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "username", "password", "passwd", "user", "inbounduser", "inbound_user", "auth":
		return true
	default:
		return strings.Contains(strings.ToLower(k), "password")
	}
}

// CloseConnection DELETEs one mihomo connection by id.
func CloseConnection(ctx context.Context, c Controller, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("empty connection id")
	}
	path := "/connections/" + id
	res, err := API(ctx, c, http.MethodDelete, path, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusNoContent {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		return fmt.Errorf("close connection: HTTP %d %s", res.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// CloseAllConnections closes every active mihomo connection. Returns how many succeeded.
func CloseAllConnections(ctx context.Context, c Controller) (int, error) {
	snap, err := FetchConnections(ctx, c)
	if err != nil {
		return 0, err
	}
	var firstErr error
	closed := 0
	for _, conn := range snap.Connections {
		if err := CloseConnection(ctx, c, conn.ID); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		closed++
	}
	if closed == 0 && firstErr != nil {
		return 0, firstErr
	}
	return closed, firstErr
}

// ConnectionMatchesChainPrefix reports whether any chain entry equals prefix or
// starts with prefix (e.g. PROF_<id> matches PROF_<id>_R0).
func ConnectionMatchesChainPrefix(conn Connection, prefix string) bool {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return false
	}
	for _, ch := range conn.Chains {
		ch = strings.TrimSpace(ch)
		if ch == "" {
			continue
		}
		if ch == prefix || strings.HasPrefix(ch, prefix) {
			return true
		}
	}
	return false
}

// CloseConnectionsByChainPrefix DELETEs mihomo connections whose chains match
// the profile group prefix (typically "PROF_"+profileID). Other profiles' tunnels
// are left untouched.
func CloseConnectionsByChainPrefix(ctx context.Context, c Controller, prefix string) (int, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return 0, fmt.Errorf("empty chain prefix")
	}
	snap, err := FetchConnections(ctx, c)
	if err != nil {
		return 0, err
	}
	var firstErr error
	closed := 0
	matched := 0
	for _, conn := range snap.Connections {
		if !ConnectionMatchesChainPrefix(conn, prefix) {
			continue
		}
		matched++
		if err := CloseConnection(ctx, c, conn.ID); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		closed++
	}
	if matched > 0 && closed == 0 && firstErr != nil {
		return 0, firstErr
	}
	return closed, firstErr
}
