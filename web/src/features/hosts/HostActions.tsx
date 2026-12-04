import {
  Ellipsis,
  ExternalLink,
  MapPin,
  Pencil,
  RotateCcw,
  Terminal,
  Trash2,
} from "lucide-react";
import { useId, useRef } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import type { Node } from "../../api";
export type HostAction = "edit" | "reset" | "remove" | "deploy" | "targets";

export function HostActions({
  node,
  onAction,
}: { node: Node; onAction: (action: HostAction, id: number) => void }) {
  const { t } = useTranslation();
  const menuId = useId();
  const trigger = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const title = t("hostsUI.more", { name: node.name });
  const commandIcons = {
    deploy: Terminal,
    targets: MapPin,
    edit: Pencil,
    reset: RotateCcw,
    remove: Trash2,
  };
  return (
    <div className="compactActions hostActions">
      <button
        type="button"
        className="btn hostMore"
        ref={trigger}
        popoverTarget={menuId}
        aria-label={title}
        title={title}
      >
        <Ellipsis size={17} aria-hidden="true" />
      </button>
      <div
        id={menuId}
        ref={menu}
        popover="auto"
        className="hostActionMenu"
        onToggle={(e) => {
          const el = e.currentTarget;
          const rect = trigger.current?.getBoundingClientRect();
          if (!rect || !el.matches(":popover-open")) return;
          const { width, height } = el.getBoundingClientRect();
          el.style.left = `${Math.max(4, rect.right - width)}px`;
          el.style.top = `${rect.bottom + height + 8 <= window.innerHeight ? rect.bottom + 4 : Math.max(4, rect.top - height - 4)}px`;
        }}
        onBlur={(e) => {
          if (
            e.relatedTarget &&
            e.relatedTarget !== trigger.current &&
            !e.currentTarget.contains(e.relatedTarget)
          )
            menu.current?.hidePopover();
        }}
      >
        <Link
          to={`/hosts/${node.id}`}
          onClick={() => menu.current?.hidePopover()}
        >
          <ExternalLink size={14} aria-hidden="true" />
          {t("hostViews.details")}
        </Link>
        {(["deploy", "targets", "edit", "reset", "remove"] as const).map(
          (action) => {
            const Icon = commandIcons[action];
            return (
              <button
                type="button"
                key={action}
                className={action === "remove" ? "danger" : ""}
                onClick={() => {
                  menu.current?.hidePopover();
                  onAction(action, node.id);
                }}
              >
                <Icon size={14} aria-hidden="true" />
                {t(action === "targets" ? "latencyUI.configure" : action)}
              </button>
            );
          },
        )}
      </div>
    </div>
  );
}
