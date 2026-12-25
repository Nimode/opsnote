import { useState } from "react";
import { Alert, App, Button, Form, Input } from "antd";

import { post } from "@/api/_api";
import { unwrapErrMsg } from "@/utils/error";

export default function InitialSetup({ active, reload }: { active: boolean; reload: () => void }) {
  const { message } = App.useApp();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const submit = async ({ username, password, token }: { username: string; password: string; token: string }) => {
    setBusy(true);
    try {
      await post({ url: "/api/security/setup", body: { username, password, token } });
      message.success("管理员已创建，请登录后在安全设置中备份主密钥并配置第二因素");
      reload();
    } catch (err) {
      setError(unwrapErrMsg(err));
      reload();
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <h2>创建 OpsNote 管理员</h2>
      <Alert
        className="mb-4!"
        showIcon
        type={active ? "info" : "warning"}
        title={active ? "请从服务器获取一次性凭证" : "凭证已失效或尝试次数已用完"}
        description={
          active
            ? "主密钥目录下的 .setup-token 后缀文件保存本次凭证（桌面端可右键右下角系统托盘图标 →「打开主密钥目录」查看 master.key.setup-token）。有效期 15 分钟，连续输错 5 次后失效。"
            : "请在服务器停止实例后，用 security-setup-renew 和原数据目录重新生成凭证，然后重启服务（桌面端未录入任何业务数据时也可退出后清空数据与密钥目录重新初始化）。"
        }
      />
      {error && <Alert className="mb-3!" type="error" title={error} />}
      {!active ? (
        <Button onClick={reload}>刷新状态</Button>
      ) : (
        <Form layout="vertical" onFinish={submit} disabled={busy} initialValues={{ username: "admin" }}>
          <Form.Item name="token" label="一次性初始化凭证" rules={[{ required: true }]}>
            <Input.Password autoComplete="off" />
          </Form.Item>
          <Form.Item name="username" label="管理员账号或邮箱" rules={[{ required: true, whitespace: true, max: 254 }]}>
            <Input autoComplete="username" />
          </Form.Item>
          <Form.Item
            name="password"
            label="管理员密码"
            extra="至少 8 个字符，最多 72 字节。大小写字母、数字、符号至少使用三类。"
            rules={[{ required: true, min: 8, max: 72 }]}
          >
            <Input.Password autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            name="repeat"
            label="再次输入密码"
            dependencies={["password"]}
            rules={[
              { required: true },
              ({ getFieldValue }) => ({
                validator: (_, v) => (v === getFieldValue("password") ? Promise.resolve() : Promise.reject(new Error("两次密码不一致"))),
              }),
            ]}
          >
            <Input.Password autoComplete="new-password" />
          </Form.Item>
          <Button block type="primary" htmlType="submit" loading={busy}>
            创建账号并返回登录
          </Button>
        </Form>
      )}
    </>
  );
}
