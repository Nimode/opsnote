import { memo, useCallback, useState } from "react";
import { useTranslation } from "react-i18next";
import { Navigate, Outlet, useLocation, useNavigate } from "react-router-dom";
import {
  IconBrandGithub,
  IconCertificate,
  IconCodeDots,
  IconFingerprint,
  IconHierarchy3,
  IconHome,
  IconLayoutSidebarLeftCollapse,
  IconLayoutSidebarRightCollapse,
  IconMenu2,
  IconPower,
  IconServer,
  IconSettings,
  IconUserCircle,
  IconWorld,
} from "@tabler/icons-react";
import { useRequest } from "ahooks";
import { Alert, Button, Drawer, Layout, Menu, type MenuProps, theme } from "antd";
import { getSecurityStatus } from "@/api/security";

import AppLocale from "@/components/AppLocale";
import Show from "@/components/Show";
import { APP_REPO_URL } from "@/domain/app";
import { useTriggerElement } from "@/hooks";
import { getAuthStore } from "@/repository/admin";
import { isBrowserHappy } from "@/utils/browser";
import { displayIdentity } from "@/utils/identity";
import { withBasePath } from "@/utils/url";

const ConsoleLayout = () => {
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { token: themeToken } = theme.useToken();

  const [siderCollapsed, setSiderCollapsed] = useState(false);

  const handleLogoutClick = () => {
    auth.clear();
    navigate("/login");
  };

  const handleGitHubClick = () => {
    window.open(APP_REPO_URL, "_blank");
  };

  const auth = getAuthStore();
  const location = useLocation();
  const security = useRequest(getSecurityStatus, { ready: auth.isValid, refreshDeps: [auth.token] });
  if (!auth.isValid || !auth.isSuperuser) {
    return <Navigate to="/login" />;
  }
  if (security.loading || (!security.data && !security.error)) return <div className="p-6">正在验证会话…</div>;
  if (security.error)
    return (
      <div className="p-6">
        会话校验失败，请重新登录。<Button onClick={handleLogoutClick}>重新登录</Button>
      </div>
    );
  if (security.data?.mustChangePassword && location.pathname !== "/security/password") return <Navigate to="/security/password" replace />;

  return (
    <Layout className="h-dvh bg-background text-foreground">
      <Show when={!isBrowserHappy()}>
        <Alert banner closable showIcon title={t("common.text.happy_browser")} type="warning" />
      </Show>

      <Layout className="min-h-0 flex-1" hasSider>
        <Layout.Sider
          className="group/sider z-20 h-full border-r bg-background max-md:static max-md:hidden"
          style={{ borderColor: themeToken.colorBorderSecondary }}
          theme="light"
          width={siderCollapsed ? 81 : 256}
        >
          <div className="flex size-full flex-col items-center justify-between overflow-hidden select-none">
            <div className="w-full px-2">
              <SiderMenu collapsed={siderCollapsed} />
            </div>
            <div className="w-full px-2 pb-2">
              <div
                className="mb-1 flex cursor-pointer items-center gap-2 overflow-hidden rounded-md px-4 py-2 hover:bg-gray-100 dark:hover:bg-gray-800"
                title={displayIdentity(auth.record?.email)}
                onClick={() => navigate("/settings/account")}
              >
                <span className="anticon shrink-0 scale-125 text-gray-500" role="img">
                  <IconUserCircle size="1em" />
                </span>
                <Show when={!siderCollapsed}>
                  <div className="flex min-w-0 flex-col leading-tight">
                    <span className="truncate text-xs text-gray-500">当前账户</span>
                    <span className="truncate text-sm font-medium">{displayIdentity(auth.record?.email) || "—"}</span>
                  </div>
                </Show>
              </div>
              <Menu
                style={{ background: "transparent", borderInlineEnd: "none" }}
                inlineCollapsed={siderCollapsed}
                items={[
                  {
                    key: "logout",
                    danger: true,
                    icon: (
                      <span className="anticon scale-125" role="img">
                        <IconPower size="1em" />
                      </span>
                    ),
                    label: t("common.menu.logout"),
                    onClick: handleLogoutClick,
                  },
                ]}
                mode="vertical"
                selectable={false}
              />
            </div>
          </div>
          <div className="absolute top-1/2 right-0 translate-x-1/2 -translate-y-1/2 opacity-0 transition-opacity group-hover/sider:opacity-100 max-lg:opacity-100">
            <Button
              className="bg-background shadow-sm"
              icon={
                siderCollapsed ? (
                  <IconLayoutSidebarRightCollapse size="1.5em" stroke="1.25" color="#999" />
                ) : (
                  <IconLayoutSidebarLeftCollapse size="1.5em" stroke="1.25" color="#999" />
                )
              }
              shape="circle"
              type="text"
              onClick={() => setSiderCollapsed(!siderCollapsed)}
            />
          </div>
        </Layout.Sider>

        <Layout className="flex min-w-0 flex-1 flex-col overflow-hidden">
          <Layout.Header
            className="relative border-b shadow-sm md:hidden"
            style={{
              padding: 0,
              borderBottomColor: themeToken.colorBorderSecondary,
            }}
          >
            <div className="absolute inset-0 z-0">
              <div
                className="size-full"
                style={{
                  backgroundImage:
                    "linear-gradient(rgba(255, 255, 255, 0.063) 1px, transparent 1px), linear-gradient(90deg, rgba(255, 255, 255, 0.063) 1px, transparent 1px)",
                  backgroundSize: "20px 20px",
                }}
              >
                <div className="size-full backdrop-blur-[1px]"></div>
              </div>
            </div>
            <div className="relative z-1 flex size-full items-center justify-between gap-2 overflow-hidden px-3 sm:px-4">
              <div className="flex min-w-0 items-center gap-2.5 sm:gap-3">
                <SiderMenuDrawer trigger={<Button icon={<IconMenu2 size="1.25em" stroke="1.25" />} />} />
                <img src={withBasePath("/logo.svg")} className="size-7 shrink-0" />
                <span className="truncate text-base font-semibold">运维手记</span>
              </div>
              <div className="flex shrink-0 items-center justify-end gap-2 sm:gap-3">
                <AppLocale.Dropdown>
                  <Button icon={<AppLocale.Icon size="1.25em" stroke="1.25" />} />
                </AppLocale.Dropdown>
                <Button icon={<IconBrandGithub size="1.25em" stroke="1.25" />} onClick={handleGitHubClick} />
                <Button danger icon={<IconPower size="1.25em" stroke="1.25" />} onClick={handleLogoutClick} />
              </div>
            </div>
          </Layout.Header>

          <Layout.Content className="relative min-w-0 flex-1 overflow-x-hidden overflow-y-auto">
            <Outlet />
          </Layout.Content>
        </Layout>
      </Layout>
    </Layout>
  );
};

const SiderMenu = memo(({ collapsed, onSelect }: { collapsed?: boolean; onSelect?: (key: string) => void }) => {
  const location = useLocation();
  const navigate = useNavigate();

  const { t } = useTranslation();

  const MENU_KEY_HOME = "/";
  const MENU_KEY_WORKFLOWS = "/workflows";
  const MENU_KEY_CERTIFICATES = "/certificates";
  const MENU_KEY_SERVERS = "/servers";
  const MENU_KEY_WEBSITES = "/domains";
  const MENU_KEY_ACCESSES = "/accesses";
  const MENU_KEY_PRESETS = "/presets";
  const MENU_KEY_SETTINGS = "/settings";
  const menuItems: Required<MenuProps>["items"] = (
    [
      [MENU_KEY_HOME, "dashboard.page.heading", <IconHome size="1em" />],
      [MENU_KEY_WEBSITES, "域名", <IconWorld size="1em" />],
      [MENU_KEY_SERVERS, "服务器", <IconServer size="1em" />],
      [MENU_KEY_CERTIFICATES, "certificate.page.heading", <IconCertificate size="1em" />],
      [MENU_KEY_WORKFLOWS, "workflow.page.heading", <IconHierarchy3 size="1em" />],
      [MENU_KEY_ACCESSES, "access.page.heading", <IconFingerprint size="1em" />],
      [MENU_KEY_PRESETS, "preset.page.heading", <IconCodeDots size="1em" />],
      [MENU_KEY_SETTINGS, "settings.page.heading", <IconSettings size="1em" />],
    ] satisfies Array<[string, string, React.ReactNode]>
  ).map(([key, label, icon]) => {
    return {
      key: key,
      icon: (
        <span className="anticon scale-125" role="img">
          {icon}
        </span>
      ),
      label: t(label),
      onClick: () => {
        navigate(key);
        onSelect?.(key);
      },
    };
  });

  const getActiveMenuItem = () => {
    const item =
      menuItems.find((item) => item!.key === location.pathname) ??
      menuItems.find((item) => item!.key !== MENU_KEY_HOME && location.pathname.startsWith(item!.key as string));
    return item;
  };

  const menuSelectedKey = getActiveMenuItem()?.key as string | undefined;

  return (
    <>
      <div className="h-[64px] w-full overflow-hidden px-4 py-2 max-md:py-0">
        <div className="flex size-full items-center justify-around gap-2">
          <img src={withBasePath("/logo.svg")} className="size-[36px]" />
          <Show when={!collapsed}>
            <span className="w-[81px] truncate text-base leading-[64px] font-semibold">运维手记</span>
          </Show>
        </div>
      </div>
      <div className="w-full grow overflow-x-hidden overflow-y-auto">
        <Menu
          style={{ background: "transparent", borderInlineEnd: "none" }}
          inlineCollapsed={collapsed}
          items={menuItems}
          mode="vertical"
          selectedKeys={menuSelectedKey ? [menuSelectedKey] : []}
          onSelect={({ key }) => {
            navigate(key);
          }}
        />
      </div>
    </>
  );
});

const SiderMenuDrawer = memo(({ trigger }: { trigger: React.ReactNode }) => {
  const { token: themeToken } = theme.useToken();

  const [siderOpen, setSiderOpen] = useState(false);

  const triggerEl = useTriggerElement(trigger, { onClick: () => setSiderOpen(true) });

  const handleMenuSelect = useCallback(() => {
    setSiderOpen(false);
  }, []);

  return (
    <>
      {triggerEl}

      <Drawer
        closable={false}
        destroyOnHidden
        open={siderOpen}
        placement="left"
        size={260}
        styles={{
          wrapper: { maxWidth: "85vw" },
          section: { paddingTop: themeToken.paddingSM, paddingBottom: themeToken.paddingSM },
          body: { padding: 0 },
        }}
        onClose={() => setSiderOpen(false)}
      >
        <SiderMenu onSelect={handleMenuSelect} />
      </Drawer>
    </>
  );
});

export default ConsoleLayout;
