package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpPeriod = 30
	totpDigits = 6
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret returns a 160-bit Base32 secret compatible with RFC 6238 authenticator apps.
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base32NoPad.EncodeToString(buf), nil
}

// NormalizeTOTPSecret validates and canonicalizes a Base32 TOTP secret.
func NormalizeTOTPSecret(raw string) (string, error) {
	cleaned := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(raw), " ", ""), "-", ""))
	cleaned = strings.TrimRight(cleaned, "=")
	if len(cleaned) < 16 {
		return "", errors.New("TOTP secret is too short")
	}
	decoded, err := base32NoPad.DecodeString(cleaned)
	if err != nil || len(decoded) < 10 {
		return "", errors.New("invalid TOTP secret")
	}
	return cleaned, nil
}

func TOTPURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", "6")
	q.Set("period", "30")
	return "otpauth://totp/" + label + "?" + q.Encode()
}

func totpCounter(secret string, counter uint64) (string, error) {
	key, err := base32NoPad.DecodeString(strings.ToUpper(strings.TrimRight(strings.TrimSpace(secret), "=")))
	if err != nil {
		return "", err
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", code%1_000_000), nil
}

func TOTPCode(secret string, at time.Time) (string, error) {
	if at.Unix() < 0 {
		return "", errors.New("invalid time")
	}
	return totpCounter(secret, uint64(at.Unix()/totpPeriod))
}

// VerifyTOTPAtStep checks a 6-digit code against the current, previous, and next
// 30-second windows, returning the matched time step for replay protection.
func VerifyTOTPAtStep(secret, code string, now time.Time) (int64, bool) {
	cleaned := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), " ", ""), "-", "")
	if len(cleaned) != totpDigits {
		return 0, false
	}
	for _, ch := range cleaned {
		if ch < '0' || ch > '9' {
			return 0, false
		}
	}
	base := now.Unix() / totpPeriod
	for delta := int64(-1); delta <= 1; delta++ {
		step := base + delta
		if step < 0 {
			continue
		}
		expected, err := totpCounter(secret, uint64(step))
		if err == nil && EqualConstantTime(expected, cleaned) {
			return step, true
		}
	}
	return 0, false
}

// VerifyTOTP checks a 6-digit code against the current, previous, and next 30-second windows.
func VerifyTOTP(secret, code string, now time.Time) bool {
	_, ok := VerifyTOTPAtStep(secret, code, now)
	return ok
}

const recoveryAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

func normalizeRecoveryCode(code string) string {
	s := strings.ToUpper(strings.TrimSpace(code))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

func hashRecoveryCodeWithPrefix(prefix, normalized string) string {
	sum := sha256.Sum256([]byte(prefix + normalized))
	return hex.EncodeToString(sum[:])
}

func hashRecoveryCode(normalized string) string {
	return hashRecoveryCodeWithPrefix("orbishub-recovery/v1:", normalized)
}

func GenerateRecoveryCodes(count int) (plain []string, hashes []string, err error) {
	if count <= 0 {
		count = 8
	}
	plain = make([]string, 0, count)
	hashes = make([]string, 0, count)
	buf := make([]byte, 8)
	for i := 0; i < count; i++ {
		if _, err = rand.Read(buf); err != nil {
			return nil, nil, err
		}
		var chars [8]byte
		for j, b := range buf {
			chars[j] = recoveryAlphabet[int(b)%len(recoveryAlphabet)]
		}
		raw := string(chars[:])
		plain = append(plain, raw[:4]+"-"+raw[4:])
		hashes = append(hashes, hashRecoveryCode(raw))
	}
	return plain, hashes, nil
}

// ConsumeRecoveryCode validates a one-time recovery code and returns the remaining hashes.
func ConsumeRecoveryCode(hashes []string, code string) (remaining []string, ok bool) {
	norm := normalizeRecoveryCode(code)
	if len(norm) < 6 {
		return hashes, false
	}
	target := hashRecoveryCode(norm)
	legacyTarget := hashRecoveryCodeWithPrefix("nodahub-recovery/v1:", norm)
	idx := -1
	for i, h := range hashes {
		if EqualConstantTime(h, target) || EqualConstantTime(h, legacyTarget) {
			idx = i
		}
	}
	if idx < 0 {
		return hashes, false
	}
	out := make([]string, 0, len(hashes)-1)
	out = append(out, hashes[:idx]...)
	out = append(out, hashes[idx+1:]...)
	return out, true
}
