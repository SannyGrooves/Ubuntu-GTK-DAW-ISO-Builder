package github

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// Keyring service and user under which the token is stored: Windows Credential Manager or the
// Linux Secret Service (S26). The token lives nowhere else.
const (
	keyringService = "isobuilder"
	keyringUser    = "github-token"
)

// SaveToken stores the token in the OS keyring.
func SaveToken(t string) error { return keyring.Set(keyringService, keyringUser, t) }

// LoadToken reads the token; a missing token is "" without an error.
func LoadToken() (string, error) {
	t, err := keyring.Get(keyringService, keyringUser)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return t, err
}

// DeleteToken removes the token.
func DeleteToken() error {
	err := keyring.Delete(keyringService, keyringUser)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
