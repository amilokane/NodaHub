import { Plus } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { type SubTemplate, useResource } from "../api";
import { EmptyState, ErrorState, PageHeader } from "../components/common";
import { SearchBox } from "../components/common/ManagementTools";
import { Badge, Button, Card, Skeleton } from "../components/ui";
import { Confirm, useWrite } from "../features/subscription";
import TemplateForm from "../features/templates/TemplateForm";
export default function TemplatesPage() {
  const { t, i18n } = useTranslation();
  const q = useResource<SubTemplate[]>("templates");
  const [format, set] = useState<"allFormats" | SubTemplate["format"]>(
    "allFormats",
  );
  const [editor, edit] = useState<SubTemplate | null | undefined>();
  const [pending, confirm] = useState<SubTemplate>();
  const write = useWrite("templates", () => confirm(undefined));
  const [search, setSearch] = useState("");
  const term = search.trim().toLowerCase();
  const rows = q.data?.filter(
    (x) =>
      (format === "allFormats" || x.format === format) &&
      [x.name, x.content].some((value) => value.toLowerCase().includes(term)),
  );
  return (
    <>
      <PageHeader title={t("templates")} desc={t("templatesDesc")}>
        <Button className="primary" onClick={() => edit(null)}>
          <Plus size={15} aria-hidden="true" />
          {t("newTemplate")}
        </Button>
      </PageHeader>
      <div className="managementToolbar">
        <SearchBox
          label={t("templateSearch")}
          value={search}
          onChange={setSearch}
        />
        <fieldset className="segmented" aria-label={t("format")}>
          {(["allFormats", "mihomo", "singbox"] as const).map((value) => (
            <button
              type="button"
              key={value}
              aria-pressed={value === format}
              onClick={() => set(value)}
            >
              {t(value)}
            </button>
          ))}
        </fieldset>
      </div>
      {q.error ? (
        <ErrorState error={q.error} retry={q.refetch} />
      ) : !rows ? (
        <Skeleton />
      ) : !rows.length ? (
        <EmptyState
          title={t(q.data?.length ? "noMatchingTemplates" : "noTemplates")}
          desc={t(q.data?.length ? "filterHint" : "templatesDesc")}
        >
          {q.data?.length ? (
            <Button
              onClick={() => {
                setSearch("");
                set("allFormats");
              }}
            >
              {t("usersUI.clear")}
            </Button>
          ) : (
            <Button className="primary" onClick={() => edit(null)}>
              {t("newTemplate")}
            </Button>
          )}
        </EmptyState>
      ) : (
        <div className="nodeGrid">
          {rows.map((x) => (
            <Card key={x.id} className="stack certCard">
              <h2>{x.name}</h2>
              <div>
                <Badge>{t(x.format)}</Badge>
                {x.is_default && (
                  <Badge className="success">{t("defaultTemplate")}</Badge>
                )}
              </div>
              <small>
                {t("updated")}:{" "}
                {new Date(x.updated_at).toLocaleString(i18n.language)}
              </small>
              <pre className="preview">{x.content.slice(0, 360)}</pre>
              <div className="row">
                <Button onClick={() => edit(x)}>{t("editTemplate")}</Button>
                <Button className="danger" onClick={() => confirm(x)}>
                  {t("delete")}
                </Button>
              </div>
            </Card>
          ))}
        </div>
      )}
      {editor !== undefined && (
        <TemplateForm
          item={editor ?? undefined}
          onClose={() => edit(undefined)}
        />
      )}
      {pending && (
        <Confirm
          action="delete"
          name={pending.name}
          busy={write.isPending}
          onClose={() => confirm(undefined)}
          onConfirm={() =>
            write.mutate({ method: "DELETE", suffix: `/${pending.id}` })
          }
        />
      )}
    </>
  );
}
