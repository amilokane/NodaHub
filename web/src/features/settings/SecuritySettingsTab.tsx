import { useMutation, useQuery } from "@tanstack/react-query";
import {
  CheckCircle2,
  Download,
  FileText,
  KeyRound,
  Lock,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  ShieldOff,
  XCircle,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type Admin,
  type AuditLog,
  api,
  client,
  downloadAuditLogs,
  useResource,
} from "../../api";
import { Credentials } from "../../components/Credentials";
import { CopyButton } from "../../components/common";
import { QRCodeSvg } from "../../components/common/QRCodeSvg";
import {
  Badge,
  Button,
  Card,
  Input,
  Label,
  Select,
  Skeleton,
} from "../../components/ui";
import { relativeTime } from "../../relativeTime";
import "./security.css";

interface Setup2FAResponse {
  secret: string;
  issuer: string;
  account: string;
  otpauth_uri: string;
}

const AUDIT_PAGE_SIZE = 50;

const auditActionCategories = [
  { value: "", labelKey: "auditLogs.filterAllActions" },
  { value: "auth.", labelKey: "auditLogs.catAuth" },
  { value: "node.", labelKey: "auditLogs.catNode" },
  { value: "inbound.", labelKey: "auditLogs.catInbound" },
  { value: "kernel.", labelKey: "auditLogs.catKernel" },
  { value: "user.", labelKey: "auditLogs.catUser" },
  { value: "fleet.", labelKey: "auditLogs.catFleet" },
  { value: "settings.", labelKey: "auditLogs.catSettings" },
  { value: "backup.", labelKey: "auditLogs.catBackup" },
] as const;

function downloadRecoveryCodesFile(username: string, codes: string[]) {
  const body = [
    "OrbisHub 2FA Recovery Codes",
    `Account: ${username}`,
    `Generated: ${new Date().toISOString()}`,
    "",
    ...codes,
    "",
    "Each recovery code can only be used once. Keep this file in a safe place.",
  ].join("\n");
  const blob = new Blob([body], { type: "text/plain;charset=utf-8" });
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = `orbishub-2fa-recovery-${username || "admin"}.txt`;
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(link.href), 1000);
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
  const [auditAction, setAuditAction] = useState("");
  const [auditStatus, setAuditStatus] = useState("");
  const [extraAudit, setExtraAudit] = useState<{
    key: string;
    items: AuditLog[];
    hasMore?: boolean;
  }>({ key: "", items: [] });
  const [loadingMore, setLoadingMore] = useState(false);
  const [exporting, setExporting] = useState<"csv" | "json" | null>(null);

  const filterKey = `${auditAction}|${auditStatus}|${auditQuery}`;
  const buildAuditParams = (extra?: Record<string, string>) => {
    const q = new URLSearchParams();
    if (auditAction) q.set("action", auditAction);
    if (auditStatus) q.set("status", auditStatus);
    if (auditQuery.trim()) q.set("q", auditQuery.trim());
    if (extra) {
      for (const [k, v] of Object.entries(extra)) q.set(k, v);
    }
    return q;
  };

  const auditLogs = useQuery({
    queryKey: ["audit-logs", auditAction, auditStatus, auditQuery],
    queryFn: async () => {
      const q = buildAuditParams({ limit: String(AUDIT_PAGE_SIZE) });
      const rows = await api<AuditLog[]>(`audit-logs?${q.toString()}`);
      setExtraAudit({
        key: filterKey,
        items: [],
        hasMore: rows.length >= AUDIT_PAGE_SIZE,
      });
      return rows;
    },
    staleTime: 10000,
  });

  const olderEntries = extraAudit.key === filterKey ? extraAudit.items : [];
  const hasMore =
    extraAudit.key === filterKey && extraAudit.hasMore !== undefined
      ? extraAudit.hasMore
      : (auditLogs.data?.length ?? 0) >= AUDIT_PAGE_SIZE;
  const combinedLogs = [...(auditLogs.data ?? []), ...olderEntries];
  const failedRecent = combinedLogs.filter((x) => x.status !== "ok").length;

  async function loadMoreAudit() {
    const last = combinedLogs[combinedLogs.length - 1];
    if (!last || loadingMore || !hasMore) return;
    setLoadingMore(true);
    try {
      const q = buildAuditParams({
        limit: String(AUDIT_PAGE_SIZE),
        before_id: String(last.id),
      });
      const rows = await api<AuditLog[]>(`audit-logs?${q.toString()}`);
      setExtraAudit((prev) => {
        const base = prev.key === filterKey ? prev.items : [];
        const seen = new Set([
          ...(auditLogs.data ?? []).map((x) => x.id),
          ...base.map((x) => x.id),
        ]);
        return {
          key: filterKey,
          items: [...base, ...rows.filter((x) => !seen.has(x.id))],
          hasMore: rows.length >= AUDIT_PAGE_SIZE,
        };
      });
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setLoadingMore(false);
    }
  }

  async function handleExport(format: "csv" | "json") {
    if (exporting) return;
    setExporting(format);
    try {
      await downloadAuditLogs(buildAuditParams({ format, limit: "1000" }));
      toast.success(t("auditLogs.exported"));
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setExporting(null);
    }
  }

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
  const recoveryLeft = admin.data?.recovery_codes_remaining ?? 0;
  const adminInitial = Array.from(
    admin.data?.username?.trim() || "A",
  )[0]?.toUpperCase();

  return (
    <div className="secPage">
      {/* Top Security Posture Hero Banner */}
      <Card
        className="settingsCard secHeroCard"
        data-protected={totpEnabled}
        aria-labelledby="settings-security-title"
      >
        {admin.data ? (
          <>
            <div className="secIdentity">
              <span className="secAvatar" aria-hidden="true">
                {adminInitial}
              </span>
              <div className="secIdentityText">
                <div className="secIdentityNameRow">
                  <strong id="settings-security-title">
                    {admin.data.username}
                  </strong>
                  <Badge className={totpEnabled ? "success" : "warning"}>
                    {totpEnabled ? (
                      <ShieldCheck size={12} aria-hidden="true" />
                    ) : (
                      <ShieldAlert size={12} aria-hidden="true" />
                    )}
                    {t(
                      totpEnabled
                        ? "securityUI.postureProtected"
                        : "securityUI.postureRecommended",
                    )}
                  </Badge>
                </div>
                <p className="secIdentityMeta">
                  {t("settingsUI.currentAdmin")} ·{" "}
                  {t("settingsUI.created", {
                    date: new Date(admin.data.created_at).toLocaleDateString(
                      i18n.language,
                    ),
                  })}
                </p>
              </div>
            </div>
            <dl className="secHeroMetrics">
              <div className="secMetricBox">
                <dt>{t("securityUI.metric2fa")}</dt>
                <dd data-tone={totpEnabled ? "success" : "warning"}>
                  {t(
                    totpEnabled
                      ? "security2fa.statusEnabled"
                      : "security2fa.statusDisabled",
                  )}
                </dd>
              </div>
              <div className="secMetricBox">
                <dt>{t("securityUI.metricRecovery")}</dt>
                <dd
                  data-tone={
                    !totpEnabled
                      ? undefined
                      : recoveryLeft <= 2
                        ? "warning"
                        : "success"
                  }
                >
                  {totpEnabled ? `${recoveryLeft} / 8` : "—"}
                </dd>
              </div>
              <div className="secMetricBox">
                <dt>{t("securityUI.metricEvents")}</dt>
                <dd data-tone={failedRecent > 0 ? "danger" : undefined}>
                  {combinedLogs.length}
                  {failedRecent > 0
                    ? ` (${t("securityUI.metricFailed", { count: failedRecent })})`
                    : ""}
                </dd>
              </div>
            </dl>
          </>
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
      </Card>

      {/* Two-Column Workbench: Password Management + TOTP 2FA */}
      <div className="secWorkbench">
        <Card
          className="settingsCard secPanelCard"
          aria-labelledby="settings-password-title"
        >
          <header className="secPanelHead">
            <div className="secPanelTitle">
              <span className="secIconTile info">
                <Lock size={16} aria-hidden="true" />
              </span>
              <div>
                <h2 id="settings-password-title">{t("change")}</h2>
                <p>{t("settingsUI.passwordHint")}</p>
              </div>
            </div>
          </header>
          <div className="secPasswordBody">
            <Credentials />
          </div>
        </Card>

        <Card
          className="settingsCard secPanelCard"
          aria-labelledby="settings-2fa-title"
        >
          <header className="secPanelHead">
            <div className="secPanelTitle">
              <span
                className={`secIconTile ${totpEnabled ? "success" : "warning"}`}
              >
                {totpEnabled ? (
                  <ShieldCheck size={16} aria-hidden="true" />
                ) : (
                  <ShieldOff size={16} aria-hidden="true" />
                )}
              </span>
              <div>
                <h2 id="settings-2fa-title">{t("security2fa.title")}</h2>
                <p>{t("security2fa.desc")}</p>
              </div>
            </div>
            <Badge className={totpEnabled ? "success" : ""}>
              {t(
                totpEnabled
                  ? "security2fa.statusEnabled"
                  : "security2fa.statusDisabled",
              )}
            </Badge>
          </header>

          {recoveryCodes && (
            <section
              className="secRecoveryPanel"
              aria-label={t("security2fa.recoveryTitle")}
            >
              <header>
                <KeyRound size={15} aria-hidden="true" />
                <span>{t("security2fa.recoveryTitle")}</span>
              </header>
              <p>{t("security2fa.recoveryHint")}</p>
              <div className="secRecoveryGrid">
                {recoveryCodes.map((rc) => (
                  <code key={rc} className="secRecoveryCode">
                    {rc}
                  </code>
                ))}
              </div>
              <div className="row wrap">
                <CopyButton
                  value={recoveryCodes.join("\n")}
                  label={t("security2fa.copyRecovery")}
                />
                <Button
                  className="subtle sm"
                  onClick={() =>
                    downloadRecoveryCodesFile(
                      admin.data?.username ?? "admin",
                      recoveryCodes,
                    )
                  }
                >
                  <Download size={14} aria-hidden="true" />
                  {t("securityUI.downloadRecovery")}
                </Button>
                <Button
                  className="ghost sm"
                  onClick={() => setRecoveryCodes(null)}
                >
                  {t("close")}
                </Button>
              </div>
            </section>
          )}

          {!totpEnabled && !setupData && (
            <>
              <ol className="sec2FASteps">
                <li>
                  <span className="sec2FAStepNum">1</span>
                  <span>{t("securityUI.stepScan")}</span>
                </li>
                <li>
                  <span className="sec2FAStepNum">2</span>
                  <span>{t("securityUI.stepVerify")}</span>
                </li>
                <li>
                  <span className="sec2FAStepNum">3</span>
                  <span>{t("securityUI.stepBackup")}</span>
                </li>
              </ol>
              <div>
                <Button
                  className="primary"
                  disabled={startSetup.isPending}
                  onClick={() => startSetup.mutate()}
                >
                  <KeyRound size={14} aria-hidden="true" />
                  {t("security2fa.setupButton")}
                </Button>
              </div>
            </>
          )}

          {!totpEnabled && setupData && (
            <form
              className="sec2FASetupGrid"
              onSubmit={(e) => {
                e.preventDefault();
                enable2FA.mutate();
              }}
            >
              <div className="secQrRow">
                <div className="secQrFrame">
                  <QRCodeSvg value={setupData.otpauth_uri} />
                </div>
                <div className="secSecretBox">
                  <small>{t("security2fa.scanHint")}</small>
                  <Label>{t("security2fa.manualSecret")}</Label>
                  <div className="secSecretChip">
                    <code>{setupData.secret}</code>
                    <CopyButton value={setupData.secret} />
                  </div>
                </div>
              </div>
              <div className="secInlineForm">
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
                <div className="row">
                  <Button
                    className="primary sm"
                    type="submit"
                    disabled={enable2FA.isPending || !password || !code.trim()}
                  >
                    {t(
                      enable2FA.isPending
                        ? "loading"
                        : "security2fa.confirmEnable",
                    )}
                  </Button>
                  <Button
                    className="ghost sm"
                    onClick={() => setSetupData(null)}
                  >
                    {t("cancel")}
                  </Button>
                </div>
              </div>
            </form>
          )}

          {totpEnabled && (
            <>
              <div
                className="sec2FAProtectedBanner"
                data-low={recoveryLeft <= 2}
              >
                <div>
                  <strong>{t("securityUI.totpActiveTitle")}</strong>
                  <small>
                    {t("security2fa.recoveryRemaining", {
                      count: recoveryLeft,
                    })}
                  </small>
                </div>
                <Badge className={recoveryLeft <= 2 ? "warning" : "success"}>
                  {recoveryLeft} / 8
                </Badge>
              </div>
              {!manageMode ? (
                <div className="row wrap">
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
                  className="secInlineForm"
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
            </>
          )}
        </Card>
      </div>

      {/* Audit Logs Card */}
      <Card
        className="settingsCard secPanelCard"
        aria-labelledby="settings-audit-title"
      >
        <header className="secPanelHead">
          <div className="secPanelTitle">
            <span className="secIconTile">
              <FileText size={16} aria-hidden="true" />
            </span>
            <div>
              <h2 id="settings-audit-title">{t("auditLogs.title")}</h2>
              <p>{t("auditLogs.desc")}</p>
            </div>
          </div>
          <div className="secAuditHeadActions">
            <Button
              className="subtle sm"
              disabled={exporting !== null}
              onClick={() => void handleExport("csv")}
            >
              <Download size={14} aria-hidden="true" />
              {t("auditLogs.exportCsv")}
            </Button>
            <Button
              className="subtle sm"
              disabled={exporting !== null}
              onClick={() => void handleExport("json")}
            >
              <Download size={14} aria-hidden="true" />
              {t("auditLogs.exportJson")}
            </Button>
            <Button
              className="subtle sm"
              disabled={auditLogs.isFetching}
              onClick={() => void auditLogs.refetch()}
            >
              <RefreshCw size={14} aria-hidden="true" />
              {t("refresh")}
            </Button>
          </div>
        </header>

        <fieldset className="secAuditPills" aria-label={t("auditLogs.action")}>
          {auditActionCategories.map((cat) => (
            <button
              type="button"
              key={cat.value || "all"}
              className="secAuditPill"
              aria-pressed={auditAction === cat.value}
              onClick={() => setAuditAction(cat.value)}
            >
              {t(cat.labelKey)}
            </button>
          ))}
        </fieldset>

        <div className="secAuditFilters">
          <Select
            aria-label={t("auditLogs.status")}
            value={auditStatus}
            onChange={(e) => setAuditStatus(e.target.value)}
          >
            <option value="">{t("auditLogs.filterAllStatuses")}</option>
            <option value="ok">{t("auditLogs.ok")}</option>
            <option value="failed">{t("auditLogs.failed")}</option>
          </Select>
          <Input
            className="secAuditSearch"
            value={auditQuery}
            onChange={(e) => setAuditQuery(e.target.value)}
            placeholder={t("auditLogs.searchPlaceholder")}
          />
        </div>

        {auditLogs.isPending ? (
          <Skeleton />
        ) : !combinedLogs.length ? (
          <div className="secAuditEmpty">
            <FileText size={20} aria-hidden="true" />
            <p>{t("auditLogs.empty")}</p>
          </div>
        ) : (
          <>
            <div className="secAuditTableWrap">
              <table
                className="secAuditTable"
                aria-label={t("auditLogs.title")}
              >
                <thead>
                  <tr>
                    <th scope="col">{t("auditLogs.time")}</th>
                    <th scope="col">{t("auditLogs.actor")}</th>
                    <th scope="col">{t("auditLogs.action")}</th>
                    <th scope="col">{t("auditLogs.target")}</th>
                    <th scope="col">{t("auditLogs.ip")}</th>
                    <th scope="col">{t("auditLogs.status")}</th>
                  </tr>
                </thead>
                <tbody>
                  {combinedLogs.map((entry) => {
                    const dt = new Date(entry.created_at * 1000);
                    const actionKey = entry.action.replace(/\./g, "_");
                    const actionTitle = t(
                      `auditLogs.actionNames.${actionKey}`,
                      {
                        defaultValue: entry.action,
                      },
                    );
                    return (
                      <tr key={entry.id}>
                        <td className="secAuditTime">
                          <time
                            dateTime={dt.toISOString()}
                            title={dt.toLocaleString(i18n.language)}
                          >
                            {dt.toLocaleString(i18n.language, {
                              month: "2-digit",
                              day: "2-digit",
                              hour: "2-digit",
                              minute: "2-digit",
                              second: "2-digit",
                            })}
                          </time>
                          <small>
                            {relativeTime(dt.getTime(), i18n.language)}
                          </small>
                        </td>
                        <td>{entry.actor || "—"}</td>
                        <td className="secAuditEvent">
                          <strong>{actionTitle}</strong>
                          {actionTitle !== entry.action && (
                            <code>{entry.action}</code>
                          )}
                        </td>
                        <td className="secAuditTarget">
                          <code>{entry.target || "—"}</code>
                          {entry.detail && (
                            <div className="secAuditDetail">{entry.detail}</div>
                          )}
                        </td>
                        <td className="font-mono tabular-nums">
                          {entry.client_ip || "—"}
                        </td>
                        <td>
                          <Badge
                            className={`secAuditStatus ${
                              entry.status === "ok" ? "success" : "danger"
                            }`}
                          >
                            {entry.status === "ok" ? (
                              <CheckCircle2 size={12} aria-hidden="true" />
                            ) : (
                              <XCircle size={12} aria-hidden="true" />
                            )}
                            {entry.status === "ok"
                              ? t("auditLogs.ok")
                              : t("auditLogs.failed")}
                          </Badge>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            {hasMore && (
              <div className="secAuditFooter">
                <Button
                  className="subtle sm"
                  disabled={loadingMore}
                  onClick={() => void loadMoreAudit()}
                >
                  {t(loadingMore ? "loading" : "auditLogs.loadMore")}
                </Button>
              </div>
            )}
          </>
        )}
      </Card>
    </div>
  );
}
