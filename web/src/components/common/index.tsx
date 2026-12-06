import { Box, Copy, TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Badge, Button, Card } from "../ui";
export function Brand() {
  const { t } = useTranslation();
  return (
    <strong className="brand">
      <svg
        className="brandMark"
        viewBox="0 0 28 28"
        fill="currentColor"
        aria-hidden="true"
        focusable="false"
      >
        <path
          d="M8 20V8l12 12V8"
          stroke="currentColor"
          strokeWidth="1.8"
          strokeLinejoin="round"
          fill="none"
        />
        <circle cx="8" cy="20" r="1.8" />
        <circle cx="8" cy="8" r="2" />
        <circle cx="20" cy="8" r="1.8" />
        <circle className="brandHub" cx="20" cy="20" r="2.4" />
      </svg>
      <span className="brandWordmark">{t("brand")}</span>
    </strong>
  );
}
export function PageHeader({
  title,
  desc,
  children,
}: { title: string; desc: string; children?: ReactNode }) {
  return (
    <header className="pageHead">
      <div>
        <h1>{title}</h1>
        <p>{desc}</p>
      </div>
      {children && <div className="row wrap">{children}</div>}
    </header>
  );
}
export function EmptyState({ title, desc }: { title: string; desc: string }) {
  return (
    <Card className="empty">
      <Box />
      <h2>{title}</h2>
      <p>{desc}</p>
    </Card>
  );
}
export function ErrorState({
  error,
  retry,
}: { error: Error; retry: () => void }) {
  const { t } = useTranslation();
  return (
    <Card className="empty">
      <TriangleAlert />
      <h2>{t("failed")}</h2>
      <p role="alert">{error.message}</p>
      <Button onClick={retry}>{t("retry")}</Button>
    </Card>
  );
}
export function CopyButton({
  value,
  label,
  className,
  "aria-label": ariaLabel,
}: {
  value: string;
  label?: string;
  className?: string;
  "aria-label"?: string;
}) {
  const { t } = useTranslation();
  return (
    <Button
      className={className}
      aria-label={ariaLabel}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          toast.success(t("copied"));
        } catch {
          toast.error(t("failed"));
        }
      }}
    >
      <Copy size={14} />
      {label ?? t("copy")}
    </Button>
  );
}
export function StatusBadge({ online }: { online: boolean | null }) {
  const { t } = useTranslation();
  if (online === null) return <Badge>{t("portalUI.unmonitored")}</Badge>;
  return (
    <Badge className={online ? "online" : ""}>
      <b />
      {t(online ? "online" : "offline")}
    </Badge>
  );
}
export function TrafficBar({
  value,
  max,
  label,
  level = "auto",
  size = "md",
}: {
  value: number;
  max: number;
  label: string;
  level?: "auto" | "normal" | "warning" | "critical";
  size?: "sm" | "md";
}) {
  const limit = Number.isFinite(max) && max > 0 ? max : 0;
  const used = Math.min(limit, Math.max(0, value || 0));
  const ratio = limit ? used / limit : 0;
  const autoLevel =
    ratio >= 0.9 ? "critical" : ratio >= 0.7 ? "warning" : "normal";
  return (
    <div
      className="trafficBar"
      data-level={level === "auto" ? autoLevel : level}
      data-size={size}
      role="progressbar"
      tabIndex={-1}
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={limit || 1}
      aria-valuenow={used}
    >
      <span className="trafficBarFill" style={{ width: `${ratio * 100}%` }} />
    </div>
  );
}
