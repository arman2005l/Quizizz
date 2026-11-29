package service

import (
	"crypto/rand"
	"encoding/binary"
	"golang.org/x/text/unicode/norm"
	"strings"
)

func NormalizeStudent(value string) string {
	value = norm.NFC.String(strings.Join(strings.Fields(value), " "))
	value = strings.NewReplacer("ي", "ی", "ى", "ی", "ك", "ک").Replace(value)
	return strings.ToLower(value)
}

func RandomToken() ([]byte, error) {
	value := make([]byte, 32)
	_, err := rand.Read(value)
	return value, err
}

func RandomSeed() (int64, error) {
	var value uint64
	err := binary.Read(rand.Reader, binary.BigEndian, &value)
	return int64(value), err
}

func Shuffle[T any](items []T, seed int64) []T {
	result := append([]T(nil), items...)
	state := uint64(seed)
	for i := len(result) - 1; i > 0; i-- {
		state ^= state << 13
		state ^= state >> 7
		state ^= state << 17
		j := int(state % uint64(i+1))
		result[i], result[j] = result[j], result[i]
	}
	return result
}
