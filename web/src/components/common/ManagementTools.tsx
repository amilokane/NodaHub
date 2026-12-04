import { LayoutGrid, Search, Table2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Input } from "../ui";
import "./management.css";

export type ListView = "table" | "cards";

export function ViewSwitch({
  value,
  onChange,
  cardsFirst = false,
}: {
  value: ListView;
  onChange: (view: ListView) => void;
  cardsFirst?: boolean;
}) {
  const { t } = useTranslation();
  const choices: ListView[] = cardsFirst
    ? ["cards", "table"]
    : ["table", "cards"];
  return (
    <fieldset className="segmented" aria-label={t("management.view")}>
      {choices.map((v) => {
        const Icon = v === "table" ? Table2 : LayoutGrid;
        return (
          <button
            key={v}
            type="button"
            aria-pressed={v === value}
            onClick={() => onChange(v)}
          >
            <Icon size={14} aria-hidden="true" />
            {t(`management.${v}`)}
          </button>
        );
      })}
    </fieldset>
  );
}

export function SearchBox({
  label,
  value,
  onChange,
}: {
  label: string;
  value: string;
  onChange: (query: string) => void;
}) {
  return (
    <div className="managementSearch">
      <Search size={15} aria-hidden="true" />
      <Input
        type="search"
        aria-label={label}
        placeholder={label}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
    </div>
  );
}
