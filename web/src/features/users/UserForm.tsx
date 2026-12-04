import { useState } from "react";
import { useTranslation } from "react-i18next";
import {
  type AccessPolicy,
  type Node,
  type User,
  useResource,
} from "../../api";
import { ErrorState } from "../../components/common";
import { Button, Dialog, Switch } from "../../components/ui";
import { Skeleton as SkeletonState } from "../../components/ui";
import { useWrite } from "../subscription";
const protocols = [
  "vless",
  "vmess",
  "trojan",
  "shadowsocks",
  "hysteria2",
  "tuic",
  "anytls",
] as const;
function localTime(seconds: number) {
  if (!seconds) return "";
  const date = new Date(seconds * 1000);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 19);
}
function Choices<T extends string | number>({
  title,
  options,
  values,
  set,
}: {
  title: string;
  options: [T, string][];
  values: T[];
  set: (values: T[]) => void;
}) {
  return (
    <fieldset>
      <legend>{title}</legend>
      <div className="row wrap">
        {options.map(([v, label]) => (
          <label className="row badge" key={v}>
            <input
              type="checkbox"
              checked={values.includes(v)}
              onChange={(e) =>
                set(
                  e.target.checked
                    ? [...values, v]
                    : values.filter((x) => x !== v),
                )
              }
            />
            {label}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
export default function UserForm({
  user: u,
  onClose,
}: { user?: User; onClose: () => void }) {
  const { t } = useTranslation();
  const nodes = useResource<Node[]>("nodes");
  const write = useWrite("users", onClose);
  const [policy, set] = useState<AccessPolicy>({
    mode: u?.policy.mode ?? "all",
    node_ids: u?.policy.node_ids ?? [],
    inbound_ids: u?.policy.inbound_ids ?? [],
    tags: u?.policy.tags ?? [],
    protocols: u?.policy.protocols ?? [],
  });
  const tags = [
    ...new Set([
      ...(nodes.data ?? []).flatMap((n) => n.tags ?? []),
      ...policy.tags,
    ]),
  ];
  return (
    <Dialog title={t(u ? "editUser" : "newUser")} onClose={onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          const f = new FormData(e.currentTarget);
          const str = (k: string) => String(f.get(k) ?? "");
          write.mutate({
            method: u ? "PUT" : "POST",
            suffix: u ? `/${u.id}` : "",
            body: {
              username: str("username").trim(),
              enabled: f.has("enabled"),
              traffic_limit: Math.round(Number(str("limit")) * 1024 ** 3),
              reset_day: Number(str("day")),
              expire_at: str("expiry")
                ? Math.floor(new Date(str("expiry")).getTime() / 1000)
                : 0,
              remark: str("remark"),
              policy,
            },
          });
        }}
      >
        <label>
          {t("username")}
          <input
            required
            pattern=".*\S.*"
            name="username"
            defaultValue={u?.username}
          />
        </label>
        <label className="row" htmlFor="user-enabled">
          {t("enabled")}
          <Switch
            id="user-enabled"
            name="enabled"
            defaultChecked={u?.enabled ?? true}
          />
        </label>
        <div className="formGrid">
          <label>
            {t("limit")}
            <input
              name="limit"
              type="number"
              required
              min="0"
              step="any"
              defaultValue={(u?.traffic_limit ?? 0) / 1024 ** 3}
            />
          </label>
          <label>
            {t("reset_day")}
            <input
              name="day"
              type="number"
              required
              min="1"
              max="28"
              defaultValue={u?.reset_day ?? 1}
            />
          </label>
        </div>
        <label>
          {t("expire_at")}
          <input
            name="expiry"
            type="datetime-local"
            step="1"
            defaultValue={localTime(u?.expire_at ?? 0)}
          />
        </label>
        <label>
          {t("remark")}
          <input name="remark" defaultValue={u?.remark} />
        </label>
        <label>
          {t("access")}
          <select
            value={policy.mode}
            onChange={(e) =>
              set({ ...policy, mode: e.target.value as AccessPolicy["mode"] })
            }
          >
            <option value="all">{t("allNodes")}</option>
            <option value="filtered">{t("filtered")}</option>
          </select>
        </label>
        {policy.mode === "filtered" && (
          <>
            {nodes.error ? (
              <ErrorState error={nodes.error} retry={nodes.refetch} />
            ) : !nodes.data ? (
              <SkeletonState />
            ) : (
              <Choices
                title={t("hosts")}
                values={policy.node_ids}
                options={nodes.data.map((n) => [n.id, n.name])}
                set={(node_ids) => set({ ...policy, node_ids })}
              />
            )}
            <Choices
              title={t("nodeTags")}
              values={policy.tags}
              options={tags.map((s) => [s, s])}
              set={(tags) => set({ ...policy, tags })}
            />
            <Choices
              title={t("protocol")}
              values={policy.protocols}
              options={protocols.map((s) => [s, t(s)])}
              set={(protocols) => set({ ...policy, protocols })}
            />
          </>
        )}
        <Button type="submit" className="primary" disabled={write.isPending}>
          {t("save")}
        </Button>
      </form>
    </Dialog>
  );
}
