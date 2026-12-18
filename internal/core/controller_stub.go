//go:build !windows

package core

import (
	"context"
	"errors"
	"net"
)

type windowsPipeController struct {
	name string
}

func (c windowsPipeController) Dial(context.Context) (net.Conn, error) {
	return nil, errors.New("named pipe controller is only available on Windows")
}

func (c windowsPipeController) BaseURL() string { return "http://proxyctl.local" }
