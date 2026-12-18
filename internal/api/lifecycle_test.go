package api

import "testing"

func TestStopCoreBestEffortWithoutInit(t *testing.T) {
	t.Setenv("PROXYCTL_HOME", t.TempDir())
	t.Setenv("PROXYCTL_STATE", t.TempDir())
	StopCoreBestEffort() // must not panic
}