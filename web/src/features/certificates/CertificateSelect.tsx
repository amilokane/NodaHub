import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { type Certificate, useResource } from "../../api";
import { ErrorState } from "../../components/common";
import { Label, Select } from "../../components/ui";
import { expiry } from "./model";
export function CertificateSelect({
  initial,
  matchHost,
  required,
  onNavigate,
  onServerName,
}: {
  initial?: number | null;
  matchHost?: string;
  required?: boolean;
  onNavigate?: () => void;
  onServerName?: (name: string) => void;
}) {
  const { t } = useTranslation();
  const q = useResource<Certificate[]>("certificates");
  const valid = q.data?.filter((c) => c.not_after * 1000 > Date.now()) ?? [];
  const host = matchHost?.toLowerCase();
  const matches = host
    ? valid.filter((c) =>
        [c.domain, ...(c.san_domains ?? [])].some((domain) => {
          const pattern = domain.toLowerCase();
          return (
            host === pattern ||
            (pattern.startsWith("*.") &&
              host.slice(host.indexOf(".")) === pattern.slice(1))
          );
        }),
      )
    : [];
  const suggested =
    matches.length === 1
      ? matches[0]
      : valid.length === 1
        ? valid[0]
        : undefined;
  const [selection, select] = useState<string>();
  const selected =
    selection ??
    initial ??
    (matchHost !== undefined ? suggested?.id : "") ??
    "";
  const certificate = valid.find((c) => c.id === Number(selected));
  const domain =
    [certificate?.domain, ...(certificate?.san_domains ?? [])].find(
      (name) => name && !name.includes("*"),
    ) ?? "";
  const serverName =
    host && matches.some((c) => c.id === Number(selected)) ? host : domain;
  useEffect(() => {
    onServerName?.(serverName);
  }, [onServerName, serverName]);
  return (
    <div className="stack">
      <Label>
        {t("certSelect")}
        <Select
          value={selected}
          onChange={(e) => select(e.target.value)}
          name="cert_id"
          required={required}
        >
          <option value="">{t("noSelection")}</option>
          {initial && !q.data?.some((c) => c.id === initial) && (
            <option value={initial}>
              {t("cert_id")} · {initial}
            </option>
          )}
          {q.data?.map((c) => (
            <option key={c.id} value={c.id}>
              {t("certOption", {
                name: c.name,
                domain: c.domain,
                expiry: expiry(c).label,
              })}
            </option>
          ))}
        </Select>
      </Label>
      {q.error ? (
        <ErrorState error={q.error} retry={q.refetch} />
      ) : q.isLoading ? (
        <small>{t("loading")}</small>
      ) : (
        !q.data?.length && (
          <Link to="/certificates" onClick={onNavigate}>
            {t("createCertLink")}
          </Link>
        )
      )}
    </div>
  );
}
