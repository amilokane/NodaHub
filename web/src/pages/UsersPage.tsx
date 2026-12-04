import { History } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { type Settings, type User, useResource } from "../api";
import { CopyButton, ErrorState, PageHeader } from "../components/common";
import { Badge, Button, Card, Skeleton } from "../components/ui";
import {
  AccountBadge,
  Confirm,
  Usage,
  status,
  useWrite,
} from "../features/subscription";
import UserForm from "../features/users/UserForm";
import UserPullLogsModal from "../features/users/UserPullLogsModal";
export default function UsersPage() {
  const { t } = useTranslation();
  const users = useResource<User[]>("users");
  const settings = useResource<Settings>("settings");
  const [term, search] = useState("");
  const [filter, setFilter] = useState("all");
  const [editor, edit] = useState<User | null | undefined>();
  const [auditUser, setAuditUser] = useState<User>();
  const [pending, confirm] = useState<{
    user: User;
    action: "reset-traffic" | "reset-token" | "delete";
  }>();
  const write = useWrite("users", () => confirm(undefined));
  const rows = users.data?.filter(
    (u) =>
      (filter === "all" || status(u) === filter) &&
      `${u.username} ${u.remark}`
        .toLowerCase()
        .includes(term.trim().toLowerCase()),
  );
  return (
    <>
      <PageHeader title={t("users")} desc={t("usersDesc")}>
        <Button className="primary" onClick={() => edit(null)}>
          {t("newUser")}
        </Button>
      </PageHeader>
      <div className="toolbar">
        <input
          aria-label={t("userSearch")}
          placeholder={t("userSearch")}
          value={term}
          onChange={(e) => search(e.target.value)}
        />
        <select
          aria-label={t("all")}
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
        >
          {(["all", "active", "disabled", "expired", "exhausted"] as const).map(
            (s) => (
              <option key={s} value={s}>
                {t(s)}
              </option>
            ),
          )}
        </select>
      </div>
      {settings.error && (
        <ErrorState error={settings.error} retry={settings.refetch} />
      )}
      {users.error ? (
        <ErrorState error={users.error} retry={users.refetch} />
      ) : !rows ? (
        <Skeleton />
      ) : !rows.length ? (
        <Card>{t("noUsers")}</Card>
      ) : (
        <div className="nodeGrid">
          {rows.map((u) => {
            const p = u.policy;
            const cfg = settings.data;
            const path = cfg
              ? `/${[cfg.sub_path.replace(/^\/+|\/+$/g, ""), encodeURIComponent(u.sub_token)].filter(Boolean).join("/")}`
              : "";
            return (
              <Card className="stack certCard" key={u.id}>
                <header className="row spread">
                  <h2>{u.username}</h2>
                  <AccountBadge value={status(u)} />
                </header>
                <Usage u={u} />
                <div>
                  <Badge
                    className={u.unique_ips_24h >= 3 ? "pullAuditWarning" : ""}
                    title={
                      u.unique_ips_24h >= 3
                        ? t("pullAudit.sharingHint")
                        : undefined
                    }
                  >
                    {u.pull_count_24h
                      ? t("pullAudit.summary", {
                          pulls: u.pull_count_24h,
                          ips: u.unique_ips_24h,
                        })
                      : t("pullAudit.noPulls")}
                  </Badge>
                  <Badge>{t(p.mode === "all" ? "allNodes" : "filtered")}</Badge>
                  {p.mode === "filtered" && (
                    <>
                      <Badge>
                        {t("nodeCount", { n: p.node_ids?.length ?? 0 })}
                      </Badge>
                      {!!p.inbound_ids?.length && (
                        <Badge>
                          {t("assignedNodes")}: {p.inbound_ids.join(", ")}
                        </Badge>
                      )}
                      {[...(p.tags ?? []), ...(p.protocols ?? [])].map(
                        (s, i) => (
                          <Badge key={`${i}-${s}`}>{s}</Badge>
                        ),
                      )}
                    </>
                  )}
                </div>
                {u.remark && <p>{u.remark}</p>}
                <hr />
                <div className="row wrap">
                  {cfg && (
                    <>
                      <CopyButton
                        value={
                          (cfg.hub_public_url || location.origin).replace(
                            /\/+$/,
                            "",
                          ) + path
                        }
                        label={t("copySub")}
                      />
                      <a
                        className="btn"
                        href={path}
                        target="_blank"
                        rel="noreferrer"
                      >
                        {t("openPortal")}
                      </a>
                    </>
                  )}
                  <Button onClick={() => edit(u)}>{t("editUser")}</Button>
                  <Button onClick={() => setAuditUser(u)}>
                    <History aria-hidden="true" size={14} />
                    {t("pullAudit.action")}
                  </Button>
                  {(["reset-traffic", "reset-token", "delete"] as const).map(
                    (action) => (
                      <Button
                        key={action}
                        onClick={() => confirm({ action, user: u })}
                      >
                        {t(action)}
                      </Button>
                    ),
                  )}
                </div>
              </Card>
            );
          })}
        </div>
      )}
      {editor !== undefined && (
        <UserForm user={editor ?? undefined} onClose={() => edit(undefined)} />
      )}
      {auditUser && (
        <UserPullLogsModal
          user={auditUser}
          onClose={() => setAuditUser(undefined)}
        />
      )}
      {pending && (
        <Confirm
          action={pending.action}
          name={pending.user.username}
          busy={write.isPending}
          onClose={() => confirm(undefined)}
          onConfirm={() =>
            write.mutate({
              method: pending.action === "delete" ? "DELETE" : "POST",
              suffix: `/${pending.user.id}${pending.action === "delete" ? "" : `/${pending.action}`}`,
            })
          }
        />
      )}
    </>
  );
}
