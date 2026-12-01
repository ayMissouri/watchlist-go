package auth

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestSealOpen(t *testing.T) {
	t.Setenv("YOUTUBE_TOKEN_KEY", "")
	if _, err := Seal("u1", []byte("x")); err != ErrNoSealKey {
		t.Fatalf("no key: got %v", err)
	}

	t.Setenv("YOUTUBE_TOKEN_KEY", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	plain := []byte(`{"refresh":"r1"}`)
	sealed, err := Seal("u1", plain)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, plain) {
		t.Fatal("plain text visible in sealed value")
	}
	got, err := Open("u1", sealed)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("round trip: %q, %v", got, err)
	}
	if _, err := Open("u2", sealed); err == nil {
		t.Fatal("another user's id opened it")
	}
}
