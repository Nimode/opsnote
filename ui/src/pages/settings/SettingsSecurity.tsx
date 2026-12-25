import { useNavigate } from "react-router-dom";
import { Alert, Button, Card } from "antd";

import SettingsRecovery from "./SettingsRecovery";

export default function SettingsSecurity() {
  const navigate = useNavigate();

  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h2 className="mb-0!">安全设置</h2>
      </div>

      <Card className="mb-4!" title="本地运行安全策略">
        <Alert
          type="info"
          showIcon
          title="当前为本机单机使用模式"
          description="已关闭本机登录图形验证码、失败锁定、双因素验证、IP 白名单与访问审计限制；敏感凭据仍由独立主密钥加密存储在本地。"
        />
        <div className="mt-4">
          <Button onClick={() => navigate("/settings/account")}>修改登录账号与密码</Button>
        </div>
      </Card>

      <SettingsRecovery mode="key" />
    </>
  );
}
