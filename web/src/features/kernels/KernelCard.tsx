import { useMutation } from "@tanstack/react-query";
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
  const path = `nodes/${node.id}/kernels/${cap.type}`;
  const mutation = useMutation({
    mutationFn: (action: "install" | "restart" | "sync") =>
      api(
        `${path}/${action}`,
        "POST",
        action === "install" ? { version: version.trim() } : undefined,
      ),
    onSuccess: () => {
      open(null);
      void client.invalidateQueries({ queryKey: ["nodes"] });
      void client.invalidateQueries({ queryKey: [`nodes/${node.id}`] });
      toast.success(t("saved"));
    },
    onError: (e) => toast.error(e.message),
  });
  return (
    <Card className="stack kernelControl">
      <div className="row spread">
        <h2>{cap.name}</h2>
        <Badge className={state?.running ? "online" : ""}>
          {t(
            state?.running
              ? "running"
              : state?.installed
                ? "stopped"
                : "notInstalled",
          )}
        </Badge>
      </div>
      <dl className="kernelMeta">
        <div>
          <dt>{t("version")}</dt>
          <dd>{state?.version || t("hostsUI.unknown")}</dd>
        </div>
        <div>
          <dt>{t("configHash")}</dt>
          <dd title={state?.config_hash}>
            {state?.config_hash?.slice(0, 12) || t("hostsUI.unknown")}
          </dd>
        </div>
      </dl>
      {state?.last_error && (
        <p className="danger" role="alert">
          {state.last_error}
        </p>
      )}
      <div className="row wrap">
        {(["install", "sync", "restart", "preview", "logs"] as const).map(
          (action) => (
            <Button
              key={action}
              disabled={
                mutation.isPending || (!node.online && action !== "preview")
              }
              onClick={() => {
                if (action === "sync" || action === "restart")
                  mutation.mutate(action);
                else {
                  setVersion("latest");
                  open(action);
                }
              }}
            >
              {t(action)}
            </Button>
          ),
        )}
      </div>
      {modal && (
        <Dialog
          title={`${cap.name} · ${t(modal)}`}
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
                <Input
                  required
                  value={version}
                  onChange={(e) => setVersion(e.target.value)}
                />
              </Label>
              <Button
                className="primary"
                type="submit"
                disabled={mutation.isPending || !version.trim()}
              >
                {t("install")}
              </Button>
            </form>
          )}
        </Dialog>
      )}
    </Card>
  );
}
