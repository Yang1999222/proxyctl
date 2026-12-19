//go:build !windows

package winshortcut

func userProgramsDir() (string, error) { return "", ErrUnsupported }

func expandLongPath(p string) string { return p }

func Inspect() (Status, error) {
	return Status{Windows: false}, nil
}

func Ensure() (Status, error) {
	return Status{Windows: false}, ErrUnsupported
}

func RemoveOwned() (Status, error) {
	return Status{Windows: false}, ErrUnsupported
}
