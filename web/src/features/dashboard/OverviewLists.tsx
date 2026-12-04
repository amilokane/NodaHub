import { ArrowDown, ArrowUp, ChevronRight, Server, Users } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { type Node, type User, bytes } from "../../api";
import { TrafficBar } from "../../components/common";
import { Card } from "../../components/ui";
import { AccountBadge, status } from "../subscription";
import { formatRate } from "./OverviewStats";

function QuotaLine({ used, limit }: { used: number; limit: number }) {
  const { t } = useTranslation();
  return (
    <div className="overviewQuota">
      <span>{bytes(used)}</span>
      <span>{limit > 0 ? bytes(limit) : t("unlimited")}</span>
      <TrafficBar label={t("quota")} value={limit > 0 ? used : 0} max={limit} />
    </div>
  );
}

function ListPanel({
  title,
  to,
  children,
}: { title: string; to: string; children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Card className="overviewList">
      <header>
        <h2>{title}</h2>
        <Link className="overviewViewAll" to={to}>
          {t("dashboard.viewAll")}
          <ChevronRight size={13} aria-hidden="true" />
        </Link>
      </header>
      {children}
    </Card>
  );
}

export function OverviewLists({
  nodes,
  users,
}: { nodes: Node[]; users: User[] }) {
  const { t } = useTranslation();
  return (
    <div className="overviewLists">
      <ListPanel title={t("dashboard.hostStatus")} to="/hosts">
        {nodes.length ? (
          <ul>
            {nodes.slice(0, 3).map((node) => (
              <li key={node.id}>
                <Link className="overviewHost" to={`/hosts/${node.id}`}>
                  <div className="overviewListRow">
                    <span className="overviewHostName">
                      <span
                        role="img"
                        aria-label={t(node.online ? "online" : "offline")}
                        title={t(node.online ? "online" : "offline")}
                        className={`overviewStatusDot${node.online ? " isOnline" : ""}`}
                      />
                      <strong title={node.name}>{node.name}</strong>
                    </span>
                    <span
                      className="overviewRates"
                      title={t("dashboard.directionRates", {
                        up: formatRate(node.up_rate),
                        down: formatRate(node.down_rate),
                      })}
                    >
                      <ArrowUp size={12} aria-label={t("upload")} />
                      {formatRate(node.up_rate)}
                      <ArrowDown size={12} aria-label={t("download")} />
                      {formatRate(node.down_rate)}
                    </span>
                  </div>
                  <span className="overviewAddress" title={node.host}>
                    {node.host}
                  </span>
                  <QuotaLine
                    used={node.traffic_used}
                    limit={node.traffic_limit}
                  />
                </Link>
              </li>
            ))}
          </ul>
        ) : (
          <p className="overviewListEmpty">
            <Server size={16} />
            {t("dashboard.noHosts")}
          </p>
        )}
      </ListPanel>
      <ListPanel title={t("dashboard.topUsers")} to="/users">
        {users.length ? (
          <ol>
            {users.slice(0, 3).map((user) => (
              <li key={user.id} className="overviewUser">
                <div className="overviewListRow">
                  <strong title={user.username}>{user.username}</strong>
                  <AccountBadge value={status(user)} />
                </div>
                <QuotaLine
                  used={user.traffic_used}
                  limit={user.traffic_limit}
                />
              </li>
            ))}
          </ol>
        ) : (
          <p className="overviewListEmpty">
            <Users size={16} />
            {t("dashboard.noUsers")}
          </p>
        )}
      </ListPanel>
    </div>
  );
}
