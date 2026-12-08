import { useMutation, useQuery } from "@tanstack/react-query";
import {
  FileText,
  KeyRound,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  UserRound,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { type Admin, type AuditLog, api, client, useResource } from "../../api";
import { Credentials } from "../../components/Credentials";
import { CopyButton } from "../../components/common";
import { QRCodeSvg } from "../../components/common/QRCodeSvg";
import {
  Badge,
  Button,
  Card,
  Input,
  Label,
  Skeleton,
} from "../../components/ui";

interface Setup2FAResponse {
  secret: string;
  issuer: string;
  account: string;
  otpauth_uri: string;
}

export function SecuritySettingsTab() {
  const { t, i18n } = useTranslation();
  const admin = useResource<Admin>("auth/me");
  const [setupData, setSetupData] = useState<Setup2FAResponse | null>(null);
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [manageMode, setManageMode] = useState<"disable" | "regen" | null>(
    null,
  );
  const [auditQuery, setAuditQuery] = useState("");

  const auditLogs = useQuery({
    queryKey: ["audit-logs", auditQuery],
    queryFn: () => {
      const q = new URLSearchParams({ limit: "60" });
      if (auditQuery.trim()) q.set("q", auditQuery.trim());
      return api<AuditLog[]>(`audit-logs?${q.toString()}`);
    },
    staleTime: 10000,
  });

  const startSetup = useMutation({
    mutationFn: () => api<Setup2FAResponse>("auth/2fa/setup", "POST"),
    onSuccess: (data) => {
      setSetupData(data);
      setPassword("");
      setCode("");
      setRecoveryCodes(null);
    },
    onError: (e) => toast.error(e.message),
  });

  const enable2FA = useMutation({
    mutationFn: () =>
      api<{ recovery_codes: string[]; admin: Admin }>(
        "auth/2fa/enable",
        "POST",
        {
          current_password: password,
          secret: setupData?.secret,
          code: code.trim(),
        },
      ),
    onSuccess: (res) => {
      client.setQueryData(["auth/me"], res.admin);
      setSetupData(null);
      setPassword("");
      setCode("");
      setRecoveryCodes(res.recovery_codes);
      void client.invalidateQueries({ queryKey: ["audit-logs"] });
      toast.success(t("security2fa.enabledSuccess"));
    },
    onError: (e) => toast.error(e.message),
  });

  const disable2FA = useMutation({
    mutationFn: () =>
      api<{ admin: Admin }>("auth/2fa/disable", "POST", {
        current_password: password,
        code: code.trim(),
      }),
    onSuccess: (res) => {
      client.setQueryData(["auth/me"], res.admin);
      setManageMode(null);
      setPassword("");
      setCode("");
      setRecoveryCodes(null);
      void client.invalidateQueries({ queryKey: ["audit-logs"] });
      toast.success(t("security2fa.disabledSuccess"));
    },
    onError: (e) => toast.error(e.message),
  });

  const regenCodes = useMutation({
    mutationFn: () =>
      api<{ recovery_codes: string[]; admin: Admin }>(
        "auth/2fa/recovery-codes",
        "POST",
        { current_password: password, code: code.trim() },
      ),
    onSuccess: (res) => {
      client.setQueryData(["auth/me"], res.admin);
      setManageMode(null);
      setPassword("");
      setCode("");
      setRecoveryCodes(res.recovery_codes);
      void client.invalidateQueries({ queryKey: ["audit-logs"] });
      toast.success(t("security2fa.recoveryRegenerated"));
    },
    onError: (e) => toast.error(e.message),
  });

  const totpEnabled = !!admin.data?.totp_enabled;

  return (
    <div className="settingsStack">
      <Card className="settingsCard" aria-labelledby="settings-security-title">
        <header className="settingsCardHeader">
          <h2 id="settings-security-title">{t("settingsUI.tabs.security")}</h2>
        </header>
        {admin.data ? (
          <div className="settingsIdentity">
            <span className="settingsAvatar">
              <UserRound size={20} aria-hidden="true" />
            </span>
            <div>
              <small>{t("settingsUI.currentAdmin")}</small>
              <strong>{admin.data.username}</strong>
              <p>
                {t("settingsUI.created", {
                  date: new Date(admin.data.created_at).toLocaleDateString(
                    i18n.language,
                  ),
                })}
              </p>
            </div>
          </div>
        ) : admin.error ? (
          <div className="settingsIdentity">
            <p className="settingsFieldError" role="alert">
              {admin.error.message}
            </p>
            <Button className="subtle sm" onClick={() => void admin.refetch()}>
              {t("retry")}
            </Button>
          </div>
        ) : (
          <Skeleton />
        )}
        <section
          className="settingsPassword"
          aria-labelledby="settings-password-title"
        >
          <header className="settingsCardHeader">
            <h3 id="settings-password-title">{t("change")}</h3>
            <p>{t("settingsUI.passwordHint")}</p>
          </header>
          <Credentials />
        </section>
      </Card>

      <Card className="settingsCard" aria-labelledby="settings-2fa-title">
        <header className="settingsCardHeader">
          <div
            className="row"
            style={{ justifyContent: "space-between", alignItems: "center" }}
          >
            <h2 id="settings-2fa-title">
              <ShieldCheck
                size={18}
                aria-hidden="true"
                style={{ verticalAlign: "-3px", marginRight: 6 }}
              />
              {t("security2fa.title")}
            </h2>
            <Badge className={totpEnabled ? "success" : ""}>
              {t(
                totpEnabled
                  ? "security2fa.statusEnabled"
                  : "security2fa.statusDisabled",
              )}
            </Badge>
          </div>
          <p>{t("security2fa.desc")}</p>
        </header>

        {recoveryCodes && (
          <div
            className="stack"
            style={{
              padding: 14,
              borderRadius: 10,
              border: "1px solid var(--border)",
              background: "var(--surface-subtle, var(--panel-2))",
            }}
          >
            <strong>{t("security2fa.recoveryTitle")}</strong>
            <p className="muted" style={{ margin: 0 }}>
              {t("security2fa.recoveryHint")}
            </p>
            <div
              style={{
                display: "grid",
                gridTemplateColumns: "repeat(auto-fill, minmax(120px, 1fr))",
                gap: 8,
              }}
            >
              {recoveryCodes.map((rc) => (
                <code
                  key={rc}
                  style={{
                    padding: "6px 8px",
                    textAlign: "center",
                    borderRadius: 6,
                    background: "var(--bg)",
                  }}
                >
                  {rc}
                </code>
              ))}
            </div>
            <div className="row">
              <CopyButton
                value={recoveryCodes.join("\n")}
                label={t("security2fa.copyRecovery")}
              />
              <Button
                className="ghost sm"
                onClick={() => setRecoveryCodes(null)}
              >
                {t("close")}
              </Button>
            </div>
          </div>
        )}

        {!totpEnabled && !setupData && (
          <div>
            <Button
              className="primary sm"
              disabled={startSetup.isPending}
              onClick={() => startSetup.mutate()}
            >
              <KeyRound size={14} aria-hidden="true" />
              {t("security2fa.setupButton")}
            </Button>
          </div>
        )}

        {!totpEnabled && setupData && (
          <form
            className="stack"
            onSubmit={(e) => {
              e.preventDefault();
              enable2FA.mutate();
            }}
          >
            <p className="muted" style={{ margin: 0 }}>
              {t("security2fa.scanHint")}
            </p>
            <div
              className="row"
              style={{ gap: 18, alignItems: "center", flexWrap: "wrap" }}
            >
              <div
                style={{
                  padding: 10,
                  background: "#fff",
                  borderRadius: 10,
                  display: "inline-flex",
                  width: 180,
                }}
              >
                <QRCodeSvg value={setupData.otpauth_uri} />
              </div>
              <div className="stack" style={{ flex: 1, minWidth: 220 }}>
                <Label>{t("security2fa.manualSecret")}</Label>
                <div className="row" style={{ alignItems: "center", gap: 8 }}>
                  <code style={{ wordBreak: "break-all", fontSize: 13 }}>
                    {setupData.secret}
                  </code>
                  <CopyButton value={setupData.secret} />
                </div>
                <Label htmlFor="totp-enable-pass">
                  {t("current_password")}
                </Label>
                <Input
                  id="totp-enable-pass"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  autoComplete="current-password"
                  required
                />
                <Label htmlFor="totp-enable-code">
                  {t("security2fa.codeLabel")}
                </Label>
                <Input
                  id="totp-enable-code"
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  placeholder="123456"
                  autoComplete="one-time-code"
                  required
                />
              </div>
            </div>
            <div className="row">
              <Button
                className="primary sm"
                type="submit"
                disabled={enable2FA.isPending || !password || !code.trim()}
              >
                {t(
                  enable2FA.isPending ? "loading" : "security2fa.confirmEnable",
                )}
              </Button>
              <Button className="ghost sm" onClick={() => setSetupData(null)}>
                {t("cancel")}
              </Button>
            </div>
          </form>
        )}

        {totpEnabled && (
          <div className="stack">
            <p className="muted" style={{ margin: 0 }}>
              {t("security2fa.recoveryRemaining", {
                count: admin.data?.recovery_codes_remaining ?? 0,
              })}
            </p>
            {!manageMode ? (
              <div className="row" style={{ flexWrap: "wrap" }}>
                <Button
                  className="subtle sm"
                  onClick={() => {
                    setManageMode("regen");
                    setPassword("");
                    setCode("");
                  }}
                >
                  <RefreshCw size={14} aria-hidden="true" />
                  {t("security2fa.regenerateRecovery")}
                </Button>
                <Button
                  className="danger sm"
                  onClick={() => {
                    setManageMode("disable");
                    setPassword("");
                    setCode("");
                  }}
                >
                  <ShieldAlert size={14} aria-hidden="true" />
                  {t("security2fa.disableButton")}
                </Button>
              </div>
            ) : (
              <form
                className="stack"
                onSubmit={(e) => {
                  e.preventDefault();
                  if (manageMode === "disable") disable2FA.mutate();
                  else regenCodes.mutate();
                }}
              >
                <Label htmlFor="totp-manage-pass">
                  {t("current_password")}
                </Label>
                <Input
                  id="totp-manage-pass"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  autoComplete="current-password"
                  required
                />
                <Label htmlFor="totp-manage-code">
                  {t("security2fa.codeLabel")}
                </Label>
                <Input
                  id="totp-manage-code"
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  placeholder={t("security2fa.codePlaceholder")}
                  autoComplete="one-time-code"
                  required
                />
                <div className="row">
                  <Button
                    type="submit"
                    className={
                      manageMode === "disable" ? "danger sm" : "primary sm"
                    }
                    disabled={
                      disable2FA.isPending ||
                      regenCodes.isPending ||
                      !password ||
                      !code.trim()
                    }
                  >
                    {t(
                      manageMode === "disable"
                        ? "security2fa.confirmDisable"
                        : "security2fa.regenerateRecovery",
                    )}
                  </Button>
                  <Button
                    className="ghost sm"
                    onClick={() => setManageMode(null)}
                  >
                    {t("cancel")}
                  </Button>
                </div>
              </form>
            )}
          </div>
        )}
      </Card>

      <Card className="settingsCard" aria-labelledby="settings-audit-title">
        <header className="settingsCardHeader">
          <div
            className="row"
            style={{
              justifyContent: "space-between",
              alignItems: "center",
              gap: 10,
              flexWrap: "wrap",
            }}
          >
            <h2 id="settings-audit-title">
              <FileText
                size={18}
                aria-hidden="true"
                style={{ verticalAlign: "-3px", marginRight: 6 }}
              />
              {t("auditLogs.title")}
            </h2>
            <div className="row" style={{ gap: 8 }}>
              <Input
                value={auditQuery}
                onChange={(e) => setAuditQuery(e.target.value)}
                placeholder={t("auditLogs.searchPlaceholder")}
                style={{ maxWidth: 220 }}
              />
              <Button
                className="subtle sm"
                disabled={auditLogs.isFetching}
                onClick={() => void auditLogs.refetch()}
              >
                <RefreshCw size={14} aria-hidden="true" />
                {t("refresh")}
              </Button>
            </div>
          </div>
          <p>{t("auditLogs.desc")}</p>
        </header>

        {auditLogs.isPending ? (
          <Skeleton />
        ) : !auditLogs.data?.length ? (
          <p className="muted">{t("auditLogs.empty")}</p>
        ) : (
          <div className="managementTableWrap">
            <table
              className="managementTable"
              aria-label={t("auditLogs.title")}
            >
              <thead>
                <tr>
                  <th>{t("auditLogs.time")}</th>
                  <th>{t("auditLogs.actor")}</th>
                  <th>{t("auditLogs.action")}</th>
                  <th>{t("auditLogs.target")}</th>
                  <th>{t("auditLogs.ip")}</th>
                  <th>{t("auditLogs.status")}</th>
                </tr>
              </thead>
              <tbody>
                {auditLogs.data.map((entry) => (
                  <tr key={entry.id}>
                    <td
                      className="tabular-nums"
                      style={{ whiteSpace: "nowrap" }}
                    >
                      {new Date(entry.created_at * 1000).toLocaleString(
                        i18n.language,
                      )}
                    </td>
                    <td>{entry.actor || "—"}</td>
                    <td>
                      <code>{entry.action}</code>
                    </td>
                    <td title={entry.detail}>
                      <span>{entry.target || "—"}</span>
                    </td>
                    <td className="tabular-nums">{entry.client_ip || "—"}</td>
                    <td>
                      <Badge
                        className={entry.status === "ok" ? "success" : "danger"}
                      >
                        {entry.status === "ok"
                          ? t("auditLogs.ok")
                          : t("auditLogs.failed")}
                      </Badge>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
