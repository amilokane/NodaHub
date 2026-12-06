import { useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { type PublicSubInfo, type User, api, client } from "../api";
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
