package crypto

import (
	"strings"
	"testing"
	"time"
)

func TestTOTPAndRecoveryCodes(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	norm, err := NormalizeTOTPSecret(strings.ToLower(secret))
	if err != nil || norm != secret {
		t.Fatalf("normalize failed: %q err=%v", norm, err)
	}
	uri := TOTPURI("OrbisHub", "admin", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/OrbisHub:admin?") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected URI: %s", uri)
	}
	now := time.Unix(1700000015, 0)
	code, err := TOTPCode(secret, now)
	if err != nil || len(code) != 6 {
		t.Fatalf("unexpected code: %q err=%v", code, err)
	}
	if !VerifyTOTP(secret, code, now) {
		t.Fatal("expected current window code to verify")
	}
	if !VerifyTOTP(secret, code[:3]+" "+code[3:], now.Add(30*time.Second)) {
		t.Fatal("expected adjacent window code to verify")
	}
	if VerifyTOTP(secret, code, now.Add(90*time.Second)) {
		t.Fatal("expected expired window code to fail")
	}

	plain, hashes, err := GenerateRecoveryCodes(8)
	if err != nil || len(plain) != 8 || len(hashes) != 8 {
		t.Fatalf("recovery codes generation failed: %v", err)
	}
	rem, ok := ConsumeRecoveryCode(hashes, strings.ToLower(strings.ReplaceAll(plain[2], "-", "")))
	if !ok || len(rem) != 7 {
		t.Fatalf("expected recovery code to match once, ok=%v len=%d", ok, len(rem))
	}
	if _, again := ConsumeRecoveryCode(rem, plain[2]); again {
		t.Fatal("recovery code must not be reusable")
	}
}

func TestChallengeJWTRejectedByParseJWT(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	ch, err := IssueChallengeJWT(secret, 1, "admin", "sess", 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseJWT(secret, ch); err == nil {
		t.Fatal("ParseJWT must reject 2FA challenge tokens")
	}
	claims, err := ParseChallengeJWT(secret, ch)
	if err != nil || claims.AdminID != 1 || claims.Purpose != PurposeTwoFAChallenge {
		t.Fatalf("ParseChallengeJWT failed: %+v err=%v", claims, err)
	}
	normal, err := IssueJWT(secret, 1, "admin", "sess", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseChallengeJWT(secret, normal); err == nil {
		t.Fatal("ParseChallengeJWT must reject normal session tokens")
	}
}
