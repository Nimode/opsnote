import { useRequest } from "ahooks";
import { Alert } from "antd";

import CertificateDetailDrawer from "@/components/certificate/CertificateDetailDrawer";
import { get } from "@/repository/certificate";
import { unwrapErrMsg } from "@/utils/error";

export default function DomainCertificateDrawer({ id, onClose }: { id: string; onClose: () => void }) {
  const { data, loading, error } = useRequest(() => get(id), { refreshDeps: [id] });
  return (
    <>
      {error && <Alert type="error" closable onClose={onClose} title="读取证书失败" description={unwrapErrMsg(error)} />}
      <CertificateDetailDrawer
        data={data}
        loading={loading}
        open
        onOpenChange={(open) => {
          if (!open) onClose();
        }}
      />
    </>
  );
}
