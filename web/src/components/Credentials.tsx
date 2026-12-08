import { zodResolver } from "@hookform/resolvers/zod";
import { ArrowLeft, Eye, EyeOff, ShieldCheck } from "lucide-react";
import { useId, useState } from "react";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { z } from "zod";
import { type Admin, api } from "../api";
import { Button, Input, Label } from "./ui";

interface LoginResponse {
  token?: string;
  admin?: Admin;
  requires_2fa?: boolean;
  challenge_token?: string;
  used_recovery_code?: boolean;
}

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
  const [challengeToken, setChallengeToken] = useState<string | null>(null);
  const [totpCode, setTotpCode] = useState("");
  const [verifying2FA, setVerifying2FA] = useState(false);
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

  async function submit2FA(event: React.FormEvent) {
    event.preventDefault();
    if (!challengeToken || !totpCode.trim() || verifying2FA) return;
    setVerifying2FA(true);
    try {
      const res = await api<LoginResponse>("auth/login/2fa", "POST", {
        challenge_token: challengeToken,
        code: totpCode.trim(),
      });
      if (res.token) {
        localStorage.setItem("token", res.token);
        if (res.used_recovery_code) {
          toast.info(t("security2fa.recoveryUsed"));
        }
        done?.();
      }
    } catch (e) {
      toast.error((e as Error).message);
    } finally {
      setVerifying2FA(false);
    }
  }

  if (login && challengeToken) {
    return (
      <form onSubmit={submit2FA} className="stack">
        <div className="credentialsField">
          <Label htmlFor={`${id}-2fa`}>
            <ShieldCheck size={15} aria-hidden="true" />{" "}
            {t("security2fa.codeLabel")}
          </Label>
          <p className="muted">{t("security2fa.loginPrompt")}</p>
          <Input
            id={`${id}-2fa`}
            value={totpCode}
            onChange={(e) => setTotpCode(e.target.value)}
            autoComplete="one-time-code"
            placeholder={t("security2fa.codePlaceholder")}
            autoFocus
            disabled={verifying2FA}
          />
        </div>
        <div className="row">
          <Button
            className="ghost"
            disabled={verifying2FA}
            onClick={() => {
              setChallengeToken(null);
              setTotpCode("");
            }}
          >
            <ArrowLeft size={14} aria-hidden="true" />
            {t("back")}
          </Button>
          <Button
            className="primary"
            type="submit"
            disabled={verifying2FA || !totpCode.trim()}
          >
            {t(verifying2FA ? "loading" : "security2fa.verify")}
          </Button>
        </div>
      </form>
    );
  }

  return (
    <form
      onSubmit={handleSubmit(async ({ first, second }) => {
        try {
          if (login) {
            const res = await api<LoginResponse>("auth/login", "POST", {
              username: first,
              password: second,
            });
            if (res.requires_2fa && res.challenge_token) {
              setChallengeToken(res.challenge_token);
              setTotpCode("");
              return;
            }
            if (res.token) {
              localStorage.setItem("token", res.token);
            }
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
