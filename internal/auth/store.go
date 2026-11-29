package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

// Store keeps a signed-in token between runs.
type Store interface {
	Load(clientID string) (*Token, error) // (nil, nil) when nothing is stored
	Save(t *Token) error
	Delete(clientID string) error
}

const keyringService = "slk-mcp"

func keyringUser(clientID string) string { return "signin:" + clientID }

// KeyringStore keeps tokens in the system credential store: the macOS
// Keychain, the Windows Credential Manager, or the Secret Service on
// Linux.
type KeyringStore struct{}

func (KeyringStore) Load(clientID string) (*Token, error) {
	s, err := keyring.Get(keyringService, keyringUser(clientID))
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t Token
	if err := json.Unmarshal([]byte(s), &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (KeyringStore) Save(t *Token) error {
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return keyring.Set(keyringService, keyringUser(t.ClientID), string(b))
}

func (KeyringStore) Delete(clientID string) error {
	err := keyring.Delete(keyringService, keyringUser(clientID))
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// FileStore keeps tokens in a file only the user can read, for systems
// without a credential store (a headless Linux box).
type FileStore struct{ Dir string }

func (s FileStore) path(clientID string) string {
	return filepath.Join(s.Dir, "signin-"+filepath.Base(clientID)+".json")
}

func (s FileStore) Load(clientID string) (*Token, error) {
	b, err := os.ReadFile(s.path(clientID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var t Token
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (s FileStore) Save(t *Token) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	tmp := s.path(t.ClientID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(t.ClientID))
}

func (s FileStore) Delete(clientID string) error {
	err := os.Remove(s.path(clientID))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// fallbackStore uses the credential store and falls back to the file when
// the credential store is unavailable.
type fallbackStore struct {
	primary, secondary Store
}

// DefaultStore is the credential store with a file fallback under dir.
func DefaultStore(dir string) Store {
	return fallbackStore{primary: KeyringStore{}, secondary: FileStore{Dir: dir}}
}

func (s fallbackStore) Load(clientID string) (*Token, error) {
	t, err := s.primary.Load(clientID)
	if err == nil && t != nil {
		return t, nil
	}
	return s.secondary.Load(clientID)
}

func (s fallbackStore) Save(t *Token) error {
	if err := s.primary.Save(t); err == nil {
		_ = s.secondary.Delete(t.ClientID) // never keep a stale file copy
		return nil
	}
	return s.secondary.Save(t)
}

func (s fallbackStore) Delete(clientID string) error {
	e1 := s.primary.Delete(clientID)
	e2 := s.secondary.Delete(clientID)
	return errors.Join(e1, e2)
}
