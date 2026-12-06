import { useMutation } from "@tanstack/react-query";
import { Pencil, Share2, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { toast } from "sonner";
import { type Node, api, client } from "../../api";
import type { ListView } from "../../components/common/ManagementTools";
import { Badge, Button, Card, Switch } from "../../components/ui";
import { invalidateInbounds } from "./invalidateInbounds";
import { stackLabel } from "./stackLabels";
import {
  type Inbound,
  type InboundConfig,
  type KernelCapabilities,
  readConfig,
} from "./types";

export function InboundRow({
  item,
  host,
  kernel,
  hostDetail = false,
  view,
  sharing,
  onEdit,
  onDelete,
  onShare,
}: {
  item: Inbound;
  host?: Node;
  kernel?: KernelCapabilities;
  hostDetail?: boolean;
  view: ListView;
  sharing: boolean;
  onEdit: (cfg: InboundConfig) => void;
  onDelete: () => void;
  onShare: () => void;
}) {
  const { t } = useTranslation();
  const toggle = useMutation({
    mutationFn: (enabled: boolean) =>
      api<Inbound>(`inbounds/${item.id}`, "PATCH", { enabled }),
    onSuccess: (updated) => {
      for (const key of ["inbounds", `nodes/${item.node_id}/inbounds`]) {
        client.setQueryData<Inbound[]>([key], (old) =>
          old?.map((i) => (i.id === item.id ? updated : i)),
        );
      }
      invalidateInbounds(item.node_id);
      toast.success(t("saved"));
    },
    onError: (err) =>
      toast.error(t("management.changeError", { reason: err.message })),
  });
  const hostName = host?.name ?? t("charts.hostId", { id: item.node_id });
  let cfg: InboundConfig | undefined;
  try {
    cfg = readConfig(item.config_json);
  } catch {
    /* Keep invalid records available for deletion. */
  }
  const cap = kernel?.protocols.find((p) => p.protocol === item.protocol);
  const transport = cfg?.transport || cap?.transports[0]?.type;
  const security =
    cfg?.security ||
    cap?.transports.find((tr) => tr.type === transport)?.securities[0];
  const stack = cfg
    ? [item.protocol, transport, security, cfg.flow]
        .filter((v): v is string => !!v && v !== "none")
        .map((v) => stackLabel(v, t))
    : [t("invalidJson")];
  const fingerprint = [
    ...stack,
    t("management.portNumber", { port: item.port }),
    hostName,
  ].join(t("management.separator"));
  const stackTags = hostDetail && (
    <span className="hostInboundStack">
      {Array.from(new Set(stack)).map((part) => (
        <span key={part}>{part}</span>
      ))}
    </span>
  );
  const edit = () => cfg && onEdit(cfg);
  const pending = toggle.isPending;
  const editable = !!cfg && !!kernel && !pending;
  const identity = (
    <div className="inboundIdentity">
      <span
        className={`statusDot${host?.online ? " isOnline" : ""}`}
        role="img"
        aria-label={t(host?.online ? "online" : "offline")}
        title={t(host?.online ? "online" : "offline")}
      />
      <button
        type="button"
        onClick={edit}
        disabled={!editable}
        title={item.name}
      >
        <span>{item.name}</span>
      </button>
      <Badge>{stackLabel(item.kernel_type, t)}</Badge>
    </div>
  );
  const editLabel = t("management.editNamed", { name: item.name });
  const deleteLabel = t("management.deleteNamed", { name: item.name });
  const actions = (
    <div className="compactActions inboundActions">
      <Button onClick={onShare} disabled={sharing}>
        <Share2 size={13} />
        {t("management.share")}
      </Button>
      <Button
        onClick={edit}
        disabled={!editable}
        title={editLabel}
        aria-label={editLabel}
      >
        <Pencil size={13} />
      </Button>
      <Button
        onClick={onDelete}
        disabled={pending}
        title={deleteLabel}
        aria-label={deleteLabel}
      >
        <Trash2 size={13} />
      </Button>
      <Switch
        role="switch"
        aria-label={t("management.enableNamed", { name: item.name })}
        disabled={pending}
        checked={pending ? toggle.variables : item.enabled}
        onChange={(e) => toggle.mutate(e.target.checked)}
      />
    </div>
  );
  return view === "cards" ? (
    <Card className="inboundCard">
      {identity}
      {hostDetail ? (
        <div className="hostInboundFingerprint">
          {stackTags}
          <span className="hostInboundPort" title={t("port")}>
            {t("management.portNumber", { port: item.port })}
          </span>
        </div>
      ) : (
        <div className="fingerprint" title={fingerprint}>
          {fingerprint}
        </div>
      )}
      {actions}
    </Card>
  ) : (
    <tr>
      <td>{identity}</td>
      <td className="fingerprint">
        {stackTags || stack.join(t("management.separator"))}
      </td>
      <td className={hostDetail ? "hostInboundPort" : "tabular-nums"}>
        {item.port}
      </td>
      {!hostDetail && (
        <td>
          <Link to={`/hosts/${item.node_id}`}>{hostName}</Link>
        </td>
      )}
      <td>{actions}</td>
    </tr>
  );
}
