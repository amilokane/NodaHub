import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button, Dialog } from "../ui";

type ConfirmDialogProps = {
  title: string;
  message?: ReactNode;
  detail?: ReactNode;
  confirmLabel: string;
  cancelLabel?: string;
  variant?: "danger" | "primary";
  busy?: boolean;
  disabled?: boolean;
  onClose: () => void;
  onConfirm: () => void;
  children?: ReactNode;
};

export function ConfirmDialog({
  title,
  message,
  detail,
  confirmLabel,
  cancelLabel,
  variant = "primary",
  busy,
  disabled,
  onClose,
  onConfirm,
  children,
}: ConfirmDialogProps) {
  const { t } = useTranslation();
  return (
    <Dialog
      title={title}
      onClose={() => {
        if (!busy) onClose();
      }}
    >
      <div className="stack">
        {message && <p>{message}</p>}
        {detail && <div>{detail}</div>}
        {children}
        <footer className="formActions">
          <Button disabled={busy} onClick={onClose}>
            {cancelLabel ?? t("cancel")}
          </Button>
          <Button
            className={variant}
            disabled={busy || disabled}
            aria-busy={busy}
            onClick={onConfirm}
          >
            {confirmLabel}
          </Button>
        </footer>
      </div>
    </Dialog>
  );
}
