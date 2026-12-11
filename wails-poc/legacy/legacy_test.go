package legacy

import "testing"

func TestDecodeSecret(t *testing.T) {
	if got := decodeSecret([]byte{'A', 0, 'I', 0, 'z', 0}); got != "AIz" {
		t.Fatalf("utf16: got %q", got)
	}
	if got := decodeSecret([]byte("AIza")); got != "AIza" {
		t.Fatalf("utf8: got %q", got)
	}
}
