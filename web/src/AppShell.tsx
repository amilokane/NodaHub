import {
  ChevronsUpDown,
  Files,
  KeyRound,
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
  X,
} from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { NavLink, Navigate, Outlet, useLocation } from "react-router-dom";
import { type Admin, logout, useResource } from "./api";
import { Controls } from "./components/Controls";
import { Credentials } from "./components/Credentials";
import { Brand } from "./components/common";
import { Dialog, DropdownMenu } from "./components/ui";

const routes = [
  ["home", "/", LayoutDashboard],
  ["hosts", "/hosts", Server],
  ["nodes", "/inbounds", Network],
  ["certificates", "/certificates", ShieldCheck],
  ["users", "/users", Users],
  ["templates", "/templates", Files],
  ["settings", "/settings", Settings],
] as const;

function Sidebar({
  collapsed = false,
  mobile = false,
  username,
  onToggle,
  onNavigate,
  onPassword,
}: {
  collapsed?: boolean;
  mobile?: boolean;
  username: string;
  onToggle: () => void;
  onNavigate?: () => void;
  onPassword: () => void;
}) {
  const { t } = useTranslation();
  const toggleLabel = t(
    mobile ? "close" : collapsed ? "expandSidebar" : "collapseSidebar",
  );
  const ToggleIcon = mobile ? X : collapsed ? PanelLeftOpen : PanelLeftClose;
  return (
    <>
      <div className="sidebarHead">
        {!collapsed && <Brand />}
        <button
          type="button"
          className="shellIcon"
          aria-label={toggleLabel}
          title={toggleLabel}
          aria-expanded={mobile ? undefined : !collapsed}
          onClick={onToggle}
        >
          <ToggleIcon size={16} aria-hidden="true" />
        </button>
      </div>
      <nav className="sidebarNav" aria-label={t("menu")}>
        {routes.map(([label, url, Icon]) => (
          <NavLink
            to={url}
            end={url === "/"}
            key={url}
            title={collapsed ? t(label) : undefined}
            aria-label={collapsed ? t(label) : undefined}
            onClick={onNavigate}
          >
            <Icon size={16} aria-hidden="true" />
            {!collapsed && <span>{t(label)}</span>}
          </NavLink>
        ))}
      </nav>
      <div className="sidebarFooter">
        <div className="sidebarPreferences">
          {!collapsed && <span>{t("interfacePreferences")}</span>}
          <Controls />
        </div>
        <DropdownMenu
          title={t("accountMenu", { username })}
          label={
            <>
              <span className="accountAvatar" aria-hidden="true">
                {Array.from(username)[0]?.toUpperCase()}
              </span>
              {!collapsed && (
                <>
                  <span className="accountName">{username}</span>
                  <ChevronsUpDown size={14} aria-hidden="true" />
                </>
              )}
            </>
          }
        >
          <button type="button" onClick={onPassword}>
            <KeyRound size={15} aria-hidden="true" />
            {t("change")}
          </button>
          <button type="button" onClick={logout}>
            <LogOut size={15} aria-hidden="true" />
            {t("logout")}
          </button>
        </DropdownMenu>
      </div>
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
    const mobile = matchMedia("(max-width: 760px)");
    const onResize = () => {
      if (!mobile.matches) dialog?.close();
    };
    dialog?.showModal();
    mobile.addEventListener("change", onResize);
    return () => {
      mobile.removeEventListener("change", onResize);
      dialog?.close();
    };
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
  return localStorage.getItem("token") ? (
    <Shell />
  ) : (
    <Navigate to="/login" replace />
  );
}

function Shell() {
  const { t } = useTranslation();
  const me = useResource<Admin>("auth/me");
  const username = me.data?.username || t("defaultAdmin");
  const [collapsed, setCollapsed] = useState(
    () => localStorage.getItem("sidebarCollapsed") === "1",
  );
  const [drawer, setDrawer] = useState(false);
  const [password, setPassword] = useState(false);
  const { pathname } = useLocation();
  const activeRoute = routes.find(
    ([, url]) => pathname === url || pathname.startsWith(`${url}/`),
  );

  const openPassword = () => {
    setDrawer(false);
    setPassword(true);
  };
  return (
    <div className="shell">
      {!drawer && (
        <aside className={collapsed ? "sidebar collapsed" : "sidebar"}>
          <Sidebar
            collapsed={collapsed}
            username={username}
            onToggle={() => {
              localStorage.setItem("sidebarCollapsed", collapsed ? "0" : "1");
              setCollapsed(!collapsed);
            }}
            onPassword={openPassword}
          />
        </aside>
      )}
      <div className="shellBody">
        <header className="shellHeader">
          <button
            type="button"
            className="shellIcon drawerTrigger"
            aria-label={t("menu")}
            aria-haspopup="dialog"
            aria-expanded={drawer}
            onClick={() => setDrawer(true)}
          >
            <Menu size={18} aria-hidden="true" />
          </button>
          {t(activeRoute?.[0] ?? "home")}
        </header>
        <main className="content">
          <Outlet />
        </main>
      </div>
      {drawer && (
        <NavigationDrawer onClose={() => setDrawer(false)}>
          <Sidebar
            mobile
            username={username}
            onToggle={() => setDrawer(false)}
            onNavigate={() => setDrawer(false)}
            onPassword={openPassword}
          />
        </NavigationDrawer>
      )}
      {password && (
        <Dialog title={t("change")} onClose={() => setPassword(false)}>
          <Credentials done={() => setPassword(false)} />
        </Dialog>
      )}
    </div>
  );
}
