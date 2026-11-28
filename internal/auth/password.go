package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	memory      = 64 * 1024
	iterations  = 3
	parallelism = 2
	keyLength   = 32
	argonPrefix = "$argon2id$v=19$m=65536,t=3,p=2$"
)

func HashPassword(password string) (string, error) {
	var salt [16]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt[:], iterations, memory, parallelism, keyLength)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("%s%s$%s", argonPrefix, enc.EncodeToString(salt[:]), enc.EncodeToString(hash)), nil
}

func VerifyPassword(encoded, password string) bool {
	fields, ok := strings.CutPrefix(encoded, argonPrefix)
	if !ok {
		return false
	}
	saltField, hashField, ok := strings.Cut(fields, "$")
	if !ok {
		return false
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(saltField)
	if err != nil || len(salt) != 16 {
		return false
	}
	expected, err := enc.DecodeString(hashField)
	if err != nil || len(expected) != keyLength {
		return false
	}
	actual := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, keyLength)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}
