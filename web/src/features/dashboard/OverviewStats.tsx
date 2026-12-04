import { Activity, ArrowDownUp, Server, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { type Dashboard, bytes } from "../../api";
import { Card } from "../../components/ui";

export function formatRate(bytesPerSecond: number) {
  return `${bytes(bytesPerSecond)}/s`;
}

export function OverviewStats({ data }: { data: Dashboard }) {
  const { t, i18n } = useTranslation();
  const number = new Intl.NumberFormat(i18n.language);
  const certs = data.certs_expiring
    ? t("dashboard.expiringCerts", { count: data.certs_expiring })
    : t("dashboard.healthyCerts", { count: data.certs_total });
  const metrics = [
    {
      title: t("onlineHosts"),
      icon: Server,
      value: `${number.format(data.nodes_online)} / ${number.format(data.nodes_total)}`,
      detail: data.nodes_expiring
        ? t("dashboard.expiringHosts", { count: data.nodes_expiring })
        : t("dashboard.connections", { count: data.active_connections }),
    },
    {
      title: t("dashboard.rate"),
      icon: ArrowDownUp,
      value: formatRate(data.total_up_rate + data.total_down_rate),
      detail: t("dashboard.directionRates", {
        up: formatRate(data.total_up_rate),
        down: formatRate(data.total_down_rate),
      }),
    },
    {
      title: t("dashboard.activeUsers"),
      icon: Users,
      value: `${number.format(data.users_active)} / ${number.format(data.users_total)}`,
      detail: data.users_expiring
        ? t("dashboard.expiringUsers", { count: data.users_expiring })
        : t("dashboard.noExpiringUsers"),
    },
    {
      title: t("dashboard.clusterTraffic"),
      icon: Activity,
      value: bytes(data.total_upload + data.total_download),
      detail: `${t("dashboard.runningInbounds", { count: data.inbounds_enabled })} · ${certs}`,
    },
  ];

  return (
    <div className="overviewStats">
      {metrics.map(({ title, icon: Icon, value, detail }) => (
        <Card className="overviewStat" key={title}>
          <h2>
            {title}
            <Icon aria-hidden="true" size={16} />
          </h2>
          <strong>{value}</strong>
          <p>{detail}</p>
        </Card>
      ))}
    </div>
  );
}
