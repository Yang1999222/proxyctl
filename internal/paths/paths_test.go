package paths

import (
	"runtime"
	"strings"
	"testing"

	"github.com/Yang1999222/proxyctl/internal/compiler"
)

func TestDefaultControllerPipe(t *testing.T) {
	if !compiler.IsPipeController(DefaultControllerPipe) {
		t.Fatalf("default pipe invalid: %q", DefaultControllerPipe)
	}
}

func TestControllerEndpointLinux(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("linux-style test")
	}
	p := ControllerEndpoint("/tmp/state")
	if !strings.HasSuffix(p, "mihomo.sock") {
		t.Fatal(p)
	}
}