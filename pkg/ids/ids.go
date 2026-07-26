package ids

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// New generates a random opaque ID with an optional prefix (e.g. "veh", "dev").
func New(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	if prefix == "" {
		return hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b[:]))
}
