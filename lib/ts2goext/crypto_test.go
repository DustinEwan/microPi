package ts2goext

// Unit tests for the node:crypto host bridges. These exercise the
// __ts2goHost_* Go implementations directly against known-good digests.

import (
	"strings"
	"testing"

	"github.com/DustinEwan/ts2go/runtime/tsgo"
)

func TestCryptoHashKnownDigests(t *testing.T) {
	cases := []struct {
		algo, data, enc, want string
	}{
		{"sha256", "hello", "hex", "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"},
		{"md5", "hello", "hex", "5d41402abc4b2a76b9719d911017c592"},
		{"sha256", "hello", "base64", "LPJNul+wow4m6DsqxbninhsWHlwfp0JecwQzYpOLmCQ="},
		{"SHA256", "hello", "hex", "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"},
	}
	for _, c := range cases {
		got := strOf(Hash(tsgo.String(c.algo), tsgo.String(c.data), tsgo.String(c.enc)))
		if got != c.want {
			t.Errorf("Hash(%q,%q,%q) = %q, want %q", c.algo, c.data, c.enc, got, c.want)
		}
	}
}

func TestCryptoHashUnsupportedAlgo(t *testing.T) {
	if got := strOf(Hash(tsgo.String("nope"), tsgo.String("x"), tsgo.String("hex"))); got != "" {
		t.Errorf("Hash unsupported algo = %q, want empty", got)
	}
}

func TestCryptoHmacKnownDigest(t *testing.T) {
	got := strOf(Hmac(tsgo.String("sha256"), tsgo.String("secret"), tsgo.String("data"), tsgo.String("hex")))
	want := "1b2c16b75bd2a870c114153ccda5bcfca63314bc722fa160d690de133ccbb9db"
	if got != want {
		t.Errorf("Hmac(sha256,secret,data) = %q, want %q", got, want)
	}
}

func TestCryptoRandomUUIDFormat(t *testing.T) {
	got := strOf(RandomUUID(tsgo.String("")))
	parts := strings.Split(got, "-")
	if len(parts) != 5 {
		t.Fatalf("RandomUUID = %q, not 5 hyphen-separated groups", got)
	}
	sizes := []int{8, 4, 4, 4, 12}
	for i, p := range parts {
		if len(p) != sizes[i] {
			t.Errorf("RandomUUID group %d = %q, want %d chars", i, p, sizes[i])
		}
	}
	if got[14] != '4' {
		t.Errorf("RandomUUID version nibble = %q, want '4'", got[14])
	}
}

func TestCryptoRandomBytesHexLength(t *testing.T) {
	got := strOf(RandomBytesHex(tsgo.Number(16)))
	if len(got) != 32 {
		t.Errorf("RandomBytesHex(16) = %q (len %d), want 32 hex chars", got, len(got))
	}
	// Two calls should differ (randomness).
	got2 := strOf(RandomBytesHex(tsgo.Number(16)))
	if got == got2 {
		t.Errorf("RandomBytesHex produced identical output twice")
	}
}

func TestCryptoRandomBytesEncode(t *testing.T) {
	// hex of bytes 0x00 0x01 0x02 -> base64 "AAEC"
	got := strOf(RandomBytesEncode(tsgo.String("000102"), tsgo.String("base64")))
	if got != "AAEC" {
		t.Errorf("RandomBytesEncode base64 = %q, want AAEC", got)
	}
}

func TestCryptoRandomIntInRange(t *testing.T) {
	for i := 0; i < 50; i++ {
		v := RandomInt(tsgo.Number(5), tsgo.Number(10))
		n := v.ToNumber()
		if n < 5 || n >= 10 {
			t.Fatalf("RandomInt(5,10) = %v, want [5,10)", n)
		}
	}
}

func TestCryptoTimingSafeEqual(t *testing.T) {
	if !TimingSafeEqual(tsgo.String("abc"), tsgo.String("abc")).ToBoolean() {
		t.Errorf("TimingSafeEqual(abc,abc) = false, want true")
	}
	if TimingSafeEqual(tsgo.String("abc"), tsgo.String("abd")).ToBoolean() {
		t.Errorf("TimingSafeEqual(abc,abd) = true, want false")
	}
}