import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { SubTemplate } from "../../api";
import { Button, Dialog, Switch } from "../../components/ui";
import { useWrite } from "../subscription";
export default function TemplateForm({
  item,
  onClose,
}: { item?: SubTemplate; onClose: () => void }) {
  const { t } = useTranslation();
  const write = useWrite("templates", onClose);
  const [invalid, setInvalid] = useState(false);
  return (
    <Dialog title={t(item ? "editTemplate" : "newTemplate")} onClose={onClose}>
      <form
        onChange={() => setInvalid(false)}
        onSubmit={(e) => {
          e.preventDefault();
          const f = new FormData(e.currentTarget);
          const content = String(f.get("content"));
          const format = f.get("format");
          if (format === "singbox") {
            try {
              JSON.parse(content);
            } catch {
              setInvalid(true);
              return;
            }
          }
          write.mutate({
            method: item ? "PUT" : "POST",
            suffix: item ? `/${item.id}` : "",
            body: {
              name: String(f.get("name")).trim(),
              format,
              content,
              is_default: f.has("default"),
            },
          });
        }}
      >
        <label>
          {t("name")}
          <input
            required
            name="name"
            pattern=".*\S.*"
            defaultValue={item?.name}
          />
        </label>
        <label>
          {t("format")}
          <select name="format" defaultValue={item?.format}>
            {(["mihomo", "singbox"] as const).map((s) => (
              <option key={s} value={s}>
                {t(s)}
              </option>
            ))}
          </select>
        </label>
        <label className="row" htmlFor="template-default">
          {t("defaultTemplate")}
          <Switch
            id="template-default"
            name="default"
            defaultChecked={item?.is_default}
          />
        </label>
        <label>
          {t("templateContent")}
          <textarea
            className="codeEditor font-mono"
            required
            spellCheck={false}
            rows={14}
            name="content"
            aria-invalid={invalid}
            defaultValue={item?.content}
          />
        </label>
        {invalid && (
          <p className="danger" role="alert">
            {t("invalidJson")}
          </p>
        )}
        <Button className="primary" type="submit" disabled={write.isPending}>
          {t("save")}
        </Button>
      </form>
    </Dialog>
  );
}
