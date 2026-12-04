import { ArrowDown, ArrowUp, Check, Plus, Trash2 } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { z } from "zod";
import { type LatencyTarget, type Settings, api, client } from "../../api";
import { Button, Card, Input, Label, Switch } from "../../components/ui";
import {
  LATENCY_PRESETS,
  RECOMMENDED_PRESET_NAMES,
  targetDisplayName,
} from "./presets";
import "./latency-settings.css";

const maxTargets = 30;
const recommended = RECOMMENDED_PRESET_NAMES.flatMap((name) =>
  LATENCY_PRESETS.filter((p) => p.name === name),
);
const ipv4 = z.string().ip({ version: "v4" });
const dnsLabel = /^[a-z\d](?:[a-z\d-]{0,61}[a-z\d])?$/i;
const numericHost = /^(?:0x[\da-f]+|\d+)(?:\.(?:0x[\da-f]+|\d+))*$/i;

function validHost(host: string) {
  if (host.includes(":")) {
    if (!/^[\da-f:.]+$/i.test(host)) return false;
    try {
      const canonical = new URL(`http://[${host}]/`).hostname.slice(1, -1);
      return (
        canonical !== "::" &&
        canonical !== "::1" &&
        canonical !== "::ffff:0:0" &&
        !/^::ffff:7f[\da-f]{2}:/.test(canonical)
      );
    } catch {
      return false;
    }
  }
  if (ipv4.safeParse(host).success)
    return !host.startsWith("127.") && host !== "0.0.0.0";
  const dns = host.toLowerCase().replace(/\.$/, "");
  return (
    dns.length <= 253 &&
    dns !== "localhost" &&
    !dns.endsWith(".localhost") &&
    !numericHost.test(dns) &&
    dns.split(".").every((part) => dnsLabel.test(part))
  );
}

function CustomTarget({
  names,
  onAdd,
  disabled,
}: {
  names: Set<string>;
  onAdd: (target: LatencyTarget) => void;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const [name, setName] = useState("");
  const [host, setHost] = useState("");
  const [port, setPort] = useState("80");
  const [attempted, setAttempted] = useState(false);
  const key = name.trim();
  const address = host.trim();
  const portValue = Number(port);
  const nameError =
    !key || [...key].length > 20
      ? t("latencySettings.nameInvalid")
      : names.has(key)
        ? t("latencySettings.duplicate")
        : "";
  const hostInvalid = !validHost(address);
  const portInvalid = !/^\d+$/.test(port) || portValue < 1 || portValue > 65535;
  return (
    <form
      className="latencyCustomTarget"
      noValidate
      aria-label={t("latencySettings.custom")}
      onSubmit={(event) => {
        event.preventDefault();
        setAttempted(true);
        if (disabled || nameError || hostInvalid || portInvalid) return;
        onAdd({ name: key, host: address, port: portValue, enabled: true });
        setAttempted(false);
        setName("");
        setHost("");
        setPort("80");
      }}
    >
      <h3>{t("latencySettings.custom")}</h3>
      <div className="latencyCustomFields">
        <Label>
          {t("name")}
          <Input
            value={name}
            disabled={disabled}
            aria-invalid={attempted && !!nameError}
            aria-describedby={
              attempted && nameError ? "target-name-error" : undefined
            }
            onChange={(event) => setName(event.target.value)}
          />
        </Label>
        <Label>
          {t("latencySettings.address")}
          <Input
            className="font-mono"
            autoCapitalize="none"
            spellCheck={false}
            value={host}
            disabled={disabled}
            aria-invalid={attempted && hostInvalid}
            aria-describedby={
              attempted && hostInvalid ? "target-host-error" : undefined
            }
            onChange={(event) => setHost(event.target.value)}
          />
        </Label>
        <Label>
          {t("port")}
          <Input
            className="font-mono"
            type="number"
            min={1}
            max={65535}
            step={1}
            value={port}
            disabled={disabled}
            aria-invalid={attempted && portInvalid}
            aria-describedby={
              attempted && portInvalid ? "target-port-error" : undefined
            }
            onChange={(event) => setPort(event.target.value)}
          />
        </Label>
        <Button type="submit" disabled={disabled}>
          <Plus size={15} />
          {t("latencySettings.add")}
        </Button>
      </div>
      {attempted && (
        <div role="alert" className="latencyTargetErrors">
          {nameError && <em id="target-name-error">{nameError}</em>}
          {hostInvalid && (
            <em id="target-host-error">{t("latencySettings.hostInvalid")}</em>
          )}
          {portInvalid && (
            <em id="target-port-error">{t("latencySettings.portInvalid")}</em>
          )}
        </div>
      )}
    </form>
  );
}

export function LatencySettingsCard({ saved }: { saved: LatencyTarget[] }) {
  const { t, i18n } = useTranslation();
  const [draft, setDraft] = useState<LatencyTarget[] | null>(null);
  const [saving, setSaving] = useState(false);
  const targets = draft ?? saved;
  const names = new Set(targets.map((p) => p.name));
  const full = targets.length >= maxTargets;
  const missing = recommended.filter((p) => !names.has(p.name));
  const recommendedNames = new Intl.ListFormat(i18n.language).format(
    recommended.map((p) => targetDisplayName(p.name, t)),
  );
  const move = (index: number, offset: number) => {
    const next = [...targets];
    [next[index], next[index + offset]] = [next[index + offset], next[index]];
    setDraft(next);
  };
  async function save() {
    if (!draft || saving) return;
    setSaving(true);
    try {
      const updated = await api<Settings>("settings", "PUT", {
        latency_targets: draft,
      });
      client.setQueryData(["settings"], updated);
      setDraft(null);
      void client.invalidateQueries({ queryKey: ["nodes"] });
      toast.success(t("latencySettings.saved"));
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setSaving(false);
    }
  }
  return (
    <Card className="latencySettingsCard">
      <header className="latencySettingsHead">
        <div>
          <div className="row">
            <h2>{t("settingsUI.probeLibrary")}</h2>
            <span className="latencySettingsCount">
              {t("latencySettings.count", {
                used: targets.length,
                limit: maxTargets,
              })}
            </span>
          </div>
          <p>{t("latencySettings.description")}</p>
        </div>
        <Button
          disabled={saving || full || !missing.length}
          onClick={() =>
            setDraft([...targets, ...missing].slice(0, maxTargets))
          }
          title={t("latencySettings.recommendationHint", {
            names: recommendedNames,
          })}
        >
          <Plus size={15} />
          {t("latencySettings.recommended")}
        </Button>
      </header>
      <div className="latencySettingsBody">
        <div className="latencySettingsEditor">
          <div>
            <h3>{t("latencySettings.presets")}</h3>
            <div className="latencyPresetGrid">
              {LATENCY_PRESETS.map((p) => {
                const added = names.has(p.name);
                const label = targetDisplayName(p.name, t);
                return (
                  <Button
                    key={p.name}
                    disabled={saving || added || full}
                    className={added ? "presetAdded" : ""}
                    aria-label={
                      added
                        ? t("latencySettings.presetAdded", { name: label })
                        : label
                    }
                    onClick={() => setDraft([...targets, p])}
                  >
                    {added ? <Check size={13} /> : <Plus size={13} />}
                    {label}
                  </Button>
                );
              })}
            </div>
          </div>
          <CustomTarget
            names={names}
            disabled={saving || full}
            onAdd={(target) => setDraft([...targets, target])}
          />
        </div>
        <div className="latencyConfigured">
          <h3>{t("latencySettings.configured")}</h3>
          {targets.length === 0 ? (
            <p className="latencySettingsEmpty">{t("latencySettings.none")}</p>
          ) : (
            <ul>
              {targets.map((p, index) => {
                const label = targetDisplayName(p.name, t);
                const host = p.host.includes(":") ? `[${p.host}]` : p.host;
                return (
                  <li key={p.name}>
                    <div className="latencyTargetAddress">
                      <strong>{label}</strong>
                      <small className="font-mono">
                        {host}:{p.port}
                      </small>
                    </div>
                    <div className="latencyTargetControls">
                      <Label>
                        <Switch
                          role="switch"
                          checked={p.enabled}
                          disabled={saving}
                          aria-label={t("latencySettings.defaultFor", {
                            name: label,
                          })}
                          onChange={(event) =>
                            setDraft(
                              targets.map((target, i) =>
                                i === index
                                  ? { ...target, enabled: event.target.checked }
                                  : target,
                              ),
                            )
                          }
                        />
                        {t("latencySettings.defaultEnabled")}
                      </Label>
                      <Button
                        disabled={saving || index === 0}
                        aria-label={t("latencySettings.up", { name: label })}
                        title={t("latencySettings.up", { name: label })}
                        onClick={() => move(index, -1)}
                      >
                        <ArrowUp size={15} />
                      </Button>
                      <Button
                        disabled={saving || index === targets.length - 1}
                        aria-label={t("latencySettings.down", { name: label })}
                        title={t("latencySettings.down", { name: label })}
                        onClick={() => move(index, 1)}
                      >
                        <ArrowDown size={15} />
                      </Button>
                      <Button
                        className="danger"
                        disabled={saving}
                        aria-label={t("latencySettings.remove", {
                          name: label,
                        })}
                        title={t("latencySettings.remove", { name: label })}
                        onClick={() =>
                          setDraft(
                            targets.filter((target) => target.name !== p.name),
                          )
                        }
                      >
                        <Trash2 size={15} />
                      </Button>
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </div>
      <footer>
        <Button
          className="primary"
          disabled={saving || draft === null}
          onClick={save}
        >
          {t(saving ? "loading" : "latencySettings.save")}
        </Button>
      </footer>
    </Card>
  );
}
