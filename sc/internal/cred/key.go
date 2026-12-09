package cred

import (
	"errors"
	"fmt"
)

// KeyStore keeps the AI providers' API keys (docs/phase5y-contract.md). Like the SQL passwords, a
// key lives in the signed-in user's Credential Manager, never in the DuckDB case file.
type KeyStore interface {
	SetKey(provider, key string) error
	// Key returns ErrNoKey when none is stored.
	Key(provider string) (string, error)
	DeleteKey(provider string) error
}

// ErrNoKey means no key is stored for the provider.
var ErrNoKey = errors.New("no API key is stored")

// keyTarget names a provider's key credential: the install id keeps two data files apart, as for
// the passwords.
func keyTarget(installID, provider string) string {
	return fmt.Sprintf("SQLMonitor:%s:ai:%s", installID, provider)
}
