package hub_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/orbishub/orbishub/internal/crypto"
	"github.com/orbishub/orbishub/internal/model"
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

	// Replaying the TOTP code already used during enable must be rejected.
	f.request("POST", "/api/auth/login/2fa", fmt.Sprintf(`{"challenge_token":%q,"code":%q}`, loginResp.ChallengeToken, code), 401, nil)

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

	// Regenerate recovery codes with next TOTP step (+30s within clock-skew window).
	nextCode, _ := crypto.TOTPCode(setupResp.Secret, time.Now().Add(30*time.Second))
	var regenResp struct {
		RecoveryCodes []string    `json:"recovery_codes"`
		Admin         model.Admin `json:"admin"`
	}
	f.request("POST", "/api/auth/2fa/recovery-codes", fmt.Sprintf(`{"current_password":"first-password","code":%q}`, nextCode), 200, &regenResp)
	if len(regenResp.RecoveryCodes) != 8 || regenResp.Admin.RecoveryCodesRemaining != 8 {
		t.Fatalf("unexpected regen response: %+v", regenResp)
	}
	// Replaying the same step again on recovery-codes must fail and record failed audit.
	f.request("POST", "/api/auth/2fa/recovery-codes", fmt.Sprintf(`{"current_password":"first-password","code":%q}`, nextCode), 400, nil)

	// Disable 2FA.
	f.request("POST", "/api/auth/2fa/disable", fmt.Sprintf(`{"current_password":"first-password","code":%q}`, regenResp.RecoveryCodes[0]), 200, nil)

	// Verify audit logs captured auth and write operations, plus filtering, pagination, and export.
	var logs []model.AuditLog
	f.request("GET", "/api/audit-logs?limit=50", "", 200, &logs)
	actions := map[string]bool{}
	for _, entry := range logs {
		actions[entry.Action] = true
	}
	for _, expected := range []string{"auth.login_failed", "auth.login", "auth.2fa_enable", "auth.2fa_failed", "auth.2fa_recovery_rotate", "node.create", "auth.2fa_disable"} {
		if !actions[expected] {
			t.Fatalf("expected audit action %q in %+v", expected, actions)
		}
	}

	// Category prefix + status filter.
	var failedAuth []model.AuditLog
	f.request("GET", "/api/audit-logs?action=auth.&status=failed&limit=50", "", 200, &failedAuth)
	if len(failedAuth) == 0 {
		t.Fatal("expected failed auth audit entries")
	}
	for _, entry := range failedAuth {
		if !strings.HasPrefix(entry.Action, "auth.") || entry.Status != "failed" {
			t.Fatalf("unexpected filtered audit entry: %+v", entry)
		}
	}

	// Cursor pagination with before_id.
	var page1, page2 []model.AuditLog
	f.request("GET", "/api/audit-logs?limit=2", "", 200, &page1)
	if len(page1) != 2 {
		t.Fatalf("expected 2 entries on page 1, got %d", len(page1))
	}
	f.request("GET", fmt.Sprintf("/api/audit-logs?limit=2&before_id=%d", page1[1].ID), "", 200, &page2)
	if len(page2) == 0 || page2[0].ID >= page1[1].ID {
		t.Fatalf("expected older entries on page 2, got %+v after %+v", page2, page1)
	}

	// Export CSV & JSON.
	csvBody := f.request("GET", "/api/audit-logs/export?format=csv&action=auth.", "", 200, nil)
	if !strings.HasPrefix(csvBody, "id,time_utc,actor,action,target,client_ip,status,detail,user_agent") || !strings.Contains(csvBody, "auth.2fa_enable") {
		t.Fatalf("unexpected audit CSV export: %s", csvBody)
	}
	var exported []model.AuditLog
	f.request("GET", "/api/audit-logs/export?format=json&status=failed", "", 200, &exported)
	if len(exported) == 0 {
		t.Fatal("expected JSON audit export entries")
	}
}
