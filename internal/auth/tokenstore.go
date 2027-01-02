package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	keychainService = "agentcity"
	keychainWait    = 30 * time.Second // long enough to unlock one
	keySize         = 32
)

var (
	// ErrNoCredential means nobody is signed in to that server.
	ErrNoCredential    = errors.New("not signed in")
	errKeychainTimeout = errors.New("the keychain did not answer")
)

// Credential is what signing in to one server gives.
type Credential struct {
	Token    string `json:"token"`
	Username string `json:"username"`
}

// Location is where a credential was put.
type Location string

// The two places a credential can be.
const (
	InKeychain Location = "keychain"
	InFile     Location = "encrypted file"
)

// TokenStore keeps credentials in the OS keychain. Where there is none, as on
// a server without a desktop, it keeps them in an encrypted file that only its
// owner can read. The encryption stops a copy of that file being used on
// another machine; it does not stop other programs of the same user.
type TokenStore struct{ dir string }

// NewTokenStore keeps its fallback file in dir.
func NewTokenStore(dir string) *TokenStore { return &TokenStore{dir: dir} }

// Save keeps the credential for host and reports where.
func (s *TokenStore) Save(host string, c Credential) (Location, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("encode credential: %w", err)
	}
	if withDeadline(keychainWait, func() error { return keyring.Set(keychainService, host, string(raw)) }) == nil {
		if err := s.mark(host, true); err != nil {
			return "", err
		}
		// An older token must not stay behind in the file.
		return InKeychain, s.edit(func(all map[string]Credential) { delete(all, host) })
	}
	// A mark stays: the keychain may still hold an earlier sign-in, which only
	// signing out with it unlocked removes.
	return InFile, s.edit(func(all map[string]Credential) { all[host] = c })
}

// Load returns the credential for host, or ErrNoCredential.
func (s *TokenStore) Load(host string) (Credential, error) {
	all, err := s.read()
	if err != nil {
		return Credential{}, err
	}
	// The file holds a host only when it was the last place the host was saved.
	if c, ok := all[host]; ok {
		return c, nil
	}
	found := make(chan string, 1)
	err = withDeadline(keychainWait, func() error {
		value, err := keyring.Get(keychainService, host)
		found <- value
		return err
	})
	switch {
	case errors.Is(err, keyring.ErrNotFound):
		return Credential{}, ErrNoCredential
	case err != nil && s.marked(host):
		return Credential{}, locked(err)
	case err != nil:
		return Credential{}, fmt.Errorf("%w (keychain: %w)", ErrNoCredential, err)
	}
	var c Credential
	if err := json.Unmarshal([]byte(<-found), &c); err != nil {
		return Credential{}, fmt.Errorf("decode credential: %w", err)
	}
	return c, nil
}

// Delete forgets the credential for host. It fails when the keychain may hold
// one and will not give it up.
func (s *TokenStore) Delete(host string) error {
	err := withDeadline(keychainWait, func() error { return keyring.Delete(keychainService, host) })
	if editErr := s.edit(func(all map[string]Credential) { delete(all, host) }); editErr != nil {
		return editErr
	}
	// Without a keychain there is nothing in it to delete, but one that holds
	// a token and will not give it up is a failure.
	if err != nil && !errors.Is(err, keyring.ErrNotFound) && s.marked(host) {
		return locked(err)
	}
	return s.mark(host, false)
}

func locked(err error) error {
	return fmt.Errorf("the keychain holds this sign-in but cannot be used; unlock it and try again: %w", err)
}

// hostsPath lists the servers whose token is in the keychain. It holds no
// secret, and tells a keychain that is locked from one that was never used.
func (s *TokenStore) hostsPath() string { return filepath.Join(s.dir, "keychain.json") }

func (s *TokenStore) hosts() []string {
	var hosts []string
	raw, err := os.ReadFile(s.hostsPath())
	if err != nil || json.Unmarshal(raw, &hosts) != nil {
		return nil
	}
	return hosts
}

func (s *TokenStore) marked(host string) bool { return slices.Contains(s.hosts(), host) }

// mark records whether the keychain holds the token for host.
func (s *TokenStore) mark(host string, in bool) error {
	hosts := s.hosts()
	if slices.Contains(hosts, host) == in {
		return nil
	}
	if in {
		hosts = append(hosts, host)
	} else {
		hosts = slices.DeleteFunc(hosts, func(h string) bool { return h == host })
	}
	if len(hosts) == 0 {
		if err := os.Remove(s.hostsPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", s.hostsPath(), err)
		}
		return nil
	}
	raw, err := json.Marshal(hosts)
	if err != nil {
		return fmt.Errorf("encode %s: %w", s.hostsPath(), err)
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", s.dir, err)
	}
	return writePrivate(s.hostsPath(), raw)
}

func withDeadline(wait time.Duration, call func() error) error {
	done := make(chan error, 1)
	go func() { done <- call() }()
	select {
	case err := <-done:
		return err
	case <-time.After(wait):
		return errKeychainTimeout
	}
}

func (s *TokenStore) path() string { return filepath.Join(s.dir, "credentials.enc") }

func (s *TokenStore) read() (map[string]Credential, error) {
	all := map[string]Credential{}
	sealed, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return all, nil
	}
	if err == nil {
		err = s.open(sealed, &all)
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read; run agentcity login again: %w", s.path(), err)
	}
	return all, nil
}

func (s *TokenStore) open(sealed []byte, into *map[string]Credential) error {
	aead, err := s.cipher(false)
	if err != nil {
		return err
	}
	if len(sealed) < aead.NonceSize() {
		return errors.New("the file is too short")
	}
	plain, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(plain, into)
}

// edit rewrites the file. A file that cannot be read is started over.
func (s *TokenStore) edit(change func(map[string]Credential)) error {
	all, err := s.read()
	if err != nil {
		all = map[string]Credential{}
	}
	change(all)
	if len(all) == 0 {
		if err := os.Remove(s.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove credentials: %w", err)
		}
		return nil
	}
	plain, err := json.Marshal(all)
	if err != nil {
		return fmt.Errorf("encode credentials: %w", err)
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", s.dir, err)
	}
	aead, err := s.cipher(true)
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	_, _ = rand.Read(nonce) // documented never to fail on supported systems
	return writePrivate(s.path(), aead.Seal(nonce, nonce, plain, nil))
}

// cipher is keyed by a random key kept beside the file, mixed with this
// machine's id where the system has one.
func (s *TokenStore) cipher(create bool) (cipher.AEAD, error) {
	keyFile := filepath.Join(s.dir, "credentials.key")
	key, err := os.ReadFile(filepath.Clean(keyFile))
	if err != nil || len(key) != keySize {
		if !create {
			return nil, errors.New("its key is missing")
		}
		key = make([]byte, keySize)
		_, _ = rand.Read(key)
		if err := writePrivate(keyFile, key); err != nil {
			return nil, err
		}
	}
	machine, _ := os.ReadFile("/etc/machine-id") // empty where there is none
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(machine)
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, fmt.Errorf("make cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// writePrivate replaces path with data that only the owner can read.
func writePrivate(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "credentials-*") // created 0600
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // nothing to remove once renamed
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
