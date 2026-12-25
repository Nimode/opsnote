import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "react-router-dom";
import { App, Button, Divider, Flex, Form, Input, Typography } from "antd";
import { createSchemaFieldRule } from "antd-zod";
import { z } from "zod";

import { changeSecurityPassword } from "@/api/security";
import { useAntdForm } from "@/hooks";
import { getAuthStore, save as saveAdmin } from "@/repository/admin";
import { unwrapErrMsg } from "@/utils/error";
import { displayIdentity, normalizeIdentity } from "@/utils/identity";

const SettingsAccount = () => {
  const { t } = useTranslation();

  return (
    <>
      <h2>{t("settings.account.username.title")}</h2>
      <SettingsAccountUsername className="md:max-w-160" />

      <Divider />

      <h2>{t("settings.account.password.title")}</h2>
      <SettingsAccountPassword className="md:max-w-160" />

      <Link className="mt-4 inline-block" to="/settings/security">
        {t("settings.account.2fa.manage")}
      </Link>
    </>
  );
};

const SettingsAccountUsername = ({ className, style }: { className?: string; style?: React.CSSProperties }) => {
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { message, notification } = App.useApp();

  const formSchema = z.object({
    username: z.string().min(1, "请输入账户名或邮箱").max(254, "账户名或邮箱不能超过 254 个字符"),
  });
  const formRule = createSchemaFieldRule(formSchema);
  const {
    form: formInst,
    formPending,
    formProps,
  } = useAntdForm<z.infer<typeof formSchema>>({
    initialValues: {
      username: displayIdentity(getAuthStore().record?.email),
    },
    onSubmit: async (values) => {
      try {
        // 纯用户名会被补全成后端接受的邮箱格式
        await saveAdmin({ email: normalizeIdentity(values.username) });

        message.success(t("common.text.operation_succeeded"));

        setTimeout(() => {
          getAuthStore().clear();
          navigate("/login");
        }, 500);
      } catch (err) {
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

        throw err;
      }
    },
  });
  const [formVisible, setFormVisible] = useState(false);
  const [formChanged, setFormChanged] = useState(false);

  const handleInputChange = () => {
    setFormChanged(formInst.getFieldValue("username") !== formProps.initialValues?.username);
  };

  const handleEditClick = () => {
    setFormVisible(true);
    formInst.resetFields();
  };

  const handleCancelClick = () => {
    setFormVisible(false);
    setFormChanged(false);
  };

  return (
    <div className={className} style={style}>
      <Form {...formProps} form={formInst} disabled={formPending} layout="vertical">
        {formVisible ? (
          <>
            <Form.Item name="username" label={t("settings.account.username.form.email.label")} rules={[formRule]}>
              <Input autoFocus placeholder={t("settings.account.username.form.email.placeholder")} onChange={handleInputChange} />
            </Form.Item>

            <Form.Item>
              <Flex align="center" gap="small">
                <Button type="primary" htmlType="submit" disabled={!formChanged} loading={formPending}>
                  {t("common.button.save")}
                </Button>
                <Button disabled={formPending} onClick={handleCancelClick}>
                  {t("common.button.cancel")}
                </Button>
              </Flex>
            </Form.Item>
          </>
        ) : (
          <>
            <div className="mb-2">
              <Typography.Text>{displayIdentity(getAuthStore().record?.email)}</Typography.Text>
            </div>

            <Button onClick={handleEditClick}>{t("settings.account.username.button.label")}</Button>
          </>
        )}
      </Form>
    </div>
  );
};

const SettingsAccountPassword = ({ className, style }: { className?: string; style?: React.CSSProperties }) => {
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { message, notification } = App.useApp();

  const formSchema = z
    .object({
      oldPassword: z.string().min(8).max(256),
      newPassword: z.string().min(8).max(72),
      confirmPassword: z.string().min(8).max(72),
    })
    .refine((values) => values.newPassword === values.confirmPassword, {
      error: t("settings.account.password.form.email.password.errmsg.not_matched"),
      path: ["confirmPassword"],
    });
  const formRule = createSchemaFieldRule(formSchema);
  const {
    form: formInst,
    formPending,
    formProps,
  } = useAntdForm({
    initialValues: {
      oldPassword: "",
      newPassword: "",
      confirmPassword: "",
    },
    onSubmit: async (values) => {
      try {
        await changeSecurityPassword({ oldPassword: values.oldPassword, password: values.newPassword, passwordConfirm: values.confirmPassword });

        message.success(t("common.text.operation_succeeded"));

        setTimeout(() => {
          getAuthStore().clear();
          navigate("/login");
        }, 500);
      } catch (err) {
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

        throw err;
      }
    },
  });
  const [formVisible, setFormVisible] = useState(false);
  const [formChanged, setFormChanged] = useState(false);

  const handleInputChange = () => {
    const values = formInst.getFieldsValue();
    setFormChanged(!!values.oldPassword && !!values.newPassword && !!values.confirmPassword);
  };

  const handleEditClick = () => {
    setFormVisible(true);
    formInst.resetFields();
  };

  const handleCancelClick = () => {
    setFormVisible(false);
    setFormChanged(false);
  };

  return (
    <div className={className} style={style}>
      <Form {...formProps} form={formInst} disabled={formPending} layout="vertical">
        {formVisible ? (
          <>
            <Form.Item name="oldPassword" label={t("settings.account.password.form.email.old_password.label")} rules={[formRule]}>
              <Input.Password autoFocus placeholder={t("settings.account.password.form.email.old_password.placeholder")} onChange={handleInputChange} />
            </Form.Item>

            <Form.Item name="newPassword" label={t("settings.account.password.form.email.new_password.label")} rules={[formRule]}>
              <Input.Password placeholder={t("settings.account.password.form.email.new_password.placeholder")} onChange={handleInputChange} />
            </Form.Item>

            <Form.Item name="confirmPassword" label={t("settings.account.password.form.email.confirm_password.label")} rules={[formRule]}>
              <Input.Password placeholder={t("settings.account.password.form.email.confirm_password.placeholder")} onChange={handleInputChange} />
            </Form.Item>

            <Form.Item>
              <Flex align="center" gap="small">
                <Button type="primary" htmlType="submit" disabled={!formChanged} loading={formPending}>
                  {t("common.button.save")}
                </Button>
                <Button disabled={formPending} onClick={handleCancelClick}>
                  {t("common.button.cancel")}
                </Button>
              </Flex>
            </Form.Item>
          </>
        ) : (
          <>
            <Button onClick={handleEditClick}>{t("settings.account.password.button.label")}</Button>
          </>
        )}
      </Form>
    </div>
  );
};

export default SettingsAccount;
