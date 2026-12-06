export function relativeTime(timestampMs: number, language: string) {
  const seconds = (timestampMs - Date.now()) / 1000;
  const magnitude = Math.abs(seconds);
  const [unit, divisor]: [Intl.RelativeTimeFormatUnit, number] =
    magnitude < 60
      ? ["second", 1]
      : magnitude < 3600
        ? ["minute", 60]
        : magnitude < 86400
          ? ["hour", 3600]
          : ["day", 86400];
  return new Intl.RelativeTimeFormat(language, { numeric: "auto" }).format(
    Math.trunc(seconds / divisor),
    unit,
  );
}
