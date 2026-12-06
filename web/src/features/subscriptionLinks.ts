import type { PublicSubInfo, Settings, User } from "../api";
import { appPath } from "../appPath";

type SubscriptionUrls = PublicSubInfo["urls"];

function subscriptionPath(settings: Settings, user: User) {
  const segments = settings.sub_path.replace(/^\/+|\/+$/g, "");
  return `/${[segments, encodeURIComponent(user.sub_token)].filter(Boolean).join("/")}`;
}

export function userSubscriptionURL(settings: Settings, user: User) {
  const path = subscriptionPath(settings, user);
  if (!settings.hub_public_url) return webUrl(appPath(path));
  return webUrl(settings.hub_public_url.replace(/\/+$/, "") + path);
}

export function localSubscriptionPath(settings: Settings, user: User) {
  return appPath(subscriptionPath(settings, user));
}

export function subscriptionUrls(url: string): SubscriptionUrls {
  function formatted(format: string) {
    if (!url) return "";
    const link = new URL(url);
    link.searchParams.set("format", format);
    return link.href;
  }
  return {
    auto: url,
    mihomo: formatted("mihomo"),
    egern: formatted("egern"),
    surge: formatted("surge"),
    loon: formatted("loon"),
    singbox: formatted("singbox"),
    base64: formatted("base64"),
    uri: formatted("uri"),
  };
}

export function webUrl(value: string | undefined) {
  if (!value?.trim()) return "";
  try {
    const url = new URL(value, window.location.origin);
    return url.protocol === "https:" || url.protocol === "http:"
      ? url.href
      : "";
  } catch {
    return "";
  }
}

export function downloadConfigUrl(url: string) {
  const download = new URL(url);
  download.searchParams.set("download", "1");
  return download.href;
}

function utf8ToBase64(value: string) {
  let binary = "";
  for (const byte of new TextEncoder().encode(value)) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary);
}

export function clientImportLinks(
  urls: SubscriptionUrls,
  profileName?: string,
) {
  const name = profileName?.trim() || "";
  const encodedName = encodeURIComponent(name);
  const nameParam = name ? `&name=${encodedName}` : "";
  const fragment = name ? `#${encodedName}` : "";
  const auto = webUrl(urls.auto);
  const singbox = webUrl(urls.singbox);
  const surge = webUrl(urls.surge);
  const loon = webUrl(urls.loon);
  const egern = webUrl(urls.egern) || auto;
  const stash = webUrl(urls.mihomo) || auto;
  return {
    clash:
      auto &&
      `clash://install-config?url=${encodeURIComponent(auto)}${nameParam}`,
    rocket:
      auto &&
      `shadowrocket://add/sub://${utf8ToBase64(auto)}${name ? `?remark=${encodedName}` : ""}`,
    surge: surge && `surge:///install-config?url=${encodeURIComponent(surge)}`,
    loon:
      loon && `loon://import?nodelist=${encodeURIComponent(loon)}${nameParam}`,
    singbox:
      singbox &&
      `sing-box://import-remote-profile?url=${encodeURIComponent(singbox)}${fragment}`,
    egern:
      egern &&
      `egern:/subscriptions/new?url=${encodeURIComponent(egern)}${nameParam}`,
    stash:
      stash &&
      `stash://install-config?url=${encodeURIComponent(stash)}${nameParam}`,
    hiddify: auto && `hiddify://import/${auto}${fragment}`,
  };
}
