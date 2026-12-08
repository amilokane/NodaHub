package hub_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/nodahub/nodahub/internal/crypto"
	"github.com/nodahub/nodahub/internal/model"
)

func TestSecurity2FAAndAudit(t *testing.T) {
	f := setup(t)
	f.login("wrong-pass", 401)
	f.login("first-password", 200)

	var setupResp struct {
		Secret     string `json:"secret"`
		OTPAuthURI string `json:"otpauth_uri"`
	}
	f.request("POST", "/api/auth/2fa/setup", "", 200, &setupResp)
	if setupResp.Secret == "" || !strings.HasPrefix(setupResp.OTPAuthURI, "otpauth://totp/") {
		t.Fatalf("unexpected setup response: %+v", setupResp)
	}

	code, err := crypto.TOTPCode(setupResp.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var enableResp struct {
		Status        string      `json:"status"`
		RecoveryCodes []string    `json:"recovery_codes"`
		Admin         model.Admin `json:"admin"`
	}
	f.request("POST", "/api/auth/2fa/enable", fmt.Sprintf(`{"current_password":"first-password","secret":%q,"code":%q}`, setupResp.Secret, code), 200, &enableResp)
	if !enableResp.Admin.TOTPEnabled || len(enableResp.RecoveryCodes) != 8 || enableResp.Admin.RecoveryCodesRemaining != 8 {
		t.Fatalf("unexpected enable response: %+v", enableResp)
	}

	// Ensure secrets are not leaked on /api/auth/me.
	meRaw := f.request("GET", "/api/auth/me", "", 200, nil)
	if strings.Contains(meRaw, setupResp.Secret) {
		t.Fatalf("TOTP secret leaked in /api/auth/me: %s", meRaw)
	}

	// Password login should now require 2FA challenge.
	f.token = ""
	var loginResp struct {
		Requires2FA    bool   `json:"requires_2fa"`
		ChallengeToken string `json:"challenge_token"`
		Token          string `json:"token"`
	}
	f.request("POST", "/api/auth/login", `{"username":"root","password":"first-password"}`, 200, &loginResp)
	if !loginResp.Requires2FA || loginResp.ChallengeToken == "" || loginResp.Token != "" {
		t.Fatalf("expected 2FA challenge, got: %+v", loginResp)
	}

	// Challenge token must NOT authenticate protected API routes.
	f.token = loginResp.ChallengeToken
	f.request("GET", "/api/nodes", "", 401, nil)
	f.token = ""

	// Invalid TOTP fails.
	f.request("POST", "/api/auth/login/2fa", fmt.Sprintf(`{"challenge_token":%q,"code":"000000"}`, loginResp.ChallengeToken), 401, nil)

	// Valid recovery code succeeds once and decrements remaining count.
	var twoFAResp struct {
		Token            string      `json:"token"`
		UsedRecoveryCode bool        `json:"used_recovery_code"`
		Admin            model.Admin `json:"admin"`
	}
	f.request("POST", "/api/auth/login/2fa", fmt.Sprintf(`{"challenge_token":%q,"code":%q}`, loginResp.ChallengeToken, enableResp.RecoveryCodes[0]), 200, &twoFAResp)
	if twoFAResp.Token == "" || !twoFAResp.UsedRecoveryCode || twoFAResp.Admin.RecoveryCodesRemaining != 7 {
		t.Fatalf("unexpected 2FA recovery response: %+v", twoFAResp)
	}
	// Reusing the same recovery code must fail.
	f.request("POST", "/api/auth/login/2fa", fmt.Sprintf(`{"challenge_token":%q,"code":%q}`, loginResp.ChallengeToken, enableResp.RecoveryCodes[0]), 401, nil)

	// Logged in with valid session token: create a node to test audit middleware.
	f.token = twoFAResp.Token
	f.request("POST", "/api/nodes", `{"name":"audit-node","host":"1.2.3.4"}`, 201, nil)

	// Regenerate recovery codes with fresh TOTP.
	code, _ = crypto.TOTPCode(setupResp.Secret, time.Now())
	var regenResp struct {
		RecoveryCodes []string    `json:"recovery_codes"`
		Admin         model.Admin `json:"admin"`
	}
	f.request("POST", "/api/auth/2fa/recovery-codes", fmt.Sprintf(`{"current_password":"first-password","code":%q}`, code), 200, &regenResp)
	if len(regenResp.RecoveryCodes) != 8 || regenResp.Admin.RecoveryCodesRemaining != 8 {
		t.Fatalf("unexpected regen response: %+v", regenResp)
	}

	// Disable 2FA.
	f.request("POST", "/api/auth/2fa/disable", fmt.Sprintf(`{"current_password":"first-password","code":%q}`, regenResp.RecoveryCodes[0]), 200, nil)

	// Verify audit logs captured auth and write operations.
	var logs []model.AuditLog
	f.request("GET", "/api/audit-logs?limit=50", "", 200, &logs)
	actions := map[string]bool{}
	for _, entry := range logs {
		actions[entry.Action] = true
	}
	for _, expected := range []string{"auth.login_failed", "auth.login", "auth.2fa_enable", "auth.2fa_failed", "node.create", "auth.2fa_disable"} {
		if !actions[expected] {
			t.Fatalf("expected audit action %q in %+v", expected, actions)
		}
	}
}
