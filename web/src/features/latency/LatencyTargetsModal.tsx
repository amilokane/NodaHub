import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { toast } from "sonner";
import { type LatencyTarget, type Node, api, client } from "../../api";
import { Button, Dialog } from "../../components/ui";
import { effectiveTargets, updateNodeCaches } from "./latencyModel";
import { targetDisplayName } from "./presets";
import "./latency.css";

export function LatencyTargetsModal({
  node,
  targets,
  onClose,
}: {
  node: Node;
  targets: LatencyTarget[];
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const [custom, setCustom] = useState(node.latency_targets != null);
  const [points, setPoints] = useState(() =>
    effectiveTargets(node, targets).map((target) => target.name),
  );
  const defaults = targets.filter((target) => target.enabled);
  const selected = targets.filter((target) => points.includes(target.name));
  const save = useMutation({
    mutationFn: () =>
      api<Node>(`nodes/${node.id}/latency-targets`, "PUT", {
        custom,
        points: custom ? selected.map((target) => target.name) : [],
      }),
    onSuccess: async (updated) => {
      await updateNodeCaches(updated, () => updated);
      await client.invalidateQueries({ queryKey: ["nodeRoute", updated.id] });
      toast.success(t("saved"));
      onClose();
    },
    onError: () => toast.error(t("latencyUI.saveError")),
  });
  return (
    <Dialog title={t("latencyUI.configure")} onClose={onClose}>
      <div className="latencyDialogBody">
        <strong className="latencyHostName">{node.name}</strong>
        <fieldset
          className="segmented latencyMode"
          aria-label={t("latencyUI.mode")}
        >
          {([false, true] as const).map((value) => (
            <button
              type="button"
              key={String(value)}
              aria-pressed={custom === value}
              onClick={() => setCustom(value)}
            >
              {t(value ? "latencyUI.custom" : "latencyUI.follow")}
            </button>
          ))}
        </fieldset>
        {custom && targets.length > 0 && (
          <div className="latencySelection">
            <span>{t("latencyUI.selected", { value: selected.length })}</span>
            <div>
              <button
                type="button"
                onClick={() => setPoints(targets.map((p) => p.name))}
              >
                {t("latencyUI.selectAll")}
              </button>
              <button
                type="button"
                onClick={() => setPoints(defaults.map((p) => p.name))}
              >
                {t("latencyUI.defaultsOnly")}
              </button>
              <button type="button" onClick={() => setPoints([])}>
                {t("latencyUI.clear")}
              </button>
            </div>
          </div>
        )}
        {(custom ? targets : defaults).length > 0 ? (
          <ul className="latencyChoices">
            {(custom ? targets : defaults).map((target) => (
              <li key={target.name}>
                {custom ? (
                  <label>
                    <input
                      type="checkbox"
                      checked={points.includes(target.name)}
                      onChange={(e) => {
                        const checked = e.currentTarget.checked;
                        setPoints((current) =>
                          checked
                            ? [...current, target.name]
                            : current.filter((name) => name !== target.name),
                        );
                      }}
                    />
                    {targetDisplayName(target.name, t)}
                  </label>
                ) : (
                  <span>{targetDisplayName(target.name, t)}</span>
                )}
                <code>
                  {t("latencyUI.address", {
                    host: target.host.includes(":")
                      ? `[${target.host}]`
                      : target.host,
                    port: target.port,
                  })}
                </code>
              </li>
            ))}
          </ul>
        ) : (
          <p className="latencyEmpty">
            {t("latencyUI.unconfigured")}{" "}
            <Link to="/settings?tab=latency">
              {t("latencyUI.openSettings")}
            </Link>
          </p>
        )}
        {custom && (
          <p className="latencyTargetHint">{t("latencyUI.emptySelection")}</p>
        )}
        <footer className="latencyFooter">
          <Button onClick={onClose}>{t("cancel")}</Button>
          <Button
            className="primary"
            disabled={save.isPending}
            onClick={() => save.mutate()}
          >
            {t(save.isPending ? "loading" : "save")}
          </Button>
        </footer>
      </div>
    </Dialog>
  );
}
