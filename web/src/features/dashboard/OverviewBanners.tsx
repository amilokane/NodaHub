import {
  AlertTriangle,
  ArrowRight,
  ArrowUpRight,
  CheckCircle2,
  Network,
  Plus,
  Server,
  Users,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import type { Dashboard } from "../../api";
import { Card } from "../../components/ui";
import type { Todo } from "./health";

export function OnboardingBanner({ data }: { data: Dashboard }) {
  const { t } = useTranslation();
  if (data.nodes_total > 0) return null;

  const hasEndpoints =
    data.inbounds_enabled > 0 || (data.external_nodes_enabled ?? 0) > 0;
  const hasUsers = data.users_total > 0;
  const steps = [
    {
      id: "host",
      step: "01",
      done: data.nodes_total > 0,
      icon: Server,
      title: t("dashboard.onboarding.step1Title"),
      desc: t("dashboard.onboarding.step1Desc"),
      cta: t("dashboard.addHost"),
      to: "/hosts?create=1",
      primary: true,
    },
    {
      id: "endpoint",
      step: "02",
      done: hasEndpoints,
      icon: Network,
      title: t("dashboard.onboarding.step2Title"),
      desc: t("dashboard.onboarding.step2Desc"),
      cta: t("dashboard.onboarding.step2Cta"),
      to: "/inbounds?tab=managed",
      primary: false,
    },
    {
      id: "user",
      step: "03",
      done: hasUsers,
      icon: Users,
      title: t("dashboard.onboarding.step3Title"),
      desc: t("dashboard.onboarding.step3Desc"),
      cta: t("dashboard.onboarding.step3Cta"),
      to: "/users?create=1",
      primary: false,
    },
  ];
  const completed = steps.filter((s) => s.done).length;

  return (
    <Card
      className="onboardingBanner"
      aria-label={t("dashboard.onboarding.title")}
    >
      <header className="onboardingHead">
        <div>
          <h2>{t("dashboard.onboarding.title")}</h2>
          <p>{t("dashboard.onboarding.subtitle")}</p>
        </div>
        <span className="onboardingProgress">
          {t("dashboard.onboarding.progress", { done: completed, total: 3 })}
        </span>
      </header>
      <div className="onboardingGrid">
        {steps.map((item) => {
          const Icon = item.icon;
          return (
            <div
              key={item.id}
              className="onboardingStep"
              data-done={item.done || undefined}
            >
              <div className="onboardingStepTop">
                <span className="onboardingStepIndex">
                  {item.done ? (
                    <CheckCircle2 size={13} aria-hidden="true" />
                  ) : (
                    `STEP ${item.step}`
                  )}
                </span>
                <Icon
                  size={15}
                  className="onboardingStepIcon"
                  aria-hidden="true"
                />
              </div>
              <h3>{item.title}</h3>
              <p>{item.desc}</p>
              <Link
                to={item.to}
                className={
                  item.primary
                    ? "btn primary sm onboardingBtn"
                    : "onboardingLink"
                }
              >
                {item.primary && <Plus size={13} aria-hidden="true" />}
                {item.cta}
                {!item.primary && <ArrowRight size={13} aria-hidden="true" />}
              </Link>
            </div>
          );
        })}
      </div>
    </Card>
  );
}

export function IncidentBanner({
  todos,
  onViewAll,
}: {
  todos: Todo[];
  onViewAll: () => void;
}) {
  const { t } = useTranslation();
  const criticalCount = todos.filter((item) => item.critical).length;
  if (criticalCount === 0) return null;
  const warnCount = todos.length - criticalCount;
  const topItems = todos.slice(0, 3);

  return (
    <section
      className="card incidentBanner"
      aria-label={t("dashboard.incidentTitle")}
    >
      <div className="incidentHead">
        <div className="incidentSummary">
          <AlertTriangle
            size={15}
            className="incidentIcon"
            aria-hidden="true"
          />
          <strong>{t("dashboard.incidentTitle")}</strong>
          <span className="incidentPill" data-tone="critical">
            {t("dashboard.criticalCount", { count: criticalCount })}
          </span>
          {warnCount > 0 && (
            <span className="incidentPill" data-tone="warning">
              {t("dashboard.warningCount", { count: warnCount })}
            </span>
          )}
        </div>
        {todos.length > 3 && (
          <button type="button" className="incidentMore" onClick={onViewAll}>
            {t("dashboard.viewAllIssues", { count: todos.length })}
            <ArrowRight size={13} aria-hidden="true" />
          </button>
        )}
      </div>
      <div className="incidentGrid">
        {topItems.map((item) => (
          <Link
            key={item.id}
            to={item.to}
            className="incidentItem"
            data-critical={item.critical}
          >
            <span className="incidentDot" aria-hidden="true" />
            <div className="incidentBody">
              <strong>{item.name}</strong>
              <small>{item.reasons.join(t("management.separator"))}</small>
            </div>
            <span className="incidentAction">
              {t("dashboard.inspect")}
              <ArrowUpRight size={13} aria-hidden="true" />
            </span>
          </Link>
        ))}
      </div>
    </section>
  );
}
