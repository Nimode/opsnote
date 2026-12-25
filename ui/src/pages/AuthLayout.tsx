import { useTranslation } from "react-i18next";
import { Navigate, Outlet } from "react-router-dom";
import { Alert, Layout } from "antd";

import DesktopTitlebar from "@/components/DesktopTitlebar";
import Show from "@/components/Show";
import { getAuthStore } from "@/repository/admin";
import { isBrowserHappy } from "@/utils/browser";

const AuthLayout = () => {
  const { t } = useTranslation();

  const auth = getAuthStore();
  if (auth.isValid && auth.isSuperuser) {
    return <Navigate to="/" />;
  }

  return (
    <Layout className="h-dvh overflow-hidden bg-background text-foreground">
      <DesktopTitlebar />

      <Show when={!isBrowserHappy()}>
        <Alert banner closable showIcon title={t("common.text.happy_browser")} type="warning" />
      </Show>

      <div className="relative min-h-0 flex-1 overflow-y-auto">
        <Outlet />
      </div>
    </Layout>
  );
};

export default AuthLayout;
