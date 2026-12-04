import { useMutation } from "@tanstack/react-query";
import { Link2, Pencil, Plus, QrCode, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { type ExternalNode, api, client, useResource } from "../../api";
import { CopyButton, ErrorState } from "../../components/common";
import { SearchBox } from "../../components/common/ManagementTools";
import { QRCodeSvg } from "../../components/common/QRCodeSvg";
import {
  Badge,
  Button,
  Card,
  Dialog,
  Select,
  Skeleton,
  Switch,
} from "../../components/ui";
import { stackLabel } from "../kernels/stackLabels";
import { ExternalNodeFormModal } from "./ExternalNodeFormModal";
import { ImportExternalModal } from "./ImportExternalModal";
import { hostPort, invalidateExternalNodes, protocols } from "./model";
import "./external.css";

type Modal =
  | { kind: "add" | "import" }
  | { kind: "edit" | "delete" | "qr"; item: ExternalNode };

function ExternalCard({
  item,
  open,
}: { item: ExternalNode; open: (modal: Modal) => void }) {
  const { t } = useTranslation();
  const toggle = useMutation({
    mutationFn: (enabled: boolean) =>
      api<ExternalNode>(`external-nodes/${item.id}`, "PUT", { enabled }),
    onSuccess: (updated) => {
      client.setQueryData<ExternalNode[]>(["external-nodes"], (old) =>
        old?.map((n) => (n.id === item.id ? updated : n)),
      );
      return invalidateExternalNodes();
    },
    onError: (e) =>
      toast.error(t("management.changeError", { reason: e.message })),
  });
  const enabled = toggle.isPending ? toggle.variables : item.enabled;
  const qr = t("externalNodes.showQr", { name: item.name });
  const edit = t("management.editNamed", { name: item.name });
  const remove = t("management.deleteNamed", { name: item.name });
  return (
    <Card className="externalCard">
      <div className="externalIdentity">
        <span
          className={`statusDot${enabled ? " externalEnabled" : ""}`}
          role="img"
          aria-label={t(enabled ? "enabled" : "disabled")}
          title={t(enabled ? "enabled" : "disabled")}
        />
        <strong>{item.name}</strong>
        <Badge>{stackLabel(item.protocol, t)}</Badge>
      </div>
      <code className="fingerprint">{hostPort(item.host, item.port)}</code>
      {!!item.tags?.length && (
        <div className="externalTags">
          {item.tags.map((tag) => (
            <Badge key={tag}>{tag}</Badge>
          ))}
        </div>
      )}
      <div className="compactActions inboundActions">
        {item.raw_uri && (
          <>
            <CopyButton value={item.raw_uri} label={t("copyLink")} />
            <Button
              title={qr}
              aria-label={qr}
              onClick={() => open({ kind: "qr", item })}
            >
              <QrCode size={14} />
            </Button>
          </>
        )}
        <Button
          title={edit}
          aria-label={edit}
          disabled={toggle.isPending}
          onClick={() => open({ kind: "edit", item })}
        >
          <Pencil size={14} />
        </Button>
        <Button
          title={remove}
          aria-label={remove}
          disabled={toggle.isPending}
          onClick={() => open({ kind: "delete", item })}
        >
          <Trash2 size={14} />
        </Button>
        <Switch
          role="switch"
          aria-label={t("management.enableNamed", { name: item.name })}
          checked={enabled}
          disabled={toggle.isPending}
          onChange={(e) => toggle.mutate(e.target.checked)}
        />
      </div>
    </Card>
  );
}

export function ExternalNodesTab() {
  const { t } = useTranslation();
  const nodes = useResource<ExternalNode[]>("external-nodes");
  const [search, setSearch] = useState("");
  const [protocol, setProtocol] = useState("");
  const [modal, open] = useState<Modal | null>(null);
  const close = () => open((current) => (current === modal ? null : current));
  const remove = useMutation({
    mutationFn: (id: number) => api(`external-nodes/${id}`, "DELETE"),
    onSuccess: async () => {
      await invalidateExternalNodes();
      toast.success(t("externalNodes.deleted"));
      close();
    },
    onError: (e) => toast.error(e.message),
  });
  const query = search.trim().toLowerCase();
  const matches = nodes.data?.filter(
    (n) =>
      (!protocol || n.protocol === protocol) &&
      [n.name, n.host, hostPort(n.host, n.port), n.protocol, ...(n.tags || [])]
        .join(" ")
        .toLowerCase()
        .includes(query),
  );
  return (
    <>
      <div className="managementToolbar">
        <div className="toolbarGroup externalFilters">
          <SearchBox
            label={t("externalNodes.search")}
            value={search}
            onChange={setSearch}
          />
          <Select
            aria-label={t("protocol")}
            value={protocol}
            onChange={(e) => setProtocol(e.target.value)}
          >
            <option value="">{t("allProtocols")}</option>
            {protocols.map((p) => (
              <option key={p} value={p}>
                {stackLabel(p, t)}
              </option>
            ))}
          </Select>
        </div>
        <div className="toolbarGroup">
          <Button onClick={() => open({ kind: "add" })}>
            <Plus size={15} />
            {t("externalNodes.add")}
          </Button>
          <Button className="primary" onClick={() => open({ kind: "import" })}>
            <Link2 size={15} />
            {t("externalNodes.import")}
          </Button>
        </div>
      </div>
      {nodes.isPending ? (
        <Skeleton />
      ) : nodes.isError ? (
        <ErrorState error={nodes.error} retry={nodes.refetch} />
      ) : matches?.length ? (
        <div className="managementGrid">
          {matches.map((item) => (
            <ExternalCard key={item.id} item={item} open={open} />
          ))}
        </div>
      ) : (
        <Card className="empty">{t("externalNodes.empty")}</Card>
      )}
      {modal?.kind === "import" && <ImportExternalModal onClose={close} />}
      {(modal?.kind === "add" || modal?.kind === "edit") && (
        <ExternalNodeFormModal
          item={modal.kind === "edit" ? modal.item : undefined}
          onClose={close}
        />
      )}
      {modal?.kind === "qr" && (
        <Dialog
          title={t("externalNodes.showQr", { name: modal.item.name })}
          onClose={close}
        >
          <div className="stack inboundShare">
            <QRCodeSvg value={modal.item.raw_uri} />
            <CopyButton value={modal.item.raw_uri} label={t("copyLink")} />
          </div>
        </Dialog>
      )}
      {modal?.kind === "delete" && (
        <Dialog title={t("externalNodes.remove")} onClose={close}>
          <div className="stack">
            <p>{t("confirmInbound", { name: modal.item.name })}</p>
            <div className="externalFooter">
              <Button onClick={close}>{t("cancel")}</Button>
              <Button
                className="danger"
                disabled={remove.isPending}
                onClick={() => remove.mutate(modal.item.id)}
              >
                {t("delete")}
              </Button>
            </div>
          </div>
        </Dialog>
      )}
    </>
  );
}
