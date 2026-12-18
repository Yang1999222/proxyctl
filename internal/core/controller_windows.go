//go:build windows

package core

import (
	"context"
	"net"

	"github.com/Microsoft/go-winio"
)

type windowsPipeController struct {
	name string
}

func (c windowsPipeController) Dial(ctx context.Context) (net.Conn, error) {
	name := c.name
	if name == "" {
		name = `\\.\pipe\proxyctl-mihomo`
	}
	return winio.DialPipeContext(ctx, name)
}

func (c windowsPipeController) BaseURL() string { return "http://proxyctl.local" }