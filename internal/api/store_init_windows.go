//go:build windows

package api

import (
	"fmt"
	"os"
)

func bootstrapStoreOnWindowsDesktop() {
	if err := VerifyAndMigrateStartup(); err != nil {
		fmt.Fprintf(os.Stderr, "error: startup security verification failed: %v\n", err)
		return
	}
	if err := EnsureStoreOnDesktopLaunch(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
	}
}