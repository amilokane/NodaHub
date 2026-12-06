import {
  Braces,
  CirclePause,
  QrCode,
  RotateCcw,
  SearchX,
  ShieldCheck,
} from "lucide-react";
import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import type {
  PublicEndpoint,
  PublicSubInfo,
  StructuredSubFormat,
} from "../../api";
import { CopyButton, StatusBadge } from "../../components/common";
import { SearchBox } from "../../components/common/ManagementTools";
import { QRCodeSvg } from "../../components/common/QRCodeSvg";
import { Badge, Button, Card, Dialog } from "../../components/ui";
import { stackLabel } from "../kernels/stackLabels";
import "./directory.css";

const snippetClients = [
  ["mihomo", "importClash"],
  ["egern", "dashboard.clients.egern"],
  ["surge", "dashboard.clients.surge"],
  ["loon", "dashboard.clients.loon"],
  ["singbox", "dashboard.clients.singbox"],
] as const;

function SnippetDialog({
  endpoint,
  relay,
  onClose,
}: {
  endpoint: PublicEndpoint;
  relay: string;
  onClose: () => void;
}) {
  const { t, i18n } = useTranslation();
  const [format, setFormat] = useState<StructuredSubFormat>("mihomo");
  const clients = snippetClients.filter(([id]) =>
    endpoint.snippets?.[id]?.trim(),
  );
  const selected = clients.find(([id]) => id === format) ?? clients[0];
  if (!selected) return null;
  const rawSnippet = endpoint.snippets?.[selected[0]];
  if (!rawSnippet) return null;
  const snippet = relay
    ? rawSnippet
    : rawSnippet.replaceAll(
        "<你的前置中转名称>",
        t(
          "portalUI.relayPlaceholderToken",
          i18n.resolvedLanguage === "en-US"
            ? "<your-relay-proxy-name>"
            : "<你的前置中转名称>",
        ),
      );

  return (
    <Dialog
      title={t("portalUI.chainTitle", { name: endpoint.name })}
      onClose={onClose}
    >
      <div className="portalSnippet">
        <fieldset
          className="hostPills portalSnippetClients"
          aria-label={t("format")}
        >
          {clients.map(([id, label]) => (
            <button
              type="button"
              key={id}
              aria-pressed={id === selected[0]}
              onClick={() => setFormat(id)}
            >
              {t(label)}
            </button>
          ))}
        </fieldset>
        {!relay && <p>{t("portalUI.placeholderHint")}</p>}
        <pre dir="ltr">
          <code>{snippet}</code>
        </pre>
        <CopyButton value={snippet} label={t("portalUI.copySnippet")} />
      </div>
    </Dialog>
  );
}

function EndpointCard({
  endpoint,
  relay,
  showAccess,
}: {
  endpoint: PublicEndpoint;
  relay: string;
  showAccess: boolean;
}) {
  const { t } = useTranslation();
  const [dialog, setDialog] = useState<"qr" | "snippet" | null>(null);
  const { name, protocol, tags, uri } = endpoint;
  const transport = endpoint.transport?.trim().toLowerCase();
  const security = endpoint.security?.trim().toLowerCase();
  const hasSnippets = snippetClients.some(([id]) =>
    endpoint.snippets?.[id]?.trim(),
  );

  return (
    <Card className="portalEndpoint">
      <div className="portalEndpointHead">
        <h3>{name}</h3>
        <StatusBadge online={endpoint.online} />
      </div>
      <div className="portalEndpointTags">
        {endpoint.relay_required ? (
          <>
            <Badge className="portalByoBadge">{t("portalUI.byoBadge")}</Badge>
            {endpoint.block_cn_inbound && (
              <Badge className="portalRestrictedBadge">
                <ShieldCheck size={12} aria-hidden="true" />
                {t("portalUI.blockCnBadge")}
              </Badge>
            )}
          </>
        ) : endpoint.source === "relay" ? (
          <Badge className="portalRelayBadge">{t("portalUI.relayBadge")}</Badge>
        ) : (
          showAccess && <Badge>{t("portalUI.directBadge")}</Badge>
        )}
        {protocol && <Badge>{stackLabel(protocol.toLowerCase(), t)}</Badge>}
        {transport && transport !== "tcp" && (
          <Badge>{stackLabel(transport, t)}</Badge>
        )}
        {security && security !== "none" && (
          <Badge>{stackLabel(security, t)}</Badge>
        )}
        {Array.from(new Set(tags?.filter(Boolean)), (tag) => (
          <Badge key={tag}>{tag}</Badge>
        ))}
      </div>
      {endpoint.relay_required && !relay && (
        <p className="portalEndpointHint">
          {t(
            endpoint.block_cn_inbound
              ? "portalUI.byoHint"
              : "portalUI.relayHint",
          )}
        </p>
      )}
      <div className="portalEndpointActions compactActions">
        {uri?.trim() ? (
          <>
            <CopyButton value={uri} label={t("copyLink")} />
            <Button
              onClick={() => setDialog("qr")}
              aria-label={t("externalNodes.showQr", { name })}
            >
              <QrCode size={14} aria-hidden="true" />
              {t("portalUI.qr")}
            </Button>
          </>
        ) : (
          <small>{t("portalUI.subscriptionOnly")}</small>
        )}
        {hasSnippets && (
          <Button onClick={() => setDialog("snippet")}>
            <Braces size={14} aria-hidden="true" />
            {t("portalUI.chain")}
          </Button>
        )}
      </div>
      {dialog === "qr" && uri && (
        <Dialog title={name} onClose={() => setDialog(null)}>
          <div className="portalEndpointQr">
            <QRCodeSvg value={uri} />
            <CopyButton value={uri} label={t("copyLink")} />
          </div>
        </Dialog>
      )}
      {dialog === "snippet" && hasSnippets && (
        <SnippetDialog
          endpoint={endpoint}
          relay={relay}
          onClose={() => setDialog(null)}
        />
      )}
    </Card>
  );
}

const filters = [
  ["all", "hostsUI.all"],
  ["online", "portalUI.onlineOnly"],
  ["direct", "portalUI.directFilter"],
  ["byo", "portalUI.byoFilter"],
] as const;

export function EndpointDirectory({
  endpoints,
  onlineCount,
  monitoredCount,
  relay,
  accountStatus,
}: {
  endpoints: PublicEndpoint[];
  onlineCount: number;
  monitoredCount: number;
  relay: string;
  accountStatus?: PublicSubInfo["status"];
}) {
  const { t } = useTranslation();
  const titleId = useId();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState<(typeof filters)[number][0]>("all");
  if (!endpoints.length && accountStatus && accountStatus !== "active") {
    return (
      <section className="portalDirectory" aria-labelledby={titleId}>
        <header className="portalDirectoryTitle">
          <h2 id={titleId}>{t("endpoints")}</h2>
        </header>
        <Card className="empty">
          <CirclePause aria-hidden="true" />
          <h3>
            {t(
              "portalUI.inactiveEndpointsTitle",
              "Nodes are unavailable for this subscription",
            )}
          </h3>
          <p>
            {t(
              `portalUI.inactiveReasons.${accountStatus}`,
              t("inactiveNotice", { status: t(accountStatus) }),
            )}
          </p>
        </Card>
      </section>
    );
  }
  const hasByo = endpoints.some((endpoint) => endpoint.relay_required);
  const showAccess =
    hasByo || endpoints.some((endpoint) => endpoint.source === "relay");
  const choices = hasByo ? filters : filters.slice(0, 2);
  const activeFilter = choices.some(([id]) => id === filter) ? filter : "all";
  const needle = query.trim().toLocaleLowerCase();
  const matches = endpoints.filter((endpoint) => {
    if (activeFilter === "online" && !endpoint.online) return false;
    if (activeFilter === "direct" && endpoint.relay_required) return false;
    if (activeFilter === "byo" && !endpoint.relay_required) return false;
    return (
      !needle ||
      [
        endpoint.name,
        ...[endpoint.protocol, endpoint.transport, endpoint.security].flatMap(
          (value) =>
            value ? [value, stackLabel(value.trim().toLowerCase(), t)] : [],
        ),
        ...(endpoint.tags ?? []),
      ].some((value) => value.toLocaleLowerCase().includes(needle))
    );
  });
  const uris = matches
    .map((endpoint) => endpoint.uri?.trim())
    .filter(Boolean)
    .join("\n");

  return (
    <section className="portalDirectory" aria-labelledby={titleId}>
      <header className="portalDirectoryToolbar">
        <div className="portalDirectoryTitle">
          <h2 id={titleId}>{t("endpoints")}</h2>
          <Badge>
            {monitoredCount
              ? t("portalUI.onlineTotal", {
                  online: onlineCount,
                  total: monitoredCount,
                })
              : t("portalUI.noMonitored")}
          </Badge>
        </div>
        <div className="portalDirectoryActions">
          <SearchBox
            value={query}
            onChange={setQuery}
            label={t("portalUI.search")}
          />
          {uris && (
            <CopyButton
              value={uris}
              label={t("portalUI.copyAllUris", "Copy all node URIs")}
            />
          )}
        </div>
      </header>
      <fieldset
        className="hostPills portalDirectoryFilters"
        aria-label={t("portalUI.filters")}
      >
        {choices.map(([id, label]) => (
          <button
            type="button"
            key={id}
            aria-pressed={activeFilter === id}
            onClick={() => setFilter(id)}
          >
            {t(label)}
          </button>
        ))}
      </fieldset>
      {matches.length ? (
        <div className="portalEndpointGrid">
          {matches.map((endpoint) => (
            <EndpointCard
              key={JSON.stringify([
                endpoint.name,
                endpoint.protocol,
                endpoint.uri,
                endpoint.source,
              ])}
              endpoint={endpoint}
              relay={relay}
              showAccess={showAccess}
            />
          ))}
        </div>
      ) : (
        <Card className="empty">
          <SearchX aria-hidden="true" />
          <h3>{t(endpoints.length ? "portalUI.noMatches" : "noEndpoints")}</h3>
          <p>
            {t(
              endpoints.length
                ? "portalUI.noMatchesHint"
                : "portalUI.noNodesHint",
            )}
          </p>
          <Button
            className="sm"
            disabled={!query && activeFilter === "all"}
            onClick={() => {
              setQuery("");
              setFilter("all");
            }}
          >
            <RotateCcw size={14} aria-hidden="true" />
            {t("usersUI.clear")}
          </Button>
        </Card>
      )}
    </section>
  );
}
