import QRCode from "qrcode";
import { useMemo } from "react";
import { useTranslation } from "react-i18next";

export function QRCodeSvg({ value }: { value: string }) {
  const { t } = useTranslation();
  const svg = useMemo(() => {
    try {
      const m = QRCode.create(value).modules;
      let path = "";
      for (let y = 0; y < m.size; y++)
        for (let x = 0; x < m.size; x++)
          if (m.get(y, x)) path += `M${x} ${y}h1v1h-1z`;
      return { size: m.size + 8, path };
    } catch {
      return null;
    }
  }, [value]);
  return svg ? (
    <svg
      className="qr"
      role="img"
      aria-label={t("scan")}
      viewBox={`-4 -4 ${svg.size} ${svg.size}`}
      shapeRendering="crispEdges"
    >
      <title>{t("scan")}</title>
      <rect x="-4" y="-4" width="100%" height="100%" fill="white" />
      <path d={svg.path} fill="black" />
    </svg>
  ) : (
    <p>{t("qrUnavailable")}</p>
  );
}
