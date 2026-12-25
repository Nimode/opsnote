import { useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";
import { IconArrowLeft } from "@tabler/icons-react";
import { Alert, App, Button, Card, Form, Space, Switch } from "antd";

import { startRun } from "@/api/workflows";
import BizApplyNodeConfigForm from "@/components/workflow/designer/forms/BizApplyNodeConfigForm";
import { newCertificateApplication } from "@/domain/certificate-request";
import { CA_PROVIDERS } from "@/domain/provider";
import { type WorkflowNodeConfigForBizApply, defaultNodeConfigForBizApply } from "@/domain/workflow";
import { save as saveWorkflow } from "@/repository/workflow";
import { prepareWorkflowInputs } from "@/repository/workflow-assets";
import { unwrapErrMsg } from "@/utils/error";
import { applyTrimmedFormValues } from "@/utils/form";

export default function WorkflowCertificateApplication() {
  const navigate = useNavigate();
  const { t } = useTranslation();
  const { message, notification } = App.useApp();
  const [form] = Form.useForm();
  const [pending, setPending] = useState(false);
  const [autoRenew, setAutoRenew] = useState(true);
  const [workflowId, setWorkflowId] = useState("");
  const busy = useRef(false);
  const initialConfig = useMemo(
    () => ({ ...defaultNodeConfigForBizApply(), identifier: "domain" as const, domains: "", contactEmail: "", caProvider: CA_PROVIDERS.LETSENCRYPT }),
    []
  );

  const submit = async () => {
    if (busy.current) return;
    busy.current = true;
    setPending(true);
    try {
      let id = workflowId;
      if (!id) {
        applyTrimmedFormValues(form);
        try {
          await form.validateFields();
        } catch {
          message.warning("请补充完整的申请信息");
          return;
        }
        const config = await prepareWorkflowInputs("bizApply", form.getFieldsValue(true));
        const workflow = await saveWorkflow(newCertificateApplication(config as WorkflowNodeConfigForBizApply, autoRenew));
        id = workflow.id;
        setWorkflowId(id);
      }
      await startRun(id);
      message.success("申请任务已提交，可在运行记录中查看进度和日志");
      navigate(`/workflows/${id}/runs`, { replace: true });
    } catch (error) {
      notification.error({ title: "申请提交失败", description: unwrapErrMsg(error) });
    } finally {
      busy.current = false;
      setPending(false);
    }
  };

  return (
    <div className="p-4 sm:px-6">
      <div className="container max-w-4xl!">
        <Button
          className="mb-2"
          type="link"
          icon={<IconArrowLeft size="1em" />}
          disabled={pending}
          onClick={() => navigate("/workflows/new", { replace: true })}
        >
          {t("workflow.new.heading")}
        </Button>
        <h1>{t("workflow.new.button.apply_certificate")}</h1>

        {workflowId && (
          <Alert
            className="mb-4"
            type="warning"
            showIcon
            title="申请任务已创建"
            description={
              <span>
                重试将使用同一任务。
                <Button type="link" onClick={() => navigate(`/workflows/${workflowId}/runs`)}>
                  查看任务与运行记录
                </Button>
              </span>
            }
          />
        )}
        <Card>
          <BizApplyNodeConfigForm form={form} initialConfig={initialConfig} disabled={pending || !!workflowId} />
          <div className="mt-4 flex flex-wrap items-center justify-between gap-4 border-t pt-4">
            <div>
              <Space>
                <Switch checked={autoRenew} disabled={pending || !!workflowId} onChange={setAutoRenew} />
                <span title="使用服务所在时区">自动续期 · 每天 09:00</span>
              </Space>
            </div>
            <Button type="primary" size="large" loading={pending} onClick={() => void submit()}>
              {workflowId ? "重试提交申请" : "提交申请"}
            </Button>
          </div>
        </Card>
      </div>
    </div>
  );
}
