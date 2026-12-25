import { useState } from "react";
import { useRequest } from "ahooks";
import { Alert, App, Button, Card, Descriptions, Form, Input, Space, Switch, Tag } from "antd";

import { getLoginProtection, getNetworkSecurity, saveNetworkSecurity } from "@/api/security";
import { unwrapErrMsg } from "@/utils/error";
import SettingsIPRecords from "./SettingsIPRecords";
import SettingsMFA from "./SettingsMFA";
import SettingsRecovery from "./SettingsRecovery";

interface NetworkForm {
  enabled: boolean;
  allowedIPs: string;
  trustedProxies: string;
}
const splitIPs = (text: string) => [
  ...new Set(
    text
      .split(/[\s,，;；]+/)
      .map((s) => s.trim())
      .filter(Boolean)
  ),
];

export default function SettingsSecurity() {
  const { message, notification } = App.useApp();
  const [form] = Form.useForm<NetworkForm>();
  const [saving, setSaving] = useState(false);
  const network = useRequest(getNetworkSecurity, {
    onSuccess: (value) =>
      form.setFieldsValue({
        enabled: value.policy.enabled,
        allowedIPs: value.policy.allowedIPs.join("\n"),
        trustedProxies: value.policy.trustedProxies.join("\n"),
      }),
  });
  const protection = useRequest(getLoginProtection);
  const save = async (values: NetworkForm) => {
    setSaving(true);
    try {
      await saveNetworkSecurity({
        enabled: values.enabled,
        allowedIPs: splitIPs(values.allowedIPs || ""),
        trustedProxies: splitIPs(values.trustedProxies || ""),
      });
      message.success("安全设置已保存并生效");
      await network.refreshAsync().catch(() => message.warning("设置已保存，信息刷新失败，请稍后刷新"));
    } catch (error) {
      notification.error({ title: "安全设置保存失败", description: unwrapErrMsg(error) });
    } finally {
      setSaving(false);
    }
  };
  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h2 className="mb-0!">安全设置</h2>
        <Button disabled={saving} loading={network.loading} onClick={() => void network.refreshAsync().catch(() => undefined)}>
          刷新信息
        </Button>
      </div>
      {(network.error || protection.error) && (
        <Alert className="mb-4" type="error" showIcon title="安全信息读取失败" description={unwrapErrMsg(network.error || protection.error)} />
      )}
      <Card className="mb-4!" title="登录保护" loading={protection.loading}>
        {protection.data && (
          <Descriptions
            column={1}
            size="small"
            items={[
              { key: "counter", label: "账号失败保护", children: "5 次失败后进入冷却，记录持久保存，重启不清零" },
              {
                key: "concurrency",
                label: "密码校验并发",
                children: `每账号 ${protection.data.accountConcurrency} 个，全局最多 ${protection.data.globalConcurrency} 个`,
              },
              {
                key: "registration",
                label: "普通用户公开注册",
                children: (
                  <Tag color={protection.data.publicRegistrationEnabled ? "warning" : "success"}>
                    {protection.data.publicRegistrationEnabled ? "已开启" : "已关闭"}
                  </Tag>
                ),
              },
              {
                key: "mfa",
                label: "邮件多因素认证",
                children: <Tag color={protection.data.mfaEnabled ? "success" : "warning"}>{protection.data.mfaEnabled ? "已开启" : "未开启"}</Tag>,
              },
            ]}
          />
        )}
        {protection.data && !protection.data.mfaEnabled && (
          <Alert
            className="mt-4"
            type="info"
            showIcon
            title="邮件 MFA 需要真实邮箱和 SMTP，也可直接使用手机验证器"
            description={`管理员邮箱：${protection.data.emailConfigured ? "已设置" : "需设置真实收信邮箱"}；SMTP：${protection.data.smtpConfigured ? "已配置，请确认邮件可正常接收" : "尚未配置"}。完成收信配置后再启用 MFA。`}
          />
        )}
      </Card>
      <SettingsRecovery />
      <SettingsMFA onChange={() => void protection.refreshAsync().catch(() => undefined)} />
      <SettingsIPRecords />
      <Card className="mt-4!" title="IP 访问白名单" loading={network.loading && !network.data}>
        {network.data && (
          <>
            <Descriptions
              className="mb-4"
              column={1}
              size="small"
              items={[
                {
                  key: "status",
                  label: "当前限制",
                  children: <Tag color={network.data.policy.enabled ? "success" : "default"}>{network.data.policy.enabled ? "已启用" : "未启用"}</Tag>,
                },
                { key: "client", label: "当前客户端 IP", children: network.data.currentIP },
                { key: "peer", label: "直接连接来源", children: network.data.peerIP },
              ]}
            />
            <Alert
              className="mb-4"
              type="info"
              showIcon
              title="默认关闭，保存时可按需启用"
              description="启用后只有允许的地址能访问登录及业务接口。保存前会检查当前客户端仍可访问，避免锁定管理入口。"
            />
            <Form form={form} layout="vertical" disabled={saving} onFinish={(values) => void save(values)}>
              <Form.Item name="enabled" label="启用 IP 访问限制" valuePropName="checked">
                <Switch />
              </Form.Item>
              <Form.Item name="allowedIPs" label="允许的 IP 或 CIDR 网段">
                <Input.TextArea
                  rows={4}
                  placeholder="127.0.0.1&#10;::1"
                />
              </Form.Item>
              <Space className="mb-4">
                <Button
                  onClick={() =>
                    form.setFieldValue("allowedIPs", [...new Set([...splitIPs(form.getFieldValue("allowedIPs") || ""), network.data!.currentIP])].join("\n"))
                  }
                >
                  加入当前 IP
                </Button>
              </Space>
              <Form.Item name="trustedProxies" label="可信反向代理 IP 或网段">
                <Input.TextArea rows={3} placeholder="例如反向代理地址 127.0.0.1" />
              </Form.Item>
              <Alert
                className="mb-4"
                type="warning"
                showIcon
                title="反向代理必须正确传递客户端 IP"
                description="未配置可信代理时，系统按直接连接来源判断；若连接来自代理，只能看到代理 IP。生产环境还应通过防火墙或 VPN 限制入口。"
              />
              <Button type="primary" htmlType="submit" loading={saving}>
                保存安全设置
              </Button>
            </Form>
          </>
        )}
      </Card>
    </>
  );
}
