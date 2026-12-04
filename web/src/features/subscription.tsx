import { useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { type PublicSubInfo, type User, api, bytes, client } from "../api";
import { TrafficBar } from "../components/common";
import { Badge, Button, Dialog } from "../components/ui";
export function useWrite(resource: string, done: () => void) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: ({
      suffix = "",
      method,
      body,
    }: { suffix?: string; method: string; body?: unknown }) =>
      api(resource + suffix, method, body),
    onError: (e) => toast.error(e.message),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: [resource] });
      toast.success(t("saved"));
      done();
    },
  });
}
export function Confirm({
  action,
  name,
  busy,
  onClose,
  onConfirm,
}: {
  action: "delete" | "reset-traffic" | "reset-token";
  name: string;
  busy: boolean;
  onClose: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog title={t(action)} onClose={onClose}>
      <p>{t("confirmAction", { action: t(action), name })}</p>
      <div className="row">
        <Button onClick={onClose}>{t("cancel")}</Button>
        <Button className="danger" disabled={busy} onClick={onConfirm}>
          {t(action)}
        </Button>
      </div>
    </Dialog>
  );
}
export function status(u: User): PublicSubInfo["status"] {
  return !u.enabled
    ? "disabled"
    : u.expire_at > 0 && u.expire_at <= Date.now() / 1000
      ? "expired"
      : u.traffic_limit > 0 && u.traffic_used >= u.traffic_limit
        ? "exhausted"
        : "active";
}
export function AccountBadge({ value }: { value: PublicSubInfo["status"] }) {
  const { t } = useTranslation();
  return (
    <Badge className={value === "active" ? "online" : "issue"}>
      <b />
      {t(value)}
    </Badge>
  );
}
export function Usage({ u }: { u: User | PublicSubInfo }) {
  const { t, i18n } = useTranslation();
  return (
    <div className="stack usage">
      <small className="eyebrow">{t("quota")}</small>
      <strong
        className="font-mono"
        title={t("exactBytes", { n: u.traffic_used })}
      >
        {bytes(u.traffic_used)} /{" "}
        {u.traffic_limit ? bytes(u.traffic_limit) : t("unlimited")}
      </strong>
      <TrafficBar
        label={t("quota")}
        value={u.traffic_limit ? u.traffic_used : 0}
        max={u.traffic_limit}
      />
      <div className="row wrap">
        <span>
          {t("upload")} {bytes(u.upload_used)}
        </span>
        <span>
          {t("download")} {bytes(u.download_used)}
        </span>
      </div>
      <small>
        {t("expire_at")}:{" "}
        {u.expire_at
          ? new Date(u.expire_at * 1000).toLocaleDateString(i18n.language)
          : t("never")}{" "}
        · {t("monthly", { day: u.reset_day })}
      </small>
    </div>
  );
}
