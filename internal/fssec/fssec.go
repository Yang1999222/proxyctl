// Package fssec enforces private filesystem permissions (Protected DACL on Windows,
// 0700/0600 on Unix) for credential-bearing directories and files.
package fssec

import "errors"

// ACEInfo describes one ACE in a file or directory DACL.
type ACEInfo struct {
	Type      uint8
	Flags     uint8
	Mask      uint32
	SID       string
	Inherited bool
}

// ACLReport summarizes the DACL or mode state of a filesystem object.
type ACLReport struct {
	Path          string
	Protected     bool
	InheritedACEs int
	Principals    []string
	ACEs          []ACEInfo
}

// ErrUnprotectedACL indicates that a path's permissions or DACL do not meet private-access requirements.
var ErrUnprotectedACL = errors.New("unprotected ACL")

// ErrReparsePoint indicates a managed path is a symlink, NTFS junction, or other reparse point.
var ErrReparsePoint = errors.New("reparse point or symlink refused")
