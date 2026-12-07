import {
  Files,
  LayoutDashboard,
  LogOut,
  Menu,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Server,
  Settings,
  ShieldCheck,
  Users,
} from "lucide-react";
import {
  type ReactNode,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { useTranslation } from "react-i18next";
import { Link, NavLink, Navigate, Outlet, useLocation } from "react-router-dom";
import {
  type Admin,
  type Settings as HubSettings,
  logout,
  safeReturnPath,
  useResource,
} from "./api";
import { Controls } from "./components/Controls";
import { Brand, ConfirmDialog } from "./components/common";

const routes = [
  ["home", "/", LayoutDashboard],
  ["hosts", "/hosts", Server],
  ["nodes", "/inbounds", Network],
  ["certificates", "/certificates", ShieldCheck],
  ["users", "/users", Users],
  ["templates", "/templates", Files],
  ["settings", "/settings", Settings],
] as const;

const mobileViewport = matchMedia("(max-width: 760px)");
function subscribeViewport(update: () => void) {
  mobileViewport.addEventListener("change", update);
  return () => mobileViewport.removeEventListener("change", update);
}

function Sidebar({
  collapsed = false,
  username,
  settings,
  onToggle,
  onNavigate,
  onLogout,
}: {
  collapsed?: boolean;
  username: string;
  settings?: HubSettings;
  onToggle?: () => void;
  onLogout: () => void;
  onNavigate?: () => void;
}) {
  const { t } = useTranslation();
  const toggleLabel = t(collapsed ? "expandSidebar" : "collapseSidebar");
  const ToggleIcon = collapsed ? PanelLeftOpen : PanelLeftClose;
  const version = settings?.version.replace(/^v/i, "");
  const accountLabel = t("sidebarUI.accountSecurity", { username });
  return (
    <>
      <div className="sidebarHead">
        <Brand />
      </div>
      <nav className="sidebarNav" aria-label={t("menu")}>
        <ul>
          {routes.map(([label, url, Icon]) => (
            <li key={url}>
              {url === "/settings" && <hr className="sidebarDivider" />}
              <NavLink
                to={url}
                end={url === "/"}
                title={collapsed ? t(label) : undefined}
                aria-label={collapsed ? t(label) : undefined}
                onClick={onNavigate}
              >
                <Icon size={16} strokeWidth={1.75} aria-hidden="true" />
                {!collapsed && <span>{t(label)}</span>}
              </NavLink>
            </li>
          ))}
        </ul>
      </nav>
      <footer className="sidebarFooter">
        <div className="sidebarDock">
          <Controls defaultTheme={settings?.default_theme} />
          {onToggle && (
            <button
              type="button"
              className="shellIcon"
              aria-label={toggleLabel}
              title={toggleLabel}
              aria-expanded={!collapsed}
              onClick={onToggle}
            >
              <ToggleIcon size={16} strokeWidth={1.75} aria-hidden="true" />
            </button>
          )}
        </div>
        <div className="sidebarAccount">
          <Link
            className="sidebarIdentity"
            to="/settings?tab=security"
            title={accountLabel}
            aria-label={accountLabel}
            onClick={onNavigate}
          >
            <span className="sidebarAvatar" aria-hidden="true">
              {Array.from(username.trim())[0]?.toUpperCase()}
            </span>
            {!collapsed && (
              <span className="sidebarIdentityText">
                <strong>{username}</strong>
                <small
                  title={
                    version
                      ? t("settingsUI.buildVersion", { version })
                      : undefined
                  }
                >
                  {version
                    ? t("settingsUI.version", {
                        version: version.split(/[-+]/)[0],
                      })
                    : "—"}
                </small>
              </span>
            )}
          </Link>
          <button
            type="button"
            className="shellIcon sidebarLogout"
            title={t("logout")}
            aria-label={t("logout")}
            onClick={onLogout}
          >
            <LogOut size={15} strokeWidth={1.75} aria-hidden="true" />
          </button>
        </div>
      </footer>
    </>
  );
}

function NavigationDrawer({
  children,
  onClose,
}: { children: ReactNode; onClose: () => void }) {
  const { t } = useTranslation();
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={t("menu")}
      className="sidebarDrawer"
      onClose={onClose}
      onPointerDown={(event) => {
        if (
          event.target === event.currentTarget &&
          event.clientX >= event.currentTarget.getBoundingClientRect().right
        )
          event.currentTarget.close();
      }}
    >
      {children}
    </dialog>
  );
}

export default function AppShell() {
  const { pathname, search, hash } = useLocation();
  const next = safeReturnPath(pathname + search + hash);
  return localStorage.getItem("token") ? (
    <Shell />
  ) : (
    <Navigate
      to={next === "/" ? "/login" : `/login?next=${encodeURIComponent(next)}`}
      replace
    />
  );
}

function Shell() {
  const { t } = useTranslation();
  const me = useResource<Admin>("auth/me");
  const settings = useResource<HubSettings>("settings");
  const username = me.data?.username || t("defaultAdmin");
  const [collapsed, setCollapsed] = useState(
    () => localStorage.getItem("sidebarCollapsed") === "1",
  );
  const [confirmLogout, setConfirmLogout] = useState(false);
  const [drawer, setDrawer] = useState(false);
  const mobile = useSyncExternalStore(
    subscribeViewport,
    () => mobileViewport.matches,
  );
  const { pathname } = useLocation();
  const activeRoute = routes.find(
    ([, url]) => pathname === url || pathname.startsWith(`${url}/`),
  );
  useEffect(() => {
    if (!mobile) setDrawer(false);
  }, [mobile]);

  return (
    <div className="shell">
      {(!mobile || !drawer) && (
        <aside className={collapsed ? "sidebar collapsed" : "sidebar"}>
          <Sidebar
            onLogout={() => setConfirmLogout(true)}
            collapsed={collapsed}
            username={username}
            settings={settings.data}
            onToggle={() => {
              localStorage.setItem("sidebarCollapsed", collapsed ? "0" : "1");
              setCollapsed(!collapsed);
            }}
          />
        </aside>
      )}
      <div className="shellBody">
        {mobile && (
          <header className="shellHeader">
            <button
              type="button"
              className="shellIcon drawerTrigger"
              aria-label={t("menu")}
              aria-haspopup="dialog"
              aria-expanded={drawer}
              onClick={() => setDrawer(true)}
            >
              <Menu size={19} aria-hidden="true" />
            </button>
            <Brand />
            <span>{t(activeRoute?.[0] ?? "home")}</span>
          </header>
        )}
        <main className="content">
          <Outlet />
        </main>
      </div>
      {mobile && drawer && (
        <NavigationDrawer onClose={() => setDrawer(false)}>
          <Sidebar
            username={username}
            settings={settings.data}
            onLogout={() => {
              setDrawer(false);
              setConfirmLogout(true);
            }}
            onNavigate={() => setDrawer(false)}
          />
        </NavigationDrawer>
      )}
      {confirmLogout && (
        <ConfirmDialog
          title={t("logout")}
          message={t("logoutConfirmMessage")}
          variant="danger"
          confirmLabel={t("logout")}
          onClose={() => setConfirmLogout(false)}
          onConfirm={() => logout()}
        />
      )}
    </div>
  );
}
