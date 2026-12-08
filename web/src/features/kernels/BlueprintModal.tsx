import { useMutation } from "@tanstack/react-query";
import { Layers, Sparkles } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type Certificate,
  type InboundBlueprint,
  type Node,
  api,
  useResource,
} from "../../api";
import {
  Badge,
  Button,
  Dialog,
  Input,
  Label,
  Select,
  Switch,
} from "../../components/ui";
import { invalidateInbounds } from "./invalidateInbounds";

export function BlueprintModal({
  hosts,
  defaultNodeId,
  onClose,
}: {
  hosts: Node[];
  defaultNodeId?: number;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const blueprints = useResource<InboundBlueprint[]>("blueprints");
  const certs = useResource<Certificate[]>("certificates");
  const [nodeId, setNodeId] = useState<number>(
    defaultNodeId ?? hosts[0]?.id ?? 0,
  );
  const [blueprintId, setBlueprintId] = useState("reality_hy2");
  const [certId, setCertId] = useState("");
  const [autoSni, setAutoSni] = useState(true);
  const [realitySni, setRealitySni] = useState("");
  const [hy2HopPorts, setHy2HopPorts] = useState("");
  const [hy2Obfs, setHy2Obfs] = useState(false);
  const [skipTlsWithoutCert, setSkipTlsWithoutCert] = useState(false);

  const selected = (blueprints.data ?? []).find((b) => b.id === blueprintId);

  const apply = useMutation({
    mutationFn: () =>
      api<{ created: { name: string; port: number }[]; reality_sni?: string }>(
        `nodes/${nodeId}/blueprints/apply`,
        "POST",
        {
          blueprint_id: blueprintId,
          cert_id: certId ? Number(certId) : null,
          auto_sni: autoSni,
          reality_sni: realitySni.trim() || undefined,
          hy2_hop_ports: hy2HopPorts.trim() || undefined,
          hy2_obfs: hy2Obfs,
          skip_tls_without_cert: skipTlsWithoutCert,
        },
      ),
    onSuccess: (res) => {
      invalidateInbounds(nodeId);
      toast.success(
        t("blueprints.applied", {
          count: res.created.length,
          sni: res.reality_sni || "—",
        }),
      );
      onClose();
    },
    onError: (e) => toast.error(e.message),
  });

  const hasHy2 = selected?.items.some((i) => i.protocol === "hysteria2");

  return (
    <Dialog title={t("blueprints.title")} onClose={onClose}>
      <form
        className="stack"
        style={{ gap: 14 }}
        onSubmit={(e) => {
          e.preventDefault();
          apply.mutate();
        }}
      >
        <p className="muted" style={{ margin: 0 }}>
          {t("blueprints.desc")}
        </p>

        {!defaultNodeId && (
          <div className="stack" style={{ gap: 4 }}>
            <Label>{t("ownerHost")}</Label>
            <Select
              value={String(nodeId)}
              onChange={(e) => setNodeId(Number(e.target.value))}
            >
              {hosts.map((h) => (
                <option key={h.id} value={String(h.id)}>
                  {h.name} ({h.host})
                </option>
              ))}
            </Select>
          </div>
        )}

        <div className="stack" style={{ gap: 8 }}>
          <Label>{t("blueprints.choose")}</Label>
          <div className="stack" style={{ gap: 8 }}>
            {(blueprints.data ?? []).map((bp) => {
              const active = bp.id === blueprintId;
              return (
                <button
                  key={bp.id}
                  type="button"
                  onClick={() => setBlueprintId(bp.id)}
                  style={{
                    textAlign: "left",
                    padding: "10px 12px",
                    borderRadius: 10,
                    border: active
                      ? "1.5px solid var(--accent)"
                      : "1px solid var(--border)",
                    background: active
                      ? "var(--accent-soft, var(--panel-2))"
                      : "transparent",
                    cursor: "pointer",
                  }}
                >
                  <div
                    className="row"
                    style={{
                      justifyContent: "space-between",
                      alignItems: "center",
                      gap: 8,
                    }}
                  >
                    <strong>
                      <Layers
                        size={14}
                        aria-hidden="true"
                        style={{ verticalAlign: "-2px", marginRight: 6 }}
                      />
                      {bp.name}
                    </strong>
                    {bp.requires_cert && (
                      <Badge>{t("blueprints.needsCert")}</Badge>
                    )}
                  </div>
                  <small className="muted">{bp.description}</small>
                </button>
              );
            })}
          </div>
        </div>

        {selected?.requires_cert && (
          <div className="stack" style={{ gap: 6 }}>
            <Label>{t("certificates")}</Label>
            <Select value={certId} onChange={(e) => setCertId(e.target.value)}>
              <option value="">{t("blueprints.autoMatchCert")}</option>
              {(certs.data ?? []).map((c) => (
                <option key={c.id} value={String(c.id)}>
                  {c.name} ({c.domain})
                </option>
              ))}
            </Select>
            <Label
              className="row"
              style={{ justifyContent: "space-between", alignItems: "center" }}
            >
              <span>{t("blueprints.skipTlsWithoutCert")}</span>
              <Switch
                checked={skipTlsWithoutCert}
                onChange={(e) => setSkipTlsWithoutCert(e.target.checked)}
              />
            </Label>
          </div>
        )}

        <div className="stack" style={{ gap: 8 }}>
          <Label
            className="row"
            style={{ justifyContent: "space-between", alignItems: "center" }}
          >
            <span>
              <Sparkles
                size={14}
                aria-hidden="true"
                style={{ verticalAlign: "-2px", marginRight: 4 }}
              />
              {t("blueprints.autoSni")}
            </span>
            <Switch
              checked={autoSni}
              onChange={(e) => setAutoSni(e.target.checked)}
            />
          </Label>
          <div className="stack" style={{ gap: 4 }}>
            <Label>{t("blueprints.customSni")}</Label>
            <Input
              value={realitySni}
              placeholder="www.openssl.org"
              onChange={(e) => setRealitySni(e.target.value)}
            />
          </div>
        </div>

        {hasHy2 && (
          <div className="stack" style={{ gap: 8 }}>
            <div className="stack" style={{ gap: 4 }}>
              <Label>{t("hy2_hop_ports")}</Label>
              <Input
                value={hy2HopPorts}
                placeholder="20000-20999"
                onChange={(e) => setHy2HopPorts(e.target.value)}
              />
            </div>
            <Label
              className="row"
              style={{ justifyContent: "space-between", alignItems: "center" }}
            >
              <span>{t("blueprints.hy2Obfs")}</span>
              <Switch
                checked={hy2Obfs}
                onChange={(e) => setHy2Obfs(e.target.checked)}
              />
            </Label>
          </div>
        )}

        <div className="row" style={{ justifyContent: "flex-end", gap: 8 }}>
          <Button
            className="ghost"
            onClick={onClose}
            disabled={apply.isPending}
          >
            {t("cancel")}
          </Button>
          <Button
            type="submit"
            className="primary"
            disabled={!nodeId || apply.isPending}
          >
            {t(apply.isPending ? "loading" : "blueprints.deploy")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
