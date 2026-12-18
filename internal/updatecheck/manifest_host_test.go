package updatecheck

import "testing"

func TestBlockedManifestHostVariants(t *testing.T) {
	cases := []struct {
		url      string
		blocked  bool
	}{
		{"https://127.0.0.1/m.json", true},
		{"https://127.1/m.json", true},
		{"https://2130706433/m.json", true},
		{"https://0x7f000001/m.json", true},
		{"https://[::1]/m.json", true},
		{"https://[::ffff:127.0.0.1]/m.json", true},
		{"https://localhost./m.json", true},
		{"https://LOCALHOST/m.json", true},
		{"https://localhost./m.json", true},
		{"https://user@127.0.0.1/m.json", true},
		{"https://allowed.example@127.0.0.1/m.json", true},
		{"https://EVIL.LOCAL/pkg", true},
		{"https://evil.local./pkg", true},
		{"https://raw.githubusercontent.com/o/r/main/m.json", false},
		{"https://EVIL.com/pkg", false},
		{"https://evil.com./pkg", false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.url, func(t *testing.T) {
			got := BlockedManifestHost(tc.url)
			if got != tc.blocked {
				t.Fatalf("BlockedManifestHost(%q) = %v, want %v", tc.url, got, tc.blocked)
			}
		})
	}
}