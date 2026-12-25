import { useMemo } from "react";
import { getI18n, useTranslation } from "react-i18next";
import { type FlowNodeEntity } from "@flowgram.ai/fixed-layout-editor";
import { type AnchorProps, Form, type FormInstance, Input, Radio } from "antd";
import { createSchemaFieldRule } from "antd-zod";
import { z } from "zod";

import WorkflowAssetFields from "@/components/assets/WorkflowAssetFields";
import Show from "@/components/Show";
import { type WorkflowNodeConfigForBizUpload, defaultNodeConfigForBizUpload } from "@/domain/workflow";
import { useAntdForm } from "@/hooks";
import { clearEditedAssetRefs } from "@/repository/workflow-assets";
import { validatePEMCertificate, validatePEMPrivateKey } from "@/utils/x509";

import { NodeFormContextProvider } from "./_context";
import { NodeType } from "../nodes/typings";

export interface BizUploadNodeConfigFormProps {
  form: FormInstance;
  node: FlowNodeEntity;
}

const UPLOAD_SOURCE_FORM = "form" as const;
const UPLOAD_SOURCE_LOCAL = "local" as const;
const UPLOAD_SOURCE_URL = "url" as const;

const BizUploadNodeConfigForm = ({ node, ...props }: BizUploadNodeConfigFormProps) => {
  if (node.flowNodeType !== NodeType.BizUpload) {
    console.warn(`[certimate] current workflow node type is not: ${NodeType.BizUpload}`);
  }

  const { i18n, t } = useTranslation();

  const initialValues = useMemo(() => {
    const config = node.form?.getValueIn("config") as WorkflowNodeConfigForBizUpload | undefined;
    const defaults = defaultNodeConfigForBizUpload();
    return {
      ...defaults,
      ...config,
      source: config?.source || (config?.certificate || config?.privateKey ? UPLOAD_SOURCE_FORM : defaults.source),
    };
  }, [node]);

  const formSchema = getSchema({ i18n });
  const formRule = createSchemaFieldRule(formSchema);
  const { form: formInst, formProps } = useAntdForm<z.infer<typeof formSchema>>({
    form: props.form,
    name: "workflowNodeBizUploadConfigForm",
    initialValues,
  });

  const fieldSource = Form.useWatch("source", { form: formInst, preserve: true }) ?? initialValues.source;
  const usesLegacyPEM = fieldSource === UPLOAD_SOURCE_FORM;
  const displaySource = (source: string) => (source === UPLOAD_SOURCE_FORM ? "record" : source);

  const handleSourceChange = (value: string) => {
    if (value === displaySource(initialValues.source ?? "record")) {
      formInst.setFieldValue("source", initialValues.source);
      formInst.resetFields(["certificate", "privateKey"]);
    } else {
      setTimeout(() => {
        formInst.setFieldValue("certificate", "");
        formInst.setFieldValue("privateKey", "");
      }, 0);
    }
  };

  return (
    <NodeFormContextProvider value={{ node }}>
      <Form
        {...formProps}
        onValuesChange={(changed) => formInst.setFieldValue("_assetRefs", clearEditedAssetRefs(changed, formInst.getFieldValue("_assetRefs")))}
        clearOnDestroy={true}
        form={formInst}
        layout="vertical"
        preserve={false}
        scrollToFirstError
      >
        <div id="parameters" data-anchor="parameters">
          <Form.Item
            name="source"
            label={t("workflow_node.upload.form.source.label")}
            getValueProps={(source: string) => ({ value: displaySource(source) })}
            rules={[formRule]}
          >
            <Radio.Group block onChange={(e) => handleSourceChange(e.target.value)}>
              <Radio.Button value="record">{t("workflow_node.upload.form.source.option.record.label")}</Radio.Button>
              <Radio.Button value={UPLOAD_SOURCE_LOCAL}>{t("workflow_node.upload.form.source.option.local.label")}</Radio.Button>
              <Radio.Button value={UPLOAD_SOURCE_URL}>{t("workflow_node.upload.form.source.option.url.label")}</Radio.Button>
            </Radio.Group>
          </Form.Item>

          <Show when={fieldSource === "record" || usesLegacyPEM}>
            <WorkflowAssetFields form={formInst} kind="upload" />
          </Show>
          <Show when={usesLegacyPEM}>
            <p className="text-sm text-gray-500">{t("workflow_node.upload.form.legacy_pem")}</p>
            <Form.Item name="certificate" hidden>
              <input type="hidden" />
            </Form.Item>
            <Form.Item name="privateKey" hidden>
              <input type="hidden" />
            </Form.Item>
          </Show>

          <Show when={fieldSource === UPLOAD_SOURCE_LOCAL}>
            <Form.Item name="certificate" label={t("workflow_node.upload.form.certificate_path.label")} rules={[formRule]}>
              <Input placeholder={t("workflow_node.upload.form.certificate_path.placeholder")} />
            </Form.Item>

            <Form.Item name="privateKey" label={t("workflow_node.upload.form.private_key_path.label")} rules={[formRule]}>
              <Input placeholder={t("workflow_node.upload.form.private_key_path.placeholder")} />
            </Form.Item>
          </Show>

          <Show when={fieldSource === UPLOAD_SOURCE_URL}>
            <Form.Item name="certificate" label={t("workflow_node.upload.form.certificate_url.label")} rules={[formRule]}>
              <Input placeholder={t("workflow_node.upload.form.certificate_url.placeholder")} />
            </Form.Item>

            <Form.Item name="privateKey" label={t("workflow_node.upload.form.private_key_url.label")} rules={[formRule]}>
              <Input placeholder={t("workflow_node.upload.form.private_key_url.placeholder")} />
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
    title: t(`workflow_node.upload.form_anchor.${key}.tab`),
    href: "#" + key,
  }));
};

const getSchema = ({ i18n = getI18n() }: { i18n?: ReturnType<typeof getI18n> }) => {
  const { t } = i18n;

  return z
    .object({
      source: z.enum(["record", UPLOAD_SOURCE_FORM, UPLOAD_SOURCE_LOCAL, UPLOAD_SOURCE_URL, ""]).default(UPLOAD_SOURCE_FORM),
      _assetRefs: z.any().nullish(),
      name: z.string().nullish(),
      certificate: z.string().nullish(),
      privateKey: z.string().nullish(),
    })
    .superRefine((values, ctx) => {
      switch (values.source) {
        case "record":
          if (!values._assetRefs?.certificateId) ctx.addIssue({ code: "custom", message: "请选择已登记的证书", path: ["_assetRefs"] });
          break;
        case "":
        case UPLOAD_SOURCE_FORM:
          {
            const scCertificate = z.string().refine((v) => validatePEMCertificate(v), t("workflow_node.upload.form.certificate_pem.errmsg.invalid"));
            const spCertificate = scCertificate.safeParse(values.certificate);
            if (!spCertificate.success) {
              ctx.addIssue({
                code: "custom",
                message: z.treeifyError(spCertificate.error).errors.join(),
                path: ["certificate"],
              });
            }

            const scPrivateKey = z.string().refine((v) => validatePEMPrivateKey(v), t("workflow_node.upload.form.private_key_pem.errmsg.invalid"));
            const spPrivateKey = scPrivateKey.safeParse(values.privateKey);
            if (!spPrivateKey.success) {
              ctx.addIssue({
                code: "custom",
                message: z.treeifyError(spPrivateKey.error).errors.join(),
                path: ["privateKey"],
              });
            }
          }
          break;

        case UPLOAD_SOURCE_LOCAL:
          {
            const scCertificate = z.string().nonempty();
            const spCertificate = scCertificate.safeParse(values.certificate);
            if (!spCertificate.success) {
              ctx.addIssue({
                code: "custom",
                message: z.treeifyError(spCertificate.error).errors.join(),
                path: ["certificate"],
              });
            }

            const scPrivateKey = z.string().nonempty();
            const spPrivateKey = scPrivateKey.safeParse(values.privateKey);
            if (!spPrivateKey.success) {
              ctx.addIssue({
                code: "custom",
                message: z.treeifyError(spPrivateKey.error).errors.join(),
                path: ["privateKey"],
              });
            }
          }
          break;

        case UPLOAD_SOURCE_URL:
          {
            const scCertificate = z.url({ protocol: z.core.regexes.httpProtocol });
            const spCertificate = scCertificate.safeParse(values.certificate);
            if (!spCertificate.success) {
              ctx.addIssue({
                code: "custom",
                message: z.treeifyError(spCertificate.error).errors.join(),
                path: ["certificate"],
              });
            }

            const scPrivateKey = z.url({ protocol: z.core.regexes.httpProtocol });
            const spPrivateKey = scPrivateKey.safeParse(values.privateKey);
            if (!spPrivateKey.success) {
              ctx.addIssue({
                code: "custom",
                message: z.treeifyError(spPrivateKey.error).errors.join(),
                path: ["privateKey"],
              });
            }
          }
          break;
      }
    });
};

const ExportedComponent = Object.assign(BizUploadNodeConfigForm, {
  getAnchorItems,
  getSchema,
});

export default ExportedComponent;
