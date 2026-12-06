import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { type ExternalNode, api, client } from "../../api";
import {
  Button,
  Dialog,
  Input,
  Label,
  Select,
  Tabs,
} from "../../components/ui";
import { splitTags } from "./model";

interface ImportResult {
  imported: ExternalNode[];
  errors: string[];
}

const importModes = ["url", "text"] as const;

export function ImportExternalModal({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const [mode, setMode] = useState<(typeof importModes)[number]>("url");
  const [url, setUrl] = useState("");
  const [userAgent, setUserAgent] = useState("");
  const [content, setContent] = useState("");
  const [tags, setTags] = useState("");
  const [filterInfo, setFilterInfo] = useState(true);
  const [forceInsecure, setForceInsecure] = useState(false);
  const [result, setResult] = useState<ImportResult | null>(null);
  const load = useMutation({
    mutationFn: () =>
      api<ImportResult>(
        "external-nodes/import",
        "POST",
        mode === "url"
          ? {
              url: url.trim(),
              user_agent: userAgent || undefined,
              tags: splitTags(tags),
              filter_info: filterInfo,
              force_insecure: forceInsecure,
            }
          : {
              content,
              tags: splitTags(tags),
              filter_info: filterInfo,
              force_insecure: forceInsecure,
            },
      ),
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
  const canSubmit =
    !load.isPending &&
    (mode === "url" ? url.trim().length > 0 : content.trim().length > 0);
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
                setUrl("");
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
          <Tabs
            items={importModes}
            value={mode}
            set={(next) => {
              setMode(next);
              load.reset();
            }}
            label={(m) => t(`externalNodes.importModes.${m}`)}
          />
          {mode === "url" ? (
            <>
              <Label>
                {t("externalNodes.subscriptionUrl")}
                <Input
                  type="url"
                  required
                  className="font-mono"
                  spellCheck={false}
                  autoCapitalize="none"
                  placeholder={t("externalNodes.subscriptionUrlPlaceholder")}
                  value={url}
                  onChange={(e) => setUrl(e.target.value)}
                />
              </Label>
              <Label>
                {t("externalNodes.subscriptionUA")}
                <Select
                  value={userAgent}
                  onChange={(e) => setUserAgent(e.target.value)}
                >
                  <option value="">{t("externalNodes.uaAuto")}</option>
                  <option value="clash-verge/v2.0.0">Clash / Mihomo</option>
                  <option value="v2rayN/6.60">v2rayN (Base64 / URI)</option>
                </Select>
              </Label>
            </>
          ) : (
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
          )}
          <Label>
            {t("tags")}
            <Input value={tags} onChange={(e) => setTags(e.target.value)} />
          </Label>
          <label
            className="row"
            style={{ gap: "0.5rem", alignItems: "center", cursor: "pointer" }}
          >
            <input
              type="checkbox"
              checked={filterInfo}
              onChange={(e) => setFilterInfo(e.target.checked)}
            />
            <span>{t("externalNodes.filterInfo")}</span>
          </label>
          <label
            className="row"
            style={{ gap: "0.5rem", alignItems: "center", cursor: "pointer" }}
          >
            <input
              type="checkbox"
              checked={forceInsecure}
              onChange={(e) => setForceInsecure(e.target.checked)}
            />
            <span>{t("externalNodes.forceInsecure")}</span>
          </label>
          {load.error && <p role="alert">{load.error.message}</p>}
          <div className="externalFooter">
            <Button onClick={onClose}>{t("cancel")}</Button>
            <Button className="primary" type="submit" disabled={!canSubmit}>
              {load.isPending ? t("loading") : t("externalNodes.submitImport")}
            </Button>
          </div>
        </form>
      )}
    </Dialog>
  );
}
