// Node crypto host bridges for the ts2go-generated Pi extensions. These
// implement the __ts2goHost_* declarations surfaced by the node:crypto shim in
// builder_ts2go_pi.go. Only the synchronous, string-oriented surface used by
// the corpus is bridged: hashing (createHash/createHmac), random generation
// (randomUUID/randomBytes/randomInt) and timing-safe comparison. Data crosses
// the bridge as plain strings because the shim represents Buffers as strings.
package ts2goext

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"math/big"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

// cryptoHash resolves a Node algorithm name to a Go hash constructor. Node
// accepts both lower-case ("sha256") and canonical ("SHA256") spellings.
func cryptoHash(algo string) (func() hash.Hash, bool) {
	switch algo {
	case "sha256", "SHA256":
		return sha256.New, true
	case "sha1", "SHA1":
		return sha1.New, true
	case "md5":
		return md5.New, true
	case "sha512", "SHA512":
		return sha512.New, true
	case "sha384", "SHA384":
		return sha512.New384, true
	case "sha224", "SHA224":
		return sha256.New224, true
	}
	return nil, false
}

// cryptoEncode renders a digest under the requested Node encoding. Hex is the
// default; base64/base64url are the other encodings the corpus uses.
func cryptoEncode(d []byte, encoding string) string {
	switch encoding {
	case "base64":
		return base64.StdEncoding.EncodeToString(d)
	case "base64url":
		return base64.URLEncoding.EncodeToString(d)
	case "buffer", "latin1":
		return string(d)
	}
	return hex.EncodeToString(d)
}

// Hash implements __ts2goHost_hash: one-shot digest of data under algo. An
// unsupported algorithm yields an empty string, matching the tolerant
// behaviour of the surrounding shims.
func Hash(algo, data, encoding tsgo.Value) tsgo.Value {
	f, ok := cryptoHash(txt(algo))
	if !ok {
		return strv("")
	}
	h := f()
	h.Write([]byte(txt(data)))
	return strv(cryptoEncode(h.Sum(nil), txt(encoding)))
}

// Hmac implements __ts2goHost_hmac: keyed MAC of data under algo and key.
func Hmac(algo, key, data, encoding tsgo.Value) tsgo.Value {
	f, ok := cryptoHash(txt(algo))
	if !ok {
		return strv("")
	}
	m := hmac.New(f, []byte(txt(key)))
	m.Write([]byte(txt(data)))
	return strv(cryptoEncode(m.Sum(nil), txt(encoding)))
}

// RandomBytesHex implements __ts2goHost_randomBytesHex: n cryptographically
// secure random bytes rendered as a hex string.
func RandomBytesHex(n tsgo.Value) tsgo.Value {
	count := int(num(n))
	if count < 0 {
		count = 0
	}
	if count > 1<<20 {
		count = 1 << 20
	}
	b := make([]byte, count)
	if _, err := rand.Read(b); err != nil {
		return strv("")
	}
	return strv(hex.EncodeToString(b))
}

// RandomBytesEncode implements __ts2goHost_randomBytesEncode: re-encode a hex
// random string under base64/base64url for Buffer.toString(encoding) calls.
func RandomBytesEncode(hexstr, encoding tsgo.Value) tsgo.Value {
	b, err := hex.DecodeString(txt(hexstr))
	if err != nil {
		return strv("")
	}
	switch txt(encoding) {
	case "base64":
		return strv(base64.StdEncoding.EncodeToString(b))
	case "base64url":
		return strv(base64.URLEncoding.EncodeToString(b))
	}
	return strv(hex.EncodeToString(b))
}

// RandomUUID implements __ts2goHost_randomUUID: a random RFC 4122 v4 UUID.
func RandomUUID(_ tsgo.Value) tsgo.Value {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return strv("")
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return strv(fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]))
}

// RandomInt implements __ts2goHost_randomInt: a random integer in [lo, hi).
func RandomInt(lo, hi tsgo.Value) tsgo.Value {
	a := int(num(lo))
	b := int(num(hi))
	if b <= a {
		return tsgo.Number(float64(a))
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(b-a)))
	if err != nil {
		return tsgo.Number(float64(a))
	}
	return tsgo.Number(float64(a) + float64(n.Int64()))
}

// TimingSafeEqual implements __ts2goHost_timingSafeEqual: constant-time
// comparison of two string values.
func TimingSafeEqual(a, b tsgo.Value) tsgo.Value {
	return boolv(hmac.Equal([]byte(txt(a)), []byte(txt(b))))
}