import { zodResolver } from "@hookform/resolvers/zod";
import { Eye, EyeOff } from "lucide-react";
import { useId, useState } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { z } from "zod";
import { type Admin, api } from "../api";
import { Button, Input, Label } from "./ui";
export function Credentials({
  login = false,
  done,
}: { login?: boolean; done?: () => void }) {
  const id = useId();
  const [visible, setVisible] = useState({
    first: false,
    second: false,
    confirm: false,
  });
  const { t } = useTranslation();
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isSubmitting },
  } = useForm({
    resolver: zodResolver(
      z
        .object({
          first: z
            .string()
            .min(
              1,
              t(login ? "validation.username" : "validation.currentPassword"),
            ),
          second: login
            ? z.string().min(1, t("validation.password"))
            : z.string().refine((value) => {
                const bytes = new TextEncoder().encode(value).length;
                return bytes >= 8 && bytes <= 72;
              }, t("validation.passwordLength")),
          confirm: z.string().optional(),
        })
        .refine((data) => login || data.confirm === data.second, {
          path: ["confirm"],
          message: t("validation.passwordMatch"),
        }),
    ),
  });
  return (
    <form
      onSubmit={handleSubmit(async ({ first, second }) => {
        try {
          if (login) {
            const { token } = await api<{ token: string; admin: Admin }>(
              "auth/login",
              "POST",
              { username: first, password: second },
            );
            localStorage.setItem("token", token);
          } else {
            const { token } = await api<{ token: string }>(
              "auth/password",
              "PUT",
              {
                current_password: first,
                new_password: second,
              },
            );
            localStorage.setItem("token", token);
            toast.success(t("saved"));
            reset();
          }
          done?.();
        } catch (e) {
          toast.error((e as Error).message);
        }
      })}
    >
      {(["first", "second", "confirm"] as const).map((key) => {
        if (login && key === "confirm") return null;
        const password = key !== "first" || !login;
        const labels = {
          first: login ? "username" : "current_password",
          second: login ? "password" : "new_password",
          confirm: "confirmNewPassword",
        } as const;
        const autocomplete =
          key === "first"
            ? login
              ? "username"
              : "current-password"
            : login
              ? "current-password"
              : "new-password";
        const VisibilityIcon = visible[key] ? EyeOff : Eye;
        const error = errors[key]?.message;
        return (
          <div key={key} className="credentialsField">
            <Label htmlFor={`${id}-${key}`}>{t(labels[key])}</Label>
            <div className="credentialsInput">
              <Input
                id={`${id}-${key}`}
                {...register(key)}
                autoComplete={autocomplete}
                type={password && !visible[key] ? "password" : "text"}
                aria-invalid={!!error}
                aria-describedby={error ? `${id}-${key}-error` : undefined}
              />
              {password && (
                <Button
                  className="iconBtn"
                  aria-label={t(
                    visible[key] ? "hidePassword" : "showPassword",
                    { field: t(labels[key]) },
                  )}
                  onClick={() =>
                    setVisible((state) => ({ ...state, [key]: !state[key] }))
                  }
                >
                  <VisibilityIcon size={16} />
                </Button>
              )}
            </div>
            {error && (
              <span id={`${id}-${key}-error`} role="alert">
                {error}
              </span>
            )}
          </div>
        );
      })}
      <Button className="primary" type="submit" disabled={isSubmitting}>
        {t(login ? "login" : "change")}
      </Button>
    </form>
  );
}
