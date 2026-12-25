import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useRequest } from "ahooks";
import { Alert, App, Button, Card, Descriptions, Form, Input, Modal, QRCode, Space, Tag, Typography } from "antd";

import { get, post } from "@/api/_api";
import { getAuthStore } from "@/repository/admin";
import { isTauriDesktop, openDesktopDir } from "@/utils/desktop";
import { unwrapErrMsg } from "@/utils/error";

type Status = {
  key: { fingerprint: string; exported: number; verified: number };
  healthy: boolean;
  path: string;
  totp: boolean;
  anyTotp: boolean;
  remaining: number;
  email: boolean;
};
type Fields = { currentPassword: string; recoveryPassword?: string; confirm?: string; code?: string };
const actions = {
  export: "导出加密恢复包",
  verify: "验证恢复包",
  start: "绑定手机验证器",
  enable: "确认启用验证器",
  disable: "关闭手机验证器",
  renew: "重新生成恢复码",
};
type Action = keyof typeof actions;
const when = (t: number) => (t ? new Date(t).toLocaleString() : "暂无记录");

export default function SettingsRecovery({ mode = "all" }: { mode?: "all" | "key" | "totp" }) {
  const inDesktop = isTauriDesktop();
  const status = useRequest(async () => (await get<Status>({ url: "/api/security/key/status" })).data!);
  const s = status.data;
  const navigate = useNavigate();
  const { message } = App.useApp();
  const [form] = Form.useForm<Fields>();
  const [action, setAction] = useState<Action>();
  const [pair, setPair] = useState<{ uri: string; secret: string }>();
  const [bundle, setBundle] = useState<File>();
  const [mail, setMail] = useState<string>();
  const [codes, setCodes] = useState<string[]>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const close = () => {
    form.resetFields();
    setAction(undefined);
    setPair(undefined);
    setBundle(undefined);
    setMail(undefined);
    setError("");
  };
  const logout = () => {
    setCodes(undefined);
    getAuthStore().clear();
    navigate("/login", { replace: true });
  };
  const send = async () => {
    setBusy(true);
    try {
      const { currentPassword } = await form.validateFields(["currentPassword"]);
      const result = await post<{ challengeId: string }>({ url: "/api/security/mfa/test", body: { purpose: "export", currentPassword } });
      setMail(result.data!.challengeId);
      setError("");
      message.success("请查收管理员邮箱的验证码");
    } catch (err) {
      setError(unwrapErrMsg(err));
    } finally {
      setBusy(false);
    }
  };
  const submit = async (values: Fields) => {
    if (!action) return;
    setBusy(true);
    setError("");
    try {
      const { currentPassword, recoveryPassword, code } = values;
      if (action === "start") {
        const result = await post<{ uri: string; secret: string }>({ url: "/api/security/totp/start", body: { currentPassword } });
        setPair(result.data!);
        setAction("enable");
      } else if (action === "export" || action === "verify") {
        if (action === "verify" && (!bundle || bundle.size > 4096)) throw new Error("请选择有效的 .opsk 恢复包");
        const result = await post<{ bundle?: string }>({
          url: "/api/security/key/" + action,
          body: { currentPassword, recoveryPassword, code, challengeId: mail, bundle: await bundle?.text() },
        });
        if (action === "export") {
          const url = URL.createObjectURL(new Blob([result.data!.bundle!], { type: "application/octet-stream" }));
          const link = document.createElement("a");
          link.href = url;
          link.download = "opsnote-key-" + s?.key.fingerprint + "-" + Date.now() + ".opsk";
          link.click();
          setTimeout(() => URL.revokeObjectURL(url), 30000);
          message.success("已生成恢复包。请异地保存并使用验证功能核对文件");
        } else {
          message.success("恢复包可解密，且与当前主密钥一致");
        }
        close();
        status.refresh();
      } else {
        const result = await post<{ codes: string[] | null }>({ url: "/api/security/totp/" + action, body: { currentPassword, code } });
        close();
        if (result.data?.codes?.length) setCodes(result.data.codes);
        else {
          message.success("验证器已关闭，请重新登录");
          logout();
        }
      }
    } catch (err) {
      setError(unwrapErrMsg(err));
    } finally {
      setBusy(false);
    }
  };
  const needsCode = action === "enable" || action === "disable" || action === "renew" || (action === "export" && (s?.totp || s?.email));
  const showKey = mode === "all" || mode === "key";
  const showTotp = mode === "all" || mode === "totp";
  return (
    <>
      {showKey && (
        <Card
          className="mb-4!"
          title="主密钥与恢复"
          extra={
            <Button type="link" onClick={status.refresh}>
              刷新
            </Button>
          }
          loading={status.loading}
        >
          {status.error && <Alert type="error" title="无法读取主密钥状态" description={unwrapErrMsg(status.error)} />}
          {s && (
            <>
              <Descriptions
                size="small"
                column={1}
                items={[
                  {
                    key: "state",
                    label: "密钥状态",
                    children: <Tag color={s.healthy ? "success" : "error"}>{s.healthy ? "可读取，指纹匹配" : "请检查主密钥和文件权限"}</Tag>,
                  },
                  { key: "id", label: "密钥指纹", children: <Typography.Text code>{s.key.fingerprint}</Typography.Text> },
                  { key: "path", label: "独立存储位置", children: <span className="break-all">{s.path}</span> },
                  { key: "export", label: "最近生成恢复包", children: when(s.key.exported) },
                  { key: "verify", label: "最近匹配验证", children: when(s.key.verified) },
                ]}
              />
              {!s.key.exported && (
                <Alert
                  className="my-3!"
                  type="info"
                  showIcon
                  title="建议导出主密钥恢复包"
                  description="业务备份不包含主密钥，重装或迁移设备时可导出 .opsk 恢复包留存备用。"
                />
              )}
              <Space wrap className="mt-3">
                <Button type="primary" disabled={!s.healthy} onClick={() => setAction("export")}>
                  导出加密恢复包
                </Button>
                <Button disabled={!s.healthy} onClick={() => setAction("verify")}>
                  验证恢复包
                </Button>
                {inDesktop && <Button onClick={() => void openDesktopDir("secrets")}>打开密钥目录</Button>}
              </Space>
            </>
          )}
        </Card>
      )}
      {showTotp && s && (
        <Card className="mb-4!" title="手机验证器（TOTP）" extra={<Tag color={s.totp ? "success" : "default"}>{s.totp ? "已绑定" : "未绑定"}</Tag>}>
          <p>{s.totp ? "可用一次性恢复码还剩 " + s.remaining + " 个。每个动态码只能使用一次。" : "使用兼容 TOTP 的手机验证器，每 30 秒生成一次动态码。"}</p>
          {s.email ? (
            <Alert type="info" showIcon title="已启用邮件 MFA。如需切换，请先验证并关闭邮件 MFA。" />
          ) : s.totp ? (
            <Space wrap>
              <Button onClick={() => setAction("renew")}>重新生成恢复码</Button>
              <Button danger onClick={() => setAction("disable")}>
                关闭手机验证器
              </Button>
            </Space>
          ) : (
            <Button type="primary" onClick={() => setAction("start")}>
              绑定手机验证器
            </Button>
          )}
          {s.anyTotp && <p className="mt-3 mb-0 text-xs">手机验证器按管理员绑定。系统启用邮件 MFA 前需先解除所有验证器绑定。</p>}
        </Card>
      )}
      <Modal
        open={!!action}
        title={action ? actions[action] : ""}
        onCancel={close}
        onOk={() => form.submit()}
        okText={action === "start" ? "获取二维码" : "确认"}
        confirmLoading={busy}
        closable={!busy}
        mask={{ closable: false }}
        cancelButtonProps={{ disabled: busy }}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" onFinish={submit} disabled={busy} preserve={false}>
          {error && <Alert className="mb-3!" type="error" title={error} />}
          {action === "enable" && pair && (
            <>
              <p>用手机验证器扫码，或手动输入下方密钥。请在 5 分钟内完成验证。</p>
              <QRCode className="mx-auto" value={pair.uri} />
              <div className="my-3 text-center break-all">
                <Typography.Text code>{pair.secret}</Typography.Text>
              </div>
            </>
          )}
          {action === "renew" && <Alert type="warning" title="旧恢复码将全部失效，请保存新码后重新登录。" />}
          {action === "disable" && <Alert type="warning" title="关闭后所有恢复码将失效，当前账号需重新登录。" />}
          <Form.Item name="currentPassword" label="当前管理员密码" rules={[{ required: true }]}>
            <Input.Password autoComplete="current-password" />
          </Form.Item>
          {action === "verify" && (
            <Form.Item label="选择本地恢复包" required>
              <input type="file" accept=".opsk" onChange={(e) => setBundle(e.target.files?.[0])} />
            </Form.Item>
          )}
          {(action === "export" || action === "verify") && (
            <Form.Item
              name="recoveryPassword"
              label="独立恢复密码"
              extra={action === "export" ? "8～72 位字符，避免使用默认弱密码或与管理员密码相同。" : undefined}
              rules={[{ required: true, min: 8 }]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
          )}
          {action === "export" && (
            <Form.Item
              name="confirm"
              label="确认恢复密码"
              dependencies={["recoveryPassword"]}
              rules={[
                { required: true },
                ({ getFieldValue }) => ({
                  validator: (_, v) => (v === getFieldValue("recoveryPassword") ? Promise.resolve() : Promise.reject(new Error("两次密码不一致"))),
                }),
              ]}
            >
              <Input.Password autoComplete="new-password" />
            </Form.Item>
          )}
          {action === "export" && s?.email && (
            <Button onClick={send} className="mb-2!">
              发送邮件验证码
            </Button>
          )}
          {needsCode && (
            <Form.Item
              name="code"
              label={s?.email ? "邮件验证码" : action === "disable" ? "动态验证码或一次性恢复码" : "手机动态验证码"}
              rules={[{ required: true }]}
            >
              <Input autoComplete="one-time-code" />
            </Form.Item>
          )}
        </Form>
      </Modal>
      <Modal
        open={!!codes}
        title="请立即保存一次性恢复码"
        closable={false}
        mask={{ closable: false }}
        keyboard={false}
        footer={
          <Button type="primary" onClick={logout}>
            已妥善保存，重新登录
          </Button>
        }
      >
        <p>以下恢复码仅显示一次，每个可替代一次登录动态码。请在安全的位置离线保存。重新登录请等待下一枚动态码。</p>
        <pre className="overflow-auto rounded-sm bg-black/5 p-3 select-all">{codes?.join("\n")}</pre>
      </Modal>
    </>
  );
}
