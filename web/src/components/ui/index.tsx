import { X } from "lucide-react";
import { type ComponentProps, type ReactNode, useEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
export function Button({
  className = "",
  type = "button",
  ...props
}: ComponentProps<"button">) {
  return <button type={type} className={`btn ${className}`} {...props} />;
}
export function Card(p: ComponentProps<"section">) {
  return <section {...p} className={`card ${p.className ?? ""}`} />;
}
export function Badge(p: ComponentProps<"span">) {
  return <span {...p} className={`badge ${p.className ?? ""}`} />;
}
export function Input(p: ComponentProps<"input">) {
  return <input {...p} />;
}
export function Label(p: ComponentProps<"label">) {
  return (
    <label {...p} htmlFor={p.htmlFor}>
      {p.children}
    </label>
  );
}
export function Select(p: ComponentProps<"select">) {
  return <select {...p} />;
}
export function Switch(p: ComponentProps<"input">) {
  return <input {...p} type="checkbox" className="switch" />;
}
export function Separator() {
  return <hr />;
}
export function Skeleton() {
  const { t } = useTranslation();
  return <output className="skeleton">{t("loading")}</output>;
}
export function Dialog({
  title,
  onClose,
  children,
}: { title: string; onClose: () => void; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null);
  const { t } = useTranslation();
  useEffect(() => {
    const el = ref.current;
    el?.showModal();
    return () => el?.close();
  }, []);
  return (
    <dialog ref={ref} aria-label={title} onCancel={onClose}>
      <div className="row spread">
        <h2>{title}</h2>
        <Button aria-label={t("close")} onClick={onClose}>
          <X size={16} />
        </Button>
      </div>
      {children}
    </dialog>
  );
}
export function DropdownMenu({
  label,
  title,
  children,
}: { label: ReactNode; title?: string; children: ReactNode }) {
  const ref = useRef<HTMLDetailsElement>(null);
  useEffect(() => {
    const close = (e: PointerEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node))
        ref.current.open = false;
    };
    document.addEventListener("pointerdown", close);
    return () => document.removeEventListener("pointerdown", close);
  }, []);
  return (
    <details
      ref={ref}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget))
          e.currentTarget.open = false;
      }}
      onKeyDown={(e) => {
        if (e.key === "Escape" && ref.current?.open) {
          e.preventDefault();
          e.stopPropagation();
          ref.current.open = false;
          ref.current.querySelector("summary")?.focus();
        }
      }}
    >
      <summary aria-label={title} title={title}>
        {label}
      </summary>
      <div className="popover">{children}</div>
    </details>
  );
}
export function Tabs<T extends string>({
  items,
  value,
  set,
  label,
}: {
  items: readonly T[];
  value: T;
  set: (v: T) => void;
  label: (v: T) => string;
}) {
  return (
    <div className="row tabs">
      {items.map((i) => (
        <Button
          className={i === value ? "selected" : ""}
          key={i}
          aria-pressed={i === value}
          onClick={() => set(i)}
        >
          {label(i)}
        </Button>
      ))}
    </div>
  );
}
