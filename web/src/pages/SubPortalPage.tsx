import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useLocation } from "react-router-dom";
import type { PublicSubInfo } from "../api";
import { Controls } from "../components/Controls";
import {
  Brand,
  CopyButton,
  EmptyState,
  ErrorState,
  StatusBadge,
} from "../components/common";
import { QRCodeSvg } from "../components/common/QRCodeSvg";
import { Badge, Button, Card, Dialog, Skeleton, Tabs } from "../components/ui";
import { AccountBadge, Usage } from "../features/subscription";

function webUrl(value: string) {
  try {
    if (!value) return "";
    const url = new URL(value, location.origin);
    return ["http:", "https:"].includes(url.protocol) ? url.href : "";
  } catch {
    return "";
  }
}
function Portal({ info }: { info: PublicSubInfo }) {
  const { t } = useTranslation();
  const [format, set] = useState<keyof PublicSubInfo["urls"]>("auto");
  const [qr, show] = useState("");
  const url = webUrl(
    info.urls[format] || (format === "auto" ? info.sub_url : ""),
  );
  const download = url ? new URL(url) : null;
  download?.searchParams.set("download", "1");
  const mihomo = webUrl(info.urls.mihomo);
  const singbox = webUrl(info.urls.singbox);
  const rocket = webUrl(info.urls.base64);
  return (
    <>
      <Card className="portalHero stack">
        <div className="row spread">
          <small className="eyebrow">{t("portal")}</small>
          <AccountBadge value={info.status} />
        </div>
        <h1>{info.username}</h1>
        {info.status !== "active" && (
          <p className="certAlert">
            {t("inactiveNotice", { status: t(info.status) })}
          </p>
        )}
        <Usage u={info} />
      </Card>
      <Card className="importCard">
        <div className="stack">
          <h2>{t("subscribe")}</h2>
          <Tabs
            items={["auto", "mihomo", "singbox", "base64", "uri"] as const}
            value={format}
            set={set}
            label={(s) => t(s)}
          />
          {url && download ? (
            <>
              <code>{url}</code>
              <div className="row wrap">
                <CopyButton value={url} label={t("copySub")} />
                <a className="btn" href={download.href} download>
                  {t("downloadConfig")}
                </a>
              </div>
            </>
          ) : (
            <p>{t("linkUnavailable")}</p>
          )}
          <div className="row wrap">
            {mihomo && (
              <a
                className="btn primary"
                href={`clash://install-config?url=${encodeURIComponent(mihomo)}`}
              >
                {t("importClash")}
              </a>
            )}
            {singbox && (
              <a
                className="btn"
                href={`sing-box://import-remote-profile?url=${encodeURIComponent(singbox)}`}
              >
                {t("importSing")}
              </a>
            )}
            {rocket && (
              <a
                className="btn"
                href={`shadowrocket://add/sub://${btoa(rocket)}`}
              >
                {t("importRocket")}
              </a>
            )}
          </div>
        </div>
        {url && (
          <figure>
            <QRCodeSvg value={url} />
            <figcaption>{t("scan")}</figcaption>
          </figure>
        )}
      </Card>
      <header className="row">
        <h2>{t("endpoints")}</h2>
        <Badge>{info.endpoints?.length ?? 0}</Badge>
      </header>
      <div className="nodeGrid">
        {info.endpoints?.map((ep) => (
          <Card
            className="stack certCard"
            key={`${ep.node_name}/${ep.name}/${ep.uri}`}
          >
            <div className="row spread">
              <small className="eyebrow">{ep.kernel_type}</small>
              <StatusBadge online={ep.online} />
            </div>
            <h2>{ep.name}</h2>
            <p>{ep.node_name}</p>
            <div className="row wrap">
              {ep.source === "external" && <Badge>{t("portalExternal")}</Badge>}
              {ep.source === "relay" && ep.dialer_proxy && (
                <Badge>{t("portalRelay", { name: ep.dialer_proxy })}</Badge>
              )}
              {Array.from(
                new Set(
                  [
                    ...(ep.tags ?? []),
                    ep.protocol,
                    ep.transport,
                    ep.security,
                  ].filter(Boolean),
                ),
              ).map((v) => (
                <Badge key={v}>{v}</Badge>
              ))}
            </div>
            {ep.uri?.trim() && (
              <div className="row">
                <CopyButton value={ep.uri} label={t("copyLink")} />
                <Button onClick={() => show(ep.uri)}>{t("scan")}</Button>
              </div>
            )}
          </Card>
        ))}
        {!info.endpoints?.length && <Card>{t("noEndpoints")}</Card>}
      </div>
      {qr && (
        <Dialog title={t("scan")} onClose={() => show("")}>
          <QRCodeSvg value={qr} />
        </Dialog>
      )}
    </>
  );
}
export default function SubPortalPage() {
  const { t } = useTranslation();
  const segment =
    useLocation().pathname.split("/").filter(Boolean).at(-1) ?? "";
  const q = useQuery({
    queryKey: ["public-sub", segment],
    retry: false,
    refetchInterval: 30000,
    queryFn: async ({ signal }) => {
      let token: string;
      try {
        token = decodeURIComponent(segment);
      } catch {
        return null;
      }
      const r = await fetch(`/api/public/sub/${encodeURIComponent(token)}`, {
        signal,
        credentials: "omit",
        cache: "no-store",
      });
      if (r.status === 401 || r.status === 404) return null;
      if (!r.ok) throw new Error(t("failed"));
      return (await r.json()) as PublicSubInfo;
    },
  });
  return (
    <div className="portal">
      <header className="top">
        <Brand />
        <Controls />
      </header>
      <main className="portalBody stack">
        {q.error ? (
          <ErrorState error={q.error} retry={q.refetch} />
        ) : q.isPending ? (
          <Skeleton />
        ) : q.data ? (
          <Portal key={segment} info={q.data} />
        ) : (
          <EmptyState title={t("missingSub")} desc={t("missingHint")} />
        )}
      </main>
    </div>
  );
}
