import { useTranslation } from "react-i18next";
import { useSearchParams } from "react-router-dom";
import { Tabs } from "antd";

import BuiltinPresetList from "@/components/preset/BuiltinPresetList";
import Show from "@/components/Show";
import { getBuiltinNotifyTemplates, getBuiltinPostDeployTemplates } from "@/domain/preset-templates";

import PresetListNotifyTemplates from "./PresetListNotifyTemplates";
import PresetListScriptTemplates from "./PresetListScriptTemplates";

const PresetList = () => {
  const [searchParams, setSearchParams] = useSearchParams();

  const { t } = useTranslation();

  const tabKey = searchParams.get("usage") === "script" ? "script" : "notification";

  const handleTabChange = (key: string) => {
    const nextParams = new URLSearchParams(searchParams);
    nextParams.set("usage", key);
    setSearchParams(nextParams);
  };

  return (
    <div className="p-4 sm:px-6">
      <div className="container">
        <h1>{t("preset.page.heading")}</h1>
      </div>

      <div className="container">
        <Tabs
          className="-mt-2"
          activeKey={tabKey}
          items={[
            {
              key: "notification",
              label: t("preset.props.usage.notification"),
            },
            {
              key: "script",
              label: t("preset.props.usage.script"),
            },
          ]}
          size="large"
          onChange={handleTabChange}
        />

        <BuiltinPresetList key={tabKey} templates={tabKey === "notification" ? getBuiltinNotifyTemplates(t) : getBuiltinPostDeployTemplates(t)} />
        <div className="relative">
          <h2 className="mb-3 text-base!">{t("preset.dropdown.option_group.custom")}</h2>
          <Show>
            <Show.Case when={tabKey === "notification"}>
              <PresetListNotifyTemplates />
            </Show.Case>
            <Show.Case when={tabKey === "script"}>
              <PresetListScriptTemplates />
            </Show.Case>
          </Show>
        </div>
      </div>
    </div>
  );
};

export default PresetList;
