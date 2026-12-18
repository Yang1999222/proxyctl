package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// NodeID derives a stable id from type|server|port|identity fields.
// Identity prefers uuid, then password, then username+password.
func NodeID(typ, server string, port int, config map[string]any) string {
	identity := identityMaterial(config)
	raw := strings.ToLower(typ) + "|" + strings.ToLower(strings.TrimSpace(server)) + "|" + strconv.Itoa(port) + "|" + identity
	sum := sha256.Sum256([]byte(raw))
	return "n_" + hex.EncodeToString(sum[:6])
}

func identityMaterial(config map[string]any) string {
	if config == nil {
		return ""
	}
	for _, key := range []string{"uuid", "password", "private-key", "token"} {
		if v, ok := config[key]; ok {
			return fmt.Sprint(v)
		}
	}
	user, _ := config["username"].(string)
	pass, _ := config["password"].(string)
	return user + ":" + pass
}

// SourceID derives a short source id from name.
func SourceID(name string) string {
	sum := sha256.Sum256([]byte("source\x00" + name))
	return "s_" + hex.EncodeToString(sum[:6])
}
