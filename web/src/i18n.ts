import i18n, { type ParseKeys } from "i18next";
import Detector from "i18next-browser-languagedetector";
import { initReactI18next } from "react-i18next";
import en from "./locales/en-US.json";
import zh from "./locales/zh-CN.json";
export type Key = ParseKeys<"translation">;
declare module "i18next" {
  interface CustomTypeOptions {
    resources: { translation: typeof en };
  }
}
const resources = {
  "en-US": { translation: en },
  "zh-CN": { translation: zh satisfies typeof en },
};
i18n.on("languageChanged", (lng) => {
  document.documentElement.lang = lng;
});
void i18n
  .use(Detector)
  .use(initReactI18next)
  .init({
    resources,
    supportedLngs: Object.keys(resources),
    fallbackLng: "zh-CN",
    interpolation: { escapeValue: false },
    detection: {
      order: ["localStorage", "navigator"],
      caches: ["localStorage"],
    },
  });
export default i18n;
