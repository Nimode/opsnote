import { useNavigate } from "react-router-dom";
import { Alert, App, Button, Card, Form, Input } from "antd";

import { changeSecurityPassword } from "@/api/security";
import { useAntdForm } from "@/hooks";
import { getAuthStore } from "@/repository/admin";
import { unwrapErrMsg } from "@/utils/error";

export default function RequiredPasswordChange() {
  const navigate = useNavigate();
  const { message, notification } = App.useApp();
  const { form, formProps, formPending } = useAntdForm<{ oldPassword: string; password: string; passwordConfirm: string }>({
    onSubmit: async (values) => {
      try {
        await changeSecurityPassword(values);
        getAuthStore().clear();
        message.success("密码已更新，请使用新密码登录");
        navigate("/login");
      } catch (err) {
        notification.error({ title: "密码更新失败", description: unwrapErrMsg(err) });
        throw err;
      }
    },
  });
  return (
    <div className="flex min-h-full items-center justify-center p-4 sm:p-6">
      <Card className="w-full max-w-lg rounded-2xl border border-stone-200/80 shadow-sm dark:border-white/10">
        <h1 className="mt-0 mb-4 text-xl font-semibold">设置安全密码</h1>
        <Alert
          type="warning"
          showIcon
          className="mb-6!"
          title="默认密码需立即修改"
          description="请设置至少 8 位且最多 72 字节、包含大小写字母、数字、符号中至少三类字符的新密码。完成前无法访问业务数据。"
        />
        <Form {...formProps} form={form} layout="vertical" disabled={formPending}>
          <Form.Item name="oldPassword" label="当前密码" rules={[{ required: true }]}>
            <Input.Password size="large" autoComplete="current-password" />
          </Form.Item>
          <Form.Item name="password" label="新密码" rules={[{ required: true, min: 8, max: 72 }]}>
            <Input.Password size="large" autoComplete="new-password" />
          </Form.Item>
          <Form.Item
            name="passwordConfirm"
            label="确认新密码"
            dependencies={["password"]}
            rules={[
              { required: true },
              ({ getFieldValue }) => ({
                validator: (_, value) => (value === getFieldValue("password") ? Promise.resolve() : Promise.reject(new Error("两次输入的密码不一致"))),
              }),
            ]}
          >
            <Input.Password size="large" autoComplete="new-password" />
          </Form.Item>
          <Button block size="large" type="primary" htmlType="submit" loading={formPending}>
            更新密码并重新登录
          </Button>
        </Form>
      </Card>
    </div>
  );
}
