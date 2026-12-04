import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { z } from "zod";
import { type Settings, api, client } from "../../api";
import { themes } from "../../components/Controls";
import { Button, Card, Input, Select } from "../../components/ui";

const reserved = new Set(
  "api ws assets install healthz login nodes hosts inbounds certificates users templates settings .well-known".split(
    " ",
  ),
);
const url = z
  .string()
  .url()
  .regex(/^https?:\/\//);
const schema = z.object({
  hub_public_url: url
    .regex(/^https?:\/\/[a-zA-Z0-9.\[\]:-]+(\/[a-zA-Z0-9._~%/-]*)?$/)
    .or(z.literal("")),
  sub_path: z
    .string()
    .transform((v) => v.replace(/^\/+|\/+$/g, ""))
    .refine((v) =>
      v
        .split("/")
        .every(
          (s) => /^[\w-][\w.-]*$/.test(s) && !reserved.has(s.toLowerCase()),
        ),
    ),
  github_proxy: url.or(z.literal("")),
  default_theme: z.enum(themes),
  traffic_retention_days: z.number().int().nonnegative().safe(),
});
const fields = [
  "hub_public_url",
  "sub_path",
  "github_proxy",
  "default_theme",
  "traffic_retention_days",
] as const;
function values(settings: Settings) {
  return {
    hub_public_url: settings.hub_public_url,
    sub_path: settings.sub_path,
    github_proxy: settings.github_proxy,
    default_theme:
      themes.find((theme) => theme === settings.default_theme) ?? "system",
    traffic_retention_days: settings.traffic_retention_days,
  };
}

export function GeneralSettingsTab({ settings }: { settings: Settings }) {
  const { t } = useTranslation();
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isDirty, isSubmitting },
  } = useForm({
    mode: "onChange",
    resolver: zodResolver(schema),
    values: values(settings),
    resetOptions: { keepDirtyValues: true },
  });
  return (
    <Card className="settingsCard">
      <header className="settingsCardHeader">
        <h2>{t("config")}</h2>
      </header>
      <form
        className="settingsForm"
        noValidate
        onSubmit={handleSubmit(async (draft) => {
          try {
            const updated = await api<Settings>("settings", "PUT", draft);
            client.setQueryData(["settings"], updated);
            reset(values(updated));
            toast.success(t("saved"));
          } catch (error) {
            toast.error((error as Error).message);
          }
        })}
      >
        <fieldset disabled={isSubmitting}>
          {fields.map((field) => (
            <div key={field} className="settingsRow">
              <div className="settingsRowLabel">
                <label htmlFor={field}>{t(field)}</label>
                <p id={`${field}-hint`}>{t(`settingsUI.hints.${field}`)}</p>
              </div>
              <div className="settingsField">
                {field === "default_theme" ? (
                  <Select
                    id={field}
                    aria-describedby={`${field}-hint`}
                    {...register(field)}
                  >
                    {themes.map((theme) => (
                      <option key={theme} value={theme}>
                        {t(theme)}
                      </option>
                    ))}
                  </Select>
                ) : (
                  <Input
                    id={field}
                    className="font-mono"
                    type={
                      field === "traffic_retention_days" ? "number" : "text"
                    }
                    min={field === "traffic_retention_days" ? 0 : undefined}
                    aria-invalid={!!errors[field]}
                    aria-describedby={`${field}-hint${errors[field] ? ` ${field}-error` : ""}`}
                    placeholder={
                      field === "hub_public_url" || field === "github_proxy"
                        ? t(`settingsUI.examples.${field}`)
                        : undefined
                    }
                    {...register(field, {
                      valueAsNumber: field === "traffic_retention_days",
                    })}
                  />
                )}
                {errors[field] && (
                  <p
                    id={`${field}-error`}
                    className="settingsFieldError"
                    role="alert"
                  >
                    {t(field === "sub_path" ? "pathError" : "invalid")}
                  </p>
                )}
              </div>
            </div>
          ))}
        </fieldset>
        <footer className="settingsActions">
          <Button
            type="submit"
            className="primary"
            disabled={!isDirty || isSubmitting}
          >
            {t("save")}
          </Button>
        </footer>
      </form>
    </Card>
  );
}
