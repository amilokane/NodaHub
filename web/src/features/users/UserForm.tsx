import { useMutation } from "@tanstack/react-query";
import { Check, Eye, EyeOff, Lock, Sparkles } from "lucide-react";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type AccessPolicy,
  type ExternalNode,
  type ExternalSubscription,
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
const quotaPresets = [0, 100, 200, 500, 1024] as const;

export function policyDraft(policy?: AccessPolicy) {
  const extMode: "none" | "all" | "subscriptions" =
    policy?.external_mode === "all" || policy?.external_mode === "subscriptions"
      ? policy.external_mode
      : "none";
  return {
    ...policy,
    mode: policy?.mode || "all",
    node_ids: policy?.node_ids ?? [],
    inbound_ids: policy?.inbound_ids ?? [],
    tags: policy?.tags ?? [],
    protocols: policy?.protocols ?? [],
    deny_nodes: policy?.deny_nodes ?? [],
    deny_inbounds: policy?.deny_inbounds ?? [],
    external_mode: extMode,
    external_sub_ids:
      extMode === "subscriptions" ? (policy?.external_sub_ids ?? []) : [],
  };
}

type PolicyDraft = ReturnType<typeof policyDraft>;

function managedInboundMatches(
  p: PolicyDraft,
  node: Node,
  inbound: Inbound,
  now: number,
): boolean {
  if (
    !node.enabled ||
    !inbound.enabled ||
    (node.expire_at && Date.parse(node.expire_at) <= now) ||
    (node.traffic_limit > 0 && node.traffic_used >= node.traffic_limit)
  )
    return false;
  if (p.deny_nodes.includes(node.id) || p.deny_inbounds.includes(inbound.id)) {
    return false;
  }
  if (!p.mode || p.mode === "all") return true;
  if (
    p.node_ids.length +
      p.tags.length +
      p.inbound_ids.length +
      p.protocols.length ===
    0
  ) {
    return false;
  }
  const nodeOk =
    (!p.require_node_id && p.node_ids.length + p.tags.length === 0) ||
    p.node_ids.includes(node.id) ||
    Boolean(node.tags?.some((tag) => p.tags.includes(tag)));
  const inboundOk =
    (!p.require_inbound_id && p.inbound_ids.length === 0) ||
    p.inbound_ids.includes(inbound.id);
  const protoOk =
    p.protocols.length === 0 || p.protocols.includes(inbound.protocol);
  return nodeOk && inboundOk && protoOk;
}

function externalNodeMatches(p: PolicyDraft, ext: ExternalNode): boolean {
  if (!ext.enabled) return false;
  if (p.external_mode === "all") return true;
  if (p.external_mode === "subscriptions") {
    return Boolean(
      ext.subscription_id && p.external_sub_ids.includes(ext.subscription_id),
    );
  }
  return false;
}

export function PolicyFields({
  policy,
  set,
}: { policy: PolicyDraft; set: (policy: PolicyDraft) => void }) {
  const { t } = useTranslation();
  const nodes = useResource<Node[]>("nodes");
  const inbounds = useResource<Inbound[]>("inbounds");
  const external = useResource<ExternalNode[]>("external-nodes");
  const externalSubs = useResource<ExternalSubscription[]>(
    "external-subscriptions",
  );
  const exclusionCount = policy.deny_nodes.length + policy.deny_inbounds.length;
  const [exclusionsOpen, setExclusionsOpen] = useState(exclusionCount > 0);
  const tags = [
    ...new Set([
      ...(nodes.data ?? []).flatMap((n) => n.tags ?? []),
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
  const subOptions: [number, string][] = useMemo(() => {
    const map = new Map<number, string>();
    for (const s of externalSubs.data ?? []) {
      map.set(s.id, `${s.name} (${s.node_count})`);
    }
    for (const id of policy.external_sub_ids) {
      if (!map.has(id)) map.set(id, `#${id}`);
    }
    return [...map];
  }, [externalSubs.data, policy.external_sub_ids]);

  const preview = useMemo(() => {
    if (!nodes.data || !inbounds.data) return null;
    const now = Date.now();
    const byNode = new Map(nodes.data.map((n) => [n.id, n]));
    let managed = 0;
    for (const inb of inbounds.data) {
      const n = byNode.get(inb.node_id);
      if (
        n &&
        n.access_mode !== "managed_relay_only" &&
        managedInboundMatches(policy, n, inb, now)
      ) {
        managed++;
      }
    }
    let ext = 0;
    for (const e of external.data ?? []) {
      if (externalNodeMatches(policy, e)) ext++;
    }
    return { managed, ext, total: managed + ext };
  }, [nodes.data, inbounds.data, external.data, policy]);

  const externalEnabled =
    policy.external_mode === "all" || policy.external_mode === "subscriptions";

  return (
    <>
      {preview && (
        <output
          className={`userPolicyPreview${preview.total === 0 ? " warning" : ""}`}
          aria-live="polite"
        >
          <Sparkles size={14} aria-hidden="true" />
          <span>
            {preview.total === 0
              ? t("usersUI.form.previewEmpty")
              : externalEnabled
                ? t("usersUI.form.previewWithExternal", {
                    total: preview.total,
                    managed: preview.managed,
                    external: preview.ext,
                  })
                : t("usersUI.form.previewManagedOnly", {
                    managed: preview.managed,
                  })}
          </span>
        </output>
      )}

      <div className="userPolicyTrack">
        <span className="userPolicyTrackLabel">
          {t("usersUI.form.managedTrack")}
        </span>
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
      </div>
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

      <div
        className={`userExternalPolicyCard${externalEnabled ? " enabled" : ""}`}
      >
        <div className="userExternalPolicyHead">
          <div className="userExternalPolicyTitle">
            <Lock size={14} aria-hidden="true" />
            <strong>{t("usersUI.form.externalPrivilegeTitle")}</strong>
            <Badge className={externalEnabled ? "warning" : ""}>
              {t(
                externalEnabled
                  ? "usersUI.form.externalEnabledBadge"
                  : "usersUI.form.externalIsolatedBadge",
              )}
            </Badge>
          </div>
          <Switch
            role="switch"
            aria-label={t("usersUI.form.externalPrivilegeTitle")}
            checked={externalEnabled}
            onChange={(e) =>
              set({
                ...policy,
                external_mode: e.target.checked ? "all" : "none",
                external_sub_ids: [],
              })
            }
          />
        </div>
        <small className="userExternalPolicyHint">
          {t("usersUI.form.externalPrivilegeHint")}
        </small>
        {externalEnabled && (
          <div className="userExternalPolicyControls">
            <fieldset
              className="segmented"
              aria-label={t("usersUI.form.externalScope")}
            >
              {(["all", "subscriptions"] as const).map((mode) => (
                <button
                  key={mode}
                  type="button"
                  aria-pressed={policy.external_mode === mode}
                  onClick={() =>
                    set({
                      ...policy,
                      external_mode: mode,
                      external_sub_ids:
                        mode === "subscriptions" ? policy.external_sub_ids : [],
                    })
                  }
                >
                  {t(
                    mode === "all"
                      ? "usersUI.form.externalAll"
                      : "usersUI.form.externalSubscriptions",
                  )}
                </button>
              ))}
            </fieldset>
            {policy.external_mode === "subscriptions" && (
              <Choices
                title={t("externalNodes.subsTitle")}
                values={policy.external_sub_ids}
                options={subOptions}
                set={(external_sub_ids) => set({ ...policy, external_sub_ids })}
              />
            )}
          </div>
        )}
      </div>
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
  const [limitGb, setLimitGb] = useState(() =>
    String((u?.traffic_limit ?? 0) / 1024 ** 3),
  );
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
                    value={limitGb}
                    onChange={(e) => setLimitGb(e.target.value)}
                    aria-describedby="user-limit-help"
                  />
                </label>
                <div className="userFormChips userFormPresets">
                  {quotaPresets.map((gb) => (
                    <button
                      key={gb}
                      type="button"
                      aria-pressed={
                        limitGb.trim() !== "" && Number(limitGb) === gb
                      }
                      onClick={() => setLimitGb(String(gb))}
                    >
                      {gb === 0
                        ? t("unlimited")
                        : gb === 1024
                          ? "1 TB"
                          : `${gb} GB`}
                    </button>
                  ))}
                </div>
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
