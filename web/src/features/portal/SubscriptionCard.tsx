import {
  Box,
  ChevronDown,
  Download,
  ExternalLink,
  Feather,
  Layers,
  Link2,
  Monitor,
  QrCode,
  Rocket,
  Shield,
  Squirrel,
  Zap,
} from "lucide-react";
import { type ReactNode, useState } from "react";
import { useTranslation } from "react-i18next";
import type { PublicSubInfo } from "../../api";
import { CopyButton } from "../../components/common";
import { QRCodeSvg } from "../../components/common/QRCodeSvg";
import { Button, Card } from "../../components/ui";
import {
  clientImportLinks,
  downloadConfigUrl,
  webUrl,
} from "../subscriptionLinks";
import "./subscription-card.css";

const clients = [
  { key: "clash", label: "importClash", icon: Monitor },
  { key: "rocket", label: "dashboard.clients.shadowrocket", icon: Rocket },
  { key: "surge", label: "dashboard.clients.surge", icon: Zap },
  { key: "loon", label: "dashboard.clients.loon", icon: Feather },
  { key: "singbox", label: "singbox", icon: Box },
  { key: "egern", label: "dashboard.clients.egern", icon: Squirrel },
  {
    key: "stash",
    label: "dashboard.clients.stash",
    name: "Stash",
    icon: Layers,
  },
  {
    key: "hiddify",
    label: "dashboard.clients.hiddify",
    name: "Hiddify",
    icon: Shield,
  },
] as const;

const formats = [
  { key: "mihomo", label: "subscriptionShare.mihomo" },
  { key: "egern", label: "dashboard.clients.egern" },
  { key: "surge", label: "dashboard.clients.surge" },
  { key: "loon", label: "dashboard.clients.loon" },
  { key: "singbox", label: "singbox" },
  { key: "base64", label: "base64" },
  { key: "uri", label: "uri" },
] as const;

export function SubscriptionCard({
  info,
  children,
}: { info: PublicSubInfo; children?: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Card className="portalSubscription">
      <SubscriptionLinks
        urls={{ ...info.urls, auto: info.urls.auto || info.sub_url }}
        profileName={info.username}
        disabled={info.status !== "active"}
        disabledMessage={
          info.status !== "active"
            ? t(
                `portalUI.inactiveReasons.${info.status}`,
                t("inactiveNotice", { status: t(info.status) }),
              )
            : undefined
        }
      >
        {children}
      </SubscriptionLinks>
    </Card>
  );
}

function SubscriptionAction({
  href,
  disabled,
  download,
  className,
  label,
  children,
}: {
  href: string;
  disabled: boolean;
  download?: boolean;
  className?: string;
  label?: string;
  children: ReactNode;
}) {
  if (disabled) {
    return (
      <Button disabled className={className} aria-label={label}>
        {children}
      </Button>
    );
  }
  return (
    <a
      className={`btn ${className ?? ""}`}
      aria-label={label}
      href={download ? downloadConfigUrl(href) : href}
      download={download}
    >
      {children}
    </a>
  );
}

export function SubscriptionLinks({
  urls,
  profileName,
  disabled = false,
  disabledMessage,
  isShareDialog = false,
  children,
}: {
  urls: PublicSubInfo["urls"];
  profileName?: string;
  disabled?: boolean;
  disabledMessage?: string;
  isShareDialog?: boolean;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const [qrMode, setQrMode] = useState<"sub" | "rocket">("sub");
  const auto = webUrl(urls.auto);
  const links = clientImportLinks(urls, profileName);
  const rocketQR = qrMode === "rocket" && Boolean(links.rocket);
  const pausedLabel = t("portalUI.servicePaused", "Service paused");
  const availableClients = clients.filter((client) => links[client.key]);
  const availableFormats = formats
    .map((format) => ({ ...format, url: webUrl(urls[format.key]) }))
    .filter((format) => format.url);

  return (
    <>
      <div className="portalSubscriptionDetail">
        <div className="portalLinkFields">
          <div>
            <h2>{t("portalUI.subscriptionLink")}</h2>
            {disabled ? (
              <p className="portalSubscriptionNotice">
                {disabledMessage || pausedLabel}
              </p>
            ) : (
              <p className="portalLinkHint">{t("subscriptionShare.hint")}</p>
            )}
          </div>
          {auto ? (
            <>
              <div className="portalLinkField" data-url={auto}>
                <Link2 size={15} aria-hidden="true" />
                <textarea
                  readOnly
                  rows={1}
                  spellCheck={false}
                  aria-label={t("portalUI.subscriptionLink")}
                  value={auto}
                  dir="ltr"
                  onFocus={(event) => event.currentTarget.select()}
                />
              </div>
              <div className="portalLinkActions">
                <CopyButton
                  className="primary"
                  value={auto}
                  label={t("copySub")}
                />
                {isShareDialog ? (
                  <a
                    className="btn"
                    href={auto}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    <ExternalLink size={15} aria-hidden="true" />
                    {t("openPortal")}
                  </a>
                ) : (
                  <SubscriptionAction href={auto} disabled={disabled} download>
                    <Download size={15} aria-hidden="true" />
                    {t("downloadConfig")}
                  </SubscriptionAction>
                )}
              </div>
            </>
          ) : (
            <p>{t("linkUnavailable")}</p>
          )}
        </div>
        {auto && (
          <figure className="portalSubscriptionQR">
            {links.rocket && (
              <fieldset
                className="portalQRMode"
                aria-label={t("portalUI.qr")}
                disabled={disabled}
              >
                <Button
                  aria-pressed={!rocketQR}
                  onClick={() => setQrMode("sub")}
                >
                  {t("portalUI.qrUniversal", "Universal")}
                </Button>
                <Button
                  aria-pressed={rocketQR}
                  onClick={() => setQrMode("rocket")}
                >
                  {t("dashboard.clients.shadowrocket")}
                </Button>
              </fieldset>
            )}
            {disabled ? (
              <div className="portalQRPaused" aria-hidden="true">
                <QrCode size={44} strokeWidth={1.4} />
              </div>
            ) : (
              <QRCodeSvg value={rocketQR ? links.rocket : auto} />
            )}
            <figcaption>
              {disabled
                ? pausedLabel
                : rocketQR
                  ? t(
                      "portalUI.qrRocketHint",
                      "Scan with the system camera or Shadowrocket to import the subscription.",
                    )
                  : t(
                      "portalUI.qrClientHint",
                      "Scan with your proxy client to import the subscription.",
                    )}
            </figcaption>
          </figure>
        )}
      </div>
      {availableClients.length > 0 && (
        <section className="portalClientSection">
          <h3>{t("subscribe")}</h3>
          <div className="portalClientLinks">
            {availableClients.map((client) => (
              <SubscriptionAction
                key={client.key}
                href={links[client.key]}
                disabled={disabled}
              >
                <client.icon size={16} aria-hidden="true" />
                <span>
                  {"name" in client
                    ? t(client.label, client.name)
                    : t(client.label)}
                </span>
              </SubscriptionAction>
            ))}
          </div>
        </section>
      )}
      {children}
      {availableFormats.length > 0 && (
        <details className="portalManualFormats">
          <summary>
            {t(
              isShareDialog
                ? "subscriptionShare.moreFormats"
                : "subscriptionShare.manualDownloads",
            )}
            <ChevronDown size={16} aria-hidden="true" />
          </summary>
          <ul>
            {availableFormats.map(({ key, label, url }) => {
              const format = t(label);
              return (
                <li key={key}>
                  <span>{format}</span>
                  <div className="portalFormatActions">
                    <CopyButton
                      value={url}
                      className="sm"
                      label={t("copyLink")}
                      aria-label={t("subscriptionShare.copyFormat", { format })}
                    />
                    {!isShareDialog && (
                      <SubscriptionAction
                        className="sm"
                        href={url}
                        disabled={disabled}
                        download
                        label={t("subscriptionShare.downloadFormat", {
                          format,
                        })}
                      >
                        <Download size={14} aria-hidden="true" />
                        {t("download")}
                      </SubscriptionAction>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        </details>
      )}
    </>
  );
}
