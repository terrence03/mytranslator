package secret

import (
	"strings"
	"testing"
)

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

func TestLongSecretFallsBackToUTF8(t *testing.T) {
	for _, n := range []int{maxBlob / 2, maxBlob/2 + 1, maxBlob} {
		s := strings.Repeat("k", n)
		b := encodeSecret(s)
		if len(b) > maxBlob {
			t.Fatalf("%d chars: blob too large (%d)", n, len(b))
		}
		if decodeSecret(b) != s {
			t.Fatalf("%d chars: round trip failed", n)
		}
	}
}
