import { App, Form } from "antd";

import FileTextInput from "@/components/FileTextInput";
import ModalForm from "@/components/ModalForm";
import type { CertificateModel } from "@/domain/certificate";
import { importCertificate } from "@/repository/workflow-assets";
import { unwrapErrMsg } from "@/utils/error";

export default function CertificateImportModal({
  id,
  onSuccess,
  onClose,
}: {
  id?: string;
  onSuccess: (record: CertificateModel) => void;
  onClose: () => void;
}) {
  const { notification } = App.useApp();
  return (
    <ModalForm<{ certificate: string; privateKey: string }>
      layout="vertical"
      title={id ? "替换证书" : "录入证书"}
      open
      width={680}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      onFinish={async (values) => {
        try {
          onSuccess(await importCertificate({ ...values, id }));
        } catch (error) {
          notification.error({ title: "证书保存失败", description: unwrapErrMsg(error) });
          throw error;
        }
      }}
    >
      <p className="mb-4 text-sm text-gray-500">保存后可在工作流中选用，并按证书包含的域名自动关联。系统会校验证书与私钥是否匹配。</p>
      <Form.Item name="certificate" label="证书内容（PEM）" rules={[{ required: true, message: "请选择或填写 PEM 证书内容" }]}>
        <FileTextInput autoSize={{ minRows: 4, maxRows: 9 }} placeholder="-----BEGIN CERTIFICATE-----" />
      </Form.Item>
      <Form.Item name="privateKey" label="对应私钥（PEM）" rules={[{ required: true, message: "请选择或填写对应的 PEM 私钥" }]}>
        <FileTextInput autoSize={{ minRows: 4, maxRows: 9 }} placeholder="-----BEGIN PRIVATE KEY-----" />
      </Form.Item>
    </ModalForm>
  );
}
