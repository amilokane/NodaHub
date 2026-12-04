import { Box, Copy, Layers3, TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { Badge, Button, Card } from "../ui";
export function Brand() {
  const { t } = useTranslation();
  return (
    <strong className="brand">
      <i>
        <Layers3 size={19} />
      </i>
      {t("brand")}
    </strong>
  );
}
export function PageHeader({
  title,
  desc,
  children,
}: { title: string; desc: string; children?: ReactNode }) {
  const { t } = useTranslation();
  return (
    <header className="pageHead">
      <div>
        <small className="eyebrow">{t("console")}</small>
        <h1>{title}</h1>
        <p>{desc}</p>
      </div>
      {children}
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
}: { value: string; label?: string }) {
  const { t } = useTranslation();
  return (
    <Button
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
export function StatusBadge({ online }: { online: boolean }) {
  const { t } = useTranslation();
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
}: { value: number; max: number; label: string }) {
  return (
    <progress
      aria-label={label}
      value={Math.min(Math.max(value, 0), max || 1)}
      max={max || 1}
    />
  );
}
