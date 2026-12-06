import { useMutation } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "react-router-dom";
import { toast } from "sonner";
import { ApiError, type Node, api } from "../../api";
import { CopyButton, PageHeader } from "../../components/common";
import {
  type ListView,
  SearchBox,
  ViewSwitch,
} from "../../components/common/ManagementTools";
import { QRCodeSvg } from "../../components/common/QRCodeSvg";
import {
  Badge,
  Button,
  Card,
  Dialog,
  Input,
  Select,
} from "../../components/ui";
import { InboundForm } from "./InboundForm";
import { InboundRow } from "./InboundRow";
import { invalidateInbounds } from "./invalidateInbounds";
import { stackLabel } from "./stackLabels";
import type { Inbound, InboundConfig, KernelCapabilities } from "./types";

type Modal =
  | { action: "newInbound" }
  | { action: "editInbound"; item: Inbound; initial: InboundConfig }
  | { action: "deleteInbound"; item: Inbound }
  | {
      action: "management.share";
      id: number;
      name: string;
      protocol: string;
      uri?: string;
    };

export function InboundManager({
  hosts,
  nodeId,
  kernels,
  records,
  hideHeader = false,
}: {
  hosts: Node[];
  nodeId?: number;
  kernels: KernelCapabilities[];
  records: Inbound[];
  hideHeader?: boolean;
}) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const owner =
    nodeId ?? hosts.find((h) => String(h.id) === params.get("host"))?.id;
  const [kernel, setKernel] = useState("");
  const [protocol, setProtocol] = useState("");
  const [search, setSearch] = useState("");
  const [view, setView] = useState<ListView>("cards");
  const [modal, open] = useState<Modal | null>(null);
  const hostDetail = nodeId !== undefined;
  const byId = new Map(hosts.map((h) => [h.id, h]));
  const counts = new Map<number, number>();
  for (const i of records)
    counts.set(i.node_id, (counts.get(i.node_id) ?? 0) + 1);
  const query = search.trim().toLowerCase();
  const items = records.filter(
    (i) =>
      (!kernel || i.kernel_type === kernel) &&
      (!owner || i.node_id === owner) &&
      (!protocol || i.protocol === protocol) &&
      [i.name, hostDetail ? "" : byId.get(i.node_id)?.name, i.port, i.protocol]
        .join(" ")
        .toLowerCase()
        .includes(query),
  );
  const protocols = Array.from(
    new Set([
      ...kernels.flatMap((k) => k.protocols.map((p) => p.protocol)),
      ...records.map((i) => i.protocol),
    ]),
  );
  const dismiss = () => open(null);
  const saved = () => {
    dismiss();
    toast.success(t("saved"));
  };
  const remove = useMutation({
    mutationFn: (item: Inbound) => api(`inbounds/${item.id}`, "DELETE"),
    onSuccess: (_, item) => {
      invalidateInbounds(item.node_id);
      saved();
    },
    onError: (err) =>
      toast.error(t("management.changeError", { reason: err.message })),
  });
  const share = useMutation({
    mutationFn: (id: number) =>
      api<{ uri: string; name: string; protocol: string }>(
        `inbounds/${id}/uri`,
      ),
    onSuccess: ({ uri, name, protocol }, id) =>
      open((current) =>
        current?.action === "management.share" && current.id === id
          ? { ...current, uri, name, protocol }
          : current,
      ),
    onError: (err, id) => {
      open((current) =>
        current?.action === "management.share" && current.id === id
          ? null
          : current,
      );
      toast.error(
        err instanceof ApiError &&
          err.status === 400 &&
          err.message.startsWith("no sharing credentials")
          ? t("management.noCredentials")
          : t("management.shareError", { reason: err.message }),
      );
    },
  });

  function selectHost(id?: number) {
    const next = new URLSearchParams(params);
    if (id) next.set("host", String(id));
    else next.delete("host");
    setParams(next);
  }

  const rows = items.map((item) => (
    <InboundRow
      key={item.id}
      item={item}
      host={byId.get(item.node_id)}
      kernel={kernels.find((k) => k.type === item.kernel_type)}
      hostDetail={hostDetail}
      view={view}
      sharing={share.isPending}
      onShare={() => {
        open({
          action: "management.share",
          id: item.id,
          name: item.name,
          protocol: item.protocol,
        });
        share.mutate(item.id);
      }}
      onDelete={() => open({ action: "deleteInbound", item })}
      onEdit={(initial) => open({ action: "editInbound", item, initial })}
    />
  ));

  return (
    <>
      {!hostDetail && (
        <>
          {!hideHeader && (
            <PageHeader title={t("nodes")} desc={t("inboundsDesc")} />
          )}
          <fieldset className="hostPills" aria-label={t("ownerHost")}>
            {[
              {
                id: undefined,
                name: t("management.all"),
                count: records.length,
              },
              ...hosts.map((h) => ({
                id: h.id,
                name: h.name,
                count: counts.get(h.id) ?? 0,
              })),
            ].map((h) => (
              <button
                type="button"
                key={h.id ?? "all"}
                aria-pressed={owner === h.id}
                onClick={() => selectHost(h.id)}
              >
                <span>{h.name}</span>
                <span className="pillCount">{h.count}</span>
              </button>
            ))}
          </fieldset>
          {!hosts.length && <Link to="/hosts">{t("createHostFirst")}</Link>}
        </>
      )}
      <div className="managementToolbar">
        <SearchBox
          label={t(hostDetail ? "hostDetail.inboundSearch" : "inboundSearch")}
          value={search}
          onChange={setSearch}
        />
        <div className="toolbarGroup">
          <Select
            aria-label={t("kernel")}
            value={kernel}
            onChange={(e) => setKernel(e.target.value)}
          >
            <option value="">{t("allKernels")}</option>
            {kernels.map((k) => (
              <option key={k.type} value={k.type}>
                {stackLabel(k.type, t)}
              </option>
            ))}
          </Select>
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
          <ViewSwitch value={view} onChange={setView} />
          <Button
            className="primary"
            disabled={!hosts.length || !kernels.length}
            onClick={() => open({ action: "newInbound" })}
          >
            <Plus size={15} />
            {t("newInbound")}
          </Button>
        </div>
      </div>
      {!items.length ? (
        <Card className="empty">{t("noInbounds")}</Card>
      ) : view === "cards" ? (
        <div className="managementGrid">{rows}</div>
      ) : (
        <div className="managementTableWrap">
          <table
            className={`managementTable inboundTable${hostDetail ? " hostInboundTable" : ""}`}
            aria-label={t("nodes")}
          >
            <thead>
              <tr>
                <th scope="col">{t("management.endpoint")}</th>
                <th scope="col">{t("management.stack")}</th>
                <th scope="col">{t("port")}</th>
                {!hostDetail && <th scope="col">{t("ownerHost")}</th>}
                <th scope="col">{t("management.actions")}</th>
              </tr>
            </thead>
            <tbody>{rows}</tbody>
          </table>
        </div>
      )}
      {modal && (
        <Dialog title={t(modal.action)} onClose={dismiss}>
          {modal.action === "management.share" ? (
            <div className="stack inboundShare">
              <div className="row wrap">
                <strong>{modal.name}</strong>
                <Badge>{stackLabel(modal.protocol, t)}</Badge>
              </div>
              {modal.uri ? (
                <>
                  <QRCodeSvg value={modal.uri} />
                  <Input
                    readOnly
                    value={modal.uri}
                    aria-label={t("uri")}
                    onFocus={(e) => e.target.select()}
                  />
                  <CopyButton
                    value={modal.uri}
                    label={t("management.copyUri")}
                  />
                </>
              ) : (
                <output>{t("loading")}</output>
              )}
            </div>
          ) : modal.action === "deleteInbound" ? (
            <div className="stack">
              <p>{t("confirmInbound", { name: modal.item.name })}</p>
              <div className="row">
                <Button onClick={dismiss}>{t("cancel")}</Button>
                <Button
                  className="danger"
                  disabled={remove.isPending}
                  onClick={() => remove.mutate(modal.item)}
                >
                  {t("deleteInbound")}
                </Button>
              </div>
            </div>
          ) : (
            <InboundForm
              nodes={hosts}
              nodeId={nodeId}
              initialNodeId={owner}
              caps={kernels}
              preferred={kernel}
              initial={modal.action === "editInbound" ? modal.initial : {}}
              item={modal.action === "editInbound" ? modal.item : undefined}
              onNavigate={dismiss}
              done={saved}
            />
          )}
        </Dialog>
      )}
    </>
  );
}
