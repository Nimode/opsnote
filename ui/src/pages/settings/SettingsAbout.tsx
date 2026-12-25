import { IconBook, IconBrandGithub, IconMessageChatbot } from "@tabler/icons-react";
import { Button, Card, Descriptions, Space, Tag, Typography } from "antd";

import { APP_DOCUMENT_URL, APP_REPO_URL, APP_VERSION } from "@/domain/app";
import { isTauriDesktop } from "@/utils/desktop";
import { withBasePath } from "@/utils/url";

const SettingsAbout = () => {
  const inDesktop = isTauriDesktop();

  return (
    <>
      <div className="mb-4">
        <h2 className="mb-0!">关于 OpsNote</h2>
      </div>

      <Card className="mb-4! md:max-w-180">
        <div className="flex flex-wrap items-center gap-4">
          <img src={withBasePath("/logo.svg")} className="size-12 shrink-0" alt="OpsNote" />
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-lg font-semibold">OpsNote 运维手记</span>
              <Tag color="orange">{APP_VERSION}</Tag>
              {inDesktop && <Tag color="blue">Windows 桌面版</Tag>}
            </div>
            <Typography.Paragraph className="mt-1 mb-0! text-sm text-stone-500 dark:text-stone-400">
              本地优先的 SSL 证书自动化与服务器/域名台账管理工具（基于 Certimate 开源项目二次开发，遵循 MIT 协议）。
            </Typography.Paragraph>
          </div>
        </div>

        <Descriptions
          className="mt-4"
          column={1}
          size="small"
          items={[
            { key: "license", label: "开源协议", children: "MIT License" },
            { key: "repo", label: "项目仓库", children: APP_REPO_URL },
          ]}
        />

        <Space wrap className="mt-4">
          <Button icon={<IconBook size="1.1em" />} onClick={() => window.open(APP_DOCUMENT_URL, "_blank")}>
            项目说明
          </Button>
          <Button icon={<IconBrandGithub size="1.1em" />} onClick={() => window.open(APP_REPO_URL, "_blank")}>
            GitHub 仓库
          </Button>
          <Button icon={<IconMessageChatbot size="1.1em" />} onClick={() => window.open(`${APP_REPO_URL}/issues`, "_blank")}>
            问题反馈
          </Button>
        </Space>
      </Card>
    </>
  );
};

export default SettingsAbout;
