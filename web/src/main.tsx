import "./i18n";
import "@fontsource-variable/geist";
import "./styles.css";
import { QueryClientProvider } from "@tanstack/react-query";
import { Suspense, lazy } from "react";
import { createRoot } from "react-dom/client";
import {
  BrowserRouter,
  Navigate,
  Route,
  Routes,
  useLocation,
  useParams,
} from "react-router-dom";
import { Toaster } from "sonner";
import { client } from "./api";
import { appBase } from "./appPath";
import { Skeleton } from "./components/ui";
const Login = lazy(() => import("./pages/LoginPage"));
const Shell = lazy(() => import("./AppShell"));
const Dashboard = lazy(() => import("./pages/DashboardPage"));
const Inbounds = lazy(() => import("./pages/InboundsPage"));
function LegacyHost() {
  const { id } = useParams();
  const { search, hash } = useLocation();
  return (
    <Navigate
      replace
      to={{ pathname: id ? `/hosts/${id}` : "/hosts", search, hash }}
    />
  );
}
const Nodes = lazy(() => import("./pages/NodesPage"));
const NodeDetail = lazy(() => import("./pages/NodeDetailPage"));
const Settings = lazy(() => import("./pages/SettingsPage"));
const Certificates = lazy(() => import("./pages/CertificatesPage"));
const Users = lazy(() => import("./pages/UsersPage"));
const Templates = lazy(() => import("./pages/TemplatesPage"));
const Portal = lazy(() => import("./pages/SubPortalPage"));
const root = document.getElementById("root");
if (root)
  createRoot(root).render(
    <QueryClientProvider client={client}>
      <BrowserRouter basename={appBase || "/"}>
        <Suspense fallback={<Skeleton />}>
          <Routes>
            <Route path="/login" element={<Login />} />
            <Route element={<Shell />}>
              <Route index element={<Dashboard />} />
              <Route path="nodes" element={<LegacyHost />} />
              <Route path="nodes/:id" element={<LegacyHost />} />
              <Route path="inbounds" element={<Inbounds />} />
              <Route path="hosts" element={<Nodes />} />
              <Route path="hosts/:id" element={<NodeDetail />} />
              <Route path="settings" element={<Settings />} />
              <Route path="certificates" element={<Certificates />} />
              <Route path="users" element={<Users />} />
              <Route path="templates" element={<Templates />} />
            </Route>
            <Route path="*" element={<Portal />} />
          </Routes>
        </Suspense>
      </BrowserRouter>
      <Toaster />
    </QueryClientProvider>,
  );
