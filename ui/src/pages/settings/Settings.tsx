import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { IconDatabaseCog, IconHeartRateMonitor, IconInfoCircle, IconPalette, IconPlugConnected, IconUserShield } from "@tabler/icons-react";
import { Menu } from "antd";

const Settings = () => {
  const location = useLocation();
  const navigate = useNavigate();

  const { t } = useTranslation();

  const menus = [
    ["account", "settings.account.tab", <IconUserShield size="1em" />],
    ["security", "安全设置", <IconUserShield size="1em" />],
    ["appearance", "settings.appearance.tab", <IconPalette size="1em" />],
    ["ssl-provider", "settings.sslprovider.tab", <IconPlugConnected size="1em" />],
    ["persistence", "settings.persistence.tab", <IconDatabaseCog size="1em" />],
    ["storage", "存储位置", <IconDatabaseCog size="1em" />],
    ["diagnostics", "settings.diagnostics.tab", <IconHeartRateMonitor size="1em" />],
    ["about", "关于", <IconInfoCircle size="1em" />],
  ] satisfies [string, string, React.ReactElement][];
  const menuKey = location.pathname.split("/")[2];
  useEffect(() => {
    const subpath = location.pathname.split("/")[2];
    if (!subpath) {
      navigate("/settings/account");
      return;
    }
  }, [location.pathname, navigate]);

  const handleMenuClick = ({ key }: { key: string }) => {
    navigate(`/settings/${key}`);
  };

  return (
    <div className="p-4 sm:px-6">
      <div className="container">
        <h1>{t("settings.page.heading")}</h1>
      </div>

      <div className="container">
        <div className="hidden select-none max-lg:block">
          <Menu
            style={{ background: "transparent", borderInlineEnd: "none" }}
            mode="horizontal"
            selectedKeys={[menuKey]}
            items={menus.map(([key, label, icon]) => ({
              key,
              label: t(label),
              icon: (
                <span className="anticon scale-125" role="img">
                  {icon}
                </span>
              ),
            }))}
            onClick={handleMenuClick}
          />
        </div>

        <div className="flex h-full min-w-0 justify-stretch gap-x-4 overflow-hidden">
          <div className="w-[256px] select-none max-lg:hidden">
            <Menu
              style={{ background: "transparent", borderInlineEnd: "none" }}
              mode="vertical"
              selectedKeys={[menuKey]}
              items={menus.map(([key, label, icon]) => ({
                key,
                label: t(label),
                icon: (
                  <span className="anticon scale-125" role="img">
                    {icon}
                  </span>
                ),
              }))}
              onClick={handleMenuClick}
            />
          </div>

          <div className="w-full min-w-0 flex-1">
            <div className="px-4 max-lg:px-0 max-lg:py-4">
              <Outlet />
            </div>
          </div>
        </div>
      </div>
    </div>
  );
};

export default Settings;
