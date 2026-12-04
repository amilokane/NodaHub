import { Download, FileUp, Info, RotateCcw } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { client, downloadBackup, restoreBackup } from "../../api";
import { Button, Card } from "../../components/ui";
import "./backup.css";

const tables = [
  "nodes",
  "inbounds",
  "certificates",
  "users",
  "sub_templates",
  "external_nodes",
  "relays",
] as const;

type Table = (typeof tables)[number];
type FileError = "extension" | "size" | "format";

interface BackupPreview {
  file: File;
  exportedAt?: Date;
  version?: string;
  counts: { table: Table; total: number }[];
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

async function previewBackup(file: File): Promise<BackupPreview | FileError> {
  if (!file.name.toLowerCase().endsWith(".json")) return "extension";
  if (file.size > 16 * 1024 * 1024) return "size";
  try {
    const backup: unknown = JSON.parse(await file.text());
    if (
      !isRecord(backup) ||
      backup.format !== "nodahub-backup" ||
      backup.schema_version !== 5 ||
      !isRecord(backup.data) ||
      !isRecord(backup.data.settings)
    )
      return "format";
    const counts: BackupPreview["counts"] = [];
    for (const table of tables) {
      const rows = backup.data[table];
      if (!Array.isArray(rows)) return "format";
      counts.push({ table, total: rows.length });
    }
    const time =
      typeof backup.exported_at === "string"
        ? Date.parse(backup.exported_at)
        : Number.NaN;
    return {
      file,
      exportedAt: Number.isNaN(time) ? undefined : new Date(time),
      version:
        typeof backup.app_version === "string" ? backup.app_version : undefined,
      counts,
    };
  } catch {
    return "format";
  }
}

export function BackupSettingsTab() {
  const { t, i18n } = useTranslation();
  const picker = useRef<HTMLInputElement>(null);
  const [preview, setPreview] = useState<BackupPreview | null>(null);
  const [error, setError] = useState<FileError | null>(null);
  const [filename, setFilename] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [restoring, setRestoring] = useState(false);

  async function selectFile(file?: File) {
    setFilename(file?.name ?? "");
    setError(null);
    setPreview(null);
    setConfirmed(false);
    if (!file) return;
    const result = await previewBackup(file);
    if (picker.current?.files?.[0] !== file) return;
    if (typeof result === "string") setError(result);
    else setPreview(result);
  }

  async function exportFile() {
    setExporting(true);
    try {
      await downloadBackup();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("failed"));
    } finally {
      setExporting(false);
    }
  }

  async function restore() {
    if (!preview || !confirmed || restoring) return;
    setRestoring(true);
    try {
      await restoreBackup(preview.file);
      if (picker.current) picker.current.value = "";
      setFilename("");
      setPreview(null);
      setConfirmed(false);
      await client.resetQueries({
        predicate: (query) => query.queryKey[0] !== "auth/me",
      });
      toast.success(t("backupSettings.restored"));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t("failed"));
    } finally {
      setRestoring(false);
    }
  }

  return (
    <div className="settingsStack">
      <Card className="settingsCard">
        <header className="settingsCardHeader">
          <h2>{t("backupSettings.exportTitle")}</h2>
          <p>{t("backupSettings.exportDescription")}</p>
        </header>
        <div className="settingsActions">
          <Button
            className="primary"
            disabled={exporting || restoring}
            onClick={exportFile}
          >
            <Download size={15} aria-hidden="true" />
            {t(
              exporting
                ? "backupSettings.exporting"
                : "backupSettings.download",
            )}
          </Button>
        </div>
      </Card>
      <Card className="settingsCard">
        <header className="settingsCardHeader">
          <h2>{t("backupSettings.restoreTitle")}</h2>
          <p>{t("backupSettings.restoreDescription")}</p>
        </header>
        <label className="backupPicker">
          <FileUp size={21} aria-hidden="true" />
          <span>
            <strong>{filename || t("backupSettings.choose")}</strong>
            <small id="backup-file-hint">{t("backupSettings.fileHint")}</small>
          </span>
          <input
            type="file"
            accept=".json"
            ref={picker}
            disabled={restoring}
            aria-label={t("backupSettings.choose")}
            aria-invalid={!!error}
            aria-describedby={
              error ? "backup-file-error backup-file-hint" : "backup-file-hint"
            }
            onChange={(event) =>
              void selectFile(event.currentTarget.files?.[0])
            }
          />
        </label>
        {error && (
          <p className="backupError" id="backup-file-error" role="alert">
            {t(`backupSettings.errors.${error}`)}
          </p>
        )}
        {preview && (
          <div className="backupDetails">
            <dl
              className="backupPreview"
              aria-label={t("backupSettings.preview")}
            >
              <div>
                <dt>{t("backupSettings.exportedAt")}</dt>
                <dd>
                  {preview.exportedAt?.toLocaleString(i18n.language) ??
                    t("backupSettings.unspecified")}
                </dd>
              </div>
              <div>
                <dt>{t("version")}</dt>
                <dd>{preview.version || t("backupSettings.unspecified")}</dd>
              </div>
              {preview.counts.map(({ table, total }) => (
                <div key={table}>
                  <dt>{t(`backupSettings.tables.${table}`)}</dt>
                  <dd>{total.toLocaleString(i18n.language)}</dd>
                </div>
              ))}
            </dl>
            <p className="backupNotice">
              <Info size={16} aria-hidden="true" />
              {t("backupSettings.warning")}
            </p>
            <label className="backupConfirm">
              <input
                type="checkbox"
                checked={confirmed}
                disabled={restoring}
                onChange={(event) => setConfirmed(event.target.checked)}
              />
              {t("backupSettings.agree")}
            </label>
          </div>
        )}
        <div className="settingsActions">
          <Button
            className="backupRestore"
            disabled={!preview || !confirmed || restoring}
            onClick={restore}
          >
            <RotateCcw size={15} aria-hidden="true" />
            {t(
              restoring ? "backupSettings.restoring" : "backupSettings.restore",
            )}
          </Button>
        </div>
      </Card>
    </div>
  );
}
