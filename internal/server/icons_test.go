package server

import (
	"strings"
	"testing"
)

// Browsers fetch /favicon.ico on their own and iOS looks for /apple-touch-icon.png,
// both without a session, so the server must answer them from the embedded assets.
func TestAppIconsAreServedWithoutSession(t *testing.T) {
	a := newTestServer(t, "", false)
	for _, path := range []string{"/favicon.ico", "/apple-touch-icon.png", "/icon.svg"} {
		w := request(a, "GET", path, "", false, nil)
		requireStatus(t, w, 200)
		if got := w.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/") {
			t.Fatalf("%s content type = %q", path, got)
		}
	}
}
