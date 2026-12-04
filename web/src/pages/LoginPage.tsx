import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { Controls } from "../components/Controls";
import { Credentials } from "../components/Credentials";
import { Brand } from "../components/common";
import { Card } from "../components/ui";
export default function LoginPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  return (
    <main className="login">
      <Card>
        <Brand />
        <h1>{t("login")}</h1>
        <p>{t("loginDesc")}</p>
        <Credentials login done={() => navigate("/", { replace: true })} />
        <Controls />
      </Card>
    </main>
  );
}
