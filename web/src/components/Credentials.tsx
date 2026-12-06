import { zodResolver } from "@hookform/resolvers/zod";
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
  const { t } = useTranslation();
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors, isSubmitting },
  } = useForm({
    resolver: zodResolver(
      z.object({
        first: z.string().min(1),
        second: z.string().min(login ? 1 : 8),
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
      <Label>
        {t(login ? "username" : "current_password")}
        <Input
          {...register("first")}
          autoComplete={login ? "username" : "current-password"}
          type={login ? "text" : "password"}
          aria-invalid={!!errors.first}
        />
      </Label>
      <Label>
        {t(login ? "password" : "new_password")}
        <Input
          {...register("second")}
          autoComplete={login ? "current-password" : "new-password"}
          type="password"
          aria-invalid={!!errors.second}
        />
      </Label>
      {(errors.first || errors.second) && <p role="alert">{t("invalid")}</p>}
      <Button className="primary" type="submit" disabled={isSubmitting}>
        {t(login ? "login" : "change")}
      </Button>
    </form>
  );
}
