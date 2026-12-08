import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import type { LatencyTarget, Node } from "../../api";
import { Card } from "../../components/ui";
import { LatencyCell } from "../latency/LatencyCell";
import { type HostAction, HostActions } from "./HostActions";
import {
  HostIdentity,
  HostLoad,
  HostMetadata,
  HostTraffic,
} from "./HostSummary";

const unlockShortNames: Record<string, string> = {
  openai: "GPT",
  claude: "Claude",
  gemini: "Gemini",
  netflix: "NF",
  disney: "Disney+",
  youtube: "YT",
  tiktok: "TikTok",
};

export function HostInboundLink({ node }: { node: Node }) {
  const { t } = useTranslation();
  return (
    <Link className="hostInboundLink" to={`/inbounds?host=${node.id}`}>
      {t("hostViews.inbounds", { count: node.inbound_count ?? 0 })}
    </Link>
  );
}

function HostNetworkPills({ node }: { node: Node }) {
  const { t } = useTranslation();
  const ddns = node.ddns;
  const services = (node.unlock_probe?.services ?? []).filter(
    (s) => s.status === "unlocked" || s.status === "originals",
  );
  if (!ddns?.enabled && services.length === 0) return null;

  const shown = services.slice(0, 4);
  const overflow = services.length - shown.length;

  return (
    <Link
      className="hostNetRow"
      to={`/nodes/${node.id}?tab=network`}
      aria-label={t("hostDetail.tabs.network")}
    >
      {ddns?.enabled && (
        <span
          className={`hostNetPill ${ddns.last_error ? "isDdnsError" : "isDdns"}`}
          title={
            ddns.last_error ||
            ddns.record_domain ||
            ddns.last_ipv4 ||
            ddns.last_ipv6 ||
            "DDNS"
          }
        >
          {ddns.last_error ? "DDNS !" : "DDNS"}
        </span>
      )}
      {shown.map((svc) => {
        const short = unlockShortNames[svc.key] ?? svc.name;
        const label = svc.region ? `${short} ${svc.region}` : short;
        return (
          <span
            key={svc.key}
            className={`hostNetPill ${svc.status === "originals" ? "isOriginals" : "isUnlocked"}`}
            title={`${svc.name}${svc.region ? ` (${svc.region})` : ""}`}
          >
            {label}
          </span>
        );
      })}
      {overflow > 0 && <span className="hostNetPill">+{overflow}</span>}
    </Link>
  );
}

function ExpiryNotice({ node }: { node: Node }) {
  const { t, i18n } = useTranslation();
  const stamp = Date.parse(node.expire_at ?? "");
  const days = Math.ceil((stamp - Date.now()) / 86_400_000);
  if (!Number.isFinite(stamp) || days > 14) return null;
  const expired = days <= 0;
  const date = new Date(stamp).toLocaleDateString(i18n.language);
  return (
    <span
      className={expired ? "hostExpiry hostExpired" : "hostExpiry hostExpiring"}
      title={t("hostsUI.expiry", { date })}
    >
      {expired ? t("expired") : t("hostViews.remaining", { days })}
    </span>
  );
}

export function HostCard({
  node,
  targets,
  onAction,
}: {
  node: Node;
  targets: LatencyTarget[];
  onAction: (action: HostAction, id: number) => void;
}) {
  return (
    <Card className="hostCard">
      <div className="hostCardHead">
        <HostIdentity node={node} wideLink />
        <HostActions node={node} onAction={onAction} />
      </div>
      <HostMetadata node={node} />
      <HostNetworkPills node={node} />
      <HostLoad node={node} />
      <HostTraffic node={node} showRate />
      <div className="hostCardFoot">
        <div className="hostFootLinks">
          <HostInboundLink node={node} />
          <ExpiryNotice node={node} />
        </div>
        <div className="hostFootLatency">
          <LatencyCell node={node} targets={targets} />
        </div>
      </div>
    </Card>
  );
}
