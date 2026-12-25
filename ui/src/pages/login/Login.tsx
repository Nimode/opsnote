import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { IconArrowRight, IconLock, IconUser } from "@tabler/icons-react";
import { App, Button, Card, Form, Input, Space } from "antd";
import { createSchemaFieldRule } from "antd-zod";
import { z } from "zod";

import { get } from "@/api/_api";
import AppLocale from "@/components/AppLocale";
import { useAntdForm, useBrowserTheme } from "@/hooks";
import { type LoginCaptcha, authWithLoginOTP, authWithPassword, getLoginCaptcha, requestLoginOTP } from "@/repository/admin";
import { unwrapErrMsg } from "@/utils/error";
import { normalizeIdentity } from "@/utils/identity";
import { withBasePath } from "@/utils/url";
import InitialSetup from "./InitialSetup";

const Login = () => {
  const navigage = useNavigate();
  const [setup, setSetup] = useState<{ pending: boolean; active: boolean }>();
  const [factor, setFactor] = useState(false);
  const loadSetup = useCallback(() => {
    void get<{ pending: boolean; active: boolean }>({ url: "/api/security/setup", requestKey: null })
      .then((r) => setSetup(r.data))
      .catch(() => setSetup(undefined));
  }, []);
  useEffect(() => {
    loadSetup();
  }, [loadSetup]);

  const { t } = useTranslation();

  const { notification } = App.useApp();
  const [mfa, setMfa] = useState<{ id: string; otpId: string }>();
  const [captcha, setCaptcha] = useState<LoginCaptcha>();
  const [captchaLoading, setCaptchaLoading] = useState(false);
  const captchaRequest = useRef(0);
  const captchaIdentity = useRef("");
  const { theme: browserTheme } = useBrowserTheme();

  const bgStyle = useMemo<React.CSSProperties>(() => {
    let svg = "";
    let mask = "";
    if (browserTheme === "dark") {
      svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="32" height="32" fill="none" stroke="rgb(202 78 13 / 0.12)"><path d="M0 .5H31.5V32"/></svg>`;
      mask = "white";
    } else {
      svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="32" height="32" fill="none" stroke="rgb(249 115 22 / 0.08)"><path d="M0 .5H31.5V32"/></svg>`;
      mask = "black";
    }

    return {
      backgroundImage: `url('data:image/svg+xml;base64,${btoa(svg)}')`,
      maskImage: `linear-gradient(to bottom right, transparent, ${mask}, transparent)`,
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
          if (!captcha?.id) {
            await loadCaptcha(normalizeIdentity(values.username));
            return;
          }
          await authWithPassword(
            normalizeIdentity(values.username),
            values.password,
            captcha?.id ? { captchaId: captcha.id, captchaCode: values.captchaCode || "", factorCode: values.factorCode?.trim() } : undefined
          );
        }
        await navigage("/");
      } catch (err) {
        if ((err as { response?: { data?: { factorRequired?: boolean } } }).response?.data?.factorRequired) {
          const wasCollapsed = !factor;
          setFactor(true);
          formInst.setFieldValue("factorCode", "");
          if (wasCollapsed) {
            await loadCaptcha(normalizeIdentity(values.username)).catch((error) => {
              notification.error({ title: "验证码加载失败", description: unwrapErrMsg(error) });
            });
            notification.info({ title: "需要第二因素验证", description: "请输入手机验证器中的 6 位动态码或一次性恢复码" });
            return;
          }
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
        if (!mfa) {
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

  return (
    <>
      <div className="pointer-events-none fixed inset-0" style={bgStyle}></div>

      <div className="relative flex min-h-screen w-full flex-col items-center px-4 py-6 sm:py-10">
        <Card className="my-auto w-full max-w-120 rounded-md shadow-md">
          <div className="px-2 py-5 sm:px-4 sm:py-6">
            <div className="mb-6 flex items-center justify-center">
              <img src={withBasePath("/logo.svg")} className="w-14 sm:w-16" />
            </div>

            {setup?.pending ? (
              <InitialSetup active={setup.active} reload={loadSetup} />
            ) : (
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
                        setFactor(false);
                        formInst.setFieldValue("factorCode", "");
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

                {!mfa && (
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
                {!mfa &&
                  (factor ? (
                    <Form.Item name="factorCode" label="动态验证码或一次性恢复码" rules={[{ required: true }]}>
                      <Input autoComplete="one-time-code" maxLength={64} placeholder="输入验证器的 6 位动态码或恢复码" />
                    </Form.Item>
                  ) : (
                    <Button type="link" className="px-0!" onClick={() => setFactor(true)}>
                      使用手机验证器或恢复码
                    </Button>
                  ))}
                <Form.Item className="mt-8 mb-0">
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
            )}

            <div className="mt-6 flex justify-center">
              <AppLocale.LinkButton />
            </div>
          </div>
        </Card>
      </div>
    </>
  );
};

export default Login;
