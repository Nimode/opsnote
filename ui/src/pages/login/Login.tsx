import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { IconArrowRight, IconLock, IconMoon, IconSun, IconUser } from "@tabler/icons-react";
import { Alert, App, Button, Card, Checkbox, Form, Input, Space } from "antd";
import { createSchemaFieldRule } from "antd-zod";
import { z } from "zod";

import { get } from "@/api/_api";
import AppLocale from "@/components/AppLocale";
import { useAntdForm, useBrowserTheme } from "@/hooks";
import { setDesktopRememberLogin } from "@/repository/_pocketbase";
import { type LoginCaptcha, authWithLoginOTP, authWithPassword, getLoginCaptcha, requestLoginOTP } from "@/repository/admin";
import { isTauriDesktop } from "@/utils/desktop";
import { unwrapErrMsg } from "@/utils/error";
import { normalizeIdentity } from "@/utils/identity";
import { withBasePath } from "@/utils/url";

const Login = () => {
  const inDesktop = isTauriDesktop();
  const navigage = useNavigate();
  const [setup, setSetup] = useState<{ pending: boolean; active: boolean; defaultAccount?: boolean }>();
  const [rememberLogin, setRememberLogin] = useState(true);

  const { t } = useTranslation();

  const { notification } = App.useApp();
  const [mfa, setMfa] = useState<{ id: string; otpId: string }>();
  const [captcha, setCaptcha] = useState<LoginCaptcha>();
  const [captchaLoading, setCaptchaLoading] = useState(false);
  const captchaRequest = useRef(0);
  const captchaIdentity = useRef("");
  const { theme: browserTheme, setThemeMode } = useBrowserTheme();

  const bgStyle = useMemo<React.CSSProperties>(() => {
    if (browserTheme === "dark") {
      return {
        background:
          "radial-gradient(640px 360px at 50% 0%, rgba(249, 115, 22, 0.14), transparent 72%), radial-gradient(480px 320px at 85% 90%, rgba(234, 88, 12, 0.08), transparent 70%)",
      };
    }
    return {
      background:
        "radial-gradient(680px 380px at 50% 0%, rgba(249, 115, 22, 0.10), transparent 72%), radial-gradient(500px 340px at 85% 90%, rgba(234, 88, 12, 0.06), transparent 70%)",
    };
  }, [browserTheme]);

  const formSchema = z.object({
    username: z.string().min(1).max(254),
    password: z.string().min(8).max(256),
    otp: z.string().optional(),
    factorCode: z.string().optional(),
    captchaCode: z.string().optional(),
  });
  const formRule = createSchemaFieldRule(formSchema);
  const {
    form: formInst,
    formPending,
    formProps,
  } = useAntdForm<z.infer<typeof formSchema>>({
    initialValues: {
      username: "",
      password: "",
    },
    onSubmit: async (values) => {
      try {
        // 允许输入纯用户名，由 normalizeIdentity 补全成后端接受的 identity
        if (mfa) {
          if (!values.otp) throw new Error("请输入邮件验证码");
          await authWithLoginOTP(mfa.otpId, values.otp, mfa.id);
        } else {
          const identity = normalizeIdentity(values.username);
          let currentCaptcha = captcha;
          if (!currentCaptcha) {
            currentCaptcha = await loadCaptcha(identity);
            if (currentCaptcha?.required) return;
          } else if (currentCaptcha.required && !currentCaptcha.id) {
            await loadCaptcha(identity);
            return;
          }

          const factorCode = values.factorCode?.trim();
          const authExtra =
            currentCaptcha?.required && currentCaptcha.id
              ? { captchaId: currentCaptcha.id, captchaCode: values.captchaCode || "", factorCode }
              : factorCode
                ? { captchaId: "", captchaCode: "", factorCode }
                : undefined;

          setDesktopRememberLogin(inDesktop ? rememberLogin : false);
          await authWithPassword(identity, values.password, authExtra);
        }
        await navigage("/");
      } catch (err) {
        if ((err as { response?: { data?: { factorRequired?: boolean } } }).response?.data?.factorRequired) {
          notification.info({ title: "需要第二因素验证", description: "请输入手机验证器中的 6 位动态码或一次性恢复码" });
          return;
        }
        const challenge = (err as { response?: { mfaId?: string } })?.response?.mfaId;
        if (challenge) {
          try {
            const otp = await requestLoginOTP(normalizeIdentity(values.username));
            setMfa({ id: challenge, otpId: otp.otpId });
            setCaptcha(undefined);
            notification.info({ title: "请输入邮件验证码", description: "验证码已发送到管理员邮箱" });
            return;
          } catch (otpError) {
            notification.error({ title: "验证码发送失败", description: unwrapErrMsg(otpError) });
            await loadCaptcha(normalizeIdentity(values.username)).catch(() => undefined);
            return;
          }
        }
        if (!mfa && ((err as { response?: { data?: { captchaRequired?: boolean } } }).response?.data?.captchaRequired || captcha?.required)) {
          await loadCaptcha(normalizeIdentity(values.username)).catch((error) => {
            notification.error({ title: "验证码加载失败", description: unwrapErrMsg(error) });
          });
        }
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

        return;
      }
    },
  });

  const loadCaptcha = useCallback(
    async (identity: string) => {
      const ticket = ++captchaRequest.current;
      captchaIdentity.current = identity;
      setCaptchaLoading(true);
      setCaptcha(undefined);
      formInst.setFieldValue("captchaCode", "");
      try {
        const next = await getLoginCaptcha(identity);
        if (ticket !== captchaRequest.current) return;
        setCaptcha(next);
        return next;
      } catch (error) {
        if (ticket === captchaRequest.current) captchaIdentity.current = "";
        throw error;
      } finally {
        if (ticket === captchaRequest.current) setCaptchaLoading(false);
      }
    },
    [formInst]
  );

  useEffect(() => {
    void get<{ pending: boolean; active: boolean; defaultAccount?: boolean }>({ url: "/api/security/setup", requestKey: null })
      .then((r) => {
        setSetup(r.data);
        if (r.data?.defaultAccount && !formInst.getFieldValue("username")) {
          formInst.setFieldValue("username", "admin");
        }
      })
      .catch(() => setSetup(undefined));
  }, [formInst]);

  const username = Form.useWatch<string>("username", formInst);
  useEffect(() => {
    if (!username?.trim()) return;
    const identity = normalizeIdentity(username);
    const timer = setTimeout(() => {
      if (captchaIdentity.current === identity) return;
      void loadCaptcha(identity).catch((error) => notification.error({ title: "验证码加载失败", description: unwrapErrMsg(error) }));
    }, 600);
    return () => clearTimeout(timer);
  }, [username, loadCaptcha, notification]);

  const fillDefaultCredentials = () => {
    formInst.setFieldsValue({ username: "admin", password: "1234567890" });
    if (captchaIdentity.current !== normalizeIdentity("admin")) {
      void loadCaptcha(normalizeIdentity("admin")).catch((error) => notification.error({ title: "验证码加载失败", description: unwrapErrMsg(error) }));
    }
  };

  return (
    <>
      <div className="pointer-events-none fixed inset-0" style={bgStyle}></div>

      <div className="relative flex min-h-full w-full flex-col items-center px-4 py-6 sm:py-10">
        <Card className="my-auto w-full max-w-116 rounded-2xl border border-stone-200/80 bg-white/95 shadow-xl shadow-stone-950/5 backdrop-blur-md dark:border-white/10 dark:bg-[#1d2128]/95 dark:shadow-black/40">
          <div className="px-2 py-4 sm:px-4 sm:py-5">
            <div className="mb-6 flex flex-col items-center text-center">
              <div className="mb-3 flex size-14 items-center justify-center rounded-2xl bg-orange-500/10 p-2 ring-1 ring-orange-500/20">
                <img src={withBasePath("/logo.svg")} className="size-10" alt="OpsNote" />
              </div>
              <h1 className="m-0 text-xl font-semibold tracking-tight">OpsNote 运维手记</h1>
              <p className="mt-1 mb-0 text-xs text-stone-500 dark:text-stone-400">SSL 证书自动化与运维资产管理</p>
            </div>

            {setup?.defaultAccount && (
              <Alert
                className="mb-5!"
                type="info"
                showIcon
                title="首次登录可使用默认账号"
                description={
                  <div className="mt-1 flex flex-wrap items-center justify-between gap-2 text-xs">
                    <span>
                      账号：<code className="font-semibold">admin</code>，默认密码：<code className="font-semibold">1234567890</code>（登录后需修改密码）
                    </span>
                    <Button size="small" type="link" className="px-0!" onClick={fillDefaultCredentials}>
                      一键填入
                    </Button>
                  </div>
                }
              />
            )}

            <Form {...formProps} form={formInst} disabled={formPending} layout="vertical" validateTrigger="onBlur">
              <Form.Item name="username" label={t("login.form.username.label")} rules={[formRule]}>
                <Space.Compact block>
                  <Space.Addon>
                    <IconUser size="1.25em" />
                  </Space.Addon>
                  <Input
                    autoComplete="username"
                    autoFocus
                    placeholder={t("login.form.username.placeholder")}
                    size="large"
                    onChange={() => {
                      setMfa(undefined);
                      setCaptcha(undefined);
                      setCaptchaLoading(false);
                      captchaRequest.current++;
                      captchaIdentity.current = "";
                      formInst.setFieldValue("captchaCode", "");
                    }}
                  />
                </Space.Compact>
              </Form.Item>

              <Form.Item name="password" label={t("login.form.password.label")} rules={[formRule]}>
                <Space.Compact block>
                  <Space.Addon>
                    <IconLock size="1.25em" />
                  </Space.Addon>
                  <Input.Password autoComplete="current-password" placeholder={t("login.form.password.placeholder")} size="large" />
                </Space.Compact>
              </Form.Item>

              {!mfa && captcha?.required && (
                <Form.Item label="图形验证码">
                  <div className="flex flex-wrap items-start gap-2">
                    <Form.Item
                      name="captchaCode"
                      noStyle
                      rules={[
                        { required: true, message: "请输入图形验证码" },
                        { len: 6, message: "请输入 6 位图形验证码" },
                      ]}
                    >
                      <Input
                        className="min-w-28 flex-1 sm:w-36 sm:flex-none"
                        maxLength={6}
                        inputMode="numeric"
                        autoComplete="off"
                        aria-label="图形验证码"
                        size="large"
                      />
                    </Form.Item>
                    <Button
                      type="text"
                      className="h-16! p-0!"
                      htmlType="button"
                      aria-label="刷新图形验证码"
                      loading={captchaLoading}
                      disabled={formPending || captchaLoading || !username?.trim()}
                      onClick={() =>
                        void loadCaptcha(normalizeIdentity(formInst.getFieldValue("username") || "")).catch((error) =>
                          notification.error({ title: "验证码加载失败", description: unwrapErrMsg(error) })
                        )
                      }
                    >
                      {captcha?.image ? (
                        <img src={captcha.image} width={208} height={64} alt="登录图形验证码" />
                      ) : username?.trim() ? (
                        "点击加载验证码"
                      ) : (
                        "请先填写账号"
                      )}
                    </Button>
                  </div>
                </Form.Item>
              )}
              {inDesktop && !mfa && (
                <div className="mb-3">
                  <Checkbox checked={rememberLogin} onChange={(e) => setRememberLogin(e.target.checked)}>
                    记住登录状态（下次打开桌面端免重新输入）
                  </Checkbox>
                </div>
              )}

              <Form.Item className="mt-6 mb-0">
                {mfa && (
                  <Form.Item name="otp" label="邮件验证码" rules={[{ required: true, message: "请输入邮件验证码" }]}>
                    <Input inputMode="numeric" autoComplete="one-time-code" />
                  </Form.Item>
                )}
                <Button block type="primary" htmlType="submit" icon={<IconArrowRight size="1.25em" />} iconPlacement="end" loading={formPending} size="large">
                  {t("login.form.submit.button")}
                </Button>
              </Form.Item>
            </Form>

            <div className="mt-6 flex items-center justify-center gap-3">
              <AppLocale.LinkButton />
              <Button
                type="text"
                size="small"
                aria-label="切换深浅色主题"
                icon={browserTheme === "dark" ? <IconSun size="1.1em" /> : <IconMoon size="1.1em" />}
                onClick={(e) => setThemeMode(browserTheme === "dark" ? "light" : "dark", e.nativeEvent)}
              >
                {browserTheme === "dark" ? "浅色" : "深色"}
              </Button>
            </div>
          </div>
        </Card>
      </div>
    </>
  );
};

export default Login;
