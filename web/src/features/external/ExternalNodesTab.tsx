import { useMutation } from "@tanstack/react-query";
import type { TFunction } from "i18next";
import {
  Filter,
  Link2,
  Pencil,
  Plus,
  QrCode,
  RefreshCw,
  Rss,
  Trash2,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type ExternalNode,
  type ExternalSubscription,
  type ExternalSubscriptionSyncResult,
  api,
  bytes,
  client,
  useResource,
} from "../../api";
import { CopyButton, ErrorState, TrafficBar } from "../../components/common";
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
import { relativeTime } from "../../relativeTime";
import { stackLabel } from "../kernels/stackLabels";
import { ExternalNodeFormModal } from "./ExternalNodeFormModal";
import { ExternalSubscriptionModal } from "./ExternalSubscriptionModal";
import { ImportExternalModal } from "./ImportExternalModal";
import { hostPort, invalidateExternalNodes, protocols } from "./model";
import "./external.css";

type Modal =
  | { kind: "add" | "import" | "addSub" | "batchDelete" }
  | { kind: "edit" | "delete" | "qr"; item: ExternalNode }
  | { kind: "editSub" | "deleteSub"; sub: ExternalSubscription };

function formatIntervalLabel(mins: number, t: TFunction) {
  if (mins <= 0) return t("externalNodes.intervalManual");
  if (mins % 60 === 0)
    return t("externalNodes.intervalHours", { h: mins / 60 });
  return t("externalNodes.intervalMinutes", { m: mins });
}

function SubscriptionCard({
  sub,
  activeFilter,
  onToggleFilter,
  open,
}: {
  sub: ExternalSubscription;
  activeFilter: boolean;
  onToggleFilter: () => void;
  open: (modal: Modal) => void;
}) {
  const { t, i18n } = useTranslation();
  const sync = useMutation({
    mutationFn: () =>
      api<ExternalSubscriptionSyncResult>(
        `external-subscriptions/${sub.id}/sync`,
        "POST",
      ),
    onSuccess: async (res) => {
      await invalidateExternalNodes();
      toast.success(t("externalNodes.subSynced", { n: res.synced }));
    },
    onError: async (e) => {
      await invalidateExternalNodes();
      toast.error(e.message);
    },
  });
  const toggle = useMutation({
    mutationFn: (enabled: boolean) =>
      api<ExternalSubscription>(`external-subscriptions/${sub.id}`, "PUT", {
        enabled,
      }),
    onSuccess: (updated) => {
      client.setQueryData<ExternalSubscription[]>(
        ["external-subscriptions"],
        (old) => old?.map((s) => (s.id === sub.id ? updated : s)),
      );
      return invalidateExternalNodes();
    },
    onError: (e) =>
      toast.error(t("management.changeError", { reason: e.message })),
  });
  const enabled = toggle.isPending ? toggle.variables : sub.enabled;
  const usedBytes = (sub.upload_bytes || 0) + (sub.download_bytes || 0);
  const hasTraffic = sub.total_bytes > 0;
  const expireText =
    sub.expire_at > 0
      ? new Date(sub.expire_at * 1000).toLocaleDateString(i18n.language)
      : "";

  return (
    <Card
      className={`externalSubCard${activeFilter ? " externalSubCardActive" : ""}`}
    >
      <div className="externalIdentity">
        <span
          className={`statusDot${enabled ? " externalEnabled" : ""}`}
          role="img"
          aria-label={t(enabled ? "enabled" : "disabled")}
          title={t(enabled ? "enabled" : "disabled")}
        />
        <strong>{sub.name}</strong>
        <Badge>{t("externalNodes.subNodeCount", { n: sub.node_count })}</Badge>
      </div>
      <div className="externalSubMeta">
        <span>{formatIntervalLabel(sub.sync_interval_minutes, t)}</span>
        <span>
          {sub.last_synced_at > 0
            ? t("externalNodes.subLastSynced", {
                time: relativeTime(sub.last_synced_at * 1000, i18n.language),
              })
            : t("externalNodes.subNeverSynced")}
        </span>
        {expireText && (
          <span>{t("externalNodes.subExpire", { date: expireText })}</span>
        )}
      </div>
      {hasTraffic && (
        <div className="externalSubTraffic">
          <div className="externalSubTrafficRow">
            <span>
              {t("externalNodes.subTraffic", {
                used: bytes(usedBytes),
                total: bytes(sub.total_bytes),
              })}
            </span>
          </div>
          <TrafficBar
            value={usedBytes}
            max={sub.total_bytes}
            size="sm"
            label={sub.name}
          />
        </div>
      )}
      {!!sub.tags?.length && (
        <div className="externalTags">
          {sub.tags.map((tag) => (
            <Badge key={tag}>{tag}</Badge>
          ))}
        </div>
      )}
      {sub.last_error && (
        <p className="externalSubError" role="alert">
          {sub.last_error}
        </p>
      )}
      <div className="compactActions inboundActions">
        <Button
          disabled={sync.isPending}
          onClick={() => sync.mutate()}
          title={t("externalNodes.syncNow")}
        >
          <RefreshCw
            size={14}
            className={sync.isPending ? "externalSpin" : undefined}
          />
          {t("externalNodes.syncNow")}
        </Button>
        <Button
          className={activeFilter ? "primary" : undefined}
          onClick={onToggleFilter}
        >
          <Filter size={14} />
          {t(
            activeFilter
              ? "externalNodes.subShowingNodes"
              : "externalNodes.subFilterNodes",
          )}
        </Button>
        <Button
          title={t("management.editNamed", { name: sub.name })}
          aria-label={t("management.editNamed", { name: sub.name })}
          onClick={() => open({ kind: "editSub", sub })}
        >
          <Pencil size={14} />
        </Button>
        <Button
          title={t("management.deleteNamed", { name: sub.name })}
          aria-label={t("management.deleteNamed", { name: sub.name })}
          onClick={() => open({ kind: "deleteSub", sub })}
        >
          <Trash2 size={14} />
        </Button>
        <Switch
          role="switch"
          aria-label={t("management.enableNamed", { name: sub.name })}
          checked={enabled}
          disabled={toggle.isPending}
          onChange={(e) => toggle.mutate(e.target.checked)}
        />
      </div>
    </Card>
  );
}

function ExternalCard({
  item,
  subName,
  selected,
  onToggleSelect,
  open,
}: {
  item: ExternalNode;
  subName?: string;
  selected: boolean;
  onToggleSelect: (id: number) => void;
  open: (modal: Modal) => void;
}) {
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
    <Card className={`externalCard${selected ? " externalCardSelected" : ""}`}>
      <div className="externalIdentity">
        <input
          type="checkbox"
          className="externalCheckbox"
          aria-label={t("externalNodes.selectNode", { name: item.name })}
          checked={selected}
          onChange={() => onToggleSelect(item.id)}
        />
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
      {(subName || !!item.tags?.length) && (
        <div className="externalTags">
          {subName && <Badge>{subName}</Badge>}
          {item.tags?.map((tag) => (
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
  const subs = useResource<ExternalSubscription[]>("external-subscriptions");
  const [search, setSearch] = useState("");
  const [protocol, setProtocol] = useState("");
  const [sourceFilter, setSourceFilter] = useState("");
  const [selectedIds, setSelectedIds] = useState<Set<number>>(new Set());
  const [modal, open] = useState<Modal | null>(null);
  const close = () => open((current) => (current === modal ? null : current));

  const subNameById = useMemo(() => {
    const map = new Map<number, string>();
    for (const s of subs.data ?? []) {
      map.set(s.id, s.name);
    }
    return map;
  }, [subs.data]);

  useEffect(() => {
    if (!nodes.data) return;
    const valid = new Set(nodes.data.map((n) => n.id));
    setSelectedIds((prev) => {
      if (prev.size === 0) return prev;
      const next = new Set<number>();
      for (const id of prev) {
        if (valid.has(id)) next.add(id);
      }
      return next.size === prev.size ? prev : next;
    });
  }, [nodes.data]);

  const remove = useMutation({
    mutationFn: (id: number) => api(`external-nodes/${id}`, "DELETE"),
    onSuccess: async () => {
      await invalidateExternalNodes();
      toast.success(t("externalNodes.deleted"));
      close();
    },
    onError: (e) => toast.error(e.message),
  });

  const batchRemove = useMutation({
    mutationFn: (ids: number[]) =>
      api<{ deleted: number }>("external-nodes/batch-delete", "POST", { ids }),
    onSuccess: async (res) => {
      setSelectedIds(new Set());
      await invalidateExternalNodes();
      toast.success(t("externalNodes.batchDeleted", { n: res.deleted }));
      close();
    },
    onError: (e) => toast.error(e.message),
  });

  const removeSub = useMutation({
    mutationFn: (id: number) => api(`external-subscriptions/${id}`, "DELETE"),
    onSuccess: async (_, id) => {
      if (sourceFilter === `sub:${id}`) setSourceFilter("");
      await invalidateExternalNodes();
      toast.success(t("externalNodes.subDeleted"));
      close();
    },
    onError: (e) => toast.error(e.message),
  });

  const query = search.trim().toLowerCase();
  const matches = useMemo(
    () =>
      nodes.data?.filter((n) => {
        if (protocol && n.protocol !== protocol) return false;
        if (sourceFilter === "manual" && n.subscription_id) return false;
        if (sourceFilter.startsWith("sub:")) {
          const target = Number(sourceFilter.slice(4));
          if (n.subscription_id !== target) return false;
        }
        const subName = n.subscription_id
          ? (subNameById.get(n.subscription_id) ?? "")
          : "";
        return [
          n.name,
          n.host,
          hostPort(n.host, n.port),
          n.protocol,
          subName,
          ...(n.tags || []),
        ]
          .join(" ")
          .toLowerCase()
          .includes(query);
      }) ?? [],
    [nodes.data, protocol, sourceFilter, query, subNameById],
  );

  const visibleSelectedCount = matches.reduce(
    (count, n) => count + (selectedIds.has(n.id) ? 1 : 0),
    0,
  );
  const allVisibleSelected =
    matches.length > 0 && visibleSelectedCount === matches.length;

  const toggleSelect = (id: number) => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const toggleSelectAllVisible = () => {
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (allVisibleSelected) {
        for (const n of matches) next.delete(n.id);
      } else {
        for (const n of matches) next.add(n.id);
      }
      return next;
    });
  };

  return (
    <>
      <section className="externalSubsSection">
        <div className="externalSubHeader">
          <h3>
            <Rss size={15} />
            {t("externalNodes.subsTitle")}
            {!!subs.data?.length && <Badge>{subs.data.length}</Badge>}
          </h3>
          <Button className="primary" onClick={() => open({ kind: "addSub" })}>
            <Plus size={15} />
            {t("externalNodes.addSub")}
          </Button>
        </div>
        {!!subs.data?.length && (
          <div className="managementGrid">
            {subs.data.map((sub) => {
              const filterKey = `sub:${sub.id}`;
              return (
                <SubscriptionCard
                  key={sub.id}
                  sub={sub}
                  activeFilter={sourceFilter === filterKey}
                  onToggleFilter={() =>
                    setSourceFilter((cur) =>
                      cur === filterKey ? "" : filterKey,
                    )
                  }
                  open={open}
                />
              );
            })}
          </div>
        )}
      </section>

      <div className="managementToolbar">
        <div className="toolbarGroup externalFilters">
          <SearchBox
            label={t("externalNodes.search")}
            value={search}
            onChange={setSearch}
          />
          <Select
            aria-label={t("externalNodes.allSources")}
            value={sourceFilter}
            onChange={(e) => setSourceFilter(e.target.value)}
          >
            <option value="">{t("externalNodes.allSources")}</option>
            <option value="manual">{t("externalNodes.manualSource")}</option>
            {subs.data?.map((s) => (
              <option key={s.id} value={`sub:${s.id}`}>
                {s.name} ({s.node_count})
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
        </div>
        <div className="toolbarGroup">
          <Button onClick={() => open({ kind: "add" })}>
            <Plus size={15} />
            {t("externalNodes.add")}
          </Button>
          <Button onClick={() => open({ kind: "import" })}>
            <Link2 size={15} />
            {t("externalNodes.import")}
          </Button>
        </div>
      </div>

      {matches.length > 0 && (
        <div className="externalBatchBar">
          <label className="externalSelectToggle">
            <input
              type="checkbox"
              className="externalCheckbox"
              checked={allVisibleSelected}
              onChange={toggleSelectAllVisible}
            />
            <span>
              {selectedIds.size > 0
                ? t("externalNodes.selectedCount", {
                    selected: selectedIds.size,
                    total: matches.length,
                  })
                : t("externalNodes.selectAll", { n: matches.length })}
            </span>
          </label>
          {selectedIds.size > 0 && (
            <div className="toolbarGroup">
              <Button onClick={() => setSelectedIds(new Set())}>
                {t("externalNodes.clearSelection")}
              </Button>
              <Button
                className="danger"
                onClick={() => open({ kind: "batchDelete" })}
              >
                <Trash2 size={14} />
                {t("externalNodes.batchDelete", { n: selectedIds.size })}
              </Button>
            </div>
          )}
        </div>
      )}

      {nodes.isPending ? (
        <Skeleton />
      ) : nodes.isError ? (
        <ErrorState error={nodes.error} retry={nodes.refetch} />
      ) : matches.length ? (
        <div className="managementGrid">
          {matches.map((item) => (
            <ExternalCard
              key={item.id}
              item={item}
              subName={
                item.subscription_id
                  ? subNameById.get(item.subscription_id)
                  : undefined
              }
              selected={selectedIds.has(item.id)}
              onToggleSelect={toggleSelect}
              open={open}
            />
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
      {(modal?.kind === "addSub" || modal?.kind === "editSub") && (
        <ExternalSubscriptionModal
          item={modal.kind === "editSub" ? modal.sub : undefined}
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
      {modal?.kind === "batchDelete" && (
        <Dialog title={t("externalNodes.batchDeleteTitle")} onClose={close}>
          <div className="stack">
            <p>
              {t("externalNodes.batchDeleteConfirm", { n: selectedIds.size })}
            </p>
            <div className="externalFooter">
              <Button onClick={close}>{t("cancel")}</Button>
              <Button
                className="danger"
                disabled={batchRemove.isPending}
                onClick={() => batchRemove.mutate([...selectedIds])}
              >
                {t("delete")}
              </Button>
            </div>
          </div>
        </Dialog>
      )}
      {modal?.kind === "deleteSub" && (
        <Dialog title={t("externalNodes.deleteSub")} onClose={close}>
          <div className="stack">
            <p>
              {t("externalNodes.deleteSubConfirm", {
                name: modal.sub.name,
                n: modal.sub.node_count,
              })}
            </p>
            <div className="externalFooter">
              <Button onClick={close}>{t("cancel")}</Button>
              <Button
                className="danger"
                disabled={removeSub.isPending}
                onClick={() => removeSub.mutate(modal.sub.id)}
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
