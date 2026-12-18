package core

import "context"

// FlushConnectionsAfterReload closes active tunnels when store preference is enabled.
func FlushConnectionsAfterReload(ctx context.Context, ctrl Controller, enabled bool) (int, error) {
	if !enabled {
		return 0, nil
	}
	return CloseAllConnections(ctx, ctrl)
}