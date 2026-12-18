package core

import (
	"context"
	"fmt"
	"os"

	"github.com/Yang1999222/proxyctl/internal/store"
)

// PersistAndReload writes config, reloads mihomo, and restores the previous file on reload failure.
func PersistAndReload(ctx context.Context, ctrl Controller, configPath, backupPath string, yamlBytes []byte) error {
	var old []byte
	if b, err := os.ReadFile(configPath); err == nil {
		old = append([]byte(nil), b...)
		if backupPath != "" {
			_ = store.WriteBytes(backupPath, old)
		}
	}
	if err := store.WriteBytes(configPath, yamlBytes); err != nil {
		return err
	}
	if err := ReloadYAML(ctx, ctrl, yamlBytes); err != nil {
		if len(old) > 0 {
			_ = store.WriteBytes(configPath, old)
		}
		return fmt.Errorf("%w（已尝试回写旧配置）", err)
	}
	return nil
}