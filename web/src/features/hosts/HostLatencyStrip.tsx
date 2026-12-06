import { useMutation } from "@tanstack/react-query";
import {
  ChartNoAxesCombined,
  Radio,
  RefreshCw,
  Route,
  Settings2,
} from "lucide-react";
import { Suspense, lazy, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { toast } from "sonner";
import {
  type LatencyTarget,
  type Node,
  type NodeLatency,
  api,
  client,
} from "../../api";
import { Badge, Button, Dialog, Skeleton } from "../../components/ui";
import RouteModal, { RouteTag, V6RouteTag } from "../latency/RouteModal";
import {
  currentLatencyPoints,
  effectiveTargets,
  resultText,
  severity,
  updateNodeCaches,
} from "../latency/latencyModel";
import { targetDisplayName } from "../latency/presets";
import "../latency/latency.css";

const LatencyTrendModal = lazy(() => import("../latency/LatencyTrendModal"));

export function HostLatencyStrip({
  node,
  targets,
  onConfigure,
}: {
  node: Node;
  targets: LatencyTarget[];
  onConfigure: () => void;
}) {
  const { t, i18n } = useTranslation();
  const [modal, setModal] = useState<"trend" | "route" | null>(null);
  const active = effectiveTargets(node, targets);
  const results = new Map(
    currentLatencyPoints(node, active).map((point) => [point.name, point]),
  );
  const updated = node.latency?.updated_at;
  const lastProbe = updated && updated > 0 ? new Date(updated * 1000) : null;
  const probe = useMutation({
    mutationFn: () => api<NodeLatency>(`nodes/${node.id}/probe`, "POST"),
    onSuccess: async (latency) => {
      await updateNodeCaches(node, (current) => ({ ...current, latency }));
      void client.invalidateQueries({ queryKey: ["latencyHistory", node.id] });
      toast.success(t("latencyUI.probed"));
    },
    onError: () => toast.error(t("latencyUI.probeError")),
  });
  return (
    <section className="hostLatencyStrip" aria-label={t("hostDetail.latency")}>
      <div className="detailLatencyReadings">
        <div className="detailLatencyHeading">
          <h2>
            <Radio size={15} aria-hidden="true" />
            {t("hostDetail.latency")}
          </h2>
          {lastProbe && results.size > 0 && (
            <time
              dateTime={lastProbe.toISOString()}
              title={lastProbe.toLocaleString(i18n.language)}
            >
              {t("latencyUI.lastProbe", {
                time: lastProbe.toLocaleTimeString(i18n.language, {
                  hour: "2-digit",
                  minute: "2-digit",
                }),
              })}
            </time>
          )}
        </div>
        {active.length > 0 ? (
          <ul className="detailLatencyPoints">
            {active.map((target) => {
              const point = results.get(target.name);
              const name = targetDisplayName(target.name, t);
              const value = point
                ? resultText(t, point)
                : t(
                    node.online ? "latencyUI.pending" : "latencyUI.unavailable",
                  );
              const loss =
                point &&
                t("latencyUI.loss", {
                  value: point.loss_pct.toLocaleString(i18n.language),
                });
              const address = t("latencyUI.address", {
                host: target.host.includes(":")
                  ? `[${target.host}]`
                  : target.host,
                port: target.port,
              });
              return (
                <li
                  key={target.name}
                  title={[name, address, value, loss, point?.error]
                    .filter(Boolean)
                    .join(" · ")}
                >
                  <span className="detailTargetName">{name}</span>
                  <strong data-latency={point ? severity(point) : undefined}>
                    {value}
                  </strong>
                  {point && point.loss_pct > 0 && (
                    <Badge className={point.ok ? "warning" : "issue"}>
                      {loss}
                    </Badge>
                  )}
                  <RouteTag short route={point?.route} />
                  <V6RouteTag route={point?.route} routeV6={point?.route_v6} />
                </li>
              );
            })}
          </ul>
        ) : (
          <p className="detailLatencyEmpty">
            {t(
              targets.length ? "latencyUI.disabled" : "latencyUI.unconfigured",
            )}
            {!targets.length && (
              <Link to="/settings">{t("latencyUI.openSettings")}</Link>
            )}
          </p>
        )}
      </div>
      <div className="detailLatencyActions">
        <Button
          className="sm subtle"
          disabled={probe.isPending || !node.online || !active.length}
          onClick={() => probe.mutate()}
        >
          <RefreshCw
            size={13}
            aria-hidden="true"
            className={probe.isPending ? "latencySpin" : undefined}
          />
          {t(probe.isPending ? "latencyUI.probing" : "latencyUI.probe")}
        </Button>
        <Button className="sm ghost" onClick={() => setModal("trend")}>
          <ChartNoAxesCombined size={14} aria-hidden="true" />
          {t("hostDetail.trend")}
        </Button>
        <Button className="sm ghost" onClick={() => setModal("route")}>
          <Route size={14} aria-hidden="true" />
          {t("latencyUI.actions.route")}
        </Button>
        <Button className="sm ghost" onClick={onConfigure}>
          <Settings2 size={14} aria-hidden="true" />
          {t("hostDetail.configure")}
        </Button>
      </div>
      {modal === "route" && (
        <RouteModal
          node={node}
          hasTargets={active.length > 0}
          onClose={() => setModal(null)}
        />
      )}
      {modal === "trend" && (
        <Suspense
          fallback={
            <Dialog title={t("latencyUI.trend")} onClose={() => setModal(null)}>
              <Skeleton />
            </Dialog>
          }
        >
          <LatencyTrendModal node={node} onClose={() => setModal(null)} />
        </Suspense>
      )}
    </section>
  );
}
