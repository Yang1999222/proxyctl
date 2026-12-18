package compiler

import (
	"path/filepath"
	"strings"
)

// IsPipeController reports whether path is a Windows named pipe endpoint.
func IsPipeController(path string) bool {
	p := strings.TrimSpace(path)
	return strings.HasPrefix(p, `\\.\pipe\`) || strings.HasPrefix(p, `\\?\pipe\`)
}

// ApplyExternalController sets Mihomo external-controller fields for unix or pipe.
func ApplyExternalController(doc map[string]any, controllerPath string) {
	doc["external-controller"] = ""
	if IsPipeController(controllerPath) {
		doc["external-controller-unix"] = ""
		doc["external-controller-pipe"] = controllerPath
		return
	}
	if controllerPath == "" {
		controllerPath = "mihomo.sock"
	}
	doc["external-controller-unix"] = filepath.Base(controllerPath)
	doc["external-controller-pipe"] = ""
}