//go:build !windows

package winshortcut

import "testing"

func TestNonWindowsUnsupported(t *testing.T) {
	st, err := Inspect()
	if err != nil || st.Windows || st.Present {
		t.Fatalf("inspect: %+v %v", st, err)
	}
	if _, err := Ensure(); err != ErrUnsupported {
		t.Fatalf("ensure: %v", err)
	}
	if _, err := RemoveOwned(); err != ErrUnsupported {
		t.Fatalf("remove: %v", err)
	}
}
