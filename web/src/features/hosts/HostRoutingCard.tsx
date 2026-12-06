import { useMutation } from "@tanstack/react-query";
import {
  ChevronRight,
  ClipboardPaste,
  Eye,
  EyeOff,
  Network,
  Save,
  ShieldCheck,
} from "lucide-react";
import { type ComponentProps, useEffect, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { type Node, type NodeRouting, api, client } from "../../api";
import { Button, Card, Input, Label, Switch } from "../../components/ui";
import { updateNodeCaches } from "../latency/latencyModel";
import {
  type RoutingDraft,
  parseWireGuard,
  routingDraft,
  routingPayload,
} from "./routingModel";
import "./routing.css";

function WireGuardPaste({
  apply,
}: { apply: (fields: Partial<RoutingDraft>) => void }) {
  const { t } = useTranslation();
  const id = useId();
  const trigger = useRef<HTMLButtonElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  const [expanded, setExpanded] = useState(false);
  const [text, setText] = useState("");
  const [invalid, setInvalid] = useState(false);
  useEffect(() => {
    if (expanded) input.current?.focus();
  }, [expanded]);
  function openEditor() {
    setExpanded(true);
    input.current?.focus();
  }
  function fill(config: string) {
    const fields = parseWireGuard(config);
    if (!fields) {
      setInvalid(true);
      openEditor();
      return;
    }
    apply(fields);
    setText("");
    setInvalid(false);
    if (expanded) trigger.current?.focus();
    setExpanded(false);
    toast.success(t("routingCard.filled"));
  }
  return (
    <div className="routingPaste">
      <div className="routingPasteBar">
        <button
          ref={trigger}
          className="routingPasteTrigger"
          type="button"
          aria-expanded={expanded}
          aria-controls={id}
          onClick={() => setExpanded(!expanded)}
        >
          <ChevronRight size={14} aria-hidden="true" />
          {t("routingCard.paste")}
        </button>
        <Button
          className="sm subtle"
          onClick={async (event) => {
            const button = event.currentTarget;
            try {
              const config = await navigator.clipboard.readText();
              if (button.isConnected && !button.matches(":disabled"))
                fill(config);
            } catch {
              if (button.isConnected && !button.matches(":disabled"))
                openEditor();
            }
          }}
        >
          <ClipboardPaste size={14} aria-hidden="true" />
          {t("hostDetail.routing.pasteClipboard")}
        </Button>
      </div>
      <div id={id} className="routingPasteBody" hidden={!expanded}>
        <textarea
          ref={input}
          aria-label={t("routingCard.paste")}
          spellCheck={false}
          autoCapitalize="none"
          rows={5}
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setInvalid(false);
          }}
        />
        {invalid && <p role="alert">{t("routingCard.invalidINI")}</p>}
        <Button
          className="sm"
          disabled={!text.trim()}
          onClick={() => fill(text)}
        >
          {t("routingCard.fill")}
        </Button>
      </div>
    </div>
  );
}

function SecretInput(props: ComponentProps<"input">) {
  const { t } = useTranslation();
  const [shown, setShown] = useState(false);
  const Icon = shown ? EyeOff : Eye;
  const description = t(shown ? "routingCard.hide" : "routingCard.show");
  return (
    <div className="routingSecret">
      <Input
        {...props}
        type={shown ? "text" : "password"}
        autoComplete="new-password"
      />
      <Button
        className="iconBtn ghost"
        aria-label={description}
        aria-pressed={shown}
        title={description}
        onClick={() => setShown(!shown)}
      >
        <Icon size={15} aria-hidden="true" />
      </Button>
    </div>
  );
}

type Protection =
  | "block_bt"
  | "block_private"
  | "block_cn_inbound"
  | "relay_whitelist_only";
type TextField = Exclude<
  keyof RoutingDraft,
  Protection | "enabled" | "type" | "mode" | "rule_presets"
>;

export function HostRoutingCard({ node }: { node: Node }) {
  const { t } = useTranslation();
  const id = useId();
  const [draft, setDraft] = useState<RoutingDraft | null>(null);
  const [attempted, setAttempted] = useState(false);
  const values = draft ?? routingDraft(node.routing);
  const { routing, errors } = routingPayload(values);
  const change = (patch: Partial<RoutingDraft>) =>
    setDraft((current) => ({ ...(current ?? values), ...patch }));
  const save = useMutation({
    mutationFn: (body: NodeRouting) =>
      api<Node>(`nodes/${node.id}/routing`, "PUT", body),
    onSuccess: async (updated) => {
      await updateNodeCaches(updated, (current) => ({
        ...current,
        routing: updated.routing,
      }));
      void client.invalidateQueries({ queryKey: ["dashboard"] });
      setDraft(null);
      setAttempted(false);
      toast.success(t("routingCard.saved"));
    },
    onError: (error) =>
      toast.error(t("routingCard.saveError", { detail: error.message })),
  });

  function field(
    name: TextField,
    options: {
      secret?: boolean;
      multiline?: boolean;
      placeholder?: string;
      min?: number;
      max?: number;
    } = {},
  ) {
    const { secret, multiline, placeholder, min, max } = options;
    const error = attempted && errors[name];
    const inputId = `${id}-${name}`;
    const props = {
      id: inputId,
      name,
      value: values[name],
      placeholder,
      spellCheck: false,
      autoCapitalize: "none",
      "aria-invalid": !!error,
      "aria-describedby": error ? `${inputId}-error` : undefined,
      onChange: (
        e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>,
      ) => change({ [name]: e.target.value }),
    };
    return (
      <div className="routingField">
        <Label htmlFor={inputId}>{t(`routingCard.${name}`)}</Label>
        {multiline ? (
          <textarea {...props} rows={name === "custom_domains" ? 4 : 2} />
        ) : secret ? (
          <SecretInput {...props} />
        ) : (
          <Input
            {...props}
            type={min !== undefined ? "number" : "text"}
            min={min}
            max={max}
          />
        )}
        {error && (
          <p id={`${inputId}-error`} role="alert">
            {t(`routingCard.${error}`)}
          </p>
        )}
      </div>
    );
  }
  function choices<K extends "type" | "mode">(
    name: K,
    options: RoutingDraft[K][],
  ) {
    const labelId = `${id}-${name}`;
    return (
      <div className="routingField">
        <span className="routingLabel" id={labelId}>
          {t(`routingCard.${name}`)}
        </span>
        <fieldset className="segmented" aria-labelledby={labelId}>
          {options.map((value) => (
            <button
              type="button"
              key={value}
              aria-pressed={values[name] === value}
              onClick={() => {
                if (values[name] !== value) change({ [name]: value });
              }}
            >
              {t(`routingCard.${value}`)}
            </button>
          ))}
        </fieldset>
      </div>
    );
  }
  function protectionToggle(name: Protection, hint: string) {
    return (
      <Label className="routingToggle">
        <span className="routingToggleCopy">
          <strong id={`${id}-${name}`}>{t(`routingCard.${name}`)}</strong>
          <small id={`${id}-${name}-hint`}>{hint}</small>
        </span>
        <Switch
          role="switch"
          aria-labelledby={`${id}-${name}`}
          aria-describedby={`${id}-${name}-hint`}
          checked={values[name]}
          onChange={(e) => change({ [name]: e.target.checked })}
        />
      </Label>
    );
  }
  return (
    <form
      className="hostRouting"
      aria-label={t("routingCard.title")}
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        if (!draft || save.isPending) return;
        setAttempted(true);
        const invalid = Object.keys(errors)[0];
        if (invalid) {
          const input = e.currentTarget.elements.namedItem(invalid);
          if (input instanceof HTMLElement) input.focus();
          return;
        }
        save.mutate(routing);
      }}
    >
      <Card className="routingPanel" aria-labelledby={`${id}-protection`}>
        <header className="routingPanelHead">
          <span className="routingPanelIcon">
            <ShieldCheck size={18} aria-hidden="true" />
          </span>
          <h2 id={`${id}-protection`}>{t("routingCard.protection")}</h2>
        </header>
        <fieldset
          disabled={save.isPending}
          className="routingGroup"
          aria-labelledby={`${id}-protection`}
        >
          {protectionToggle("block_bt", t("hostDetail.routing.blockBtHint"))}
          {protectionToggle(
            "block_private",
            t("hostDetail.routing.blockPrivateHint"),
          )}
        </fieldset>
      </Card>
      <Card className="routingPanel" aria-labelledby={`${id}-sources`}>
        <header className="routingPanelHead">
          <span className="routingPanelIcon">
            <ShieldCheck size={18} aria-hidden="true" />
          </span>
          <h2 id={`${id}-sources`}>{t("routingCard.sources")}</h2>
        </header>
        <fieldset
          disabled={save.isPending}
          className="routingGroup"
          aria-labelledby={`${id}-sources`}
        >
          {protectionToggle("block_cn_inbound", t("routingCard.blockCnHint"))}
          {protectionToggle(
            "relay_whitelist_only",
            t("routingCard.whitelistHint"),
          )}
          {field("allowed_source_cidrs", {
            multiline: true,
            placeholder: t("routingCard.sourcesPlaceholder"),
          })}
        </fieldset>
      </Card>
      <Card className="routingPanel" aria-labelledby={`${id}-unlock`}>
        <header className="routingPanelHead">
          <span className="routingPanelIcon">
            <Network size={18} aria-hidden="true" />
          </span>
          <div className="routingToggleCopy">
            <h2 id={`${id}-unlock`}>
              <label htmlFor={`${id}-enabled`}>
                {t("routingCard.enabled")}
              </label>
            </h2>
            <small id={`${id}-unlock-hint`}>
              {t("hostDetail.routing.unlockHint")}
            </small>
          </div>
          <Switch
            id={`${id}-enabled`}
            role="switch"
            aria-describedby={`${id}-unlock-hint`}
            disabled={save.isPending}
            checked={values.enabled}
            onChange={(e) => change({ enabled: e.target.checked })}
          />
        </header>
        {values.enabled && (
          <fieldset
            className="routingEditor"
            disabled={save.isPending}
            aria-labelledby={`${id}-unlock`}
          >
            {choices("type", ["socks5", "http", "wireguard"])}
            <section
              className="routingEditorBlock"
              aria-labelledby={`${id}-connection`}
            >
              <h3 id={`${id}-connection`}>
                {t("hostDetail.routing.connection")}
              </h3>
              {values.type === "wireguard" ? (
                <>
                  <WireGuardPaste apply={change} />
                  <div className="routingFields">
                    {field("wg_private_key", { secret: true })}
                    {field("wg_peer_public_key")}
                    {field("wg_endpoint", {
                      placeholder: t("routingCard.endpointPlaceholder"),
                    })}
                    {field("wg_local_addrs", {
                      multiline: true,
                      placeholder: t("routingCard.cidrPlaceholder"),
                    })}
                    {field("wg_reserved")}
                    {field("wg_mtu", {
                      min: 576,
                      max: 65535,
                      placeholder: t("routingCard.mtuPlaceholder"),
                    })}
                  </div>
                </>
              ) : (
                <div className="routingFields">
                  {field("server")}
                  {field("port", { min: 1, max: 65535 })}
                  {field("username")}
                  {field("password", { secret: true })}
                </div>
              )}
            </section>
            <div className="routingEditorBlock">
              {choices("mode", ["rules", "all"])}
              {values.mode === "rules" && (
                <>
                  <fieldset className="routingPresets">
                    <legend>{t("routingCard.presets")}</legend>
                    {(["ai", "streaming"] as const).map((preset) => (
                      <Label key={preset}>
                        <input
                          type="checkbox"
                          checked={values.rule_presets.includes(preset)}
                          onChange={(e) =>
                            change({
                              rule_presets: e.target.checked
                                ? [...values.rule_presets, preset]
                                : values.rule_presets.filter(
                                    (v) => v !== preset,
                                  ),
                            })
                          }
                        />
                        {t(`routingCard.${preset}`)}
                      </Label>
                    ))}
                  </fieldset>
                  {field("custom_domains", { multiline: true })}
                </>
              )}
            </div>
          </fieldset>
        )}
      </Card>
      <footer className="routingFooter">
        {draft && (
          <>
            <output className="routingDirty">
              {t("hostDetail.routing.unsaved")}
            </output>
            <Button
              className="ghost sm"
              disabled={save.isPending}
              onClick={() => {
                setDraft(null);
                setAttempted(false);
              }}
            >
              {t("hostDetail.routing.discard")}
            </Button>
          </>
        )}
        <Button
          type="submit"
          className={draft ? "primary sm" : "subtle sm"}
          disabled={!draft || save.isPending}
        >
          <Save size={14} aria-hidden="true" />
          {t(save.isPending ? "loading" : "routingCard.save")}
        </Button>
      </footer>
    </form>
  );
}
