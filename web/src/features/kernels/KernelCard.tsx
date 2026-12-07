import { useMutation, useQuery } from "@tanstack/react-query";
import {
  AlertCircle,
  Box,
  Copy,
  Download,
  FileCode2,
  FileText,
  RefreshCw,
  RotateCcw,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type Node,
  type NodeKernel,
  api,
  client,
  useResource,
} from "../../api";
import { copyText } from "../../clipboard";
import { CopyButton, ErrorState } from "../../components/common";
import {
  Badge,
  Button,
  Card,
  Dialog,
  Input,
  Label,
  Select,
  Skeleton,
} from "../../components/ui";
import { type KernelCapabilities, displayJSON } from "./types";
import "./kernels.css";
function Preview({ path }: { path: string }) {
  const q = useResource<{
    kernel_type: string;
    config: string;
    config_hash: string;
  }>(`${path}/preview`);
  if (q.error) return <ErrorState error={q.error} retry={q.refetch} />;
  if (!q.data) return <Skeleton />;
  const text = displayJSON(q.data.config);
  return (
    <div className="stack">
      <code>{q.data.config_hash}</code>
      <pre>{text}</pre>
      <CopyButton value={text} />
    </div>
  );
}
function Logs({ path }: { path: string }) {
  const { t } = useTranslation();
  const [lines, set] = useState("100");
  const q = useResource<{ lines: string[] }>(`${path}/logs?lines=${lines}`);
  return (
    <div className="stack">
      <div className="row">
        <Label>
          {t("lines")}
          <Select value={lines} onChange={(e) => set(e.target.value)}>
            <option>100</option>
            <option>300</option>
          </Select>
        </Label>
        <Button disabled={q.isFetching} onClick={() => q.refetch()}>
          {t("refresh")}
        </Button>
      </div>
      {q.error ? (
        <ErrorState error={q.error} retry={q.refetch} />
      ) : q.data ? (
        <pre className="terminal">
          {q.data.lines?.join("\n") || t("noLogs")}
        </pre>
      ) : (
        <Skeleton />
      )}
    </div>
  );
}
export function KernelCard({
  node,
  cap,
}: { node: Node; cap: KernelCapabilities }) {
  const { t } = useTranslation();
  const state: NodeKernel | undefined = node.kernels?.find(
    (k) => k.kernel_type === cap.type,
  );
  const [modal, open] = useState<"install" | "preview" | "logs" | null>(null);
  const [version, setVersion] = useState("latest");
  const [customVersion, setCustomVersion] = useState(false);
  const [sha256, setSha256] = useState("");
  const path = `nodes/${node.id}/kernels/${cap.type}`;
  const releases = useQuery({
    queryKey: ["kernel-releases", cap.type],
    queryFn: () =>
      api<{
        kernel_type: string;
        releases: { tag: string; name: string; published_at: string }[];
        error?: string;
      }>(`kernels/${cap.type}/releases`),
    enabled: modal === "install",
    staleTime: 10 * 60 * 1000,
  });
  const mutation = useMutation({
    mutationFn: (action: "install" | "restart" | "sync") =>
      api(
        `${path}/${action}`,
        "POST",
        action === "install"
          ? { version: version.trim(), sha256: sha256.trim() || undefined }
          : undefined,
      ),
    onSuccess: () => {
      open(null);
      void client.invalidateQueries({ queryKey: ["nodes"] });
      void client.invalidateQueries({ queryKey: [`nodes/${node.id}`] });
      toast.success(t("saved"));
    },
    onError: (e) => toast.error(e.message),
  });
  const unavailable = !node.online || mutation.isPending;
  const installLabel = t(
    state?.installed ? "install" : "hostDetail.kernel.install",
  );
  const hash = state?.config_hash;
  const [refreshingReleases, setRefreshingReleases] = useState(false);
  async function copyHash() {
    if (!hash) return;
    try {
      if (!(await copyText(hash))) {
        toast.error(t("failed"));
        return;
      }
      toast.success(t("copied"));
    } catch {
      toast.error(t("failed"));
    }
  }
  return (
    <Card className="kernelControl">
      <header className="kernelControlHead">
        <h2>
          <Box size={18} aria-hidden="true" />
          {cap.name}
        </h2>
        <Badge className={state?.running ? "success" : ""}>
          {(state?.installed || state?.running) && <b />}
          {t(
            state?.running
              ? "running"
              : state?.installed
                ? "stopped"
                : "notInstalled",
          )}
        </Badge>
      </header>
      <dl className="kernelMeta">
        <div>
          <dt>{t("version")}</dt>
          <dd>
            <code title={state?.version}>
              {state?.version || t("hostsUI.unknown")}
            </code>
          </dd>
        </div>
        <div>
          <dt>{t("configHash")}</dt>
          <dd>
            {hash ? (
              <button
                type="button"
                className="kernelHash"
                title={hash}
                aria-label={t("hostDetail.kernel.copyHash")}
                onClick={copyHash}
              >
                <span>{hash}</span>
                <Copy size={12} aria-hidden="true" />
              </button>
            ) : (
              <code>{t("hostsUI.unknown")}</code>
            )}
          </dd>
        </div>
      </dl>
      {state?.last_error && (
        <p className="kernelError" role="alert">
          <AlertCircle size={15} aria-hidden="true" />
          <span>{state.last_error}</span>
        </p>
      )}
      <footer className="kernelActions">
        <div className="kernelOperations">
          {state?.installed && (
            <>
              <Button
                className="sm subtle"
                disabled={unavailable}
                onClick={() => mutation.mutate("sync")}
              >
                <RefreshCw size={13} aria-hidden="true" />
                {t("sync")}
              </Button>
              <Button
                className="sm"
                disabled={unavailable}
                onClick={() => mutation.mutate("restart")}
              >
                <RotateCcw size={13} aria-hidden="true" />
                {t("restart")}
              </Button>
            </>
          )}
          <Button
            className={state?.installed ? "sm" : "sm primary"}
            disabled={unavailable}
            onClick={() => {
              setVersion("latest");
              setCustomVersion(false);
              setSha256("");
              open("install");
            }}
          >
            <Download size={13} aria-hidden="true" />
            {installLabel}
          </Button>
        </div>
        <div className="kernelDiagnostics">
          <Button
            className="sm ghost"
            disabled={mutation.isPending}
            onClick={() => open("preview")}
          >
            <FileCode2 size={14} aria-hidden="true" />
            {t("preview")}
          </Button>
          <Button
            className="sm ghost"
            disabled={unavailable}
            onClick={() => open("logs")}
          >
            <FileText size={14} aria-hidden="true" />
            {t("logs")}
          </Button>
        </div>
      </footer>
      {modal && (
        <Dialog
          title={`${cap.name} · ${modal === "install" ? installLabel : t(modal)}`}
          onClose={() => {
            if (!mutation.isPending) open(null);
          }}
        >
          {modal === "logs" ? (
            <Logs path={path} />
          ) : modal === "preview" ? (
            <Preview path={path} />
          ) : (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                mutation.mutate("install");
              }}
            >
              <Label>
                {t("version")}
                <div className="row" style={{ gap: "0.5rem" }}>
                  <Select
                    style={{ flex: 1 }}
                    value={customVersion ? "__custom__" : version}
                    onChange={(e) => {
                      const val = e.target.value;
                      if (val === "__custom__") {
                        setCustomVersion(true);
                        if (version === "latest") setVersion("");
                      } else {
                        setCustomVersion(false);
                        setVersion(val);
                      }
                    }}
                  >
                    <option value="latest">
                      latest ({t("hostDetail.kernel.latestOption")})
                    </option>
                    {(releases.data?.releases ?? []).map((rel) => {
                      const date = rel.published_at
                        ? ` (${rel.published_at.slice(0, 10)})`
                        : "";
                      return (
                        <option key={rel.tag} value={rel.tag}>
                          {rel.tag}
                          {date}
                        </option>
                      );
                    })}
                    <option value="__custom__">
                      {t("hostDetail.kernel.customVersion")}
                    </option>
                  </Select>
                  <Button
                    className="sm ghost"
                    disabled={releases.isFetching || refreshingReleases}
                    aria-label={t("refresh")}
                    title={t("refresh")}
                    onClick={async () => {
                      setRefreshingReleases(true);
                      try {
                        const fresh = await api<{
                          kernel_type: string;
                          releases: {
                            tag: string;
                            name: string;
                            published_at: string;
                          }[];
                          error?: string;
                        }>(`kernels/${cap.type}/releases?force=1`);
                        client.setQueryData(
                          ["kernel-releases", cap.type],
                          fresh,
                        );
                      } catch (err) {
                        toast.error(
                          err instanceof Error ? err.message : String(err),
                        );
                      } finally {
                        setRefreshingReleases(false);
                      }
                    }}
                  >
                    <RefreshCw
                      size={14}
                      className={refreshingReleases ? "realitySpin" : undefined}
                      aria-hidden="true"
                    />
                  </Button>
                </div>
              </Label>
              {releases.isFetching && (
                <small>{t("hostDetail.kernel.loadingVersions")}</small>
              )}
              {releases.data?.error && (
                <small>
                  {t("hostDetail.kernel.versionsUnavailable", {
                    detail: releases.data.error,
                  })}
                </small>
              )}
              {customVersion && (
                <Label>
                  {t("hostDetail.kernel.customVersionInput")}
                  <Input
                    required
                    placeholder="v1.12.0"
                    value={version}
                    onChange={(e) => setVersion(e.target.value)}
                  />
                </Label>
              )}
              <Label>
                {t("kernelArchiveSHA256")}
                <Input
                  value={sha256}
                  pattern="[A-Fa-f0-9]{64}"
                  onChange={(e) => setSha256(e.target.value.trim())}
                  spellCheck={false}
                />
              </Label>
              <Button
                className="primary"
                type="submit"
                disabled={unavailable || !version.trim()}
              >
                {installLabel}
              </Button>
            </form>
          )}
        </Dialog>
      )}
    </Card>
  );
}
