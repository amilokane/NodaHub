import { Download, FileUp, Info, RotateCcw } from "lucide-react";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { client, downloadBackup, restoreBackup } from "../../api";
import { followPublicMount } from "../../appPath";
import { Button, Card } from "../../components/ui";
import "./backup.css";

const tables = [
  "nodes",
  "node_routes",
  "inbounds",
  "certificates",
  "users",
  "sub_templates",
  "external_nodes",
  "external_subscriptions",
  "relays",
] as const;

type Table = (typeof tables)[number];
type FileError = "extension" | "size" | "format";

interface BackupPreview {
  file: File;
  hubPublicURL: string;
  exportedAt?: Date;
  version?: string;
  counts: { table: Table; total: number }[];
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

async function previewBackup(file: File): Promise<BackupPreview | FileError> {
  if (!file.name.toLowerCase().endsWith(".json")) return "extension";
  if (file.size > 64 * 1024 * 1024) return "size";
  try {
    const backup: unknown = JSON.parse(await file.text());
    if (
      !isRecord(backup) ||
      (backup.format !== "orbishub-backup" &&
        backup.format !== "nodahub-backup") ||
      (backup.schema_version !== 5 &&
        backup.schema_version !== 6 &&
        backup.schema_version !== 7) ||
      !isRecord(backup.data) ||
      !isRecord(backup.data.settings)
    )
      return "format";
    const counts: BackupPreview["counts"] = [];
    for (const table of tables) {
      const rows = backup.data[table];
      if (
        backup.schema_version === 5 &&
        table === "node_routes" &&
        rows == null
      )
        continue;
      if (table === "external_subscriptions" && rows == null) continue;
      if (!Array.isArray(rows)) return "format";
      counts.push({ table, total: rows.length });
    }
    const time =
      typeof backup.exported_at === "string"
        ? Date.parse(backup.exported_at)
        : Number.NaN;
    return {
      file,
      hubPublicURL:
        typeof backup.data.settings.hub_public_url === "string"
          ? backup.data.settings.hub_public_url
          : "",
      exportedAt: Number.isNaN(time) ? undefined : new Date(time),
      version:
        typeof backup.app_version === "string" ? backup.app_version : undefined,
      counts,
    };
  } catch {
    return "format";
  }
}

export function BackupSettingsTab({ hubPublicURL }: { hubPublicURL?: string }) {
  const { t, i18n } = useTranslation();
  const selectedFile = useRef<File | null>(null);
  const [dragging, setDragging] = useState(false);
  const [preview, setPreview] = useState<BackupPreview | null>(null);
  const [error, setError] = useState<FileError | null>(null);
  const [filename, setFilename] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [restoring, setRestoring] = useState(false);

  async function selectFile(file: File) {
    selectedFile.current = file;
    setFilename(file.name);
    setError(null);
    setPreview(null);
    setConfirmed(false);
    const result = await previewBackup(file);
    if (selectedFile.current !== file) return;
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
      if (followPublicMount(hubPublicURL, preview.hubPublicURL)) return;
      selectedFile.current = null;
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
      <Card className="settingsCard backupExport">
        <header className="settingsCardHeader">
          <h2>{t("backupSettings.exportTitle")}</h2>
          <p>{t("backupSettings.exportDescription")}</p>
        </header>
        <Button disabled={exporting || restoring} onClick={exportFile}>
          <Download size={15} aria-hidden="true" />
          {t(
            exporting ? "backupSettings.exporting" : "backupSettings.download",
          )}
        </Button>
      </Card>
      <Card className="settingsCard">
        <header className="settingsCardHeader">
          <h2>{t("backupSettings.restoreTitle")}</h2>
          <p>{t("backupSettings.restoreDescription")}</p>
        </header>
        <label className="backupPicker" data-dragging={dragging}>
          <FileUp size={21} aria-hidden="true" />
          <span>
            <strong>{filename || t("backupSettings.choose")}</strong>
            <small id="backup-file-hint">{t("backupSettings.fileHint")}</small>
          </span>
          <input
            type="file"
            accept=".json"
            disabled={restoring}
            aria-label={t("backupSettings.choose")}
            aria-invalid={!!error}
            aria-describedby={
              error ? "backup-file-error backup-file-hint" : "backup-file-hint"
            }
            onChange={(event) => {
              const file = event.currentTarget.files?.[0];
              event.currentTarget.value = "";
              if (file) void selectFile(file);
            }}
            onDragOver={(event) => {
              event.preventDefault();
              setDragging(event.dataTransfer.types.includes("Files"));
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={(event) => {
              event.preventDefault();
              setDragging(false);
              const file = event.dataTransfer.files[0];
              if (file && !restoring) void selectFile(file);
            }}
          />
        </label>
        {error && (
          <p className="backupError" id="backup-file-error" role="alert">
            {t(`backupSettings.errors.${error}`)}
          </p>
        )}
        {preview && (
          <div className="backupDetails">
            <h3>{t("backupSettings.preview")}</h3>
            <dl className="backupMetadata">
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
            </dl>
            <dl className="backupCounts">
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
