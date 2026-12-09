//go:build windows

package cred

import (
	"errors"
	"testing"
)

// A real round trip through the signed-in user's Credential Manager, under a throwaway install id.
func TestKeysRoundTrip(t *testing.T) {
	k := NewKeys("test-" + t.Name())
	t.Cleanup(func() { _ = k.DeleteKey("anthropic") })
	if _, err := k.Key("anthropic"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("before: want ErrNoKey, got %v", err)
	}
	if err := k.SetKey("anthropic", "sk-ant-round-trip"); err != nil {
		t.Fatal(err)
	}
	if got, err := k.Key("anthropic"); err != nil || got != "sk-ant-round-trip" {
		t.Errorf("read back %q, %v", got, err)
	}
	if err := k.DeleteKey("anthropic"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Key("anthropic"); !errors.Is(err, ErrNoKey) {
		t.Errorf("after delete: want ErrNoKey, got %v", err)
	}
	if err := k.DeleteKey("anthropic"); err != nil {
		t.Errorf("deleting twice: %v", err)
	}
}
