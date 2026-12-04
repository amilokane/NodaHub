import { ArrowLeft, Terminal } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useParams } from "react-router-dom";
import { type Node, type Settings, bytes, useResource } from "../api";
import { ErrorState, StatusBadge } from "../components/common";
import { Badge, Button, Card, Dialog, Skeleton } from "../components/ui";
import { formatRate } from "../features/dashboard/OverviewStats";
import { Deployment } from "../features/hosts/Deployment";
import { HostRoutingCard } from "../features/hosts/HostRoutingCard";
import {
  AgentInfo,
  HostBilling,
  HostLoad,
  HostRate,
  HostTraffic,
} from "../features/hosts/HostSummary";
import "../features/hosts/hosts.css";
import "../features/hosts/detail.css";
import { InboundManager } from "../features/kernels/InboundManager";
import { KernelCard } from "../features/kernels/KernelCard";
import type { Inbound, KernelCapabilities } from "../features/kernels/types";
import { LatencyCell } from "../features/latency/LatencyCell";
export default function NodeDetailPage() {
  const { id } = useParams();
  return <Detail key={id} id={Number(id)} />;
}
function Detail({ id }: { id: number }) {
  const { t } = useTranslation();
  const node = useResource<Node>(`nodes/${id}`, 10000);
  const caps = useResource<KernelCapabilities[]>("kernels");
  const settings = useResource<Settings>("settings");
  const path = `nodes/${id}/inbounds`;
  const list = useResource<Inbound[]>(path);
  const [deploy, openDeploy] = useState(false);
  const n = node.data;
  const kernels = caps.data ?? [];
  return (
    <div className="hostDetail">
      <Link className="hostDetailBack" to="/hosts">
        <ArrowLeft size={15} aria-hidden="true" />
        {t("hostsUI.back")}
      </Link>
      {node.error ? (
        <ErrorState error={node.error} retry={node.refetch} />
      ) : !n ? (
        <Skeleton />
      ) : (
        <>
          <Card className="hostDetailSummary">
            <header className="hostDetailHeader">
              <div className="hostDetailIdentity">
                <div className="row wrap">
                  <h1>{n.name}</h1>
                  <StatusBadge online={n.online} />
                  {n.tags?.map((tag) => (
                    <Badge key={tag}>{tag}</Badge>
                  ))}
                </div>
                <div className="row wrap">
                  {n.host && <small className="hostAddress">{n.host}</small>}
                  <AgentInfo node={n} />
                </div>
              </div>
              <Button className="primary" onClick={() => openDeploy(true)}>
                <Terminal size={15} aria-hidden="true" />
                {t("deploy")}
              </Button>
            </header>
            <dl className="hostDetailFacts">
              <div>
                <dt>{t("hostsUI.rate")}</dt>
                <dd>
                  <HostRate node={n} showLoad={false} />
                  {n.online && (
                    <small>
                      {t("dashboard.directionRates", {
                        up: formatRate(n.up_rate ?? 0),
                        down: formatRate(n.down_rate ?? 0),
                      })}
                    </small>
                  )}
                </dd>
              </div>
              <div>
                <dt>{t("hostDetail.load")}</dt>
                <dd>
                  <HostLoad node={n} />
                  {n.online && n.mem_total > 0 && (
                    <small className="hostDetailBytes">
                      {t("hostDetail.capacity", {
                        name: t("memory"),
                        used: bytes(n.mem_used),
                        total: bytes(n.mem_total),
                      })}
                    </small>
                  )}
                  {n.online && n.disk_total > 0 && (
                    <small className="hostDetailBytes">
                      {t("hostDetail.capacity", {
                        name: t("disk"),
                        used: bytes(n.disk_used),
                        total: bytes(n.disk_total),
                      })}
                    </small>
                  )}
                </dd>
              </div>
              <div>
                <dt>{t("hostsUI.traffic")}</dt>
                <dd>
                  <HostTraffic node={n} />
                </dd>
              </div>
              <div>
                <dt>{t("hostsUI.billing")}</dt>
                <dd>
                  <HostBilling node={n} />
                </dd>
              </div>
            </dl>
            <section className="hostDetailLatency">
              <h2>{t("hostDetail.latency")}</h2>
              {settings.error ? (
                <ErrorState error={settings.error} retry={settings.refetch} />
              ) : settings.data ? (
                <LatencyCell
                  node={n}
                  targets={settings.data.latency_targets ?? []}
                />
              ) : (
                <Skeleton />
              )}
            </section>
          </Card>
          <section className="hostDetailSection">
            <h2>{t("hostsUI.kernels")}</h2>
            {caps.error ? (
              <ErrorState error={caps.error} retry={caps.refetch} />
            ) : !caps.data ? (
              <Skeleton />
            ) : (
              <div className="hostDetailKernels">
                {kernels.map((cap) => (
                  <KernelCard key={cap.type} cap={cap} node={n} />
                ))}
              </div>
            )}
          </section>
          <HostRoutingCard node={n} />
          <section className="hostDetailInbounds">
            {list.error ? (
              <ErrorState error={list.error} retry={list.refetch} />
            ) : list.isPending ? (
              <Skeleton />
            ) : (
              <InboundManager
                nodeId={id}
                hosts={[n]}
                kernels={kernels}
                records={list.data ?? []}
              />
            )}
          </section>
          {deploy && (
            <Dialog title={t("deploy")} onClose={() => openDeploy(false)}>
              <Deployment id={id} />
            </Dialog>
          )}
        </>
      )}
    </div>
  );
}
