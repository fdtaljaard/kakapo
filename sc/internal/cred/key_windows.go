//go:build windows

package cred

import "github.com/danieljoos/wincred"

type windowsKeys struct{ installID string }

// NewKeys returns the platform store for this install's AI provider keys.
func NewKeys(installID string) KeyStore { return windowsKeys{installID: installID} }

func (w windowsKeys) SetKey(provider, key string) error {
	c := wincred.NewGenericCredential(keyTarget(w.installID, provider))
	c.CredentialBlob = []byte(key)
	c.Persist = wincred.PersistLocalMachine
	c.UserName = "kakapo"
	return c.Write()
}

func (w windowsKeys) Key(provider string) (string, error) {
	c, err := wincred.GetGenericCredential(keyTarget(w.installID, provider))
	if err != nil || len(c.CredentialBlob) == 0 {
		return "", ErrNoKey
	}
	return string(c.CredentialBlob), nil
}

func (w windowsKeys) DeleteKey(provider string) error {
	c, err := wincred.GetGenericCredential(keyTarget(w.installID, provider))
	if err != nil {
		return nil
	}
	return c.Delete()
}
