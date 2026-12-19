//go:build !windows

package store

func isTransientSharingError(error) bool { return false }
