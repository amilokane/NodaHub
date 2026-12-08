import { useMutation, useQuery } from "@tanstack/react-query";
import {
  ArrowUpCircle,
  CheckCircle2,
  ExternalLink,
  RefreshCw,
  Server,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api, client } from "../../api";
import { appPath } from "../../appPath";
import { ConfirmDialog, CopyButton, ErrorState } from "../../components/common";
import { Badge, Button, Card, Skeleton } from "../../components/ui";

interface AgentUpgradeStatus {
  id: number;
  name: string;
  agent_version: string;
  online: boolean;
  supports_upgrade: boolean;
  outdated: boolean;
}

interface SystemUpdateInfo {
  current_version: string;
  commit: string;
  build_time: string;
  deployment_mode: string;
  can_self_upgrade: boolean;
  latest_version: string;
  release_tag: string;
  release_notes: string;
  published_at: string;
  release_url: string;
  update_available: boolean;
  upgrade_command: string;
  check_error?: string;
  agents: AgentUpgradeStatus[];
}

export function SystemUpdateTab() {
  const { t } = useTranslation();
  const [restarting, setRestarting] = useState(false);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [batchProgress, setBatchProgress] = useState<{
    current: number;
    total: number;
  } | null>(null);
  const [pending, setPending] = useState<"hub" | "agents">();
  async function waitForRestart(expectedVersion?: string) {
    const deadline = Date.now() + 90000;
    for (let i = 0; i < 45 && mounted.current; i++) {
      await new Promise((resolve) =>
        setTimeout(resolve, Math.max(0, Math.min(2000, deadline - Date.now()))),
      );
      if (!mounted.current) return;
      try {
        const res = await fetch(appPath("/healthz"), {
          cache: "no-store",
          signal: AbortSignal.timeout(
            Math.max(1, Math.min(2000, deadline - Date.now())),
          ),
        });
        if (
          res.ok &&
          (!expectedVersion ||
            (await res.json()).version === expectedVersion) &&
          mounted.current
        ) {
          location.reload();
          return;
        }
      } catch {
        /* The Hub may still be restarting. */
      }
      if (Date.now() >= deadline) break;
    }
    if (mounted.current) {
      setRestarting(false);
      toast.error(t("systemUpdate.restartTimeout"));
    }
  }

  const info = useQuery({
    queryKey: ["system-update"],
    queryFn: () => api<SystemUpdateInfo>("system/update"),
    staleTime: 60000,
  });

  const checkNow = useMutation({
    mutationFn: () => api<SystemUpdateInfo>("system/update?force=1"),
    onSuccess: (data) => {
      client.setQueryData(["system-update"], data);
      if (data.check_error) {
        toast.error(data.check_error);
      } else if (data.update_available) {
        toast.success(
          t("systemUpdate.newVersionFound", { version: data.latest_version }),
        );
      } else {
        toast.success(t("systemUpdate.upToDate"));
      }
    },
    onError: (err) => toast.error(err.message),
  });

  const upgradeHub = useMutation({
    mutationFn: (target?: string) =>
      api<{ status: string; version: string }>("system/update", "POST", {
        version: target || "latest",
      }),
    onSuccess: (res) => {
      if (!mounted.current) return;
      setRestarting(true);
      toast.success(t("systemUpdate.restarting", { version: res.version }));
      void waitForRestart(res.version);
    },
    onError: (err) => toast.error(err.message),
  });

  const upgradeAgent = useMutation({
    mutationFn: ({ id, version }: { id: number; version?: string }) =>
      api<{ status: string }>(`nodes/${id}/upgrade`, "POST", {
        version: version || "latest",
      }),
    onSuccess: () => {
      toast.success(t("systemUpdate.agentUpgrading"));
      setTimeout(() => {
        void client.invalidateQueries({ queryKey: ["system-update"] });
        void client.invalidateQueries({ queryKey: ["nodes"] });
      }, 4000);
    },
    onError: (err) => toast.error(err.message),
  });

  if (info.isPending) return <Skeleton />;
  if (info.error || !info.data) {
    return (
      <ErrorState
        error={info.error ?? new Error(t("failed"))}
        retry={info.refetch}
      />
    );
  }

  const data = info.data;
  const upgradeableOutdated = data.agents.filter(
    (a) => a.online && a.outdated && a.supports_upgrade,
  );

  async function upgradeAllOutdated() {
    if (!upgradeableOutdated.length) return;
    setBatchProgress({
      current: 0,
      total: upgradeableOutdated.length,
    });
    try {
      const res = await api<{
        results: { node_name: string; status: string; message?: string }[];
      }>("fleet/upgrade-agents", "POST", {
        node_ids: upgradeableOutdated.map((a) => a.id),
        version: data.release_tag || "latest",
      });
      const okCount = res.results.filter((r) => r.status === "ok").length;
      const failCount = res.results.filter((r) => r.status === "failed").length;
      if (okCount > 0) {
        toast.success(t("systemUpdate.agentUpgrading"));
      }
      if (failCount > 0) {
        toast.error(
          res.results
            .filter((r) => r.status === "failed")
            .map((r) => `${r.node_name}: ${r.message}`)
            .join("; "),
        );
      }
      setTimeout(() => {
        void client.invalidateQueries({ queryKey: ["system-update"] });
        void client.invalidateQueries({ queryKey: ["nodes"] });
      }, 4000);
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      if (mounted.current) setBatchProgress(null);
    }
  }

  return (
    <div className="settingsStack">
      <Card className="settingsCard">
        <header className="settingsCardHeader">
          <h2>{t("systemUpdate.hubTitle")}</h2>
          <p>{t("systemUpdate.hubDesc")}</p>
        </header>

        <div className="settingsRow">
          <span className="settingsRowLabel">
            {t("systemUpdate.currentVersion")}
          </span>
          <div className="row updateVersion">
            <code>v{data.current_version}</code>
            <Badge>{data.deployment_mode}</Badge>
          </div>
        </div>

        <div className="settingsRow">
          <span className="settingsRowLabel">
            {t("systemUpdate.latestVersion")}
          </span>
          <div className="row updateVersion">
            {data.latest_version ? (
              <>
                <code>v{data.latest_version}</code>
                {data.update_available ? (
                  <Badge className="warning">
                    {t("systemUpdate.available")}
                  </Badge>
                ) : (
                  <Badge className="success">
                    <CheckCircle2 size={12} aria-hidden="true" />
                    {t("systemUpdate.upToDate")}
                  </Badge>
                )}
                {data.release_url && (
                  <a
                    href={data.release_url}
                    target="_blank"
                    rel="noreferrer"
                    className="btn sm ghost"
                  >
                    <ExternalLink size={13} aria-hidden="true" />
                    {t("systemUpdate.releaseLink")}
                  </a>
                )}
              </>
            ) : (
              <span>{data.check_error || t("hostsUI.unknown")}</span>
            )}
          </div>
        </div>

        {data.release_notes && data.update_available && (
          <div className="settingsRow">
            <span className="settingsRowLabel">
              {t("systemUpdate.releaseNotes")}
            </span>
            <pre className="updateNotes">{data.release_notes}</pre>
          </div>
        )}

        {!data.can_self_upgrade && (
          <div className="settingsRow">
            <div className="settingsRowLabel">
              <strong>{t("systemUpdate.hostUpgradeCmd")}</strong>
              <p>{t("systemUpdate.hostUpgradeHint")}</p>
            </div>
            <div className="stack updateCommand">
              <pre>{data.upgrade_command}</pre>
              <CopyButton value={data.upgrade_command} />
            </div>
          </div>
        )}

        <footer className="settingsActions">
          <Button
            disabled={!!batchProgress || checkNow.isPending || restarting}
            onClick={() => checkNow.mutate()}
          >
            <RefreshCw size={14} aria-hidden="true" />
            {t(
              checkNow.isPending
                ? "systemUpdate.checking"
                : "systemUpdate.checkNow",
            )}
          </Button>
          {data.can_self_upgrade && data.update_available && (
            <Button
              className="primary"
              disabled={!!batchProgress || upgradeHub.isPending || restarting}
              onClick={() => setPending("hub")}
            >
              <ArrowUpCircle size={14} aria-hidden="true" />
              {t(
                restarting
                  ? "systemUpdate.waitingRestart"
                  : upgradeHub.isPending
                    ? "systemUpdate.upgrading"
                    : "systemUpdate.upgradeHub",
              )}
            </Button>
          )}
        </footer>
      </Card>

      <Card className="settingsCard">
        <header className="settingsCardHeader updateAgentsHeader">
          <div>
            <h2>{t("systemUpdate.agentsTitle")}</h2>
            <p>{t("systemUpdate.agentsDesc")}</p>
          </div>
          {batchProgress && (
            <output>
              {batchProgress.current}/{batchProgress.total}
            </output>
          )}
          {(batchProgress || upgradeableOutdated.length > 0) && (
            <Button
              className="sm primary"
              disabled={!!batchProgress || upgradeAgent.isPending}
              onClick={() => setPending("agents")}
            >
              <ArrowUpCircle size={14} aria-hidden="true" />
              {t("systemUpdate.upgradeAllAgents", {
                count: upgradeableOutdated.length,
              })}
            </Button>
          )}
        </header>

        {data.agents.length === 0 ? (
          <p className="updateHint">{t("systemUpdate.noAgents")}</p>
        ) : (
          <div className="stack">
            {data.agents.map((agent) => (
              <div key={agent.id} className="settingsRow">
                <div className="row updateVersion">
                  <Server size={15} aria-hidden="true" />
                  <strong>{agent.name}</strong>
                  <code>{agent.agent_version || t("hostsUI.unknown")}</code>
                  <Badge className={agent.online ? "success" : ""}>
                    {t(agent.online ? "online" : "offline")}
                  </Badge>
                  {agent.outdated && (
                    <Badge className="warning">
                      {t("systemUpdate.outdated")}
                    </Badge>
                  )}
                </div>
                <div>
                  {agent.online && agent.supports_upgrade ? (
                    <Button
                      className={agent.outdated ? "sm primary" : "sm"}
                      disabled={!!batchProgress || upgradeAgent.isPending}
                      onClick={() =>
                        upgradeAgent.mutate({
                          id: agent.id,
                          version: data.release_tag || "latest",
                        })
                      }
                    >
                      <ArrowUpCircle size={13} aria-hidden="true" />
                      {t(
                        upgradeAgent.isPending &&
                          upgradeAgent.variables?.id === agent.id
                          ? "systemUpdate.upgrading"
                          : "systemUpdate.upgradeAgent",
                      )}
                    </Button>
                  ) : (
                    <small className="updateHint">
                      {t(
                        agent.online
                          ? "systemUpdate.agentManualHint"
                          : "offline",
                      )}
                    </small>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </Card>
      {pending && (
        <ConfirmDialog
          variant="danger"
          title={t(
            pending === "hub"
              ? "systemUpdate.upgradeHub"
              : "systemUpdate.agentsTitle",
          )}
          message={t(
            pending === "hub"
              ? "systemUpdate.confirmHub"
              : "systemUpdate.confirmAgents",
            { version: data.latest_version, count: upgradeableOutdated.length },
          )}
          confirmLabel={
            pending === "hub"
              ? t("systemUpdate.upgradeHub")
              : t("systemUpdate.upgradeAllAgents", {
                  count: upgradeableOutdated.length,
                })
          }
          onClose={() => setPending(undefined)}
          onConfirm={() => {
            setPending(undefined);
            if (pending === "hub") upgradeHub.mutate(data.release_tag);
            else void upgradeAllOutdated();
          }}
        />
      )}
    </div>
  );
}
