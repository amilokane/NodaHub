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

// Keep the current origin (including direct/admin access on a different host).
// A stripping proxy can supply an implicit mount even with no configured URL.
export function followPublicMount(
  previousURL: string | undefined,
  nextURL: string,
) {
  const mount = (url: string) =>
    url ? new URL(url).pathname.replace(/\/$/, "") : "";
  const previous = previousURL === undefined ? appBase : mount(previousURL);
  const next = mount(nextURL);
  if (previous === next || next === appBase) return false;
  if (previous && previous !== appBase) return false;
  const target = new URL(location.href);
  target.pathname = next + (location.pathname.slice(appBase.length) || "/");
  location.replace(target.href);
  return true;
}
