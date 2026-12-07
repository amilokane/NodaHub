import { useMutation } from "@tanstack/react-query";
import {
  AlertTriangle,
  Check,
  CheckCircle2,
  Loader2,
  MinusCircle,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  XCircle,
} from "lucide-react";
import { useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  type RealityCheckItem,
  type RealitySNICandidate,
  type RealitySNIProbeResponse,
  type RealitySNIVerifyResponse,
  api,
} from "../../api";
import { Button, Input, Label, Select } from "../../components/ui";

const REGIONS = [
  "auto",
  "US",
  "CA",
  "JP",
  "HK",
  "SG",
  "TW",
  "KR",
  "EU",
  "GB",
  "GLOBAL",
] as const;

type RegionChoice = (typeof REGIONS)[number];

function primaryDomain(raw: string): string {
  const first = raw
    .split(",")
    .map((s) => s.trim())
    .find(Boolean);
  if (!first) return "";
  return first
    .replace(/^https?:\/\//i, "")
    .split(/[/?#]/)[0]
    .replace(/:\d+$/, "")
    .trim();
}

function CheckIcon({ status }: { status: RealityCheckItem["status"] }) {
  switch (status) {
    case "pass":
      return <CheckCircle2 size={13} aria-hidden="true" />;
    case "warn":
      return <AlertTriangle size={13} aria-hidden="true" />;
    case "fail":
      return <XCircle size={13} aria-hidden="true" />;
    default:
      return <MinusCircle size={13} aria-hidden="true" />;
  }
}

export function RealitySNIPicker({
  nodeId,
  serverNames,
  dest,
  onChangeServerNames,
  onChangeDest,
}: {
  nodeId?: number;
  serverNames: string;
  dest: string;
  onChangeServerNames: (value: string) => void;
  onChangeDest: (value: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const isZh = i18n.language.toLowerCase().startsWith("zh");
  const [region, setRegion] = useState<RegionChoice>("auto");
  const [probeData, setProbeData] = useState<RealitySNIProbeResponse | null>(
    null,
  );
  const [verifyData, setVerifyData] = useState<RealitySNIVerifyResponse | null>(
    null,
  );

  const nodeIdRef = useRef(nodeId);
  const probeSeqRef = useRef(0);
  const verifySeqRef = useRef(0);
  useLayoutEffect(() => {
    nodeIdRef.current = nodeId;
    probeSeqRef.current++;
    verifySeqRef.current++;
    setProbeData(null);
    setVerifyData(null);
    setRegion("auto");
    return () => {
      nodeIdRef.current = undefined;
    };
  }, [nodeId]);

  const currentPrimary = primaryDomain(serverNames);

  function applyDomain(domain: string) {
    onChangeServerNames(domain);
    onChangeDest(`${domain}:443`);
    if (verifyData && verifyData.domain !== domain.toLowerCase()) {
      setVerifyData(null);
    }
  }

  function handleServerNamesInput(next: string) {
    const prevFirst = primaryDomain(serverNames);
    const nextFirst = primaryDomain(next);
    onChangeServerNames(next);
    if (
      nextFirst &&
      (!dest.trim() ||
        dest.trim().toLowerCase() === `${prevFirst.toLowerCase()}:443`)
    ) {
      onChangeDest(`${nextFirst}:443`);
    }
    if (verifyData && verifyData.domain !== nextFirst.toLowerCase()) {
      setVerifyData(null);
    }
  }

  const probe = useMutation({
    mutationFn: ({
      targetNodeId,
      targetRegion,
    }: { targetNodeId: number; seq: number; targetRegion: RegionChoice }) =>
      api<RealitySNIProbeResponse>(
        `nodes/${targetNodeId}/reality-sni/probe`,
        "POST",
        {
          region: targetRegion,
        },
      ),
    onSuccess: (res, { seq, targetNodeId }) => {
      if (seq !== probeSeqRef.current || targetNodeId !== nodeIdRef.current)
        return;
      setProbeData(res);
      setVerifyData(null);
      if (res.probed && res.recommended) {
        applyDomain(res.recommended);
        const best = res.candidates.find((c) => c.domain === res.recommended);
        toast.success(
          best && best.rtt_ms > 0
            ? t("wizard.realitySni.pickedWithRtt", {
                domain: res.recommended,
                rtt: best.rtt_ms,
              })
            : t("wizard.realitySni.picked", { domain: res.recommended }),
        );
      } else if (!res.probed) {
        toast.info(
          t(
            res.fallback_reason === "agent_outdated"
              ? "wizard.realitySni.fallbackOutdated"
              : "wizard.realitySni.fallbackOffline",
          ),
        );
      } else {
        toast.warning(t("wizard.realitySni.noCleanMatch"));
      }
    },
    onError: (err, { seq, targetNodeId }) => {
      if (seq !== probeSeqRef.current || targetNodeId !== nodeIdRef.current)
        return;
      toast.error(t("wizard.realitySni.probeError", { reason: err.message }));
    },
  });

  const verify = useMutation({
    mutationFn: ({
      targetNodeId,
      domain,
    }: { targetNodeId: number; seq: number; domain: string }) =>
      api<RealitySNIVerifyResponse>(
        `nodes/${targetNodeId}/reality-sni/verify`,
        "POST",
        { domain, check_cn: true },
      ),
    onSuccess: (res, { seq, targetNodeId }) => {
      if (seq !== verifySeqRef.current || targetNodeId !== nodeIdRef.current)
        return;
      setVerifyData(res);
    },
    onError: (err, { seq, targetNodeId }) => {
      if (seq !== verifySeqRef.current || targetNodeId !== nodeIdRef.current)
        return;
      toast.error(t("wizard.realitySni.verifyError", { reason: err.message }));
    },
  });

  function runProbe(targetRegion: RegionChoice) {
    if (nodeId)
      probe.mutate({
        seq: ++probeSeqRef.current,
        targetNodeId: nodeId,
        targetRegion,
      });
  }

  const probePending =
    probe.isPending &&
    probe.variables.targetNodeId === nodeId &&
    probe.variables.seq === probeSeqRef.current;
  function runVerify(domain: string) {
    if (nodeId)
      verify.mutate({
        seq: ++verifySeqRef.current,
        targetNodeId: nodeId,
        domain,
      });
  }

  const verifyPending =
    verify.isPending &&
    verify.variables.targetNodeId === nodeId &&
    verify.variables.seq === verifySeqRef.current;
  function candidateLabel(c: RealitySNICandidate) {
    return (isZh ? c.label_zh : c.label_en) || c.label_en || c.label_zh || "";
  }

  function renderCandidateRow(c: RealitySNICandidate) {
    const selected = currentPrimary.toLowerCase() === c.domain.toLowerCase();
    const isBest = probeData?.probed && probeData.recommended === c.domain;
    const label = candidateLabel(c);
    const tone = !c.probed
      ? "neutral"
      : c.clean
        ? "pass"
        : c.ok
          ? "warn"
          : "fail";

    return (
      <button
        key={c.domain}
        type="button"
        className="realityCandidateRow"
        data-selected={selected || undefined}
        data-tone={tone}
        onClick={() => applyDomain(c.domain)}
      >
        <div className="realityCandidateMain">
          <span className="realityCandidateDomain">
            <code>{c.domain}</code>
            {isBest && (
              <span className="realityTag" data-tone="pass">
                {t("wizard.realitySni.best")}
              </span>
            )}
            {selected && <Check size={13} aria-hidden="true" />}
          </span>
          {label && <small>{label}</small>}
        </div>
        <div className="realityCandidateMeta">
          {c.probed ? (
            c.error ? (
              <span className="realityTag" data-tone="fail">
                {t("wizard.realitySni.failed")}
              </span>
            ) : (
              <>
                {c.is_cloudflare && (
                  <span className="realityTag" data-tone="warn">
                    CF
                  </span>
                )}
                {c.is_redirect && (
                  <span className="realityTag" data-tone="warn">
                    {c.http_status}
                  </span>
                )}
                {!c.ok && (
                  <span className="realityTag" data-tone="fail">
                    {c.tls_version || "?"}/{c.alpn || "none"}
                  </span>
                )}
                <span className="realityRtt" data-tone={tone}>
                  {c.rtt_ms} ms
                </span>
              </>
            )
          ) : (
            <span className="realityTag" data-tone="neutral">
              {t("wizard.realitySni.curated")}
            </span>
          )}
        </div>
      </button>
    );
  }

  const regionalCandidates =
    probeData?.candidates.filter((c) => c.group === "regional") ?? [];
  const globalCandidates =
    probeData?.candidates.filter((c) => c.group !== "regional") ?? [];

  return (
    <section className="realitySniSection">
      <div className="realitySniHead">
        <h3>{t("wizard.realitySni.title")}</h3>
        <div className="realitySniActions">
          <Select
            aria-label={t("wizard.realitySni.regionLabel")}
            value={region}
            disabled={probePending}
            onChange={(e) => {
              const next = e.target.value as RegionChoice;
              setRegion(next);
              if (probeData) runProbe(next);
            }}
          >
            {REGIONS.map((code) => (
              <option key={code} value={code}>
                {t(`wizard.realitySni.regions.${code}`)}
              </option>
            ))}
          </Select>

          <Button
            className="sm"
            disabled={!nodeId || probePending}
            onClick={() => runProbe(region)}
          >
            {probePending ? (
              <Loader2 size={13} className="realitySpin" aria-hidden="true" />
            ) : (
              <Sparkles size={13} aria-hidden="true" />
            )}
            {t(
              probePending
                ? "wizard.realitySni.probing"
                : "wizard.realitySni.autoSelect",
            )}
          </Button>
          <Button
            className="sm"
            disabled={!nodeId || !currentPrimary || verifyPending}
            onClick={() => runVerify(currentPrimary)}
          >
            {verifyPending ? (
              <Loader2 size={13} className="realitySpin" aria-hidden="true" />
            ) : (
              <ShieldCheck size={13} aria-hidden="true" />
            )}
            {t(
              verifyPending
                ? "wizard.realitySni.verifying"
                : "wizard.realitySni.verify",
            )}
          </Button>
        </div>
      </div>

      <div className="formGrid">
        <Label>
          {t("reality_server_names")}
          <Input
            name="reality_server_names"
            type="text"
            required
            value={serverNames}
            placeholder="addons.mozilla.org"
            onChange={(e) => handleServerNamesInput(e.target.value)}
          />
        </Label>
        <Label>
          {t("reality_dest")}
          <Input
            name="reality_dest"
            type="text"
            required
            value={dest}
            placeholder="addons.mozilla.org:443"
            onChange={(e) => onChangeDest(e.target.value)}
          />
        </Label>
      </div>

      {verifyData && (
        <div className="realityVerifyCard" data-tone={verifyData.overall}>
          <div className="realityVerifyTop">
            <span className="realityVerifyTitle">
              <CheckIcon status={verifyData.overall} />
              <strong>{verifyData.domain}</strong>
              <span className="realityTag" data-tone={verifyData.overall}>
                {t(`wizard.realitySni.overall.${verifyData.overall}`)}
              </span>
            </span>
            <span className="realityVerifyMeta">
              {verifyData.rtt_ms > 0 && <code>{verifyData.rtt_ms} ms</code>}
              <span>
                {t(
                  verifyData.source === "agent"
                    ? "wizard.realitySni.sourceAgent"
                    : "wizard.realitySni.sourceHub",
                )}
              </span>
            </span>
          </div>
          <div className="realityCheckGrid">
            <div
              className="realityCheckPill"
              data-tone={verifyData.checks.tls13_h2.status}
            >
              <CheckIcon status={verifyData.checks.tls13_h2.status} />
              <span>
                {t("wizard.realitySni.checks.tls13H2")}
                {verifyData.checks.tls13_h2.detail
                  ? ` · ${verifyData.checks.tls13_h2.detail}`
                  : ""}
              </span>
            </div>
            <div
              className="realityCheckPill"
              data-tone={verifyData.checks.non_cf.status}
            >
              <CheckIcon status={verifyData.checks.non_cf.status} />
              <span>
                {t("wizard.realitySni.checks.nonCf")}
                {verifyData.checks.non_cf.detail
                  ? ` · ${verifyData.checks.non_cf.detail}`
                  : ""}
              </span>
            </div>
            <div
              className="realityCheckPill"
              data-tone={verifyData.checks.no_cn_cdn.status}
            >
              <CheckIcon status={verifyData.checks.no_cn_cdn.status} />
              <span>
                {verifyData.checks.no_cn_cdn.ip
                  ? t("wizard.realitySni.checks.cnCdnDetected", {
                      ip: verifyData.checks.no_cn_cdn.ip,
                    })
                  : verifyData.checks.no_cn_cdn.status === "skipped"
                    ? t("wizard.realitySni.checks.cnSkipped")
                    : t("wizard.realitySni.checks.noCnCdn")}
              </span>
            </div>
            <div
              className="realityCheckPill"
              data-tone={verifyData.checks.cn_reachable.status}
            >
              <CheckIcon status={verifyData.checks.cn_reachable.status} />
              <span>
                {verifyData.checks.cn_reachable.total
                  ? t("wizard.realitySni.checks.cnReachableCount", {
                      ok: verifyData.checks.cn_reachable.reachable ?? 0,
                      total: verifyData.checks.cn_reachable.total,
                    })
                  : verifyData.checks.cn_reachable.status === "warn"
                    ? t("wizard.realitySni.checks.cnTimeout")
                    : t("wizard.realitySni.checks.cnSkipped")}
              </span>
            </div>
          </div>
          {verifyData.is_redirect && (
            <small className="realityVerifyWarn">
              {t("wizard.realitySni.redirectHint", {
                status: verifyData.http_status,
              })}
            </small>
          )}
        </div>
      )}

      {probeData && (
        <div className="realitySniPanel">
          <div className="realitySniPanelBar">
            <div className="realitySniRegionInfo">
              {probeData.probed && (probeData.country || probeData.region) && (
                <small>
                  {t("wizard.realitySni.detectedLocation", {
                    location: probeData.country || probeData.region,
                  })}
                </small>
              )}
            </div>
            <Button
              className="wizardTextButton"
              disabled={!nodeId || probePending}
              onClick={() => runProbe(region)}
            >
              <RefreshCw
                size={12}
                className={probePending ? "realitySpin" : undefined}
                aria-hidden="true"
              />
              {t("wizard.realitySni.reprobe")}
            </Button>
          </div>

          {!probeData.probed && (
            <div className="realityFallbackHint">
              <AlertTriangle size={13} aria-hidden="true" />
              <span>
                {t(
                  probeData.fallback_reason === "agent_outdated"
                    ? "wizard.realitySni.fallbackOutdated"
                    : "wizard.realitySni.fallbackOffline",
                )}
              </span>
            </div>
          )}

          {regionalCandidates.length > 0 && (
            <div className="realityCandidateGroup">
              <small className="realityGroupLabel">
                {t("wizard.realitySni.regionalGroup", {
                  region: probeData.region || region,
                })}
              </small>
              <div className="realityCandidateList">
                {regionalCandidates.map(renderCandidateRow)}
              </div>
            </div>
          )}

          {globalCandidates.length > 0 && (
            <div className="realityCandidateGroup">
              <small className="realityGroupLabel">
                {t("wizard.realitySni.globalGroup")}
              </small>
              <div className="realityCandidateList">
                {globalCandidates.map(renderCandidateRow)}
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
