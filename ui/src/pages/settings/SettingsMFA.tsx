import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useCountDown, useRequest } from "ahooks";
import { Alert, App, Button, Card, Checkbox, Col, Collapse, Form, Input, InputNumber, Row, Select, Space, Switch, Tag } from "antd";

import { type SystemSMTP, confirmMFA, getMFASettings, saveSystemSMTP, sendMFATest } from "@/api/security";
import { getAuthStore } from "@/repository/admin";
import { unwrapErrMsg } from "@/utils/error";

type SMTPForm = Omit<SystemSMTP, "hasPassword"> & { password?: string; clearPassword?: boolean; currentPassword: string };
type MFAForm = { email: string; currentPassword: string; code: string };

export default function SettingsMFA({ onChange }: { onChange: () => void }) {
  const { message, notification } = App.useApp();
  const navigate = useNavigate();
  const [smtpForm] = Form.useForm<SMTPForm>();
  const [mfaForm] = Form.useForm<MFAForm>();
  const [busy, setBusy] = useState(false);
  const [challenge, setChallenge] = useState<{ id: string; email: string }>();
  const [resendAt, setResendAt] = useState<number>();
  const [countdown] = useCountDown({ targetDate: resendAt });
  const settings = useRequest(getMFASettings, {
    onSuccess: (value) => {
      smtpForm.setFieldsValue({
        ...value.smtp,
        port: value.smtp.port || 465,
        authMethod: value.smtp.authMethod || "PLAIN",
        password: "",
        clearPassword: false,
        currentPassword: "",
      });
      mfaForm.setFieldsValue({ email: value.email.endsWith("@opsnote.local") ? "" : value.email, currentPassword: "", code: "" });
      setChallenge(undefined);
    },
  });
  const report = (error: unknown) => {
    if (error && typeof error === "object" && "errorFields" in error) return;
    notification.error({ title: "安全设置操作失败", description: unwrapErrMsg(error) });
  };
  const save = async () => {
    setBusy(true);
    try {
      const values = await smtpForm.validateFields();
      await saveSystemSMTP(values);
      smtpForm.setFieldsValue({ password: "", currentPassword: "", clearPassword: false });
      setChallenge(undefined);
      message.success("系统邮件配置已保存，请发送测试验证码确认收信");
      onChange();
      await settings.refreshAsync().catch(() => message.warning("配置已保存，请刷新查看状态"));
    } catch (error) {
      report(error);
    } finally {
      setBusy(false);
    }
  };
  const send = async () => {
    setBusy(true);
    try {
      const values = await mfaForm.validateFields(["email", "currentPassword"]);
      const result = await sendMFATest({
        email: values.email,
        currentPassword: values.currentPassword,
        purpose: settings.data!.mfaEnabled ? "disable" : "enable",
      });
      setChallenge({ id: result.challengeId, email: result.email });
      setResendAt(Date.now() + result.resendAfter * 1000);
      mfaForm.setFieldValue("code", "");
      message.success("验证邮件已发送，请检查收件箱或垃圾邮件");
    } catch (error) {
      report(error);
    } finally {
      setBusy(false);
    }
  };
  const confirm = async () => {
    setBusy(true);
    try {
      const values = await mfaForm.validateFields();
      const result = await confirmMFA({ challengeId: challenge!.id, code: values.code, currentPassword: values.currentPassword });
      mfaForm.resetFields();
      smtpForm.resetFields();
      getAuthStore().clear();
      message.success(`${result.mfaEnabled ? "MFA 已启用" : "MFA 已关闭"}，请使用 ${result.email} 重新登录`);
      navigate("/login", { replace: true });
    } catch (error) {
      report(error);
    } finally {
      setBusy(false);
    }
  };
  const enabled = settings.data?.mfaEnabled ?? false;
  return (
    <Card
      className="mb-4!"
      title="MFA 与系统认证邮件"
      loading={settings.loading && !settings.data}
      extra={settings.data && <Tag color={enabled ? "success" : "default"}>{enabled ? "MFA 已启用" : "MFA 未启用"}</Tag>}
    >
      {settings.error && (
        <Alert
          className="mb-4"
          type="error"
          showIcon
          title="配置读取失败"
          description={unwrapErrMsg(settings.error)}
          action={<Button onClick={() => void settings.refreshAsync().catch(() => undefined)}>重试</Button>}
        />
      )}
      {settings.data && (
        <>
          <Alert
            className="mb-4"
            type="info"
            showIcon
            title="先保存系统邮件，再验证收信并启用 MFA"
            description={`当前登录账号：${settings.data.email}。启用时将切换为下方已验证的收信邮箱，之后使用该邮箱登录。配置用于登录认证邮件，与工作流通知邮件分开。`}
          />
          <Collapse
            className="mb-4!"
            items={[
              {
                key: "smtp",
                forceRender: true,
                label: "系统认证邮件（SMTP）配置",
                extra: <Tag color={settings.data.smtp.enabled ? "success" : "default"}>{settings.data.smtp.enabled ? "已配置" : "未配置"}</Tag>,
                children: (
                  <Form name="systemSMTP" form={smtpForm} layout="vertical" disabled={busy || enabled} autoComplete="off">
                    <Form.Item label="启用系统 SMTP" name="enabled" valuePropName="checked">
                      <Switch />
                    </Form.Item>
                    <Row gutter={16}>
                      <Col xs={24} md={16}>
                        <Form.Item name="host" label="SMTP 服务器" rules={[{ required: true, message: "请输入 SMTP 服务器" }]}>
                          <Input placeholder="例如 smtp.example.com" maxLength={253} />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={8}>
                        <Form.Item name="port" label="端口" rules={[{ required: true }]}>
                          <InputNumber min={1} max={65535} className="w-full!" />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={12}>
                        <Form.Item
                          name="tls"
                          label="连接加密"
                          rules={[{ required: true }]}
                          getValueProps={(value: boolean) => ({ value: value ? "tls" : "starttls" })}
                          getValueFromEvent={(value: string) => value === "tls"}
                        >
                          <Select
                            options={[
                              { value: "tls", label: "TLS 直连（常用端口 465）" },
                              { value: "starttls", label: "STARTTLS（常用端口 587）" },
                            ]}
                          />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={12}>
                        <Form.Item name="authMethod" label="认证方式">
                          <Select
                            options={[
                              { value: "PLAIN", label: "PLAIN" },
                              { value: "LOGIN", label: "LOGIN" },
                            ]}
                          />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={12}>
                        <Form.Item name="username" label="发信账号">
                          <Input maxLength={254} />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={12}>
                        <Form.Item name="password" label="SMTP 授权码 / 密码">
                          <Input.Password autoComplete="new-password" maxLength={4096} />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={12}>
                        <Form.Item name="senderAddress" label="发件邮箱" rules={[{ required: true, type: "email", message: "请输入有效发件邮箱" }]}>
                          <Input maxLength={254} />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={12}>
                        <Form.Item name="senderName" label="发件人名称">
                          <Input placeholder="OpsNote" maxLength={128} />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={12}>
                        <Form.Item name="localName" label="HELO 名称（选填）">
                          <Input maxLength={253} />
                        </Form.Item>
                      </Col>
                      <Col xs={24} md={12}>
                        <Form.Item name="currentPassword" label="当前管理员密码" rules={[{ required: true, message: "请输入当前管理员密码" }]}>
                          <Input.Password autoComplete="current-password" maxLength={256} />
                        </Form.Item>
                      </Col>
                    </Row>
                    <Form.Item name="clearPassword" valuePropName="checked">
                      <Checkbox>清除已保存的 SMTP 授权码（仅用于无需认证的邮件服务器）</Checkbox>
                    </Form.Item>
                    <Button loading={busy} onClick={() => void save()}>
                      保存邮件设置
                    </Button>
                  </Form>
                ),
              },
            ]}
          />
          {enabled && (
            <Alert
              className="mt-4"
              type="info"
              showIcon
              title="邮件配置已锁定"
              description="修改 SMTP 或登录邮箱前，请先用下方邮件验证码关闭 MFA，修改后重新验证并开启。"
            />
          )}
          <div className="mt-6">
            <h3>{enabled ? "验证并关闭 MFA" : "测试收信并启用 MFA"}</h3>
            <Form
              name="mfaSetup"
              form={mfaForm}
              layout="vertical"
              disabled={busy}
              autoComplete="off"
              onValuesChange={(changed) => {
                if ("email" in changed) setChallenge(undefined);
              }}
            >
              <Row gutter={16}>
                <Col xs={24} md={12}>
                  <Form.Item
                    name="email"
                    label={enabled ? "当前收信邮箱" : "管理员收信邮箱（启用后作为登录账号）"}
                    rules={[{ required: true, type: "email", message: "请输入真实收信邮箱" }]}
                  >
                    <Input readOnly={enabled} maxLength={254} />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <Form.Item name="currentPassword" label="当前管理员密码" rules={[{ required: true, message: "请输入当前管理员密码" }]}>
                    <Input.Password autoComplete="current-password" maxLength={256} />
                  </Form.Item>
                </Col>
              </Row>
              <Space wrap className="mb-4">
                <Button loading={busy} disabled={!settings.data.smtp.enabled || countdown > 0} onClick={() => void send()}>
                  {countdown > 0 ? `${Math.ceil(countdown / 1000)} 秒后可重发` : "发送测试验证码"}
                </Button>
              </Space>
              {challenge && (
                <>
                  <Alert
                    className="mb-4"
                    type="success"
                    showIcon
                    title={`验证邮件已发至 ${challenge.email}`}
                    description="请输入邮件中的 6 位验证码，有效期 10 分钟；连续错误 5 次后需重新发送。"
                  />
                  <Form.Item name="code" label="邮件验证码" rules={[{ required: true, pattern: /^\d{6}$/, message: "请输入 6 位邮件验证码" }]}>
                    <Input inputMode="numeric" autoComplete="one-time-code" maxLength={6} />
                  </Form.Item>
                  <Button type="primary" danger={enabled} loading={busy} onClick={() => void confirm()}>
                    {enabled ? "验证并关闭 MFA" : "验证并启用 MFA"}
                  </Button>
                </>
              )}
            </Form>
            <p className="mt-4 text-sm text-gray-500">
              启停 MFA 会退出所有管理员会话，需要重新登录。启用后需输入密码、图形验证码和邮件验证码；收信故障可通过服务器控制台恢复。
            </p>
          </div>
        </>
      )}
    </Card>
  );
}
