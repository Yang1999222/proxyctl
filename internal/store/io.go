package store

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/Yang1999222/proxyctl/internal/fssec"
)

// NewEmpty returns a store ready for first use (after init).
func NewEmpty() Store {
	return Store{
		Version:   Version,
		Revision:  0,
		Port:      DefaultPort,
		AutoPort:  false,
		Auth:      NewAuth(),
		RouteHops: []RouteHop{},
		Sources:   []Source{},
	}
}

// NewAuth returns a random local credential pair.
func NewAuth() Auth {
	userRand := make([]byte, 3)
	passRand := make([]byte, 32)
	_, _ = rand.Read(userRand)
	_, _ = rand.Read(passRand)
	return Auth{
		Username: "pc_" + base64.RawURLEncoding.EncodeToString(userRand),
		Password: base64.RawURLEncoding.EncodeToString(passRand),
	}
}

// Load reads sources.json. A missing file is an error; call init first.
func Load(path string) (Store, error) {
	f, err := openRetry(path)
	if err != nil {
		return Store{}, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxStoreBytes+1))
	if err != nil {
		return Store{}, err
	}
	if len(b) > MaxStoreBytes {
		return Store{}, errors.New("sources.json 超过 32 MiB")
	}
	var s Store
	if err := json.Unmarshal(b, &s); err != nil {
		return Store{}, fmt.Errorf("代理配置无效：%w", err)
	}
	if err := s.migrateLoadedProfiles(); err != nil {
		return Store{}, err
	}
	if err := s.migrateLoadedAIAccounts(); err != nil {
		return Store{}, err
	}
	if err := s.validate(); err != nil {
		return Store{}, err
	}
	return s, nil
}

// migrateLoadedProfiles fills P8 ExitPolicy defaults for profiles saved before
// AnchorMode / monitor fields existed. Invalid legacy values fail closed.
func (s *Store) migrateLoadedProfiles() error {
	for i := range s.Profiles {
		p := &s.Profiles[i]
		if err := NormalizeExitPolicy(&p.ExitPolicy); err != nil {
			id := p.ID
			if id == "" {
				id = fmt.Sprintf("#%d", i+1)
			}
			return fmt.Errorf("环境 %s 的 exit_policy 无法迁移：%w", id, err)
		}
		if p.Fingerprint.Lang != "" || p.Fingerprint.Timezone != "" || p.Fingerprint.UserAgent != "" ||
			p.Fingerprint.WindowWidth != 0 || p.Fingerprint.WindowHeight != 0 {
			if err := NormalizeFingerprint(&p.Fingerprint); err != nil {
				id := p.ID
				if id == "" {
					id = fmt.Sprintf("#%d", i+1)
				}
				return fmt.Errorf("环境 %s 的 fingerprint 无法迁移：%w", id, err)
			}
		}
	}
	return nil
}

// LoadOrEmpty loads or returns empty if missing (used before init checks).
func LoadOrEmpty(path string) (Store, bool, error) {
	s, err := Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewEmpty(), false, nil
	}
	if err != nil {
		return Store{}, false, err
	}
	return s, true, nil
}

func (s Store) validate() error {
	if s.Version != Version {
		return fmt.Errorf("不支持的 store version=%d", s.Version)
	}
	if s.Port < 1024 || s.Port > 65535 {
		return errors.New("port 必须在 1024–65535")
	}
	if s.Auth.Username == "" || s.Auth.Password == "" {
		return errors.New("auth 无效")
	}
	if s.Revision < 0 {
		return errors.New("revision 无效")
	}
	return nil
}

// Save writes the store atomically with 0600 permissions under flock.
// expectedRevision must match the on-disk revision (0 when creating).
func (s Store) Save(storePath, lockPath string, expectedRevision int) error {
	if err := s.validate(); err != nil {
		return err
	}
	cleanStore := filepath.Clean(storePath)
	proxyDir := filepath.Dir(cleanStore)
	if filepath.Base(proxyDir) == "proxy" {
		if err := fssec.RejectReparsePoint(filepath.Dir(proxyDir)); err != nil {
			return err
		}
	}
	if err := fssec.EnsurePrivateDir(proxyDir); err != nil {
		return err
	}

	lock, err := AcquireLock(lockPath)
	if err != nil {
		return err
	}
	defer lock.Release()

	_, exists, err := LoadOrEmpty(storePath)
	if err != nil {
		return err
	}
	diskRev := 0
	if exists {
		cur, err := Load(storePath)
		if err != nil {
			return err
		}
		diskRev = cur.Revision
	}
	if diskRev != expectedRevision {
		return fmt.Errorf("配置已被其他进程修改（disk revision=%d, expected=%d），请重新加载后再试", diskRev, expectedRevision)
	}

	s.Revision = expectedRevision + 1
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if len(b) > MaxStoreBytes {
		return errors.New("代理来源配置总大小超过 32 MiB")
	}
	return atomicWrite(storePath, b, 0o600)
}

func atomicWrite(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := fssec.CreatePrivateTemp(dir, ".proxyctl-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if mode != 0o600 {
		if err := tmp.Chmod(mode); err != nil {
			tmp.Close()
			return err
		}
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := renameRetry(tmpName, path); err != nil {
		return err
	}
	// Best-effort directory fsync for durability after rename.
	if df, err := os.Open(dir); err == nil {
		_ = df.Sync()
		_ = df.Close()
	}
	return nil
}

// WriteBytes writes runtime YAML (or other credential-bearing files) safely.
func WriteBytes(path string, data []byte) error {
	if err := fssec.EnsurePrivateDir(filepath.Dir(path)); err != nil {
		return err
	}
	return atomicWrite(path, data, 0o600)
}
