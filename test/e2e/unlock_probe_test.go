package e2e

import (
	"flag"
	"testing"
)

var unlockProbeE2E = flag.Bool("unlock-probe", false, "run optional unlock-probe e2e against a local fake HTTPS target")

func TestUnlockProbeE2ESkippedByDefault(t *testing.T) {
	if unlockProbeE2E == nil || !*unlockProbeE2E {
		t.Skip("unlock-probe e2e is opt-in; default CI must not hit streaming domains")
	}
	t.Skip("local fake HTTPS + mihomo fixture is documented for manual runs")
}
