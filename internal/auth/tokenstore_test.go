package auth

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
)

const host = "https://city.example.com"

var signedIn = Credential{Token: "session-secret", Username: "octocat"}

func fileOf(dir string) string { return filepath.Join(dir, "credentials.enc") }

func TestCredentialsLiveInTheKeychain(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	store := NewTokenStore(dir)

	_, err := store.Load(host)
	require.ErrorIs(t, err, ErrNoCredential)
	where, err := store.Save(host, signedIn)
	require.NoError(t, err)
	assert.Equal(t, InKeychain, where)
	got, err := store.Load(host)
	require.NoError(t, err)
	assert.Equal(t, signedIn, got)
	assert.NoFileExists(t, fileOf(dir))
	_, err = store.Load("https://other.example.com")
	require.ErrorIs(t, err, ErrNoCredential)

	require.NoError(t, store.Delete(host))
	_, err = store.Load(host)
	require.ErrorIs(t, err, ErrNoCredential)
	require.NoError(t, store.Delete(host), "deleting twice is not an error")
}

func TestWithoutAKeychainCredentialsAreInAnEncryptedPrivateFile(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service"))
	dir := t.TempDir()
	store := NewTokenStore(dir)

	where, err := store.Save(host, signedIn)
	require.NoError(t, err)
	assert.Equal(t, InFile, where)
	_, err = store.Save("https://other.example.com", Credential{Token: "second"})
	require.NoError(t, err)

	raw, err := os.ReadFile(fileOf(dir))
	require.NoError(t, err)
	for _, secret := range []string{"session-secret", "octocat", "city.example.com"} {
		assert.NotContains(t, string(raw), secret)
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{fileOf(dir), filepath.Join(dir, "credentials.key")} {
			info, err := os.Stat(name)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), name)
		}
	}
	got, err := NewTokenStore(dir).Load(host)
	require.NoError(t, err)
	assert.Equal(t, signedIn, got)

	require.NoError(t, store.Delete(host))
	_, err = store.Load(host)
	require.ErrorIs(t, err, ErrNoCredential)
	got, err = store.Load("https://other.example.com")
	require.NoError(t, err)
	assert.Equal(t, "second", got.Token)
	require.NoError(t, store.Delete("https://other.example.com"))
	assert.NoFileExists(t, fileOf(dir))
}

func TestAFileFromBeforeTheKeychainWorkedIsStillFoundAndThenReplaced(t *testing.T) {
	dir := t.TempDir()
	store := NewTokenStore(dir)
	keyring.MockInitWithError(errors.New("locked"))
	_, err := store.Save(host, signedIn)
	require.NoError(t, err)

	keyring.MockInit()
	got, err := store.Load(host)
	require.NoError(t, err)
	assert.Equal(t, signedIn, got)
	_, err = store.Save(host, Credential{Token: "newer"})
	require.NoError(t, err)
	assert.NoFileExists(t, fileOf(dir), "the old token must not linger")
}

func TestADamagedFileIsAnErrorNotACredential(t *testing.T) {
	keyring.MockInitWithError(errors.New("no secret service"))
	dir := t.TempDir()
	store := NewTokenStore(dir)
	_, err := store.Save(host, signedIn)
	require.NoError(t, err)

	for _, damaged := range [][]byte{[]byte("x"), []byte("0123456789012345678901234567890123456789")} {
		require.NoError(t, os.WriteFile(fileOf(dir), damaged, 0o600))
		_, err = store.Load(host)
		require.ErrorContains(t, err, "credentials.enc")
		require.NotErrorIs(t, err, ErrNoCredential)
	}
	// Signing in again starts the file over.
	_, err = store.Save(host, signedIn)
	require.NoError(t, err)
	got, err := store.Load(host)
	require.NoError(t, err)
	assert.Equal(t, signedIn, got)
}

func TestAKeychainThatNeverAnswersIsNotWaitedForForEver(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	err := withDeadline(10*time.Millisecond, func() error { <-release; return nil })
	require.ErrorIs(t, err, errKeychainTimeout)
	require.NoError(t, withDeadline(time.Second, func() error { return nil }))
}

// TestTheRealKeychain runs where the CI job says there is one. The other tests
// swap the keychain for a mock for as long as the process lives, so this one
// runs in a process of its own.
func TestTheRealKeychain(t *testing.T) {
	if os.Getenv("AGENTCITY_REAL_KEYCHAIN") != "1" {
		t.Skip("set AGENTCITY_REAL_KEYCHAIN=1 to use this machine's keychain")
	}
	if os.Getenv("AGENTCITY_KEYCHAIN_ALONE") != "1" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestTheRealKeychain$", "-test.v") // #nosec G204 -- this binary
		cmd.Env = append(os.Environ(), "AGENTCITY_KEYCHAIN_ALONE=1")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		assert.Contains(t, string(out), "--- PASS: TestTheRealKeychain")
		return
	}
	require.NoError(t, keyring.Set(keychainService, "probe", "probe"), "the keychain cannot be used")
	require.NoError(t, keyring.Delete(keychainService, "probe"))
	dir := t.TempDir()
	store := NewTokenStore(dir)
	host := "https://ci.invalid/" + filepath.Base(dir)
	t.Cleanup(func() { _ = store.Delete(host) })

	where, err := store.Save(host, signedIn)
	require.NoError(t, err)
	assert.Equal(t, InKeychain, where)
	got, err := store.Load(host)
	require.NoError(t, err)
	assert.Equal(t, signedIn, got)
	require.NoError(t, store.Delete(host))
	_, err = store.Load(host)
	require.ErrorIs(t, err, ErrNoCredential)
}

func TestALockedKeychainIsNotTakenForSignedOut(t *testing.T) {
	keyring.MockInit()
	store := NewTokenStore(t.TempDir())
	where, err := store.Save(host, signedIn)
	require.NoError(t, err)
	require.Equal(t, InKeychain, where)

	keyring.MockInitWithError(errors.New("locked"))
	_, err = store.Load(host)
	require.ErrorContains(t, err, "unlock")
	require.NotErrorIs(t, err, ErrNoCredential, "the token is still there, and still works")
	require.ErrorContains(t, store.Delete(host), "unlock", "it was not forgotten")
	_, err = store.Load(host)
	require.NotErrorIs(t, err, ErrNoCredential)

	// Where nothing was ever put in the keychain, its state says nothing.
	_, err = store.Load("https://other.example.com")
	require.ErrorIs(t, err, ErrNoCredential)
	require.NoError(t, store.Delete("https://other.example.com"))
}

// A keychain that is locked, as it is over SSH, sends the next sign-in to the
// file and still holds the one before.
func TestSignOutSaysWhenAnEarlierSignInStaysInALockedKeychain(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	store := NewTokenStore(dir)
	_, err := store.Save(host, signedIn)
	require.NoError(t, err)
	keyring.MockInitWithError(errors.New("locked"))
	where, err := store.Save(host, Credential{Token: "newer"})
	require.NoError(t, err)
	require.Equal(t, InFile, where)

	require.ErrorContains(t, store.Delete(host), "unlock", "the first token is still there")
	assert.NoFileExists(t, fileOf(dir), "what can be removed is removed")
	_, err = store.Load(host)
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrNoCredential, "the machine is not signed out yet")
}
