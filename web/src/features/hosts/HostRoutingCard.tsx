import { useMutation } from "@tanstack/react-query";
import { ChevronRight, Eye, EyeOff } from "lucide-react";
import { type ComponentProps, useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { type Node, type NodeRouting, api } from "../../api";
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
  const details = useRef<HTMLDetailsElement>(null);
  const [text, setText] = useState("");
  const [invalid, setInvalid] = useState(false);
  return (
    <details className="routingPaste" ref={details}>
      <summary>
        <ChevronRight size={15} aria-hidden="true" />
        {t("routingCard.paste")}
      </summary>
      <div className="routingPasteBody">
        <textarea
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
          disabled={!text.trim()}
          onClick={() => {
            const fields = parseWireGuard(text);
            if (!fields) {
              setInvalid(true);
              return;
            }
            apply(fields);
            setText("");
            if (details.current) {
              details.current.open = false;
              details.current.querySelector("summary")?.focus();
            }
            toast.success(t("routingCard.filled"));
          }}
        >
          {t("routingCard.fill")}
        </Button>
      </div>
    </details>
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

type TextField = Exclude<
  keyof RoutingDraft,
  "block_bt" | "block_private" | "enabled" | "type" | "mode" | "rule_presets"
>;

export function HostRoutingCard({ node }: { node: Node }) {
  const { t } = useTranslation();
  const id = useId();
  const [draft, setDraft] = useState<RoutingDraft | null>(null);
  const [attempted, setAttempted] = useState(false);
  const values = draft ?? routingDraft(node.routing);
  const { routing, errors } = routingPayload(values);
  const change = (patch: Partial<RoutingDraft>) =>
    setDraft({ ...values, ...patch });
  const save = useMutation({
    mutationFn: (body: NodeRouting) =>
      api<Node>(`nodes/${node.id}/routing`, "PUT", body),
    onSuccess: async (updated) => {
      await updateNodeCaches(updated, (current) => ({
        ...current,
        routing: updated.routing,
      }));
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
              onClick={() => change({ [name]: value })}
            >
              {t(`routingCard.${value}`)}
            </button>
          ))}
        </fieldset>
      </div>
    );
  }
  function toggle(name: "block_bt" | "block_private" | "enabled") {
    return (
      <Label className="routingToggle">
        <span>{t(`routingCard.${name}`)}</span>
        <Switch
          role="switch"
          checked={values[name]}
          onChange={(e) => change({ [name]: e.target.checked })}
        />
      </Label>
    );
  }
  return (
    <section className="hostDetailSection" aria-labelledby={`${id}-title`}>
      <h2 id={`${id}-title`}>{t("routingCard.title")}</h2>
      <Card className="hostRouting">
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
            if (save.isPending) return;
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
          <fieldset disabled={save.isPending} className="routingGroup">
            <legend>{t("routingCard.protection")}</legend>
            {toggle("block_bt")}
            {toggle("block_private")}
          </fieldset>
          <fieldset
            className="routingGroup routingUnlock"
            disabled={save.isPending}
          >
            {toggle("enabled")}
            {values.enabled && (
              <div className="routingEditor">
                {choices("type", ["socks5", "http", "wireguard"])}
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
            )}
          </fieldset>
          <footer>
            <Button type="submit" className="primary" disabled={save.isPending}>
              {t(save.isPending ? "loading" : "routingCard.save")}
            </Button>
          </footer>
        </form>
      </Card>
    </section>
  );
}
