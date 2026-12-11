package gallery

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"

	"flatnasgo-backend/config"
)

func mediaSignature(sourceID, key string, exp int64) string {
	mac := hmac.New(sha256.New, []byte(config.GetSecretKeyString()))
	fmt.Fprintf(mac, "%s\n%s\n%d", sourceID, key, exp)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SignMedia grants short-lived access to one object. It keeps the JWT out of
// image URLs while still authorizing <img> and <video> requests.
func SignMedia(sourceID, key string, ttl time.Duration) (int64, string) {
	exp := time.Now().Add(ttl).Unix()
	return exp, mediaSignature(sourceID, key, exp)
}

func VerifyMedia(sourceID, key string, exp int64, sig string) bool {
	if exp < time.Now().Unix() || sig == "" {
		return false
	}
	want := mediaSignature(sourceID, key, exp)
	return hmac.Equal([]byte(want), []byte(sig))
}
