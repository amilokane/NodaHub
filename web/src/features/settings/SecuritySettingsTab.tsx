import { UserRound } from "lucide-react";
import { useTranslation } from "react-i18next";
import { type Admin, useResource } from "../../api";
import { Credentials } from "../../components/Credentials";
import { ErrorState } from "../../components/common";
import { Card, Skeleton } from "../../components/ui";

export function SecuritySettingsTab() {
  const { t, i18n } = useTranslation();
  const admin = useResource<Admin>("auth/me");
  return (
    <div className="settingsStack">
      {admin.data ? (
        <Card className="settingsCard">
          <header className="settingsCardHeader">
            <h2>{t("settingsUI.currentAdmin")}</h2>
          </header>
          <div className="settingsIdentity">
            <span className="settingsAvatar">
              <UserRound size={20} aria-hidden="true" />
            </span>
            <div>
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
        </Card>
      ) : admin.error ? (
        <ErrorState error={admin.error} retry={admin.refetch} />
      ) : (
        <Skeleton />
      )}
      <Card className="settingsCard settingsPassword">
        <header className="settingsCardHeader">
          <h2>{t("change")}</h2>
          <p>{t("settingsUI.passwordHint")}</p>
        </header>
        <Credentials />
      </Card>
    </div>
  );
}
