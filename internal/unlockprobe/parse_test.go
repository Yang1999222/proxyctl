package unlockprobe

import "testing"

func TestParseNetflixUnlockedFixture(t *testing.T) {
	body := []byte(`<html data-country="US"><script>{"requestCountry":"US"}</script>Watch Now nflx</html>`)
	got := Parse("netflix", 200, body)
	if got.Status != "unlocked" || got.Region != "US" {
		t.Fatalf("got=%+v", got)
	}
}

func TestParseNetflixBlockedFixture(t *testing.T) {
	got := Parse("netflix", 200, []byte("This title is not available in your country"))
	if got.Status != "blocked" {
		t.Fatalf("got=%+v", got)
	}
}

func TestParseUnknownIsNotBlocked(t *testing.T) {
	got := Parse("netflix", 503, []byte("upstream error"))
	if got.Status != "unknown" {
		t.Fatalf("got=%+v", got)
	}
}

func TestParseYouTubeBlocked(t *testing.T) {
	got := Parse("youtube", 200, []byte("Premium is not available in your country"))
	if got.Status != "blocked" {
		t.Fatalf("got=%+v", got)
	}
}

func TestParseCustom2xxUnlocked(t *testing.T) {
	got := Parse("custom:lab", 204, nil)
	if got.Status != "unlocked" {
		t.Fatalf("got=%+v", got)
	}
}
