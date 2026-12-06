// The Hub sets the document base for its public mount. A direct visit to the
// origin root can still use the console when a public subpath is configured.
const base = new URL(document.baseURI).pathname.replace(/\/$/, "");
export const appBase =
  location.pathname === base || location.pathname.startsWith(`${base}/`)
    ? base
    : "";

export function appPath(path: string) {
  return appBase + path;
}
