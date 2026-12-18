package store

import (
	"fmt"
	"strconv"
	"strings"
)

// EndpointHostPort reads server and port from a node Mihomo config map.
func EndpointHostPort(n Node) (host string, port int, err error) {
	server, _ := n.Config["server"].(string)
	server = strings.TrimSpace(server)
	if server == "" {
		return "", 0, fmt.Errorf("节点缺少 server")
	}
	port = parsePort(n.Config["port"])
	if port <= 0 {
		return "", 0, fmt.Errorf("节点缺少有效 port")
	}
	return server, port, nil
}

func parsePort(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		p, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return 0
		}
		return p
	default:
		return 0
	}
}
