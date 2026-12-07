import { useMutation } from "@tanstack/react-query";
import {
  ArrowDownWideNarrow,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ListFilter,
  Plus,
  X,
} from "lucide-react";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router-dom";
import { toast } from "sonner";
import {
  type Dashboard,
  type ExternalSubscription,
  type Node,
  type Settings,
  type User,
  api,
  useResource,
} from "../api";
import { EmptyState, ErrorState, PageHeader } from "../components/common";
import {
  ActionMenu,
  type ListView,
  SearchBox,
  ViewSwitch,
} from "../components/common/ManagementTools";
import { Button, Dialog, Skeleton } from "../components/ui";
import { MULTI_IP_ALERT_THRESHOLD } from "../features/clientDetect";
import type { Inbound } from "../features/kernels/types";
import { status } from "../features/subscription";
import type { UserConfirmAction } from "../features/users/UserActions";
import { type BatchChange, UserBatchBar } from "../features/users/UserBatchBar";
import UserForm from "../features/users/UserForm";
import UserPullLogsModal from "../features/users/UserPullLogsModal";
import { UserShareModal } from "../features/users/UserShareModal";
import { UserTrafficDrawer } from "../features/users/UserTrafficDrawer";
import { UserCards, UserTable } from "../features/users/UserViews";
import {
  type QuickChange,
  invalidateUserData,
  isUserExpiring,
  matchesPolicy,
  policyFilters,
} from "../features/users/userOperations";
import "../features/users/users.css";

const filters = [
  "all",
  "active",
  "sharing",
  "expiring",
  "disabled",
  "expired",
  "exhausted",
] as const;
const sorts = ["newest", "usage", "expiry", "ips"] as const;
const viewKey = "nodahub.users.view";
const PAGE_SIZE = 25;
type Sort = (typeof sorts)[number];

function compareUsers(a: User, b: User, sort: Sort) {
  let difference = 0;
  if (sort === "usage") difference = b.traffic_used - a.traffic_used;
  if (sort === "ips") difference = b.unique_ips_24h - a.unique_ips_24h;
  if (sort === "expiry")
    difference =
      (a.expire_at || Number.POSITIVE_INFINITY) -
      (b.expire_at || Number.POSITIVE_INFINITY);
  return (
    difference ||
    Date.parse(b.created_at) - Date.parse(a.created_at) ||
    b.id - a.id
  );
}

export default function UsersPage() {
  const { t } = useTranslation();
  const users = useResource<User[]>("users", 30000);
  const [params, setParams] = useSearchParams();
  const settings = useResource<Settings>("settings");
  const nodes = useResource<Node[]>("nodes");
  const inbounds = useResource<Inbound[]>("inbounds");
  const externalSubs = useResource<ExternalSubscription[]>(
    "external-subscriptions",
  );
  const dashboard = useResource<Dashboard>("dashboard", 30000);
  const nodeNames = new Map(nodes.data?.map((node) => [node.id, node.name]));
  const subNames = new Map(externalSubs.data?.map((sub) => [sub.id, sub.name]));
  const inboundNames = new Map(
    inbounds.data?.map((inbound) => [
      inbound.id,
      `${nodeNames.get(inbound.node_id) ?? `#${inbound.node_id}`} / ${inbound.name || inbound.protocol}`,
    ]),
  );
  const term = params.get("q") ?? "";
  const filter =
    filters.find((value) => value === params.get("status")) ?? "all";
  const policyFilter =
    policyFilters.find((value) => value === params.get("policy")) ?? "any";
  const sort = sorts.find((value) => value === params.get("sort")) ?? "newest";
  const [page, setPage] = useState(1);
  const [view, setView] = useState<ListView>(() =>
    localStorage.getItem(viewKey) === "cards" ? "cards" : "table",
  );
  const [shareUser, setShareUser] = useState<User>();
  const [selected, setSelected] = useState<Set<number>>(() => new Set());
  useEffect(() => {
    if (!users.data) return;
    const ids = new Set(users.data.map((user) => user.id));
    setSelected((current) => {
      const kept = new Set([...current].filter((id) => ids.has(id)));
      return kept.size === current.size ? current : kept;
    });
  }, [users.data]);
  const [pending, setPending] = useState<{
    user: User;
    action: UserConfirmAction;
  }>();
  const toggle = useMutation({
    mutationFn: (user: User) =>
      api(`users/${user.id}`, "PUT", { enabled: !user.enabled }),
    onSuccess: async () => {
      await invalidateUserData();
      toast.success(t("saved"));
    },
    onError: (error) => toast.error(error.message),
  });
  const confirm = useMutation({
    mutationFn: ({
      user,
      action,
    }: { user: User; action: UserConfirmAction }) =>
      action === "delete"
        ? api(`users/${user.id}`, "DELETE")
        : api(`users/${user.id}/${action}`, "POST"),
    onSuccess: async (_, { user, action }) => {
      setPending(undefined);
      await invalidateUserData();
      toast.success(
        action === "reset-credentials"
          ? t("usersUI.form.credentialsReset", {
              name: user.username,
              defaultValue: "Connection credentials reset for {{name}}.",
            })
          : t("saved"),
      );
    },
    onError: (error) => toast.error(error.message),
  });
  const quick = useMutation({
    mutationFn: async ({
      user,
      change,
    }: { user: User; change: QuickChange }) => {
      const operation =
        change === "capacity"
          ? { action: "add_traffic", delta_bytes: 100 * 1024 ** 3 }
          : { action: "renew", term: change };
      const result = await api<{ succeeded: number[]; failed: number[] }>(
        "users/batch",
        "POST",
        { ids: [user.id], ...operation },
      );
      if (!result.succeeded.includes(user.id)) throw new Error(t("failed"));
    },
    onSuccess: async (_, { user, change }) => {
      await invalidateUserData();
      toast.success(
        change === "capacity"
          ? t("usersUI.actions.capacityDone", { name: user.username })
          : t("usersUI.actions.renewed", {
              name: user.username,
              term: t(`usersUI.form.${change}`),
            }),
      );
    },
    onError: (error) => toast.error(error.message),
  });
  const batch = useMutation({
    mutationFn: ({
      targets,
      change,
    }: { targets: User[]; change: BatchChange }) => {
      const payload = {
        ids: targets.map((user) => user.id),
        action: change.type,
        ...(change.type === "renew" && { term: change.term }),
        ...(change.type === "add_traffic" && {
          delta_bytes: change.deltaBytes,
        }),
        ...(change.type === "policy" && { policy: change.policy }),
      };
      return api<{ succeeded: number[]; failed: number[] }>(
        "users/batch",
        "POST",
        payload,
      );
    },
    onSuccess: async ({ succeeded, failed }) => {
      setSelected(new Set(failed));
      await invalidateUserData();
      const message = t("usersUI.batch.summary", {
        success: succeeded.length,
        failed: failed.length,
      });
      if (failed.length) toast.error(message);
      else toast.success(message);
    },
    onError: (error) => toast.error(error.message),
  });
  const busy =
    toggle.isPending || quick.isPending || batch.isPending || confirm.isPending;
  const actionLabel =
    pending?.action === "reset-credentials"
      ? t("reset-credentials", "Reset connection credentials")
      : pending
        ? t(pending.action)
        : "";

  const allUsers = users.data ?? [];
  const create = params.get("create") === "1";
  const modal = create
    ? "create"
    : (["edit", "audit", "user"] as const).find((key) => params.has(key));
  const target =
    modal && modal !== "create"
      ? allUsers.find((user) => String(user.id) === params.get(modal))
      : undefined;

  function setLinkedView(
    key?: "create" | "edit" | "audit" | "user",
    user?: User,
  ) {
    const next = new URLSearchParams(params);
    for (const name of ["create", "edit", "audit", "user"]) next.delete(name);
    if (key) next.set(key, String(user?.id ?? 1));
    setParams(next, { replace: true });
  }
  function setFilters(changes: Record<string, string>) {
    const next = new URLSearchParams(params);
    for (const [key, value] of Object.entries(changes)) {
      if (value) next.set(key, value);
      else next.delete(key);
    }
    setPage(1);
    setParams(next, { replace: true });
  }
  const query = term.trim().toLowerCase();
  const counts = {
    all: 0,
    active: 0,
    sharing: 0,
    expiring: 0,
    disabled: 0,
    expired: 0,
    exhausted: 0,
  };
  const visible: User[] = [];
  const now = Date.now();
  for (const user of allUsers) {
    if (
      !matchesPolicy(user.policy, policyFilter) ||
      (query &&
        !user.username.toLowerCase().includes(query) &&
        !user.remark.toLowerCase().includes(query))
    )
      continue;
    const state = status(user);
    counts.all++;
    counts[state]++;
    const expiring = isUserExpiring(user, now);
    const sharing = user.unique_ips_24h >= MULTI_IP_ALERT_THRESHOLD;
    if (expiring) counts.expiring++;
    if (sharing) counts.sharing++;
    if (
      filter === "all" ||
      state === filter ||
      (filter === "expiring" && expiring) ||
      (filter === "sharing" && sharing)
    )
      visible.push(user);
  }
  visible.sort((a, b) => compareUsers(a, b, sort));
  const pageCount = Math.max(1, Math.ceil(visible.length / PAGE_SIZE));
  const currentPage = Math.min(page, pageCount);
  useEffect(() => {
    setPage((previous) => Math.min(previous, pageCount));
  }, [pageCount]);
  const pageUsers = visible.slice(
    (currentPage - 1) * PAGE_SIZE,
    currentPage * PAGE_SIZE,
  );
  const allSelectedUsers = allUsers.filter((user) => selected.has(user.id));
  const hiddenSelectedCount =
    allSelectedUsers.length -
    visible.filter((user) => selected.has(user.id)).length;

  const viewProps = {
    users: pageUsers,
    nodeNames,
    inboundNames,
    subNames,
    recentPulls: dashboard.data?.recent_pulls,
    settings: settings.data,
    onEdit: (user: User) => setLinkedView("edit", user),
    onAudit: (user: User) => setLinkedView("audit", user),
    onShare: setShareUser,
    onTraffic: (user: User) => setLinkedView("user", user),
    onQuickChange: (user: User, change: QuickChange) =>
      quick.mutate({ user, change }),
    selected,
    onSelect: (id: number) =>
      setSelected((current) => {
        const next = new Set(current);
        if (next.has(id)) next.delete(id);
        else next.add(id);
        return next;
      }),
    onSelectAll: () =>
      setSelected((current) => {
        const next = new Set(current);
        const allChecked = pageUsers.every((user) => current.has(user.id));
        for (const user of pageUsers) {
          if (allChecked) next.delete(user.id);
          else next.add(user.id);
        }
        return next;
      }),
    onToggle: (user: User) => toggle.mutate(user),
    onConfirm: (user: User, action: UserConfirmAction) =>
      setPending({ user, action }),
    busy,
  };

  return (
    <div className="usersPage">
      <PageHeader title={t("users")} desc={t("usersDesc")}>
        <Button className="primary" onClick={() => setLinkedView("create")}>
          <Plus size={15} aria-hidden="true" />
          {t("newUser")}
        </Button>
      </PageHeader>
      <div className="managementToolbar usersToolbar">
        <SearchBox
          label={t("userSearch")}
          value={term}
          onChange={(q) => setFilters({ q })}
        />
        <div className="toolbarGroup usersToolbarControls">
          <ActionMenu
            aria-label={t("usersUI.display.policy")}
            trigger={
              <>
                <ListFilter size={15} />
                {t(`usersUI.policyFilter.${policyFilter}`)}
                <ChevronDown size={12} />
              </>
            }
            groups={[
              policyFilters.map((value) => ({
                id: value,
                label: t(`usersUI.policyFilter.${value}`),
                icon: policyFilter === value ? <Check size={14} /> : undefined,
                onSelect: () =>
                  setFilters({ policy: value === "any" ? "" : value }),
              })),
            ]}
          />
          <ActionMenu
            aria-label={t("usersUI.sortLabel")}
            trigger={
              <>
                <ArrowDownWideNarrow size={15} />
                {t(`usersUI.sort.${sort}`)}
                <ChevronDown size={12} />
              </>
            }
            groups={[
              sorts.map((value) => ({
                id: value,
                label: t(`usersUI.sort.${value}`),
                icon: sort === value ? <Check size={14} /> : undefined,
                onSelect: () =>
                  setFilters({ sort: value === "newest" ? "" : value }),
              })),
            ]}
          />
          <ViewSwitch
            value={view}
            onChange={(next) => {
              setView(next);
              localStorage.setItem(viewKey, next);
            }}
          />
        </div>
      </div>
      <fieldset
        className="hostPills usersFilters"
        aria-label={t("usersUI.filterLabel")}
        aria-busy={users.isFetching}
      >
        {filters.map((value) => (
          <button
            type="button"
            key={value}
            aria-pressed={filter === value}
            onClick={() => setFilters({ status: value === "all" ? "" : value })}
          >
            {value !== "all" && (
              <span
                aria-hidden="true"
                className="statusDot"
                data-status={value}
              />
            )}
            {value === "expiring"
              ? t("usersUI.status.expiring", "Expiring within 14 days")
              : t(`usersUI.status.${value}`)}
            <span className="pillCount">
              {users.data ? counts[value] : "–"}
            </span>
          </button>
        ))}
      </fieldset>
      {allSelectedUsers.length > 0 && (
        <UserBatchBar
          users={allSelectedUsers}
          hiddenSelectedCount={hiddenSelectedCount}
          busy={busy}
          onClear={() => setSelected(new Set())}
          onRun={(targets, change) => batch.mutate({ targets, change })}
        />
      )}
      {settings.error && (
        <ErrorState error={settings.error} retry={settings.refetch} />
      )}
      {users.error ? (
        <ErrorState error={users.error} retry={users.refetch} />
      ) : !users.data ? (
        <Skeleton />
      ) : !visible.length ? (
        <div className="usersEmpty">
          <EmptyState
            title={t(allUsers.length ? "usersUI.noMatches" : "usersUI.empty")}
            desc={t(
              allUsers.length ? "usersUI.noMatchesHint" : "usersUI.emptyHint",
            )}
          />
          {allUsers.length ? (
            <Button
              className="sm"
              onClick={() => setFilters({ status: "", policy: "", q: "" })}
            >
              <X size={14} aria-hidden="true" />
              {t("usersUI.clear")}
            </Button>
          ) : (
            <Button
              className="primary sm"
              onClick={() => setLinkedView("create")}
            >
              <Plus size={14} aria-hidden="true" />
              {t("newUser")}
            </Button>
          )}
        </div>
      ) : view === "table" ? (
        <UserTable {...viewProps} />
      ) : (
        <UserCards {...viewProps} />
      )}
      {pageCount > 1 && (
        <nav
          className="userPagination"
          aria-label={t("usersUI.pagination.label", "User list pages")}
        >
          <Button
            className="sm"
            disabled={currentPage === 1}
            onClick={() => setPage(currentPage - 1)}
          >
            <ChevronLeft size={14} aria-hidden="true" />
            {t("usersUI.pagination.previous", "Previous")}
          </Button>
          <span aria-live="polite">
            {t("usersUI.pagination.page", {
              page: currentPage,
              total: pageCount,
              defaultValue: "Page {{page}} of {{total}}",
            })}
          </span>
          <Button
            className="sm"
            disabled={currentPage === pageCount}
            onClick={() => setPage(currentPage + 1)}
          >
            {t("usersUI.pagination.next", "Next")}
            <ChevronRight size={14} aria-hidden="true" />
          </Button>
        </nav>
      )}
      {(create || (modal === "edit" && target)) && (
        <UserForm
          key={target?.id ?? "new"}
          user={target}
          onClose={() => setLinkedView()}
        />
      )}
      {modal === "audit" && target && (
        <UserPullLogsModal
          key={target.id}
          user={target}
          onClose={() => setLinkedView()}
        />
      )}
      {shareUser && (
        <UserShareModal
          user={shareUser}
          onClose={() => setShareUser(undefined)}
        />
      )}
      {modal === "user" && target && (
        <UserTrafficDrawer
          key={target.id}
          user={target}
          busy={busy}
          onEdit={viewProps.onEdit}
          onAudit={viewProps.onAudit}
          onQuickChange={viewProps.onQuickChange}
          onClose={() => setLinkedView()}
        />
      )}
      {pending && (
        <Dialog title={actionLabel} onClose={() => setPending(undefined)}>
          <p>
            {pending.action === "reset-credentials"
              ? t("confirmResetCredentials", {
                  name: pending.user.username,
                  defaultValue:
                    "Reset the UUID and password for {{name}}? Existing connections will be disconnected. Clients must refresh their subscriptions.",
                })
              : t("confirmAction", {
                  action: actionLabel,
                  name: pending.user.username,
                })}
          </p>
          <div className="row">
            <Button onClick={() => setPending(undefined)}>{t("cancel")}</Button>
            <Button
              className="danger"
              disabled={confirm.isPending}
              onClick={() => confirm.mutate(pending)}
            >
              {actionLabel}
            </Button>
          </div>
        </Dialog>
      )}
    </div>
  );
}
