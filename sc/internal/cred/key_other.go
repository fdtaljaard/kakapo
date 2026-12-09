//go:build !windows

package cred

import "errors"

type unsupportedKeys struct{}

// NewKeys returns a store that refuses, so a non-Windows build still compiles.
func NewKeys(string) KeyStore { return unsupportedKeys{} }

var errKeysUnsupported = errors.New("storing an API key is only supported on Windows in this version")

func (unsupportedKeys) SetKey(string, string) error { return errKeysUnsupported }
func (unsupportedKeys) Key(string) (string, error)  { return "", ErrNoKey }
func (unsupportedKeys) DeleteKey(string) error      { return nil }
