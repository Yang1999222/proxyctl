package wintray

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const loginKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const loginName = "ProxyctlDesktop"

func loginCommand(exe string) string { return `"` + exe + `"` }

// Refuse to replace or delete an unrelated entry, including another installation.
func loginState(value, exe string) (bool, error) {
	if value == "" {
		return false, nil
	}
	if !strings.EqualFold(value, loginCommand(exe)) {
		return false, errors.New("登录启动项已被其他程序或安装路径占用")
	}
	return true, nil
}

// Only the explicit tray menu action passes a non-nil value. Reads never
// create a key. No arguments or inherited command line are persisted.
func login(on *bool) (bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	var key registry.Key
	if on == nil {
		key, err = registry.OpenKey(registry.CURRENT_USER, loginKey, registry.QUERY_VALUE)
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
	} else {
		key, _, err = registry.CreateKey(registry.CURRENT_USER, loginKey, registry.QUERY_VALUE|registry.SET_VALUE)
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	value, _, err := key.GetStringValue(loginName)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, err
	}
	active, err := loginState(value, exe)
	if err != nil || on == nil || active == *on {
		return active, err
	}
	if *on {
		err = key.SetStringValue(loginName, loginCommand(exe))
	} else {
		err = key.DeleteValue(loginName)
	}
	return *on, err
}
