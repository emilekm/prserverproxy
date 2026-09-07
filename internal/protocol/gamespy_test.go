package protocol

import (
	"bytes"
	"testing"
)

func TestXorGameSpyKnownVector(t *testing.T) {
	// XORing the key against itself must yield all zero bytes.
	out := XorGameSpy([]byte("gamespy"))
	for i, b := range out {
		if b != 0 {
			t.Fatalf("byte %d = %#x, want 0x00", i, b)
		}
	}
}

func TestXorGameSpyRoundTrip(t *testing.T) {
	original := []byte(`\auth\\pid\0\ch\abcd\resp\deadbeef\ip\1\skey\1\reqproof\1\`)

	encoded := XorGameSpy(original)
	decoded := XorGameSpy(encoded)

	if !bytes.Equal(decoded, original) {
		t.Fatalf("round trip mismatch: got %q, want %q", decoded, original)
	}
}

func TestXorGameSpyStringRoundTrip(t *testing.T) {
	original := `\auth\\pid\0\ch\abcd\`

	encoded := XorGameSpyString(original)
	decoded := XorGameSpyString(encoded)

	if decoded != original {
		t.Fatalf("round trip mismatch: got %q, want %q", decoded, original)
	}
}
