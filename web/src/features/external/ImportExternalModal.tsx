import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { type ExternalNode, api, client } from "../../api";
import { Button, Dialog, Input, Label } from "../../components/ui";
import { splitTags } from "./model";

interface ImportResult {
  imported: ExternalNode[];
  errors: string[];
}

export function ImportExternalModal({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const [content, setContent] = useState("");
  const [tags, setTags] = useState("");
  const [result, setResult] = useState<ImportResult | null>(null);
  const load = useMutation({
    mutationFn: () =>
      api<ImportResult>("external-nodes/import", "POST", {
        content,
        tags: splitTags(tags),
      }),
    onSuccess: async (response) => {
      await client.invalidateQueries({ queryKey: ["external-nodes"] });
      if (response.errors.length) setResult(response);
      else {
        toast.success(
          t("externalNodes.imported", { n: response.imported.length }),
        );
        onClose();
      }
    },
  });
  return (
    <Dialog title={t("externalNodes.import")} onClose={onClose}>
      {result ? (
        <div className="stack">
          <output>
            {t("externalNodes.imported", { n: result.imported.length })}
          </output>
          <div className="externalImportErrors" role="alert">
            <p>
              {t("externalNodes.importErrors", { n: result.errors.length })}
            </p>
            <ul>
              {result.errors.map((err) => {
                const line = /^line (\d+): (.*)$/.exec(err);
                return (
                  <li key={err}>
                    {line
                      ? t("externalNodes.lineError", {
                          line: line[1],
                          reason: line[2],
                        })
                      : err}
                  </li>
                );
              })}
            </ul>
          </div>
          <div className="externalFooter">
            <Button
              onClick={() => {
                setResult(null);
                setContent("");
                load.reset();
              }}
            >
              {t("externalNodes.importMore")}
            </Button>
            <Button className="primary" onClick={onClose}>
              {t("close")}
            </Button>
          </div>
        </div>
      ) : (
        <form
          className="externalForm"
          onSubmit={(e) => {
            e.preventDefault();
            load.mutate();
          }}
        >
          <Label>
            {t("externalNodes.importContent")}
            <textarea
              className="externalCode"
              rows={9}
              required
              spellCheck={false}
              autoCapitalize="none"
              placeholder={t("externalNodes.importHint")}
              value={content}
              onChange={(e) => setContent(e.target.value)}
            />
          </Label>
          <Label>
            {t("tags")}
            <Input value={tags} onChange={(e) => setTags(e.target.value)} />
          </Label>
          {load.error && <p role="alert">{load.error.message}</p>}
          <div className="externalFooter">
            <Button onClick={onClose}>{t("cancel")}</Button>
            <Button
              className="primary"
              type="submit"
              disabled={load.isPending || !content.trim()}
            >
              {t("externalNodes.submitImport")}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}
