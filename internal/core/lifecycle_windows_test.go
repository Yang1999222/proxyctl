package core

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

// Start invokes the test executable with Mihomo arguments, before flag parsing.
func init() {
	pipe := os.Getenv("PROXYCTL_TEST_CHILD_PIPE")
	if pipe == "" || len(os.Args) != 5 || os.Args[1] != "-d" || os.Args[3] != "-f" {
		return
	}
	l, err := winio.ListenPipe(pipe, nil)
	if err != nil {
		panic(err)
	}
	panic(http.Serve(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "{}")
	})))
}

func TestWindowsLifecycle(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := Paths{
		Binary:     exe,
		HomeDir:    dir,
		Config:     filepath.Join(dir, "config.yaml"),
		PidFile:    filepath.Join(dir, "core.pid"),
		LogFile:    filepath.Join(dir, "core.log"),
		Controller: fmt.Sprintf(`\\.\pipe\proxyctl-test-%d-%d`, os.Getpid(), time.Now().UnixNano()),
	}
	if err := os.WriteFile(p.Config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROXYCTL_TEST_CHILD_PIPE", p.Controller)
	if err := Start(p); err != nil {
		log, _ := os.ReadFile(p.LogFile)
		t.Fatalf("%v: %s", err, log)
	}
	rec, err := ReadPID(p.PidFile)
	if err != nil || rec.Created == 0 || !recordAlive(rec) {
		t.Fatalf("invalid child record: %+v %v", rec, err)
	}
	child, err := os.FindProcess(rec.PID)
	if err != nil {
		t.Fatal(err)
	}
	defer child.Release()
	defer child.Kill()
	if Start(p) == nil {
		t.Fatal("duplicate launch accepted")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if Alive(ctx, childController(p.Controller, os.Getpid())) {
		t.Fatal("accepted foreign pipe")
	}
	stop := func() error { return Stop(p.PidFile, p.Controller, dir, exe) }
	for _, stamp := range []uint64{0, rec.Created + 1} {
		bad := rec
		bad.Created = stamp
		if err := WritePID(p.PidFile, bad); err != nil {
			t.Fatal(err)
		}
		if stop() == nil || !recordAlive(rec) {
			t.Fatal("unsafe stop")
		}
		if stamp != 0 && (recordAlive(bad) || checkStart(p.PidFile) != nil || !recordAlive(rec)) {
			t.Fatal("stale PID cleanup failed")
		}
	}
	if err := WritePID(p.PidFile, rec); err != nil {
		t.Fatal(err)
	}
	if Stop(p.PidFile, p.Controller, t.TempDir(), exe) == nil ||
		Stop(p.PidFile, p.Controller, dir, p.Config) == nil ||
		Stop(p.PidFile, p.Controller+"-missing", dir, exe) == nil || !recordAlive(rec) {
		t.Fatal("failed to protect live child")
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	assertGone(t, p.PidFile, rec)
	p.Controller += "-missing"
	done := make(chan PidRecord, 1)
	go func() {
		for i := 0; i < 120; i++ {
			if r, err := ReadPID(p.PidFile); err == nil {
				done <- r
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		done <- PidRecord{}
	}()
	if Start(p) == nil {
		t.Fatal("expected startup timeout")
	}
	assertGone(t, p.PidFile, <-done)
}

func assertGone(t *testing.T, path string, rec PidRecord) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) || rec.PID == 0 || recordAlive(rec) {
		t.Fatalf("child cleanup failed: %+v %v", rec, err)
	}
}
