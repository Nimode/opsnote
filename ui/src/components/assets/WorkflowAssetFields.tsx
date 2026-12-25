import { useState } from "react";
import { useDebounceFn, useRequest } from "ahooks";
import { Button, Form, type FormInstance, Select, Space } from "antd";
import type { NamePath } from "antd/es/form/interface";

import CertificateImportModal from "@/components/certificate/CertificateImportModal";
import { DomainForm } from "@/pages/domains/DomainList";
import { ServerForm } from "@/pages/servers/ServerList";
import { type CatalogKind, type CatalogRecord, type WorkflowAssetRefs, catalogOptions, resolveCertificateReference } from "@/repository/workflow-assets";

function CatalogSelect({
  kind,
  ids,
  multiple,
  wildcards,
  onPick,
  disabled,
}: {
  kind: CatalogKind;
  ids: string[];
  multiple?: boolean;
  wildcards?: boolean;
  onPick: (records: { record: CatalogRecord; wildcard: boolean }[]) => void;
  disabled?: boolean;
}) {
  const [keyword, setKeyword] = useState("");
  const { run: search } = useDebounceFn(setKeyword, { wait: 250 });
  const selected = ids.map((id) => id.replace(/:\*$/, ""));
  const { data, loading } = useRequest(() => catalogOptions(kind, keyword, selected), { refreshDeps: [kind, keyword, ids.join(",")] });
  const certificateId = kind === "certificate" ? ids[0] : undefined;
  const { data: reference, loading: resolving } = useRequest(
    async () => (certificateId ? { certificateId, record: await resolveCertificateReference(certificateId) } : undefined),
    { ready: Boolean(certificateId), refreshDeps: [certificateId] }
  );
  const currentCertificate = reference?.certificateId === certificateId ? reference?.record : undefined;
  const records =
    currentCertificate && certificateId
      ? [{ ...currentCertificate, id: certificateId }, ...(data ?? []).filter(({ id }) => id !== certificateId && id !== currentCertificate.id)]
      : (data ?? []);
  const options = records.flatMap((record) => {
    const label =
      kind === "domains"
        ? record.domain
        : kind === "servers"
          ? `${record.name}（${record.host}）`
          : `${record.subjectAltNames || record.subjectName || record.id} · ${record.validityNotAfter?.slice(0, 10) || "日期未知"}`;
    const normal = { value: record.id, label, record, wildcard: false };
    return wildcards ? [normal, { ...normal, value: `${record.id}:*`, label: `*.${record.domain}`, wildcard: true }] : [normal];
  });
  for (const id of ids)
    if (!options.some((option) => option.value === id))
      options.push({ value: id, label: `记录 ${id}`, record: { id: id.replace(/:\*$/, "") }, wildcard: id.endsWith(":*") });
  return (
    <Select
      mode={multiple ? "multiple" : undefined}
      value={multiple ? ids : ids[0]}
      options={options}
      loading={loading || resolving}
      allowClear
      disabled={disabled}
      style={{ flex: 1, minWidth: 0 }}
      showSearch={{ filterOption: false, onSearch: search }}
      placeholder="搜索并选择已有记录"
      onChange={(_, option) => {
        const picked = Array.isArray(option) ? option : option ? [option] : [];
        onPick(picked.map((item) => ({ record: item.record, wildcard: item.wildcard })));
      }}
    />
  );
}

function AssetControls({
  form,
  kind,
  value = {},
  onChange,
}: {
  form: FormInstance;
  kind: "apply" | "monitor" | "upload" | "deploy";
  value?: WorkflowAssetRefs;
  onChange?: (value: WorkflowAssetRefs) => void;
}) {
  const [creating, setCreating] = useState<"domain" | "server" | "certificate">();
  const update = (patch: Partial<WorkflowAssetRefs>) => onChange?.({ ...value, ...patch });
  const pickDomain = (records: { record: CatalogRecord; wildcard: boolean }[]) => {
    if (kind === "apply") {
      update({ domains: records.map((item) => ({ id: item.record.id, wildcard: item.wildcard })) });
      form.setFieldValue("domains", records.map((item) => `${item.wildcard ? "*." : ""}${item.record.domain || ""}`).join(";"));
    } else {
      const record = records[0]?.record;
      const server = record?.expand?.serverRef;
      update({
        domainId: record?.id,
        followDomainServer: server ? true : undefined,
        serverId: server || value.followDomainServer ? undefined : value.serverId,
      });
      form.setFieldValue("domain", record?.domain || "");
      if (server) form.setFieldValue("host", server.host);
      else if (value.followDomainServer) form.setFieldValue("host", "");
    }
  };
  const pickServer = (record?: CatalogRecord) => {
    update({ serverId: record?.id, followDomainServer: undefined });
    if (record) form.setFieldValue("host", record.host);
  };
  const pickCertificate = (record?: CatalogRecord) => {
    update({ certificateId: record?.id });
    if (kind === "upload") {
      form.setFieldsValue({ source: "record", certificate: "", privateKey: "" });
    } else {
      form.setFieldValue("certificateOutputNodeId", undefined);
    }
  };
  return (
    <div className="space-y-3">
      {(kind === "apply" || kind === "monitor") && (
        <div>
          <div className="mb-1 text-xs text-gray-500">域名列表</div>
          <Space.Compact style={{ width: "100%" }}>
            <CatalogSelect
              kind="domains"
              ids={kind === "apply" ? (value.domains ?? []).map((item) => `${item.id}${item.wildcard ? ":*" : ""}`) : value.domainId ? [value.domainId] : []}
              multiple={kind === "apply"}
              wildcards={kind === "apply"}
              onPick={pickDomain}
            />
            <Button onClick={() => setCreating("domain")}>新增</Button>
          </Space.Compact>
        </div>
      )}
      {kind === "monitor" && (
        <div>
          <div className="mb-1 text-xs text-gray-500">服务器列表</div>
          {value.followDomainServer && <div className="mb-1 text-xs text-gray-500">运行时使用域名当前所属的服务器，也可另选服务器或手填地址。</div>}
          <Space.Compact style={{ width: "100%" }}>
            <CatalogSelect kind="servers" ids={value.serverId ? [value.serverId] : []} onPick={(records) => pickServer(records[0]?.record)} />
            <Button onClick={() => setCreating("server")}>新增</Button>
          </Space.Compact>
        </div>
      )}
      {(kind === "upload" || kind === "deploy") && (
        <div>
          <div className="mb-1 text-xs text-gray-500">SSL 证书列表</div>
          <Space.Compact style={{ width: "100%" }}>
            <CatalogSelect
              kind="certificate"
              ids={value.certificateId ? [value.certificateId] : []}
              onPick={(records) => pickCertificate(records[0]?.record)}
            />
            <Button onClick={() => setCreating("certificate")}>录入</Button>
          </Space.Compact>
        </div>
      )}

      {creating === "domain" && (
        <DomainForm
          onOpenChange={(open) => {
            if (!open) setCreating(undefined);
          }}
          onSuccess={(record) => {
            if (kind === "apply") {
              const enteredDomains: string | undefined = form.getFieldValue("domains");
              if (value.domains?.length || !enteredDomains?.trim()) {
                update({ domains: [...(value.domains ?? []), { id: record.id }] });
              }
              form.setFieldValue("domains", [enteredDomains, record.domain].filter(Boolean).join(";"));
            } else pickDomain([{ record, wildcard: false }]);
            setCreating(undefined);
          }}
        />
      )}
      {creating === "server" && (
        <ServerForm
          onOpenChange={(open) => {
            if (!open) setCreating(undefined);
          }}
          onSuccess={(record) => {
            pickServer(record);
            setCreating(undefined);
          }}
        />
      )}
      {creating === "certificate" && (
        <CertificateImportModal
          onClose={() => setCreating(undefined)}
          onSuccess={(record) => {
            pickCertificate(record);
            setCreating(undefined);
          }}
        />
      )}
    </div>
  );
}

export default function WorkflowAssetFields({ form, kind }: { form: FormInstance; kind: "apply" | "monitor" | "upload" | "deploy" }) {
  return (
    <Form.Item
      name="_assetRefs"
      label="从信息列表选择或新增"
      dependencies={["source"]}
      rules={[
        {
          validator: (_, value: WorkflowAssetRefs | undefined) =>
            kind === "upload" && form.getFieldValue("source") === "record" && !value?.certificateId
              ? Promise.reject(new Error("请选择证书或点击录入"))
              : Promise.resolve(),
        },
      ]}
    >
      <AssetControls form={form} kind={kind} />
    </Form.Item>
  );
}

export function SSHServerField({ form, parentNamePath, disabled }: { form: FormInstance; parentNamePath: NamePath; disabled?: boolean }) {
  const parent = Array.isArray(parentNamePath) ? parentNamePath : [parentNamePath];
  const id = Form.useWatch([...parent, "serverRef"], form) as string | undefined;
  const [creating, setCreating] = useState(false);
  const pick = (record?: CatalogRecord) => {
    form.setFieldValue([...parent, "serverRef"], record?.id);
    if (record) {
      form.setFieldValue([...parent, "host"], record.host);
      form.setFieldValue([...parent, "port"], record.sshPort || 22);
    }
  };
  return (
    <Form.Item label="所属服务器">
      <Form.Item name={[...parent, "serverRef"]} hidden>
        <ReferenceValue />
      </Form.Item>
      <Space.Compact style={{ width: "100%" }}>
        <CatalogSelect kind="servers" ids={id ? [id] : []} disabled={disabled} onPick={(records) => pick(records[0]?.record)} />
        <Button disabled={disabled} onClick={() => setCreating(true)}>
          新增
        </Button>
      </Space.Compact>
      {creating && (
        <ServerForm
          onOpenChange={setCreating}
          onSuccess={(record) => {
            pick(record);
            setCreating(false);
          }}
        />
      )}
    </Form.Item>
  );
}
function ReferenceValue() {
  return null;
}
