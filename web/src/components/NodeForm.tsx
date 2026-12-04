import { zodResolver } from "@hookform/resolvers/zod";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { z } from "zod";
import { type Node, api } from "../api";
import { Button, Input, Label, Switch } from "./ui";
const schema = z.object({
  name: z.string().trim().min(1),
  host: z.string().trim().min(1),
  tags: z.string(),
  limit: z.number().nonnegative(),
  multiplier: z.number().positive(),
  reset_day: z.number().int().min(1).max(28),
  expire_at: z.string(),
  remark: z.string(),
  enabled: z.boolean(),
});
const gb = 1024 ** 3;
function localTime(s?: string | null) {
  if (!s) return "";
  const d = new Date(s);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 16);
}
export function NodeForm({
  node: n,
  done,
}: { node?: Node; done: (n: Node) => void }) {
  const { t } = useTranslation();
  const {
    register,
    handleSubmit,
    formState: { errors, isSubmitting },
  } = useForm({
    resolver: zodResolver(schema),
    defaultValues: {
      name: n?.name ?? "",
      host: n?.host ?? "",
      tags: n?.tags?.join(", ") ?? "",
      limit: (n?.traffic_limit ?? 0) / gb,
      multiplier: n?.traffic_multiplier ?? 1,
      reset_day: n?.reset_day ?? 1,
      expire_at: localTime(n?.expire_at),
      remark: n?.remark ?? "",
      enabled: n?.enabled ?? true,
    },
  });
  return (
    <form
      className="formGrid"
      onSubmit={handleSubmit(
        async ({ limit, multiplier, tags, expire_at, ...rest }) => {
          try {
            done(
              await api<Node>(
                n ? `nodes/${n.id}` : "nodes",
                n ? "PUT" : "POST",
                {
                  ...rest,
                  tags: tags
                    .split(",")
                    .map((x) => x.trim())
                    .filter(Boolean),
                  traffic_limit: Math.round(limit * gb),
                  traffic_multiplier: multiplier,
                  expire_at: expire_at
                    ? new Date(expire_at).toISOString()
                    : null,
                },
              ),
            );
          } catch (e) {
            toast.error((e as Error).message);
          }
        },
      )}
    >
      {(
        [
          "name",
          "host",
          "tags",
          "limit",
          "multiplier",
          "reset_day",
          "expire_at",
          "remark",
        ] as const
      ).map((k) => {
        const numeric = ["limit", "multiplier", "reset_day"].includes(k);
        return (
          <Label key={k}>
            {t(k)}
            <Input
              className={k === "host" ? "font-mono" : ""}
              type={
                numeric
                  ? "number"
                  : k === "expire_at"
                    ? "datetime-local"
                    : "text"
              }
              step={numeric ? "any" : undefined}
              {...register(k, { valueAsNumber: numeric })}
              aria-invalid={!!errors[k]}
            />
            {errors[k] && <em>{t("invalid")}</em>}
          </Label>
        );
      })}
      <Label className="row">
        <Switch {...register("enabled")} />
        {t("enabled")}
      </Label>
      <Button type="submit" className="primary" disabled={isSubmitting}>
        {t("save")}
      </Button>
    </form>
  );
}
