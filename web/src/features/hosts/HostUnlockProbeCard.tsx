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
import "./routing.css";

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
    <div className="unlockIpBox">
      <div className="unlockIpHead">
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
          <code className="unlockIpAddr">{info.ip}</code>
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
      <header className="routingPanelHead">
        <span className="routingPanelIcon">
          <Radar size={18} aria-hidden="true" />
        </span>
        <div className="routingToggleCopy">
          <h2>{t("unlockProbe.title")}</h2>
          <small>{t("unlockProbe.desc")}</small>
        </div>
        <div className="routingPanelActions">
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
          <Button
            className="sm primary"
            disabled={!node.online || probe.isPending}
            onClick={() => probe.mutate("direct")}
          >
            <RefreshCw size={14} aria-hidden="true" />
            {t(probe.isPending ? "loading" : "unlockProbe.probeDirect")}
          </Button>
        </div>
      </header>

      <div className="routingPanelBody">
        {!data ? (
          <p className="unlockEmpty">{t("unlockProbe.empty")}</p>
        ) : (
          <>
            <div className="unlockMetaRow">
              <Badge className={data.via === "unlock" ? "info" : ""}>
                <Globe size={12} aria-hidden="true" />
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

            <div className="unlockIpGrid">
              <IPBlock label="IPv4" info={data.ipv4} />
              <IPBlock label="IPv6" info={data.ipv6} />
            </div>

            <div className="unlockSvcGrid">
              {data.services?.map((svc) => (
                <div key={svc.key} className="unlockSvcCard">
                  <div className="unlockSvcTop">
                    <strong>{svc.name}</strong>
                    <Badge className={statusTone[svc.status] ?? ""}>
                      {t(
                        statusLabels[svc.status as keyof typeof statusLabels] ??
                          "unlockProbe.status.error",
                      )}
                    </Badge>
                  </div>
                  <div className="unlockSvcMeta">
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
          </>
        )}
      </div>
    </Card>
  );
}
