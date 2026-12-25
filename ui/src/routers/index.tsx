import { Navigate, createHashRouter } from "react-router-dom";

import AuthLayout from "@/pages/AuthLayout";
import ConsoleLayout from "@/pages/ConsoleLayout";
import ErrorLayout from "@/pages/ErrorLayout";

export const router = createHashRouter([
  {
    path: "/",
    element: <ConsoleLayout />,
    HydrateFallback: () => <div className="p-8 text-center">加载中…</div>,
    children: [
      {
        path: "/security/password",
        lazy: async () => ({ Component: (await import("@/pages/settings/RequiredPasswordChange")).default }),
      },
      {
        path: "/",
        lazy: async () => ({ Component: (await import("@/pages/dashboard/Dashboard")).default }),
      },
      {
        path: "/accesses",
        lazy: async () => ({ Component: (await import("@/pages/accesses/AccessList")).default }),
      },
      {
        path: "/accesses/new",
        lazy: async () => ({ Component: (await import("@/pages/accesses/AccessNew")).default }),
      },
      {
        path: "/certificates",
        lazy: async () => ({ Component: (await import("@/pages/certificates/CertificateList")).default }),
      },
      {
        path: "/certificates/request",
        element: <Navigate to="/workflows/new?template=certificate" replace />,
      },
      {
        path: "/certificate-requests",
        element: <Navigate to="/workflows/new?template=certificate" replace />,
      },
      {
        path: "/servers",
        lazy: async () => ({ Component: (await import("@/pages/servers/ServerList")).default }),
      },
      {
        path: "/websites",
        element: <Navigate to="/domains" replace />,
      },
      {
        path: "/domains",
        lazy: async () => ({ Component: (await import("@/pages/domains/DomainList")).default }),
      },
      {
        path: "/workflows",
        lazy: async () => ({ Component: (await import("@/pages/workflows/WorkflowList")).default }),
      },
      {
        path: "/workflows/new",
        lazy: async () => ({ Component: (await import("@/pages/workflows/WorkflowNew")).default }),
      },
      {
        path: "/workflows/:id",
        lazy: async () => ({ Component: (await import("@/pages/workflows/WorkflowDetail")).default }),
        children: [
          {
            path: "/workflows/:id/design",
            lazy: async () => ({ Component: (await import("@/pages/workflows/WorkflowDetailDesign")).default }),
          },
          {
            path: "/workflows/:id/runs",
            lazy: async () => ({ Component: (await import("@/pages/workflows/WorkflowDetailRuns")).default }),
          },
        ],
      },
      {
        path: "/presets",
        lazy: async () => ({ Component: (await import("@/pages/presets/PresetList")).default }),
      },
      {
        path: "/settings",
        lazy: async () => ({ Component: (await import("@/pages/settings/Settings")).default }),
        children: [
          {
            path: "/settings/security",
            lazy: async () => ({ Component: (await import("@/pages/settings/SettingsSecurity")).default }),
          },
          {
            path: "/settings/account",
            lazy: async () => ({ Component: (await import("@/pages/settings/SettingsAccount")).default }),
          },
          {
            path: "/settings/appearance",
            lazy: async () => ({ Component: (await import("@/pages/settings/SettingsAppearance")).default }),
          },
          {
            path: "/settings/ssl-provider",
            lazy: async () => ({ Component: (await import("@/pages/settings/SettingsSSLProvider")).default }),
          },
          {
            path: "/settings/persistence",
            lazy: async () => ({ Component: (await import("@/pages/settings/SettingsPersistence")).default }),
          },
          {
            path: "/settings/diagnostics",
            lazy: async () => ({ Component: (await import("@/pages/settings/SettingsDiagnostics")).default }),
          },
          {
            path: "/settings/storage",
            lazy: async () => ({ Component: (await import("@/pages/settings/SettingsStorage")).default }),
          },
          {
            path: "/settings/about",
            lazy: async () => ({ Component: (await import("@/pages/settings/SettingsAbout")).default }),
          },
        ],
      },
    ],
  },
  {
    path: "/login",
    element: <AuthLayout />,
    HydrateFallback: () => <div className="p-8 text-center">加载中…</div>,
    children: [
      {
        path: "/login",
        lazy: async () => ({ Component: (await import("@/pages/login/Login")).default }),
      },
    ],
  },
  {
    path: "*",
    element: (
      <ErrorLayout>
        <div className="flex min-h-full w-full flex-col items-center justify-center py-12">
          <div className="flex flex-wrap items-center justify-center gap-x-4 gap-y-2">
            <h1>404</h1>
            <h2>This page could not be found.</h2>
          </div>
        </div>
      </ErrorLayout>
    ),
  },
]);
