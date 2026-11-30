package core

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const (
	pbkdf2Algorithm  = "pbkdf2_sha256"
	pbkdf2Iterations = 60000
	pbkdf2KeyLength  = 32
	pbkdf2SaltLength = 16
)

// HashPassword hashes a plaintext password with PBKDF2-HMAC-SHA256 using Go's standard library.
// Format: pbkdf2_sha256$<iterations>$<salt_b64>$<hash_b64>
func HashPassword(password string) (string, error) {
	salt := make([]byte, pbkdf2SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, pbkdf2Iterations, pbkdf2KeyLength)
	if err != nil {
		return "", fmt.Errorf("derive pbkdf2 key: %w", err)
	}
	return fmt.Sprintf("%s$%d$%s$%s",
		pbkdf2Algorithm,
		pbkdf2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(dk),
	), nil
}

// VerifyPassword compares plaintext password against an encoded hash in constant time.
// Supports pbkdf2_sha256$<iter>$<salt_b64>$<hash_b64> and sha256$<salt>$<hex_digest>.
func VerifyPassword(password, encodedHash string) bool {
	encodedHash = strings.TrimSpace(encodedHash)
	if encodedHash == "" || password == "" {
		return false
	}

	parts := strings.Split(encodedHash, "$")
	switch parts[0] {
	case pbkdf2Algorithm:
		if len(parts) != 4 {
			return false
		}
		iterations, err := strconv.Atoi(parts[1])
		if err != nil || iterations < 1000 || iterations > 2000000 {
			return false
		}
		salt, err := base64.RawStdEncoding.DecodeString(parts[2])
		if err != nil || len(salt) == 0 {
			return false
		}
		expected, err := base64.RawStdEncoding.DecodeString(parts[3])
		if err != nil || len(expected) == 0 {
			return false
		}
		derived, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expected))
		if err != nil {
			return false
		}
		return subtle.ConstantTimeCompare(derived, expected) == 1

	case "sha256":
		if len(parts) != 3 {
			return false
		}
		expected, err := hex.DecodeString(parts[2])
		if err != nil || len(expected) == 0 {
			return false
		}
		sum := sha256.Sum256([]byte(parts[1] + ":" + password))
		return subtle.ConstantTimeCompare(sum[:], expected) == 1

	default:
		return false
	}
}
