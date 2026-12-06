import { useMutation } from "@tanstack/react-query";
import { Check, Eye, EyeOff } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type AccessPolicy,
  type ExternalNode,
  type Node,
  type User,
  api,
  client,
  useResource,
} from "../../api";
import { CopyButton, ErrorState } from "../../components/common";
import { Badge, Button, Dialog, Skeleton, Switch } from "../../components/ui";
import type { Inbound } from "../kernels/types";
import { useWrite } from "../subscription";
import {
  type RenewalTerm,
  invalidateUserData,
  renewalTerms,
} from "./userOperations";
const protocols = [
  "vless",
  "vmess",
  "trojan",
  "shadowsocks",
  "hysteria2",
  "tuic",
  "anytls",
] as const;
function localDate(seconds: number) {
  if (!seconds) return "";
  const date = new Date(seconds * 1000);
  return new Date(date.getTime() - date.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 10);
}
export function Choices<T extends string | number>({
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
  const { t } = useTranslation();
  return (
    <fieldset className="userFormChoices">
      <legend>{title}</legend>
      <div className="userFormChips">
        {options.map(([value, label]) => {
          const selected = values.includes(value);
          return (
            <button
              key={value}
              type="button"
              aria-pressed={selected}
              onClick={() =>
                set(
                  selected
                    ? values.filter((v) => v !== value)
                    : [...values, value],
                )
              }
            >
              {selected && <Check size={12} aria-hidden="true" />}
              {label}
            </button>
          );
        })}
        {!options.length && <small>{t("usersUI.form.noOptions")}</small>}
      </div>
    </fieldset>
  );
}
export function policyDraft(policy?: AccessPolicy) {
  return {
    ...policy,
    mode: policy?.mode || "all",
    node_ids: policy?.node_ids ?? [],
    inbound_ids: policy?.inbound_ids ?? [],
    tags: policy?.tags ?? [],
    protocols: policy?.protocols ?? [],
    deny_nodes: policy?.deny_nodes ?? [],
    deny_inbounds: policy?.deny_inbounds ?? [],
  };
}

type PolicyDraft = ReturnType<typeof policyDraft>;

export function PolicyFields({
  policy,
  set,
}: { policy: PolicyDraft; set: (policy: PolicyDraft) => void }) {
  const { t } = useTranslation();
  const nodes = useResource<Node[]>("nodes");
  const inbounds = useResource<Inbound[]>("inbounds");
  const external = useResource<ExternalNode[]>("external-nodes");
  const exclusionCount = policy.deny_nodes.length + policy.deny_inbounds.length;
  const [exclusionsOpen, setExclusionsOpen] = useState(exclusionCount > 0);
  const tags = [
    ...new Set([
      ...(nodes.data ?? []).flatMap((n) => n.tags ?? []),
      ...(external.data ?? []).flatMap((n) => n.tags ?? []),
      ...policy.tags,
    ]),
  ];
  const hostNames = new Map(nodes.data?.map((n) => [n.id, n.name]));
  for (const id of [...policy.node_ids, ...policy.deny_nodes]) {
    if (!hostNames.has(id)) hostNames.set(id, `#${id}`);
  }
  const inboundNames = new Map(
    inbounds.data?.map((i) => [
      i.id,
      `${hostNames.get(i.node_id) ?? i.node_id} / ${i.name || i.protocol} (#${i.id})`,
    ]),
  );
  for (const id of [...policy.inbound_ids, ...policy.deny_inbounds]) {
    if (!inboundNames.has(id)) inboundNames.set(id, `#${id}`);
  }
  return (
    <>
      <fieldset className="segmented" aria-label={t("usersUI.form.policy")}>
        {(["all", "filtered"] as const).map((mode) => (
          <button
            key={mode}
            type="button"
            aria-pressed={policy.mode === mode}
            onClick={() => set({ ...policy, mode })}
          >
            {t(
              mode === "all"
                ? "usersUI.form.allNodes"
                : "usersUI.form.filtered",
            )}
          </button>
        ))}
      </fieldset>
      {(policy.mode === "filtered" || exclusionsOpen) && (
        <>
          {nodes.error && (
            <ErrorState error={nodes.error} retry={nodes.refetch} />
          )}
          {inbounds.error && (
            <ErrorState error={inbounds.error} retry={inbounds.refetch} />
          )}
          {(nodes.isPending || inbounds.isPending) && <Skeleton />}
        </>
      )}
      {policy.mode === "filtered" && (
        <>
          <Choices
            title={t("hosts")}
            values={policy.node_ids}
            options={[...hostNames]}
            set={(node_ids) =>
              set({ ...policy, node_ids, require_node_id: undefined })
            }
          />
          <Choices
            title={t("policyInbounds")}
            values={policy.inbound_ids}
            options={[...inboundNames]}
            set={(inbound_ids) =>
              set({ ...policy, inbound_ids, require_inbound_id: undefined })
            }
          />
          {policy.require_node_id && (
            <Button
              onClick={() => set({ ...policy, require_node_id: undefined })}
            >
              {t("usersUI.form.clearNodeRestriction")}
            </Button>
          )}
          {policy.require_inbound_id && (
            <Button
              onClick={() => set({ ...policy, require_inbound_id: undefined })}
            >
              {t("usersUI.form.clearInboundRestriction")}
            </Button>
          )}
          {external.error && (
            <ErrorState error={external.error} retry={external.refetch} />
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
      <details
        className="userPolicyExclusions"
        open={exclusionsOpen}
        onToggle={(e) => setExclusionsOpen(e.currentTarget.open)}
      >
        <summary>
          {t("usersUI.form.exclusions", "Exclusion rules (blocklist)")}{" "}
          <Badge>{exclusionCount}</Badge>
        </summary>
        <Choices
          title={t("hosts")}
          values={policy.deny_nodes}
          options={[...hostNames]}
          set={(deny_nodes) => set({ ...policy, deny_nodes })}
        />
        <Choices
          title={t("policyInbounds")}
          values={policy.deny_inbounds}
          options={[...inboundNames]}
          set={(deny_inbounds) => set({ ...policy, deny_inbounds })}
        />
      </details>
    </>
  );
}

function Credentials({ user }: { user: User }) {
  const { t } = useTranslation();
  const [updatedCredentials, setUpdatedCredentials] =
    useState<Pick<User, "uuid" | "password">>();
  const [showPassword, setShowPassword] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const reset = useMutation({
    mutationFn: () => api<User>(`users/${user.id}/reset-credentials`, "POST"),
    onError: (error) => toast.error(error.message),
    onSuccess: async (updated) => {
      setUpdatedCredentials({ uuid: updated.uuid, password: updated.password });
      setShowPassword(false);
      setConfirming(false);
      client.setQueryData<User[]>(["users"], (users) =>
        users?.map((entry) => (entry.id === updated.id ? updated : entry)),
      );
      toast.success(
        t("usersUI.form.credentialsReset", {
          name: updated.username,
          defaultValue: "Connection credentials reset for {{name}}.",
        }),
      );
      await invalidateUserData();
    },
  });
  const credentials = updatedCredentials ?? user;
  return (
    <section className="userFormSection">
      <h3>{t("usersUI.form.credentials", "Connection credentials")}</h3>
      <div className="userFormField">
        <label htmlFor="user-uuid">{t("externalNodes.uuid")}</label>
        <div className="userCredentialRow">
          <input id="user-uuid" value={credentials.uuid} readOnly />
          <CopyButton
            value={credentials.uuid}
            aria-label={t("usersUI.form.copyUuid", "Copy UUID")}
          />
        </div>
      </div>
      <div className="userFormField">
        <label htmlFor="user-password">{t("password")}</label>
        <div className="userCredentialRow">
          <input
            id="user-password"
            type={showPassword ? "text" : "password"}
            autoComplete="off"
            value={credentials.password}
            readOnly
          />
          <Button
            className="iconBtn"
            aria-label={t(
              showPassword ? "routingCard.hide" : "routingCard.show",
            )}
            aria-pressed={showPassword}
            onClick={() => setShowPassword(!showPassword)}
          >
            {showPassword ? <EyeOff size={15} /> : <Eye size={15} />}
          </Button>
          <CopyButton
            value={credentials.password}
            aria-label={t("usersUI.form.copyPassword", "Copy password")}
          />
        </div>
      </div>
      {confirming && (
        <p>
          {t("confirmResetCredentials", {
            name: user.username,
            defaultValue:
              "Reset the UUID and password for {{name}}? Existing connections will be disconnected. Clients must refresh their subscriptions.",
          })}
        </p>
      )}
      <div className="row">
        {confirming && (
          <Button
            disabled={reset.isPending}
            onClick={() => setConfirming(false)}
          >
            {t("cancel")}
          </Button>
        )}
        <Button
          className={confirming ? "danger" : "sm"}
          disabled={reset.isPending}
          onClick={() => (confirming ? reset.mutate() : setConfirming(true))}
        >
          {t("reset-credentials", "Reset connection credentials")}
        </Button>
      </div>
    </section>
  );
}

export default function UserForm({
  user: u,
  onClose,
}: { user?: User; onClose: () => void }) {
  const { t } = useTranslation();
  const write = useWrite("users", onClose);
  const [initialDate] = useState(() => localDate(u?.expire_at ?? 0));
  const [expiry, setExpiry] = useState(initialDate);
  const [policy, set] = useState(() => policyDraft(u?.policy));
  function applyExpiry(preset: RenewalTerm) {
    const today = new Date();
    today.setHours(0, 0, 0, 0);
    const draft = expiry ? new Date(`${expiry}T00:00:00`) : today;
    const date = new Date(Math.max(today.getTime(), draft.getTime()));
    if (preset === "plusYear") {
      const month = date.getMonth();
      date.setFullYear(date.getFullYear() + 1);
      if (date.getMonth() !== month) date.setDate(0);
    } else {
      date.setDate(date.getDate() + (preset === "plus30" ? 30 : 90));
    }
    setExpiry(localDate(date.getTime() / 1000));
  }
  return (
    <Dialog title={t(u ? "editUser" : "newUser")} onClose={onClose}>
      <form
        className="userForm"
        onSubmit={(e) => {
          e.preventDefault();
          const f = new FormData(e.currentTarget);
          const str = (k: string) => String(f.get(k) ?? "");
          let expireAt = u ? undefined : 0;
          if (expiry !== initialDate) {
            const [year, month, day] = expiry.split("-").map(Number);
            expireAt = expiry
              ? Math.floor(
                  new Date(year, month - 1, day, 23, 59, 59).getTime() / 1000,
                )
              : 0;
          }
          write.mutate({
            method: u ? "PUT" : "POST",
            suffix: u ? `/${u.id}` : "",
            body: {
              username: str("username").trim(),
              enabled: f.has("enabled"),
              traffic_limit: Math.round(Number(str("limit")) * 1024 ** 3),
              reset_day: Number(str("day")),
              expire_at: expireAt,
              remark: str("remark"),
              policy,
            },
          });
        }}
      >
        <div className="userFormBody">
          <section className="userFormSection">
            <h3>{t("usersUI.form.basic")}</h3>
            <div className="userFormIdentity">
              <label>
                {t("username")}
                <input
                  required
                  pattern=".*\S.*"
                  name="username"
                  defaultValue={u?.username}
                />
              </label>
              <label className="userFormSwitch" htmlFor="user-enabled">
                {t("enabled")}
                <Switch
                  id="user-enabled"
                  name="enabled"
                  defaultChecked={u?.enabled ?? true}
                />
              </label>
            </div>
            <label>
              {t("remark")}
              <input name="remark" defaultValue={u?.remark} />
            </label>
          </section>
          <section className="userFormSection">
            <h3>{t("usersUI.form.quota")}</h3>
            <div className="formGrid">
              <div className="userFormField">
                <label>
                  {t("usersUI.form.limit")}
                  <input
                    name="limit"
                    type="number"
                    required
                    min="0"
                    step="any"
                    defaultValue={(u?.traffic_limit ?? 0) / 1024 ** 3}
                    aria-describedby="user-limit-help"
                  />
                </label>
                <small id="user-limit-help">
                  {t("usersUI.form.limitHint")}
                </small>
              </div>
              <div className="userFormField">
                <label>
                  {t("usersUI.form.resetDay")}
                  <input
                    name="day"
                    type="number"
                    required
                    min="0"
                    max="31"
                    defaultValue={u?.reset_day ?? 1}
                    aria-describedby="user-day-help"
                  />
                </label>
                <small id="user-day-help">{t("usersUI.form.resetHint")}</small>
              </div>
            </div>
            <div className="userFormField">
              <label>
                {t("expire_at")}
                <input
                  name="expiry"
                  type="date"
                  value={expiry}
                  onChange={(e) => setExpiry(e.target.value)}
                />
              </label>
              <div className="userFormChips userFormPresets">
                {renewalTerms.map((preset) => (
                  <button
                    key={preset}
                    type="button"
                    onClick={() => applyExpiry(preset)}
                  >
                    {t(`usersUI.form.${preset}`)}
                  </button>
                ))}
                <button type="button" onClick={() => setExpiry("")}>
                  {t("never")}
                </button>
              </div>
            </div>
          </section>
          <section className="userFormSection">
            <h3>{t("usersUI.form.policy")}</h3>
            <PolicyFields policy={policy} set={set} />
          </section>
          {u && <Credentials key={u.id} user={u} />}
        </div>
        <footer className="userFormFooter">
          <Button onClick={onClose}>{t("cancel")}</Button>
          <Button type="submit" className="primary" disabled={write.isPending}>
            {t("save")}
          </Button>
        </footer>
      </form>
    </Dialog>
  );
}
