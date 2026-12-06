import { useMutation, useQuery } from "@tanstack/react-query";
import {
  ArrowUpCircle,
  CheckCircle2,
  ExternalLink,
  RefreshCw,
  Server,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { api, client } from "../../api";
import { appPath } from "../../appPath";
import { CopyButton, ErrorState } from "../../components/common";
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

async function waitForRestart(expectedVersion?: string) {
  for (let i = 0; i < 45; i++) {
    await new Promise((r) => setTimeout(r, 2000));
    try {
      const res = await fetch(appPath("/healthz"), { cache: "no-store" });
      if (res.ok) {
        const body = (await res.json()) as { version?: string };
        if (!expectedVersion || body.version === expectedVersion || i > 8) {
          location.reload();
          return;
        }
      }
    } catch {
      // Server is restarting; keep polling.
    }
  }
  location.reload();
}

export function SystemUpdateTab() {
  const { t } = useTranslation();
  const [restarting, setRestarting] = useState(false);
  const [upgradingNodeId, setUpgradingNodeId] = useState<number | null>(null);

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
    onMutate: ({ id }) => setUpgradingNodeId(id),
    onSuccess: () => {
      toast.success(t("systemUpdate.agentUpgrading"));
      setTimeout(() => {
        void client.invalidateQueries({ queryKey: ["system-update"] });
        void client.invalidateQueries({ queryKey: ["nodes"] });
      }, 4000);
    },
    onError: (err) => toast.error(err.message),
    onSettled: () => setUpgradingNodeId(null),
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
    for (const agent of upgradeableOutdated) {
      try {
        await upgradeAgent.mutateAsync({
          id: agent.id,
          version: data.release_tag || "latest",
        });
      } catch {
        // Error toast already shown per node.
      }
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
          <div className="row" style={{ gap: "0.5rem", alignItems: "center" }}>
            <code>v{data.current_version}</code>
            <Badge>{data.deployment_mode}</Badge>
          </div>
        </div>

        <div className="settingsRow">
          <span className="settingsRowLabel">
            {t("systemUpdate.latestVersion")}
          </span>
          <div className="row" style={{ gap: "0.5rem", alignItems: "center" }}>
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
                    Release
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
            <pre style={{ maxHeight: "12rem", overflow: "auto", margin: 0 }}>
              {data.release_notes}
            </pre>
          </div>
        )}

        {!data.can_self_upgrade && (
          <div className="settingsRow">
            <div className="settingsRowLabel">
              <strong>{t("systemUpdate.hostUpgradeCmd")}</strong>
              <p>{t("systemUpdate.hostUpgradeHint")}</p>
            </div>
            <div className="stack" style={{ flex: 1 }}>
              <pre style={{ margin: 0 }}>{data.upgrade_command}</pre>
              <CopyButton value={data.upgrade_command} />
            </div>
          </div>
        )}

        <footer className="settingsActions">
          <Button
            disabled={checkNow.isPending || restarting}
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
              disabled={upgradeHub.isPending || restarting}
              onClick={() => upgradeHub.mutate(data.release_tag)}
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
        <header
          className="settingsCardHeader"
          style={{
            display: "flex",
            justifyContent: "space-between",
            alignItems: "center",
            gap: "0.75rem",
          }}
        >
          <div>
            <h2>{t("systemUpdate.agentsTitle")}</h2>
            <p>{t("systemUpdate.agentsDesc")}</p>
          </div>
          {upgradeableOutdated.length > 0 && (
            <Button
              className="sm primary"
              disabled={upgradeAgent.isPending}
              onClick={() => void upgradeAllOutdated()}
            >
              <ArrowUpCircle size={14} aria-hidden="true" />
              {t("systemUpdate.upgradeAllAgents", {
                count: upgradeableOutdated.length,
              })}
            </Button>
          )}
        </header>

        {data.agents.length === 0 ? (
          <p style={{ opacity: 0.7 }}>{t("systemUpdate.noAgents")}</p>
        ) : (
          <div className="stack">
            {data.agents.map((agent) => (
              <div key={agent.id} className="settingsRow">
                <div
                  className="row"
                  style={{ gap: "0.5rem", alignItems: "center" }}
                >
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
                      disabled={upgradeAgent.isPending}
                      onClick={() =>
                        upgradeAgent.mutate({
                          id: agent.id,
                          version: data.release_tag || "latest",
                        })
                      }
                    >
                      <ArrowUpCircle size={13} aria-hidden="true" />
                      {t(
                        upgradingNodeId === agent.id
                          ? "systemUpdate.upgrading"
                          : "systemUpdate.upgradeAgent",
                      )}
                    </Button>
                  ) : (
                    <small style={{ opacity: 0.7 }}>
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
    </div>
  );
}
