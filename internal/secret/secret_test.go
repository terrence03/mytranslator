package secret

import "testing"

func TestTargetMatchesKeyringCrate(t *testing.T) {
	if got := target("google-cloud"); got != "google-cloud.com.chienhua.mytranslator" {
		t.Fatal(got)
	}
}

func TestUTF16RoundTrip(t *testing.T) {
	key := "AIzaSyExample-Key_123"
	b := encodeUTF16(key)
	if len(b) != 2*len(key) || b[0] != 'A' || b[1] != 0 {
		t.Fatalf("bad encoding %v", b[:4])
	}
	if got := decodeSecret(b); got != key {
		t.Fatalf("got %q", got)
	}
}

func TestDecodeUTF8(t *testing.T) {
	if got := decodeSecret([]byte("AIza")); got != "AIza" {
		t.Fatalf("got %q", got)
	}
}
