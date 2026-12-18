package api

import (
	"fmt"
	"os"

	"github.com/Yang1999222/proxyctl/internal/compiler"
	"github.com/Yang1999222/proxyctl/internal/paths"
	"github.com/Yang1999222/proxyctl/internal/store"
)

type env struct {
	configRoot string
	stateRoot  string
	dataRoot   string
	storePath  string
	lockPath   string
	runtimeDir string
	configYAML string
	sock       string
	pid        string
	log        string
}

func openEnv() (env, error) {
	cfg, err := paths.ConfigRoot()
	if err != nil {
		return env{}, err
	}
	st, err := paths.StateRoot()
	if err != nil {
		return env{}, err
	}
	data, err := paths.DataRoot()
	if err != nil {
		return env{}, err
	}
	return env{
		configRoot: cfg,
		stateRoot:  st,
		dataRoot:   data,
		storePath:  paths.StorePath(cfg),
		lockPath:   paths.LockPath(cfg),
		runtimeDir: paths.RuntimeDir(st),
		configYAML: paths.ConfigYAML(st),
		sock:       paths.ControllerEndpoint(st),
		pid:        paths.PidPath(st),
		log:        paths.LogPath(st),
	}, nil
}

func (e env) loadStore() (store.Store, error) {
	s, err := store.Load(e.storePath)
	if err != nil {
		if os.IsNotExist(err) {
			return store.Store{}, fmt.Errorf("尚未初始化：请先运行 proxyctl init")
		}
		return store.Store{}, err
	}
	if err := store.HydrateCircuitBreaks(e.stateRoot, &s); err != nil {
		return store.Store{}, err
	}
	return s, nil
}

func (e env) compile(s store.Store) ([]byte, error) {
	if err := s.NormalizeRoute(); err != nil {
		return nil, err
	}
	return compiler.Compile(s, compiler.Options{Controller: e.sock})
}