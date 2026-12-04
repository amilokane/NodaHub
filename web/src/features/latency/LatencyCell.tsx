import { useMutation } from "@tanstack/react-query";
import {
  Activity,
  ChartNoAxesCombined,
  RefreshCw,
  Settings2,
} from "lucide-react";
import {
  Suspense,
  lazy,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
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
import { Button, Dialog, Skeleton } from "../../components/ui";
import { LatencyTargetsModal } from "./LatencyTargetsModal";
import {
  effectiveTargets,
  resultText,
  severity,
  updateNodeCaches,
  worstPoint,
} from "./latencyModel";
import { targetDisplayName } from "./presets";
import "./latency.css";

const LatencyTrendModal = lazy(() => import("./LatencyTrendModal"));

export function LatencyCell({
  node,
  targets,
}: { node: Node; targets: LatencyTarget[] }) {
  const { t, i18n } = useTranslation();
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLElement>(null);
  const id = useId();
  const [open, setOpen] = useState(false);
  const [modal, setModal] = useState<"trend" | "targets" | null>(null);
  const active = effectiveTargets(node, targets);
  const names = new Set(active.map((p) => p.name));
  const results = (node.latency?.points ?? []).filter((point) =>
    names.has(point.name),
  );
  const worst = worstPoint(results);
  const disabled = node.latency_targets?.points.length === 0;
  const emptyLabel = disabled
    ? "latencyUI.disabled"
    : !active.length
      ? "latencyUI.unconfigured"
      : node.online
        ? "latencyUI.pending"
        : "latencyUI.unavailable";
  const probe = useMutation({
    mutationFn: () => api<NodeLatency>(`nodes/${node.id}/probe`, "POST"),
    onSuccess: async (latency) => {
      await updateNodeCaches(node, (current) => ({ ...current, latency }));
      void client.invalidateQueries({ queryKey: ["latencyHistory", node.id] });
      toast.success(t("latencyUI.probed"));
    },
    onError: () => toast.error(t("latencyUI.probeError")),
  });

  useLayoutEffect(() => {
    if (!open) return;
    const anchor = trigger.current;
    const popover = panel.current;
    if (!anchor || !popover) return;
    const position = () => {
      const rect = anchor.getBoundingClientRect();
      const { width, height } = popover.getBoundingClientRect();
      const above = rect.top - height - 5;
      const below = rect.bottom + 5;
      popover.style.left = `${Math.max(8, Math.min(window.innerWidth - width - 8, rect.right - width))}px`;
      popover.style.top = `${Math.max(8, below + height <= window.innerHeight - 8 ? below : above)}px`;
    };
    position();
    const observer = new ResizeObserver(position);
    observer.observe(popover);
    window.addEventListener("resize", position);
    window.addEventListener("scroll", position, true);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", position);
      window.removeEventListener("scroll", position, true);
    };
  }, [open]);

  function openModal(value: "trend" | "targets") {
    panel.current?.hidePopover();
    trigger.current?.focus();
    setModal(value);
  }

  return (
    <>
      <button
        className="latencyTrigger"
        ref={trigger}
        type="button"
        popoverTarget={id}
        aria-expanded={open}
        title={t("latencyUI.details")}
        onClick={(e) => e.stopPropagation()}
        onKeyDown={(e) => e.stopPropagation()}
      >
        {worst ? (
          <>
            <span className="latencyName">
              {targetDisplayName(worst.name, t)}
            </span>
            <b data-latency={severity(worst)}>{resultText(t, worst)}</b>
            {active.length > 1 && (
              <span className="latencyMore">
                {t("latencyUI.more", { value: active.length - 1 })}
              </span>
            )}
          </>
        ) : (
          <>
            <Activity size={12} aria-hidden="true" />
            {t(emptyLabel)}
          </>
        )}
      </button>
      <section
        ref={panel}
        id={id}
        popover="auto"
        className="latencyPanel"
        aria-label={t("latencyUI.details")}
        onToggle={(e) => setOpen(e.currentTarget.matches(":popover-open"))}
        onBlur={(e) => {
          if (
            e.relatedTarget &&
            e.relatedTarget !== trigger.current &&
            !e.currentTarget.contains(e.relatedTarget)
          )
            e.currentTarget.hidePopover();
        }}
      >
        <header>
          <strong>{t("latencyUI.details")}</strong>
          {results.length > 0 &&
            node.latency &&
            node.latency.updated_at > 0 && (
              <small>
                {t("latencyUI.lastProbe", {
                  time: new Date(node.latency.updated_at * 1000).toLocaleString(
                    i18n.language,
                    { dateStyle: "short", timeStyle: "short" },
                  ),
                })}
              </small>
            )}
        </header>
        {active.length ? (
          <ul className="latencyResults">
            {active.map((target) => {
              const point = results.find((p) => p.name === target.name);
              return (
                <li key={target.name}>
                  <span>{targetDisplayName(target.name, t)}</span>
                  {point ? (
                    <>
                      <b data-latency={severity(point)}>
                        {resultText(t, point)}
                      </b>
                      <small>
                        {t("latencyUI.loss", {
                          value: point.loss_pct.toLocaleString(i18n.language),
                        })}
                      </small>
                    </>
                  ) : (
                    <small className="latencyNoResult">{t(emptyLabel)}</small>
                  )}
                </li>
              );
            })}
          </ul>
        ) : (
          <p className="latencyEmpty">{t(emptyLabel)}</p>
        )}
        {!targets.length && (
          <Link className="latencySettingsLink" to="/settings">
            {t("latencyUI.openSettings")}
          </Link>
        )}
        <footer>
          <Button
            onClick={() => probe.mutate()}
            disabled={probe.isPending || !node.online || !active.length}
          >
            <RefreshCw
              size={13}
              aria-hidden="true"
              className={probe.isPending ? "latencySpin" : undefined}
            />
            {t(probe.isPending ? "latencyUI.probing" : "latencyUI.probe")}
          </Button>
          <Button onClick={() => openModal("trend")}>
            <ChartNoAxesCombined size={13} aria-hidden="true" />
            {t("latencyUI.trend")}
          </Button>
          <Button onClick={() => openModal("targets")}>
            <Settings2 size={13} aria-hidden="true" />
            {t("latencyUI.configure")}
          </Button>
        </footer>
      </section>
      {modal === "targets" && (
        <LatencyTargetsModal
          node={node}
          targets={targets}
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
    </>
  );
}
