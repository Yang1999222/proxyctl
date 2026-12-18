//go:build windows

package fssec

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const dirInheritance = windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE

// AllowedPrincipals returns the exact SIDs allowed in a private Protected DACL:
// {CurrentUserSID, NT AUTHORITY\SYSTEM, BUILTIN\Administrators}, deduplicated.
func AllowedPrincipals() ([]*windows.SID, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("query process user SID: %w", err)
	}
	userSID, err := tu.User.Sid.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy user SID: %w", err)
	}
	systemSID, err := windows.CreateWellKnownSid(windows.WinLocalSystemSid)
	if err != nil {
		return nil, fmt.Errorf("create SYSTEM SID: %w", err)
	}
	adminSID, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		return nil, fmt.Errorf("create Administrators SID: %w", err)
	}

	out := []*windows.SID{userSID}
	for _, cand := range []*windows.SID{systemSID, adminSID} {
		dup := false
		for _, existing := range out {
			if existing.Equals(cand) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, cand)
		}
	}
	return out, nil
}

func buildPrivateACL(inheritance uint32) (*windows.ACL, []*windows.SID, error) {
	sids, err := AllowedPrincipals()
	if err != nil {
		return nil, nil, err
	}
	entries := make([]windows.EXPLICIT_ACCESS, 0, len(sids))
	for _, sid := range sids {
		entries = append(entries, windows.EXPLICIT_ACCESS{
			AccessPermissions: windows.GENERIC_ALL,
			AccessMode:        windows.GRANT_ACCESS,
			Inheritance:       inheritance,
			Trustee: windows.TRUSTEE{
				TrusteeForm:  windows.TRUSTEE_IS_SID,
				TrusteeType:  windows.TRUSTEE_IS_UNKNOWN,
				TrusteeValue: windows.TrusteeValueFromSID(sid),
			},
		})
	}
	acl, err := windows.ACLFromEntries(entries, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("build ACL: %w", err)
	}
	return acl, sids, nil
}

func setProtectedDACL(path string, inheritance uint32) error {
	acl, sids, err := buildPrivateACL(inheritance)
	if err != nil {
		return err
	}
	err = windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		acl,
		nil,
	)
	runtime.KeepAlive(acl)
	runtime.KeepAlive(sids)
	if err != nil {
		return fmt.Errorf("apply protected DACL to %s: %w", path, err)
	}
	return nil
}

// RejectReparsePoint returns ErrReparsePoint if path exists and is a symlink or NTFS reparse point.
func RejectReparsePoint(path string) error {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || clean == "." {
		return nil
	}
	info, err := os.Lstat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if isReparseOrSymlink(clean, info) {
		return fmt.Errorf("%w: %s", ErrReparsePoint, clean)
	}
	return nil
}

// EnsurePrivateDir creates dir (if missing) and applies a Protected DACL allowing
// only {CurrentUser, NT AUTHORITY\SYSTEM, BUILTIN\Administrators}.
func EnsurePrivateDir(dir string) error {
	clean := filepath.Clean(strings.TrimSpace(dir))
	if clean == "" || clean == "." {
		return errors.New("dir cannot be empty")
	}
	if err := RejectReparsePoint(clean); err != nil {
		return err
	}
	if err := os.MkdirAll(clean, 0o700); err != nil {
		return err
	}
	if err := RejectReparsePoint(clean); err != nil {
		return err
	}
	return setProtectedDACL(clean, dirInheritance)
}

// EnsurePrivateFile applies a Protected DACL (NO_INHERITANCE) to an existing file.
func EnsurePrivateFile(path string) error {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || clean == "." {
		return errors.New("path cannot be empty")
	}
	if err := RejectReparsePoint(clean); err != nil {
		return err
	}
	return setProtectedDACL(clean, windows.NO_INHERITANCE)
}

func buildPrivateFileSecurityAttributes() (*windows.SecurityAttributes, error) {
	acl, sids, err := buildPrivateACL(windows.NO_INHERITANCE)
	if err != nil {
		return nil, err
	}
	absSD, err := windows.NewSecurityDescriptor()
	if err != nil {
		return nil, fmt.Errorf("new security descriptor: %w", err)
	}
	if err := absSD.SetDACL(acl, true, false); err != nil {
		return nil, fmt.Errorf("set descriptor DACL: %w", err)
	}
	if err := absSD.SetControl(windows.SE_DACL_PROTECTED, windows.SE_DACL_PROTECTED); err != nil {
		return nil, fmt.Errorf("set descriptor control: %w", err)
	}
	relSD, err := absSD.ToSelfRelative()
	if err != nil {
		return nil, fmt.Errorf("make self-relative descriptor: %w", err)
	}
	runtime.KeepAlive(acl)
	runtime.KeepAlive(sids)
	sa := &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: relSD,
		InheritHandle:      0,
	}
	return sa, nil
}

// OpenPrivateFile opens or creates path. New files receive a Protected DACL (same as EnsurePrivateFile).
func OpenPrivateFile(path string, flag int) (*os.File, error) {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || clean == "." {
		return nil, errors.New("path cannot be empty")
	}
	if err := EnsurePrivateDir(filepath.Dir(clean)); err != nil {
		return nil, err
	}
	sa, err := buildPrivateFileSecurityAttributes()
	if err != nil {
		return nil, err
	}
	u16, err := windows.UTF16PtrFromString(clean)
	if err != nil {
		return nil, err
	}
	access := uint32(windows.GENERIC_READ)
	switch {
	case flag&os.O_RDWR != 0:
		access = windows.GENERIC_READ | windows.GENERIC_WRITE
	case flag&os.O_WRONLY != 0:
		access = windows.GENERIC_WRITE
	}
	disposition := uint32(windows.OPEN_EXISTING)
	if flag&(os.O_CREATE|os.O_TRUNC) != 0 {
		disposition = windows.OPEN_ALWAYS
	}
	if flag&os.O_TRUNC != 0 && flag&os.O_CREATE == 0 {
		disposition = windows.TRUNCATE_EXISTING
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE)
	h, err := windows.CreateFile(
		u16,
		access,
		share,
		sa,
		disposition,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	runtime.KeepAlive(sa)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: clean, Err: err}
	}
	return os.NewFile(uintptr(h), clean), nil
}

// CreatePrivateTemp ensures dir is protected, then atomically creates a new temp file
// with a Protected DACL via CreateFile(CREATE_NEW) before any bytes are written.
func CreatePrivateTemp(dir, pattern string) (*os.File, error) {
	if strings.ContainsAny(pattern, `/\`) {
		return nil, &os.PathError{Op: "createtemp", Path: pattern, Err: os.ErrInvalid}
	}
	if err := EnsurePrivateDir(dir); err != nil {
		return nil, err
	}
	cleanDir := filepath.Clean(dir)

	sa, err := buildPrivateFileSecurityAttributes()
	if err != nil {
		return nil, err
	}

	prefix, suffix := splitTempPattern(pattern)
	for attempt := 0; attempt < 10000; attempt++ {
		rnd, err := randomHex(8)
		if err != nil {
			return nil, err
		}
		candidate := filepath.Join(cleanDir, prefix+rnd+suffix)
		u16, err := windows.UTF16PtrFromString(candidate)
		if err != nil {
			return nil, err
		}
		h, err := windows.CreateFile(
			u16,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			windows.FILE_SHARE_READ,
			sa,
			windows.CREATE_NEW,
			windows.FILE_ATTRIBUTE_NORMAL,
			0,
		)
		runtime.KeepAlive(sa)
		if err == nil {
			return os.NewFile(uintptr(h), candidate), nil
		}
		if errors.Is(err, windows.ERROR_FILE_EXISTS) || errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			continue
		}
		return nil, &os.PathError{Op: "create", Path: candidate, Err: err}
	}
	return nil, &os.PathError{Op: "createtemp", Path: filepath.Join(cleanDir, pattern), Err: os.ErrExist}
}

func splitTempPattern(pattern string) (prefix, suffix string) {
	if idx := strings.LastIndexByte(pattern, '*'); idx >= 0 {
		return pattern[:idx], pattern[idx+1:]
	}
	return pattern, ""
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// InspectPrivateACL reads back the DACL of path via GetNamedSecurityInfo.
func InspectPrivateACL(path string) (ACLReport, error) {
	clean := filepath.Clean(path)
	report := ACLReport{Path: clean}

	sd, err := windows.GetNamedSecurityInfo(clean, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return report, fmt.Errorf("get security info for %s: %w", clean, err)
	}
	ctrl, _, err := sd.Control()
	if err != nil {
		return report, fmt.Errorf("read security descriptor control for %s: %w", clean, err)
	}
	report.Protected = (ctrl & windows.SE_DACL_PROTECTED) != 0

	dacl, _, err := sd.DACL()
	if err != nil {
		if errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) {
			return report, nil
		}
		return report, fmt.Errorf("read DACL for %s: %w", clean, err)
	}
	if dacl == nil {
		return report, nil
	}

	seenPrincipals := make(map[string]bool)
	for i := uint32(0); i < uint32(dacl.AceCount); i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return report, fmt.Errorf("get ACE[%d] for %s: %w", i, clean, err)
		}
		inherited := (ace.Header.AceFlags & windows.INHERITED_ACE) != 0
		if inherited {
			report.InheritedACEs++
		}
		var sidStr string
		if ace.Header.AceType == windows.ACCESS_ALLOWED_ACE_TYPE || ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if sid.IsValid() {
				sidStr = sid.String()
			}
		}
		report.ACEs = append(report.ACEs, ACEInfo{
			Type:      ace.Header.AceType,
			Flags:     ace.Header.AceFlags,
			Mask:      uint32(ace.Mask),
			SID:       sidStr,
			Inherited: inherited,
		})
		if sidStr != "" && !seenPrincipals[sidStr] {
			seenPrincipals[sidStr] = true
			report.Principals = append(report.Principals, sidStr)
		}
	}
	return report, nil
}

// VerifyPrivateACL verifies that path is not a reparse point, has SE_DACL_PROTECTED,
// zero INHERITED_ACEs, only ACCESS_ALLOWED_ACE_TYPE entries, and the exact principal set
// {CurrentUserSID, NT AUTHORITY\SYSTEM, BUILTIN\Administrators}.
func VerifyPrivateACL(path string) error {
	if err := RejectReparsePoint(path); err != nil {
		return err
	}
	report, err := InspectPrivateACL(path)
	if err != nil {
		return err
	}
	if !report.Protected {
		return fmt.Errorf("%w: %s missing SE_DACL_PROTECTED", ErrUnprotectedACL, report.Path)
	}
	if report.InheritedACEs > 0 {
		return fmt.Errorf("%w: %s has %d inherited ACE(s)", ErrUnprotectedACL, report.Path, report.InheritedACEs)
	}
	if len(report.ACEs) == 0 {
		return fmt.Errorf("%w: %s has empty or nil DACL", ErrUnprotectedACL, report.Path)
	}

	expectedSIDs, err := AllowedPrincipals()
	if err != nil {
		return err
	}
	expected := make(map[string]bool, len(expectedSIDs))
	for _, s := range expectedSIDs {
		expected[s.String()] = true
	}

	seen := make(map[string]bool, len(expected))
	for _, ace := range report.ACEs {
		if ace.Type != windows.ACCESS_ALLOWED_ACE_TYPE {
			return fmt.Errorf("%w: %s has non-allow ACE type %d", ErrUnprotectedACL, report.Path, ace.Type)
		}
		if ace.Inherited {
			return fmt.Errorf("%w: %s has inherited ACE for %s", ErrUnprotectedACL, report.Path, ace.SID)
		}
		if ace.SID == "" || !expected[ace.SID] {
			return fmt.Errorf("%w: %s grants access to unexpected SID %q", ErrUnprotectedACL, report.Path, ace.SID)
		}
		seen[ace.SID] = true
	}
	for sidStr := range expected {
		if !seen[sidStr] {
			return fmt.Errorf("%w: %s missing required principal SID %s", ErrUnprotectedACL, report.Path, sidStr)
		}
	}
	return nil
}

// VerifyBrowserChildACL validates an object beneath a protected browser root directory.
// It rejects reparse points and unexpected external principals (such as Everyone or Users),
// while permitting inherited ACEs from the protected root and Chromium/Edge capability
// SIDs (S-1-15-3-*) added to cookie/network paths. Broader AppContainer package SIDs
// (e.g. S-1-15-2-1 ALL APPLICATION PACKAGES) are rejected.
func VerifyBrowserChildACL(path string) error {
	if err := RejectReparsePoint(path); err != nil {
		return err
	}
	report, err := InspectPrivateACL(path)
	if err != nil {
		return err
	}
	if len(report.ACEs) == 0 {
		return fmt.Errorf("%w: %s has empty or nil DACL", ErrUnprotectedACL, report.Path)
	}

	expectedSIDs, err := AllowedPrincipals()
	if err != nil {
		return err
	}
	expected := make(map[string]bool, len(expectedSIDs))
	for _, s := range expectedSIDs {
		expected[s.String()] = true
	}

	for _, ace := range report.ACEs {
		if ace.Type != windows.ACCESS_ALLOWED_ACE_TYPE {
			return fmt.Errorf("%w: %s has non-allow ACE type %d", ErrUnprotectedACL, report.Path, ace.Type)
		}
		if ace.SID == "" {
			return fmt.Errorf("%w: %s has ACE with empty SID", ErrUnprotectedACL, report.Path)
		}
		if expected[ace.SID] || strings.HasPrefix(ace.SID, "S-1-15-3-") {
			continue
		}
		if strings.HasPrefix(ace.SID, "S-1-15-") {
			return fmt.Errorf("%w: %s grants access to disallowed AppContainer SID %q (only S-1-15-3-* capability SIDs permitted)", ErrUnprotectedACL, report.Path, ace.SID)
		}
		return fmt.Errorf("%w: %s grants access to unexpected SID %q", ErrUnprotectedACL, report.Path, ace.SID)
	}
	return nil
}

func isReparseOrSymlink(path string, info fs.FileInfo) bool {
	if info != nil && info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	u16, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := windows.GetFileAttributes(u16)
	if err != nil {
		return false
	}
	return attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

// MigrateDirIfNeeded inspects root first; if root already passes VerifyPrivateACL,
// it avoids walking the subtree. Otherwise it runs MigrateTree(root) and re-verifies root.
func MigrateDirIfNeeded(root string) (bool, error) {
	if strings.TrimSpace(root) == "" {
		return false, nil
	}
	clean := filepath.Clean(root)
	if _, err := os.Lstat(clean); err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	if err := RejectReparsePoint(clean); err != nil {
		return false, err
	}
	if err := VerifyPrivateACL(clean); err == nil {
		return false, nil
	}
	if err := MigrateTree(clean); err != nil {
		return false, err
	}
	if err := VerifyPrivateACL(clean); err != nil {
		return false, err
	}
	return true, nil
}

// MigrateTree walks root (if it exists), refusing if root itself is a symlink/reparse point
// while skipping interior symlinks/reparse points, tightening any non-compliant directory or regular file.
func MigrateTree(root string) error {
	if strings.TrimSpace(root) == "" {
		return nil
	}
	clean := filepath.Clean(root)
	info, err := os.Lstat(clean)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if isReparseOrSymlink(clean, info) {
		return fmt.Errorf("%w: %s", ErrReparsePoint, clean)
	}
	return filepath.WalkDir(clean, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		entryInfo, infoErr := d.Info()
		if infoErr != nil {
			if os.IsNotExist(infoErr) {
				return nil
			}
			return infoErr
		}
		if p != clean && isReparseOrSymlink(p, entryInfo) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if err := VerifyPrivateACL(p); err != nil {
				return setProtectedDACL(p, dirInheritance)
			}
			return nil
		}
		if entryInfo.Mode().IsRegular() {
			if err := VerifyPrivateACL(p); err != nil {
				return EnsurePrivateFile(p)
			}
		}
		return nil
	})
}
