import { useState } from "react";
import { useTranslation } from "react-i18next";
import { type SubTemplate, useResource } from "../api";
import { ErrorState, PageHeader } from "../components/common";
import { Badge, Button, Card, Skeleton, Tabs } from "../components/ui";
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
  const rows = q.data?.filter(
    (x) => format === "allFormats" || x.format === format,
  );
  return (
    <>
      <PageHeader title={t("templates")} desc={t("templatesDesc")}>
        <Button className="primary" onClick={() => edit(null)}>
          {t("newTemplate")}
        </Button>
      </PageHeader>
      <div className="toolbar">
        <Tabs
          items={["allFormats", "mihomo", "singbox"] as const}
          value={format}
          set={set}
          label={(s) => t(s)}
        />
      </div>
      {q.error ? (
        <ErrorState error={q.error} retry={q.refetch} />
      ) : !rows ? (
        <Skeleton />
      ) : !rows.length ? (
        <Card>{t("noTemplates")}</Card>
      ) : (
        <div className="nodeGrid">
          {rows.map((x) => (
            <Card key={x.id} className="stack certCard">
              <h2>{x.name}</h2>
              <div>
                <Badge>{t(x.format)}</Badge>
                {x.is_default && (
                  <Badge className="online">{t("defaultTemplate")}</Badge>
                )}
              </div>
              <small>
                {t("updated")}:{" "}
                {new Date(x.updated_at).toLocaleString(i18n.language)}
              </small>
              <pre className="preview">{x.content.slice(0, 360)}</pre>
              <div className="row">
                <Button onClick={() => edit(x)}>{t("editTemplate")}</Button>
                <Button onClick={() => confirm(x)}>{t("delete")}</Button>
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
