package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/scrypt"
)

const encPrefix = "enc:"

// machineKey derives a 32-byte encryption key from the current machine's identity.
// The key is stable per-machine so encrypted values survive process restarts.
//
// TODO(v1.1): Replace with a random salt stored in ~/.config/kb/.salt and
// derive the key from that salt instead of hostname+username. The current
// approach ties decryption to the machine identity, which is inconvenient
// when migrating configs between machines. A stored random salt is more
// portable and equally secure.
func machineKey() ([]byte, error) {
	host, _ := os.Hostname()
	user := os.Getenv("USER")
	if user == "" {
		user = os.Getenv("USERNAME") // Windows fallback
	}
	// Use the identity string as both passphrase and salt.
	// scrypt makes brute-force expensive even with a weak identity string.
	identity := []byte("kb-v1-" + host + "-" + user)
	return scrypt.Key(identity, identity, 1<<15, 8, 1, chacha20poly1305.KeySize)
}

// Encrypt encrypts plaintext using ChaCha20-Poly1305 and returns an "enc:<base64>" string.
// Values that already start with "enc:" are returned unchanged.
func Encrypt(plaintext string) (string, error) {
	if strings.HasPrefix(plaintext, encPrefix) {
		return plaintext, nil
	}
	key, err := machineKey()
	if err != nil {
		return "", fmt.Errorf("deriving encryption key: %w", err)
	}
	aead, err := chacha20poly1305.New(key)
	if err != nil {
		return "", fmt.Errorf("initializing cipher: %w", err)
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generating nonce: %w", err)
	}
	ct := aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return encPrefix + base64.StdEncoding.EncodeToString(ct), nil
}

// Decrypt decrypts an "enc:<base64>" value produced by Encrypt.
// Plaintext values (no "enc:" prefix) are returned unchanged, allowing
// transparent handling of both encrypted and unencrypted keys.
func Decrypt(ciphertext string) (string, error) {
	if !strings.HasPrefix(ciphertext, encPrefix) {
		return ciphertext, nil
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(ciphertext, encPrefix))
	if err != nil {
		return "", fmt.Errorf("invalid encrypted key format: run `kb config` to re-enter the API key")
	}
	key, err := machineKey()
	if err != nil {
		return "", fmt.Errorf("deriving decryption key: %w", err)
	}
	aead, err := chacha20poly1305.New(key)
	if err != nil {
		return "", fmt.Errorf("initializing cipher: %w", err)
	}
	ns := aead.NonceSize()
	if len(data) < ns {
		return "", fmt.Errorf("corrupted encrypted key: run `kb config` to re-enter the API key")
	}
	pt, err := aead.Open(nil, data[:ns], data[ns:], nil)
	if err != nil {
		return "", fmt.Errorf("decryption failed (wrong machine or corrupted key): run `kb config` to re-enter the API key")
	}
	return string(pt), nil
}
