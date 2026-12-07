import { useTranslation } from "react-i18next";
import { useNavigate, useSearchParams } from "react-router-dom";
import { safeReturnPath } from "../api";
import { Controls } from "../components/Controls";
import { Credentials } from "../components/Credentials";
import { Brand } from "../components/common";
import { Card } from "../components/ui";
export default function LoginPage() {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  return (
    <main className="login">
      <Card>
        <Brand />
        <h1>{t("login")}</h1>
        <p>{t("loginDesc")}</p>
        <Credentials
          login
          done={() =>
            navigate(safeReturnPath(params.get("next")), { replace: true })
          }
        />
        <Controls />
      </Card>
    </main>
  );
}
