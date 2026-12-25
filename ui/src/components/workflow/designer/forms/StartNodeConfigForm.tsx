import { useEffect, useMemo, useState } from "react";
import { getI18n, useTranslation } from "react-i18next";
import { type FlowNodeEntity } from "@flowgram.ai/fixed-layout-editor";
import { IconDice6 } from "@tabler/icons-react";
import { type AnchorProps, Button, Form, type FormInstance, Input, Radio, Space, Tooltip } from "antd";
import { createSchemaFieldRule } from "antd-zod";
import { z } from "zod";

import { previewCronExecutions } from "@/api/workflows";
import Show from "@/components/Show";
import { WORKFLOW_TRIGGERS, type WorkflowNodeConfigForStart, defaultNodeConfigForStart } from "@/domain/workflow";
import { useAntdForm } from "@/hooks";
import { formatCronExecution, validateCronExpression } from "@/utils/cron";

import { NodeFormContextProvider } from "./_context";
import { NodeType } from "../nodes/typings";

export interface StartNodeConfigFormProps {
  form: FormInstance;
  node: FlowNodeEntity;
}

const StartNodeConfigForm = ({ node, ...props }: StartNodeConfigFormProps) => {
  if (node.flowNodeType !== NodeType.Start) {
    console.warn(`[certimate] current workflow node type is not: ${NodeType.Start}`);
  }

  const { i18n, t } = useTranslation();

  const initialValues = useMemo(() => {
    return node.form?.getValueIn("config") as WorkflowNodeConfigForStart | undefined;
  }, [node]);

  const formSchema = getSchema({ i18n });
  const formRule = createSchemaFieldRule(formSchema);
  const { form: formInst, formProps } = useAntdForm<z.infer<typeof formSchema>>({
    form: props.form,
    name: "workflowNodeStartConfigForm",
    initialValues: initialValues ?? getInitialValues(),
  });

  const fieldTrigger = Form.useWatch("trigger", formInst);
  const fieldTriggerCron = Form.useWatch("triggerCron", formInst);
  const expression = fieldTrigger === WORKFLOW_TRIGGERS.SCHEDULED && typeof fieldTriggerCron === "string" ? fieldTriggerCron : "";
  const validExpression = validateCronExpression(expression);
  const [preview, setPreview] = useState<{ expression: string; times: string[] | null }>();
  const currentPreview = preview?.expression === expression ? preview : undefined;

  useEffect(() => {
    if (!validExpression) return;

    const controller = new AbortController();
    const timeout = setTimeout(() => {
      void previewCronExecutions([expression], 5, controller.signal).then(
        ({ data }) => {
          if (!controller.signal.aborted) setPreview({ expression, times: data.items[0] ?? null });
        },
        () => {
          if (!controller.signal.aborted) setPreview({ expression, times: null });
        }
      );
    }, 250);
    return () => {
      clearTimeout(timeout);
      controller.abort();
    };
  }, [expression, validExpression]);

  const handleTriggerChange = (value: string) => {
    if (value === WORKFLOW_TRIGGERS.SCHEDULED) {
      formInst.setFieldValue("triggerCron", initialValues?.triggerCron || "0 0 * * *");
    } else {
      formInst.setFieldValue("triggerCron", void 0);
    }
  };

  const handleRandomCronClick = () => {
    const m = Math.floor(Math.random() * 60);
    const h = Math.floor(Math.random() * 24);
    formInst.setFieldValue("triggerCron", `${m} ${h} * * *`);
  };

  return (
    <NodeFormContextProvider value={{ node }}>
      <Form {...formProps} clearOnDestroy={true} form={formInst} layout="vertical" preserve={false} scrollToFirstError>
        <div id="parameters" data-anchor="parameters">
          <Form.Item name="trigger" label={t("workflow_node.start.form.trigger.label")} rules={[formRule]}>
            <Radio.Group onChange={(e) => handleTriggerChange(e.target.value)}>
              <Radio value={WORKFLOW_TRIGGERS.MANUAL}>{t("workflow_node.start.form.trigger.option.manual.label")}</Radio>
              <Radio value={WORKFLOW_TRIGGERS.SCHEDULED}>{t("workflow_node.start.form.trigger.option.scheduled.label")}</Radio>
            </Radio.Group>
          </Form.Item>

          <Form.Item
            hidden={fieldTrigger !== WORKFLOW_TRIGGERS.SCHEDULED}
            label={t("workflow_node.start.form.trigger_cron.label")}
            tooltip={<span dangerouslySetInnerHTML={{ __html: t("workflow_node.start.form.trigger_cron.tooltip") }}></span>}
          >
            <Space.Compact className="w-full">
              <Form.Item name="triggerCron" noStyle rules={[formRule]}>
                <Input placeholder={t("workflow_node.start.form.trigger_cron.placeholder")} />
              </Form.Item>
              <Tooltip title={t("common.text.random_roll")}>
                <Button className="px-2" onClick={handleRandomCronClick}>
                  <IconDice6 size="1.25em" />
                </Button>
              </Tooltip>
            </Space.Compact>
          </Form.Item>

          <Show when={validExpression}>
            <Form.Item label={t("workflow_node.start.form.trigger_cron.preview.label")}>
              {!currentPreview && t("workflow_node.start.form.trigger_cron.preview.loading")}
              {currentPreview?.times === null && t("workflow_node.start.form.trigger_cron.preview.unavailable")}
              {currentPreview?.times?.length === 0 && t("workflow_node.start.form.trigger_cron.preview.empty")}
              {currentPreview?.times?.map((time) => (
                <div key={time}>{formatCronExecution(time)}</div>
              ))}
            </Form.Item>
          </Show>
        </div>
      </Form>
    </NodeFormContextProvider>
  );
};

const getAnchorItems = ({ i18n = getI18n() }: { i18n?: ReturnType<typeof getI18n> }): Required<AnchorProps>["items"] => {
  const { t } = i18n;

  return ["parameters"].map((key) => ({
    key: key,
    title: t(`workflow_node.start.form_anchor.${key}.tab`),
    href: "#" + key,
  }));
};

const getInitialValues = (): Nullish<z.infer<ReturnType<typeof getSchema>>> => {
  return {
    trigger: WORKFLOW_TRIGGERS.MANUAL,
    ...(defaultNodeConfigForStart() as Nullish<z.infer<ReturnType<typeof getSchema>>>),
  };
};

const getSchema = ({ i18n = getI18n() }: { i18n?: ReturnType<typeof getI18n> }) => {
  const { t } = i18n;

  return z
    .object({
      trigger: z.string().nonempty(),
      triggerCron: z.string().nullish(),
    })
    .superRefine((values, ctx) => {
      if (values.trigger === WORKFLOW_TRIGGERS.SCHEDULED) {
        const scTriggerCron = z.string().refine((v) => validateCronExpression(v), t("workflow_node.start.form.trigger_cron.errmsg.invalid"));
        const spTriggerCron = scTriggerCron.safeParse(values.triggerCron);
        if (!spTriggerCron.success) {
          ctx.addIssue({
            code: "custom",
            message: z.treeifyError(spTriggerCron.error).errors.join(),
            path: ["triggerCron"],
          });
        }
      }
    });
};

const ExportedComponent = Object.assign(StartNodeConfigForm, {
  getAnchorItems,
  getSchema,
});

export default ExportedComponent;
