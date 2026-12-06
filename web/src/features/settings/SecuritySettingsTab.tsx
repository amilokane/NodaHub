import { UserRound } from "lucide-react";
import { useTranslation } from "react-i18next";
import { type Admin, useResource } from "../../api";
import { Credentials } from "../../components/Credentials";
import { Button, Card, Skeleton } from "../../components/ui";

export function SecuritySettingsTab() {
  const { t, i18n } = useTranslation();
  const admin = useResource<Admin>("auth/me");
  return (
    <Card className="settingsCard" aria-labelledby="settings-security-title">
      <header className="settingsCardHeader">
        <h2 id="settings-security-title">{t("settingsUI.tabs.security")}</h2>
      </header>
      {admin.data ? (
        <div className="settingsIdentity">
          <span className="settingsAvatar">
            <UserRound size={20} aria-hidden="true" />
          </span>
          <div>
            <small>{t("settingsUI.currentAdmin")}</small>
            <strong>{admin.data.username}</strong>
            <p>
              {t("settingsUI.created", {
                date: new Date(admin.data.created_at).toLocaleDateString(
                  i18n.language,
                ),
              })}
            </p>
          </div>
        </div>
      ) : admin.error ? (
        <div className="settingsIdentity">
          <p className="settingsFieldError" role="alert">
            {admin.error.message}
          </p>
          <Button className="subtle sm" onClick={() => void admin.refetch()}>
            {t("retry")}
          </Button>
        </div>
      ) : (
        <Skeleton />
      )}
      <section
        className="settingsPassword"
        aria-labelledby="settings-password-title"
      >
        <header className="settingsCardHeader">
          <h3 id="settings-password-title">{t("change")}</h3>
          <p>{t("settingsUI.passwordHint")}</p>
        </header>
        <Credentials />
      </section>
    </Card>
  );
}
