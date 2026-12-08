import { useMutation } from "@tanstack/react-query";
import { Globe, Radar, RefreshCw, ShieldCheck } from "lucide-react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type EgressIPInfo,
  type Node,
  type NodeUnlockProbe,
  api,
} from "../../api";
import { Badge, Button, Card } from "../../components/ui";
import { updateNodeCaches } from "../latency/latencyModel";

const ipTypeLabels = {
  isp: "unlockProbe.ipType.isp",
  hosting: "unlockProbe.ipType.hosting",
  unknown: "unlockProbe.ipType.unknown",
} as const;

const statusLabels = {
  unlocked: "unlockProbe.status.unlocked",
  originals: "unlockProbe.status.originals",
  blocked: "unlockProbe.status.blocked",
  error: "unlockProbe.status.error",
} as const;

function IPBlock({
  label,
  info,
}: { label: string; info?: EgressIPInfo | null }) {
  const { t } = useTranslation();
  return (
    <div
      className="stack"
      style={{
        flex: "1 1 260px",
        padding: 12,
        borderRadius: 10,
        border: "1px solid var(--border)",
        gap: 6,
      }}
    >
      <div
        className="row"
        style={{ justifyContent: "space-between", alignItems: "center" }}
      >
        <strong>{label}</strong>
        {info?.ip_type && info.ip_type !== "unknown" && (
          <Badge className={info.ip_type === "isp" ? "success" : ""}>
            {t(
              ipTypeLabels[info.ip_type as keyof typeof ipTypeLabels] ??
                "unlockProbe.ipType.unknown",
            )}
          </Badge>
        )}
      </div>
      {info?.ip ? (
        <>
          <code style={{ fontSize: 13, wordBreak: "break-all" }}>
            {info.ip}
          </code>
          <small className="muted">
            {[info.country_code, info.country, info.region, info.city]
              .filter(Boolean)
              .join(" · ") || "—"}
          </small>
          <small className="muted">
            {[info.asn, info.isp || info.org].filter(Boolean).join(" · ") ||
              "—"}
          </small>
        </>
      ) : (
        <span className="muted">{t("unlockProbe.unavailable")}</span>
      )}
    </div>
  );
}

const statusTone: Record<string, string> = {
  unlocked: "success",
  originals: "warning",
  blocked: "danger",
  error: "",
};

export function HostUnlockProbeCard({ node }: { node: Node }) {
  const { t, i18n } = useTranslation();
  const data = node.unlock_probe;
  const hasDialableUnlock =
    !!node.routing?.unlock?.enabled &&
    (node.routing.unlock.type === "socks5" ||
      node.routing.unlock.type === "http");

  const probe = useMutation({
    mutationFn: (via: "direct" | "unlock") =>
      api<NodeUnlockProbe>(`nodes/${node.id}/unlock-probe`, "POST", { via }),
    onSuccess: async (res) => {
      await updateNodeCaches(node, (cur) => ({ ...cur, unlock_probe: res }));
      toast.success(t("unlockProbe.done"));
    },
    onError: (e) => toast.error(e.message),
  });

  return (
    <Card className="routingPanel">
      <header
        className="routingPanelHead"
        style={{ flexWrap: "wrap", gap: 10 }}
      >
        <span className="routingPanelIcon">
          <Radar size={18} aria-hidden="true" />
        </span>
        <div className="routingToggleCopy">
          <h2>{t("unlockProbe.title")}</h2>
          <small>{t("unlockProbe.desc")}</small>
        </div>
        <div className="row" style={{ gap: 8, flexWrap: "wrap" }}>
          <Button
            className="sm primary"
            disabled={!node.online || probe.isPending}
            onClick={() => probe.mutate("direct")}
          >
            <RefreshCw size={14} aria-hidden="true" />
            {t(probe.isPending ? "loading" : "unlockProbe.probeDirect")}
          </Button>
          {hasDialableUnlock && (
            <Button
              className="sm subtle"
              disabled={!node.online || probe.isPending}
              onClick={() => probe.mutate("unlock")}
            >
              <ShieldCheck size={14} aria-hidden="true" />
              {t("unlockProbe.probeUnlock")}
            </Button>
          )}
        </div>
      </header>

      {!data ? (
        <p className="muted" style={{ margin: 0 }}>
          {t("unlockProbe.empty")}
        </p>
      ) : (
        <div className="stack" style={{ gap: 14 }}>
          <div
            className="row"
            style={{ gap: 10, alignItems: "center", flexWrap: "wrap" }}
          >
            <Badge className={data.via === "unlock" ? "info" : ""}>
              <Globe size={12} aria-hidden="true" style={{ marginRight: 4 }} />
              {t(
                data.via === "unlock"
                  ? "unlockProbe.viaUnlock"
                  : "unlockProbe.viaDirect",
              )}
            </Badge>
            <small className="muted">
              {t("unlockProbe.checkedAt", {
                time: new Date(data.checked_at * 1000).toLocaleString(
                  i18n.language,
                ),
              })}
            </small>
          </div>

          <div className="row" style={{ gap: 12, flexWrap: "wrap" }}>
            <IPBlock label="IPv4" info={data.ipv4} />
            <IPBlock label="IPv6" info={data.ipv6} />
          </div>

          <div
            style={{
              display: "grid",
              gridTemplateColumns: "repeat(auto-fill, minmax(190px, 1fr))",
              gap: 10,
            }}
          >
            {data.services?.map((svc) => (
              <div
                key={svc.key}
                style={{
                  padding: "10px 12px",
                  borderRadius: 10,
                  border: "1px solid var(--border)",
                  display: "flex",
                  flexDirection: "column",
                  gap: 6,
                }}
              >
                <div
                  className="row"
                  style={{
                    justifyContent: "space-between",
                    alignItems: "center",
                    gap: 6,
                  }}
                >
                  <strong style={{ fontSize: 13 }}>{svc.name}</strong>
                  <Badge className={statusTone[svc.status] ?? ""}>
                    {t(
                      statusLabels[svc.status as keyof typeof statusLabels] ??
                        "unlockProbe.status.error",
                    )}
                  </Badge>
                </div>
                <div
                  className="row"
                  style={{
                    justifyContent: "space-between",
                    alignItems: "center",
                  }}
                >
                  <small className="muted">
                    {svc.region ? svc.region : svc.detail || "—"}
                  </small>
                  {svc.latency_ms ? (
                    <small className="muted tabular-nums">
                      {svc.latency_ms} ms
                    </small>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}
    </Card>
  );
}
