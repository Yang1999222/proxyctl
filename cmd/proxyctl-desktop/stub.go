//go:build !wails

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "proxyctl-desktop: 本二进制为占位构建。")
	fmt.Fprintln(os.Stderr, "请使用 go build -tags wails ./cmd/proxyctl-desktop，详见 docs/D1-WAILS.md")
	os.Exit(2)
}