package vault

import "github.com/zalando/go-keyring"

// OSKeyring talks to the real OS keychain.
type OSKeyring struct{}

func (OSKeyring) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (OSKeyring) Set(service, user, pw string) error       { return keyring.Set(service, user, pw) }
func (OSKeyring) Delete(service, user string) error        { return keyring.Delete(service, user) }

// MemKeyring is an in-memory keyring for tests.
type MemKeyring struct{ m map[string]string }

func NewMemKeyring() *MemKeyring { return &MemKeyring{m: map[string]string{}} }

func (k *MemKeyring) Get(s, u string) (string, error) {
	v, ok := k.m[s+"/"+u]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}
func (k *MemKeyring) Set(s, u, p string) error { k.m[s+"/"+u] = p; return nil }
func (k *MemKeyring) Delete(s, u string) error { delete(k.m, s+"/"+u); return nil }
