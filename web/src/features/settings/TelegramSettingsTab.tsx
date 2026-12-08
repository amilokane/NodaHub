import { useQuery } from "@tanstack/react-query";
import {
  Bell,
  Code2,
  Eye,
  EyeOff,
  MessageSquareText,
  RefreshCw,
  Send,
} from "lucide-react";
import { Fragment, type ReactNode, useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type NotificationLog,
  type NotificationPreview,
  type Settings,
  type TelegramConfig,
  api,
  client,
  useResource,
} from "../../api";
import {
  Badge,
  Button,
  Card,
  Input,
  Label,
  Skeleton,
  Switch,
} from "../../components/ui";
import "./telegram.css";

const logPath = "notifications/logs?limit=50";
const rules = [
  "host_offline",
  "latency_alert",
  "quota_alert",
  "expiry_alert",
  "ddns_alert",
  "cert_alert",
] as const;
const eventTypes = [
  "host_offline",
  "host_online",
  "latency_alert",
  "quota_alert",
  "expiry_alert",
  "ddns_change",
  "ddns_error",
  "cert_renew_failed",
  "test",
] as const;
const thresholds = [
  { name: "cooldown_minutes", min: 1, max: 1440, unit: "minutes" },
  { name: "latency_threshold_ms", min: 10, max: undefined, unit: "ms" },
  { name: "loss_threshold_pct", min: 1, max: 100, unit: "percent" },
  { name: "quota_threshold_pct", min: 1, max: 100, unit: "percent" },
] as const;

function decodeEntities(raw: string): string {
  return raw
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&#34;/g, '"')
    .replace(/&amp;/g, "&");
}

function renderLines(text: string, keyPrefix: string): ReactNode[] {
  const parts = decodeEntities(text).split("\n");
  const out: ReactNode[] = [];
  let seq = 0;
  for (const part of parts) {
    if (seq > 0) out.push(<br key={`${keyPrefix}-br-${seq}`} />);
    if (part) {
      out.push(<Fragment key={`${keyPrefix}-t-${seq}`}>{part}</Fragment>);
    }
    seq++;
  }
  return out;
}

// Safe recursive parser for the strict Telegram HTML subset (b, i, code, blockquote, a).
function renderTelegramHTML(input: string, keyPrefix = "tg"): ReactNode[] {
  const nodes: ReactNode[] = [];
  const tagRe =
    /<(b|i|code|blockquote)>([\s\S]*?)<\/\1>|<a\s+href="([^"]+)">([\s\S]*?)<\/a>/g;
  let lastIndex = 0;
  let seq = 0;
  for (const match of input.matchAll(tagRe)) {
    const start = match.index ?? 0;
    if (start > lastIndex) {
      nodes.push(
        ...renderLines(
          input.slice(lastIndex, start),
          `${keyPrefix}-p-${seq++}`,
        ),
      );
    }
    const key = `${keyPrefix}-n-${seq++}`;
    if (match[1]) {
      const tag = match[1];
      const inner = match[2] ?? "";
      if (tag === "b") {
        nodes.push(<strong key={key}>{renderTelegramHTML(inner, key)}</strong>);
      } else if (tag === "i") {
        nodes.push(<em key={key}>{renderTelegramHTML(inner, key)}</em>);
      } else if (tag === "code") {
        nodes.push(<code key={key}>{decodeEntities(inner)}</code>);
      } else if (tag === "blockquote") {
        nodes.push(
          <blockquote key={key} className="telegramQuote">
            {renderTelegramHTML(inner, key)}
          </blockquote>,
        );
      }
    } else if (match[3] !== undefined) {
      const href = decodeEntities(match[3]);
      const safeHref = /^https?:\/\//i.test(href) ? href : undefined;
      nodes.push(
        <a
          key={key}
          href={safeHref}
          target="_blank"
          rel="noopener noreferrer"
          className="telegramPreviewLink"
        >
          {renderTelegramHTML(match[4] ?? "", key)}
        </a>,
      );
    }
    lastIndex = start + match[0].length;
  }
  if (lastIndex < input.length) {
    nodes.push(...renderLines(input.slice(lastIndex), `${keyPrefix}-tail`));
  }
  return nodes;
}

function NotificationPreviewCard({
  latencyMs,
  lossPct,
  quotaPct,
}: {
  latencyMs: number;
  lossPct: number;
  quotaPct: number;
}) {
  const { t } = useTranslation();
  const [selected, setSelected] = useState<string>("quota_alert");
  const [showSource, setShowSource] = useState(false);

  const safeLat =
    Number.isFinite(latencyMs) && latencyMs >= 10 ? latencyMs : 300;
  const safeLoss =
    Number.isFinite(lossPct) && lossPct >= 1 && lossPct <= 100 ? lossPct : 30;
  const safeQuota =
    Number.isFinite(quotaPct) && quotaPct >= 1 && quotaPct <= 100
      ? quotaPct
      : 80;

  const previews = useQuery({
    queryKey: ["notifications-preview", safeLat, safeLoss, safeQuota],
    queryFn: () =>
      api<NotificationPreview[]>(
        `notifications/preview?latency_threshold_ms=${safeLat}&loss_threshold_pct=${safeLoss}&quota_threshold_pct=${safeQuota}`,
      ),
    staleTime: 30000,
  });

  const list = previews.data ?? [];
  const active = list.find((item) => item.event_type === selected) ?? list[0];

  return (
    <Card className="settingsCard">
      <header className="settingsCardHeader telegramLogHeader">
        <div>
          <h2 id="telegram-preview-title">
            {t("telegramSettings.preview.title")}
          </h2>
          <p>{t("telegramSettings.preview.desc")}</p>
        </div>
        <Button
          className="ghost sm"
          onClick={() => setShowSource((v) => !v)}
          disabled={!active}
        >
          {showSource ? (
            <MessageSquareText size={14} aria-hidden="true" />
          ) : (
            <Code2 size={14} aria-hidden="true" />
          )}
          {t(
            showSource
              ? "telegramSettings.preview.hideSource"
              : "telegramSettings.preview.showSource",
          )}
        </Button>
      </header>
      {previews.error && (
        <p className="settingsFieldError" role="alert">
          {t("telegramSettings.preview.error", {
            detail: previews.error.message,
          })}
        </p>
      )}
      {previews.isPending && <Skeleton />}
      {list.length > 0 && active && (
        <div className="telegramPreviewWrap">
          <div
            className="telegramPreviewPills"
            role="tablist"
            aria-label={t("telegramSettings.preview.title")}
          >
            {list.map((item) => (
              <button
                type="button"
                role="tab"
                key={item.event_type}
                aria-selected={active.event_type === item.event_type}
                className="telegramPreviewPill"
                onClick={() => setSelected(item.event_type)}
              >
                {item.label}
              </button>
            ))}
          </div>
          <div className="telegramChatCanvas">
            <article className="telegramBubble">
              <header className="telegramBubbleHead">
                <span className="telegramBotAvatar" aria-hidden="true">
                  O
                </span>
                <div className="telegramBotMeta">
                  <strong>{t("telegramSettings.preview.botName")}</strong>
                  <Badge className="info">
                    {t("telegramSettings.preview.formatBadge")}
                  </Badge>
                </div>
              </header>
              {showSource ? (
                <pre className="telegramBubbleSource">
                  <code>{active.html}</code>
                </pre>
              ) : (
                <div className="telegramBubbleBody">
                  {renderTelegramHTML(active.html, active.event_type)}
                </div>
              )}
            </article>
          </div>
        </div>
      )}
    </Card>
  );
}

function NotificationLogs() {
  const { t, i18n } = useTranslation();
  const logs = useResource<NotificationLog[]>(logPath);
  const time = new Intl.DateTimeFormat(i18n.language, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });

  return (
    <Card className="settingsCard">
      <header className="settingsCardHeader telegramLogHeader">
        <h2 id="telegram-log-title">{t("telegramSettings.logs")}</h2>
        <Button
          className="ghost sm"
          disabled={logs.isFetching}
          onClick={() => void logs.refetch()}
        >
          <RefreshCw size={14} aria-hidden="true" />
          {t("refresh")}
        </Button>
      </header>
      {logs.error && (
        <p className="settingsFieldError" role="alert">
          {t("telegramSettings.logsError", { detail: logs.error.message })}
        </p>
      )}
      {logs.isPending && <Skeleton />}
      {logs.data &&
        (logs.data.length > 0 ? (
          <div className="telegramLogScroll">
            <table
              aria-labelledby="telegram-log-title"
              className="telegramLogTable"
            >
              <thead>
                <tr>
                  {(
                    ["time", "event", "target", "status", "summary"] as const
                  ).map((field) => (
                    <th scope="col" key={field}>
                      {t(`telegramSettings.columns.${field}`)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {logs.data.map((log) => {
                  const event = eventTypes.find(
                    (key) => key === log.event_type,
                  );
                  return (
                    <tr key={log.id}>
                      <td>
                        <time
                          dateTime={new Date(
                            log.created_at * 1000,
                          ).toISOString()}
                        >
                          {time.format(log.created_at * 1000)}
                        </time>
                      </td>
                      <td>
                        <Badge>
                          {event
                            ? t(`telegramSettings.events.${event}`)
                            : log.event_type}
                        </Badge>
                      </td>
                      <td className="font-mono">{log.target_key}</td>
                      <td>
                        <Badge
                          className={
                            log.status === "sent"
                              ? "telegramSent"
                              : "telegramFailed"
                          }
                        >
                          {t(`telegramSettings.${log.status}`)}
                        </Badge>
                      </td>
                      <td>
                        <strong>{log.title}</strong>
                        <div className="telegramLogSummary">{log.message}</div>
                        {log.error && (
                          <div className="telegramLogError">{log.error}</div>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="telegramLogEmpty">
            <Bell size={18} aria-hidden="true" />
            <p>{t("telegramSettings.empty")}</p>
          </div>
        ))}
    </Card>
  );
}

export function TelegramSettingsTab({
  settings,
  onDirtyChange,
}: { settings: Settings; onDirtyChange?: (dirty: boolean) => void }) {
  const { t } = useTranslation();
  const [visible, setVisible] = useState(false);
  const [testing, setTesting] = useState(false);
  const {
    register,
    watch,
    getValues,
    handleSubmit,
    reset,
    formState: { isDirty, isSubmitting },
  } = useForm<TelegramConfig>({
    values: settings.telegram,
    resetOptions: { keepDirtyValues: true },
  });
  useEffect(() => {
    onDirtyChange?.(isDirty);
    return () => onDirtyChange?.(false);
  }, [isDirty, onDirtyChange]);
  const enabled = watch("enabled");
  const watchedLatency = Number(watch("latency_threshold_ms"));
  const watchedLoss = Number(watch("loss_threshold_pct"));
  const watchedQuota = Number(watch("quota_threshold_pct"));
  const tokenConfigured = !!settings.telegram.bot_token_configured;
  const canTest =
    (!!watch("bot_token")?.trim() || tokenConfigured) &&
    !!watch("chat_id")?.trim();

  const unsavedNotice = isDirty && (
    <output className="telegramUnsaved">{t("settingsUI.unsaved")}</output>
  );
  const saveButton = (
    <Button
      type="submit"
      className={isDirty ? "primary" : undefined}
      disabled={!isDirty || isSubmitting || testing}
    >
      {t(isSubmitting ? "loading" : "telegramSettings.save")}
    </Button>
  );
  async function test() {
    const { bot_token, chat_id, api_base } = getValues();
    setTesting(true);
    try {
      await api("notifications/test", "POST", { bot_token, chat_id, api_base });
      toast.success(t("telegramSettings.tested"));
    } catch (error) {
      toast.error(
        t("telegramSettings.testError", { detail: (error as Error).message }),
      );
    } finally {
      void client.invalidateQueries({ queryKey: [logPath] });
      setTesting(false);
    }
  }

  async function save(telegram: TelegramConfig) {
    try {
      const updated = await api<Settings>("settings", "PUT", { telegram });
      client.setQueryData(["settings"], updated);
      reset(updated.telegram);
      toast.success(t("saved"));
    } catch (error) {
      toast.error((error as Error).message);
    }
  }

  return (
    <div className="settingsStack">
      <form
        className="settingsStack telegramForm"
        onSubmit={handleSubmit(save)}
      >
        <Card className="settingsCard">
          <header className="settingsCardHeader">
            <h2>{t("telegramSettings.bot")}</h2>
            <p>{t("telegramSettings.botHint")}</p>
          </header>
          <Label className="settingsRow telegramToggle">
            <span className="settingsRowLabel">
              {t("telegramSettings.enable")}
            </span>
            <Switch
              role="switch"
              disabled={isSubmitting}
              {...register("enabled")}
            />
          </Label>
          <div className="settingsRow">
            <Label className="settingsRowLabel" htmlFor="telegram-token">
              {t("telegramSettings.token")}
            </Label>
            <div className="telegramToken">
              <Input
                className="font-mono"
                id="telegram-token"
                autoComplete="off"
                autoCapitalize="none"
                spellCheck={false}
                placeholder={
                  tokenConfigured
                    ? t("telegramSettings.tokenConfiguredPlaceholder")
                    : undefined
                }
                required={enabled && !tokenConfigured}
                disabled={isSubmitting}
                type={visible ? "text" : "password"}
                {...register("bot_token")}
              />
              <Button
                className="iconBtn ghost"
                aria-pressed={visible}
                aria-label={t(
                  visible ? "telegramSettings.hide" : "telegramSettings.show",
                )}
                title={t(
                  visible ? "telegramSettings.hide" : "telegramSettings.show",
                )}
                onClick={() => setVisible(!visible)}
              >
                {visible ? <EyeOff size={16} /> : <Eye size={16} />}
              </Button>
            </div>
          </div>
          <Label className="settingsRow">
            <span className="settingsRowLabel">
              {t("telegramSettings.chat")}
            </span>
            <Input
              className="font-mono"
              required={enabled}
              disabled={isSubmitting}
              {...register("chat_id")}
            />
          </Label>
          <Label className="settingsRow">
            <span className="settingsRowLabel">
              {t("telegramSettings.base")}
            </span>
            <Input
              type="url"
              className="font-mono"
              placeholder={t("telegramSettings.basePlaceholder")}
              autoCapitalize="none"
              spellCheck={false}
              disabled={isSubmitting}
              {...register("api_base")}
            />
          </Label>
          <footer className="settingsActions">
            {unsavedNotice}
            <Button
              disabled={!canTest || testing || isSubmitting}
              onClick={test}
            >
              <Send size={14} />
              {t(
                testing ? "telegramSettings.testing" : "telegramSettings.test",
              )}
            </Button>
            {isDirty && saveButton}
          </footer>
        </Card>
        <Card className="settingsCard">
          <header className="settingsCardHeader">
            <h2>{t("telegramSettings.rules")}</h2>
          </header>
          {rules.map((rule) => (
            <Label key={rule} className="settingsRow telegramToggle">
              <span className="settingsRowLabel">
                {t(`telegramSettings.ruleLabels.${rule}`)}
              </span>
              <Switch
                role="switch"
                disabled={isSubmitting}
                {...register(`events.${rule}`)}
              />
            </Label>
          ))}
          <div className="telegramThresholds">
            {thresholds.map(({ name, min, max, unit }) => (
              <Label key={name}>
                {t(`telegramSettings.thresholds.${name}`)}
                <span className="telegramNumber">
                  <Input
                    type="number"
                    min={min}
                    max={max}
                    step={1}
                    required
                    disabled={isSubmitting}
                    {...register(name, { valueAsNumber: true })}
                  />
                  <span>{t(`telegramSettings.units.${unit}`)}</span>
                </span>
              </Label>
            ))}
          </div>
          <footer className="settingsActions">
            {unsavedNotice}
            {saveButton}
          </footer>
        </Card>
      </form>
      <NotificationPreviewCard
        latencyMs={watchedLatency}
        lossPct={watchedLoss}
        quotaPct={watchedQuota}
      />
      <NotificationLogs />
    </div>
  );
}
