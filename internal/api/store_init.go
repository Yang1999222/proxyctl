package api

import (
	"fmt"
	"os"

	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

// initStoreIfMissing creates the default store when it does not exist yet.
// When the store already exists it returns (nil, false, nil).
func initStoreIfMissing(e env, autoPort bool) (*store.Store, bool, error) {
	if err := paths.EnsureDirs(e.configRoot, e.stateRoot); err != nil {
		return nil, false, err
	}
	if _, err := os.Stat(e.storePath); err == nil {
		return nil, false, nil
	} else if !os.IsNotExist(err) {
		return nil, false, err
	}
	st := store.NewEmpty()
	if autoPort {
		st.AutoPort = true
	}
	if err := st.AssignPortIfNeeded(); err != nil {
		return nil, false, err
	}
	if err := st.Save(e.storePath, e.lockPath, 0); err != nil {
		return nil, false, err
	}
	return &st, true, nil
}

// EnsureStoreOnDesktopLaunch provisions the default store on first Windows desktop
// start when no store exists. Idempotent; does not overwrite an existing store.
func EnsureStoreOnDesktopLaunch() error {
	e, err := openEnv()
	if err != nil {
		return err
	}
	_, created, err := initStoreIfMissing(e, true)
	if err != nil {
		return fmt.Errorf("first-run store init: %w", err)
	}
	if created {
		fmt.Fprintf(os.Stderr, "proxyctl: created local configuration at %s\n", e.storePath)
	}
	return nil
}