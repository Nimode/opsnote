import { Suspense, lazy, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { IconEdit, IconPlus, IconReload, IconTrash, IconWorld } from "@tabler/icons-react";
import { useMount, useRequest } from "ahooks";
import { App, Button, DatePicker, Form, Input, Segmented, Select, Skeleton, Space, Switch, Table, Tag, Tooltip, Typography } from "antd";
import type { Dayjs } from "dayjs";
import dayjs from "dayjs";

import Empty from "@/components/Empty";
import ModalForm from "@/components/ModalForm";
import ServerSelect from "@/components/ServerSelect";
import { type AssetListQuery, type DomainModel, expiryBadge } from "@/domain/asset";
import { createDomain, listDomains, refreshDomainRegistration, removeDomain, updateDomain } from "@/repository/asset";
import { usePersistenceSettingsStore } from "@/stores/settings";
import { unwrapErrMsg } from "@/utils/error";

const CertificateDrawer = lazy(() => import("./DomainCertificateDrawer"));

interface DomainFormValues {
  domain: string;
  serverRef?: string;
  registeredAt?: Dayjs;
  expiresAt?: Dayjs;
  autoLookup: boolean;
  tags?: string[];
  remark?: string;
}

export const DomainForm = ({
  record,
  onSuccess,
  onOpenChange,
}: {
  record?: DomainModel;
  onSuccess: (record: DomainModel) => void;
  onOpenChange: (open: boolean) => void;
}) => {
  const { notification } = App.useApp();
  const [form] = Form.useForm<DomainFormValues>();
  const autoLookup = Form.useWatch("autoLookup", form) ?? record?.autoLookup ?? true;
  return (
    <ModalForm<DomainFormValues>
      form={form}
      title={record ? "编辑域名" : "新增域名"}
      open
      onOpenChange={onOpenChange}
      width={620}
      initialValues={
        record
          ? {
              ...record,
              registeredAt: record.registeredAt ? dayjs(record.registeredAt) : undefined,
              expiresAt: record.expiresAt ? dayjs(record.expiresAt) : undefined,
            }
          : { tags: [], autoLookup: true }
      }
      onFinish={async (values) => {
        const payload = {
          domain: values.domain.trim(),
          serverRef: values.serverRef || "",
          registeredAt: values.registeredAt?.toISOString() || "",
          expiresAt: values.expiresAt?.toISOString() || "",
          autoLookup: values.autoLookup ?? true,
          tags: values.tags ?? [],
          remark: values.remark ?? "",
        };
        try {
          const saved = record ? await updateDomain(record.id, payload) : await createDomain(payload);
          if (saved?.autoLookup && saved.registrationInfo?.status !== "success")
            notification.warning({ title: "域名已保存", description: saved.registrationInfo?.message || "尚未获取完整日期，可稍后同步或切换手工维护。" });
          onSuccess(saved);
        } catch (err) {
          notification.error({ title: "保存失败", description: unwrapErrMsg(err) });
          throw err;
        }
      }}
    >
      <Form.Item name="domain" label="域名" rules={[{ required: true, whitespace: true, message: "请输入域名" }, { max: 512 }]}>
        <Input placeholder="example.com" />
      </Form.Item>
      <Form.Item name="serverRef" label="所属服务器">
        <ServerSelect placeholder="从服务器列表选择，可搜索名称或主机" initialServer={record?.expand?.serverRef} />
      </Form.Item>
      <Form.Item name="autoLookup" label="自动获取注册信息" valuePropName="checked">
        <Switch />
      </Form.Item>
      <Form.Item name="registeredAt" label="注册时间">
        <DatePicker disabled={autoLookup} showTime style={{ width: "100%" }} placeholder={autoLookup ? "保存后自动获取" : "选择域名注册时间"} />
      </Form.Item>
      <Form.Item
        name="expiresAt"
        label="到期时间"
        dependencies={["registeredAt"]}
        rules={[
          ({ getFieldValue }) => ({
            validator: (_, value: Dayjs | undefined) => {
              const registered = getFieldValue("registeredAt") as Dayjs | undefined;
              return value && registered && value.isBefore(registered) ? Promise.reject(new Error("到期时间不能早于注册时间")) : Promise.resolve();
            },
          }),
        ]}
      >
        <DatePicker disabled={autoLookup} showTime style={{ width: "100%" }} placeholder={autoLookup ? "保存后自动获取" : "选择域名到期时间"} />
      </Form.Item>
      <Form.Item label="SSL 证书">
        <Typography.Text type="secondary">保存后自动关联</Typography.Text>
      </Form.Item>
      <Form.Item name="tags" label="标签">
        <Select mode="tags" tokenSeparators={[","]} placeholder="输入后回车添加" />
      </Form.Item>
      <Form.Item name="remark" label="备注">
        <Input.TextArea rows={3} placeholder="域名用途说明" />
      </Form.Item>
    </ModalForm>
  );
};

const sslLabels = {
  valid: { label: "有效", color: "green" },
  expired: { label: "已过期", color: "red" },
  revoked: { label: "已吊销", color: "red" },
  pending: { label: "尚未生效", color: "gold" },
  unknown: { label: "日期未知", color: "default" },
};

function RegistrationSummary({ record }: { record: DomainModel }) {
  const info = record.registrationInfo;
  if (!record.autoLookup) return <Tag>手工维护</Tag>;
  const label = info?.status === "success" ? "已获取" : info?.status === "partial" ? "部分获取" : info?.status === "failed" ? "获取失败" : "待获取";
  const color = info?.status === "success" ? "green" : info?.status === "failed" ? "red" : "gold";
  return (
    <div className="mt-1 space-y-1">
      <Tooltip title={info?.message || "展开详情可查看查询来源和更新时间"}>
        <Tag color={color}>{label}</Tag>
      </Tooltip>
      {info?.registrar && (
        <div className="truncate text-xs text-gray-500" title={info.registrar}>
          {info.registrar}
        </div>
      )}
    </div>
  );
}

function DomainDetails({ record }: { record: DomainModel }) {
  const info = record.registrationInfo;
  const fullDate = (value?: string) => (value ? dayjs(value).format("YYYY-MM-DD HH:mm:ss") : "未登记");
  const details = [
    ["注册时间", fullDate(record.registeredAt)],
    ["到期时间", fullDate(record.expiresAt)],
    ["查询主域名", info?.domain || "未查询"],
    ["查询方式", record.autoLookup ? info?.source || "待获取" : "手工维护"],
    ["注册商", info?.registrar || "未提供"],
    ["最近查询", fullDate(info?.queriedAt)],
    ["注册来源", info?.registeredSource || "未提供"],
    ["到期来源", info?.expiresSource || "未提供"],
    ["证书签发机构", record.ssl?.issuerOrg || "未匹配证书"],
    ["证书到期时间", fullDate(record.ssl?.validityNotAfter)],
    ["查询说明", info?.message || "—"],
    ["备注", record.remark || "—"],
  ];
  return (
    <dl className="asset-list-details">
      {details.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
      {!!record.tags?.length && (
        <div>
          <dt>标签</dt>
          <dd>
            <Space size={4} wrap>
              {record.tags.map((tag) => (
                <Tag key={tag}>{tag}</Tag>
              ))}
            </Space>
          </dd>
        </div>
      )}
    </dl>
  );
}

export default function DomainList() {
  const { modal, notification } = App.useApp();
  const [searchParams] = useSearchParams();
  const [query, setQuery] = useState<AssetListQuery>({ page: 1, keyword: searchParams.get("keyword") || "" });
  const [editor, setEditor] = useState<{ record?: DomainModel }>();
  const [certificateId, setCertificateId] = useState<string>();
  const [syncingId, setSyncingId] = useState<string>();
  const [expandedKeys, setExpandedKeys] = useState<string[]>([]);
  const warningDays = usePersistenceSettingsStore((state) => state.settings.assetsWarningDaysBeforeExpire);
  const loadSettings = usePersistenceSettingsStore((state) => state.loadSettings);
  useMount(() => loadSettings(false));
  const { data, loading, error, refresh } = useRequest(() => listDomains({ ...query, warningDays }), {
    refreshDeps: [query, warningDays],
    onSuccess: (result) => {
      const lastPage = Math.max(1, result.totalPages);
      if (query.page > lastPage) setQuery((current) => ({ ...current, page: lastPage }));
    },
  });
  const updateQuery = (patch: Partial<AssetListQuery>) => setQuery((current) => ({ ...current, ...patch, page: 1 }));
  const syncRegistration = async (record: DomainModel) => {
    setSyncingId(record.id);
    try {
      const updated = await refreshDomainRegistration(record.id);
      if (updated.registrationInfo?.status === "success") notification.success({ title: "注册信息已同步" });
      else notification.warning({ title: "同步结果", description: updated.registrationInfo?.message || "未获取完整日期，已保留已有数据。" });
      refresh();
    } catch (err) {
      notification.error({ title: "同步失败", description: unwrapErrMsg(err) });
    } finally {
      setSyncingId(undefined);
    }
  };
  const remove = (record: DomainModel) =>
    modal.confirm({
      title: "删除域名",
      content: `确定删除「${record.domain}」吗？`,
      okText: "确认删除",
      cancelText: "取消",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await removeDomain(record.id);
          refresh();
        } catch (err) {
          notification.error({ title: "删除失败", description: unwrapErrMsg(err) });
          throw err;
        }
      },
    });
  const dateText = (value?: string) => (value ? dayjs(value).format("YYYY-MM-DD") : "未登记");
  return (
    <div className="asset-list-page p-4 sm:px-6">
      <div className="container">
        <h1>域名</h1>
      </div>
      <div className="container">
        <div className="asset-list-filters flex flex-wrap items-center justify-between gap-3">
          <Segmented
            size="large"
            options={[
              { label: "全部", value: "" },
              { label: "30 天内到期", value: "expiringSoon" },
              { label: "已过期", value: "expired" },
              { label: "未关联服务器", value: "unbound" },
            ]}
            value={query.state ?? ""}
            onChange={(state) => updateQuery({ state })}
          />
          <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">
            <Input.Search
              allowClear
              placeholder="搜索域名、服务器或备注"
              style={{ flex: "1 1 220px", minWidth: 0, maxWidth: "100%" }}
              size="large"
              onSearch={(keyword) => updateQuery({ keyword })}
              onChange={(event) => {
                if (!event.target.value) updateQuery({ keyword: "" });
              }}
            />
            <ServerSelect
              placeholder="按服务器筛选"
              style={{ flex: "1 1 180px", minWidth: 0, maxWidth: "100%" }}
              size="large"
              value={query.serverId}
              onChange={(serverId) => updateQuery({ serverId })}
            />
            <Button aria-label="刷新域名" icon={<IconReload size="1.25em" />} size="large" onClick={refresh} />
            <Button type="primary" size="large" icon={<IconPlus size="1.25em" />} onClick={() => setEditor({})}>
              新增域名
            </Button>
          </div>
        </div>
        {error && data && <div className="mt-3 text-error">刷新失败：{unwrapErrMsg(error)}</div>}
        <Table<DomainModel>
          className="asset-list-table mt-4"
          rowKey="id"
          loading={loading}
          dataSource={data?.items ?? []}
          tableLayout="fixed"
          expandable={{ showExpandColumn: false, expandedRowKeys: expandedKeys, expandedRowRender: (record) => <DomainDetails record={record} /> }}
          locale={{
            emptyText: loading ? (
              <Skeleton />
            ) : (
              <Empty
                className="py-24"
                title={error ? "加载失败" : "还没有域名记录"}
                description={error ? unwrapErrMsg(error) : "新增域名后可关联服务器、维护注册和到期时间，并查看匹配的 SSL 证书。"}
                icon={<IconWorld size={24} />}
              />
            ),
          }}
          pagination={{ current: query.page, total: data?.totalItems ?? 0, pageSize: 15, showSizeChanger: false }}
          onChange={(pagination, _, sorter) => {
            const active = Array.isArray(sorter) ? sorter[0] : sorter;
            const field = active.columnKey === "registeredAt" ? "registeredAt" : "expiresAt";
            const sort = active.order ? `${active.order === "descend" ? "-" : ""}${field},id` : undefined;
            setQuery((current) => ({ ...current, page: sort !== current.sort ? 1 : (pagination.current ?? 1), sort }));
          }}
          columns={[
            {
              key: "domain",
              title: "域名",
              width: "25%",
              onCell: () => ({ "aria-label": "域名", className: "asset-list-cell-primary" }),
              render: (_, record) => (
                <div className="min-w-0">
                  <Typography.Text strong copyable className="wrap-anywhere">
                    {record.domain}
                  </Typography.Text>
                  <RegistrationSummary record={record} />
                </div>
              ),
            },
            {
              key: "serverRef",
              title: "所属服务器",
              width: "17%",
              onCell: () => ({ "aria-label": "所属服务器" }),
              render: (_, record) =>
                record.expand?.serverRef ? (
                  <div>
                    <Link to={`/servers?keyword=${encodeURIComponent(record.expand.serverRef.host)}`}>{record.expand.serverRef.name}</Link>
                    <div className="text-xs text-gray-500">{record.expand.serverRef.host}</div>
                  </div>
                ) : (
                  <Typography.Text type="secondary">未关联</Typography.Text>
                ),
            },
            {
              key: "registeredAt",
              title: "注册时间",
              width: "13%",
              onCell: () => ({ "aria-label": "注册时间" }),
              sorter: true,
              sortOrder: query.sort?.startsWith("-registeredAt") ? "descend" : query.sort?.startsWith("registeredAt") ? "ascend" : null,
              render: (_, record) => dateText(record.registeredAt),
            },
            {
              key: "expiresAt",
              title: "到期时间",
              width: "16%",
              onCell: () => ({ "aria-label": "到期时间" }),
              sorter: true,
              sortOrder: query.sort?.startsWith("-expiresAt") ? "descend" : query.sort?.startsWith("expiresAt") ? "ascend" : null,
              render: (_, record) => {
                const badge = expiryBadge(record.expiresAt);
                return (
                  <div className="space-y-1">
                    <div>{dateText(record.expiresAt)}</div>
                    {badge && (
                      <div>
                        <Tag color={badge.color}>{badge.text}</Tag>
                      </div>
                    )}
                    {record.autoLookup && record.registrationInfo?.expiresAt && (
                      <div className="text-xs text-gray-500">
                        {record.registrationInfo.expiryKind === "registrar"
                          ? "注册商到期"
                          : record.registrationInfo.expiryKind === "registry"
                            ? "注册局到期"
                            : "WHOIS 到期"}
                      </div>
                    )}
                  </div>
                );
              },
            },
            {
              key: "ssl",
              title: "SSL 证书",
              width: "17%",
              onCell: () => ({ "aria-label": "SSL 证书" }),
              render: (_, record) => {
                if (!record.ssl) return <Typography.Text type="secondary">未匹配证书</Typography.Text>;
                const status = sslLabels[record.ssl.status];
                const badge = expiryBadge(record.ssl.validityNotAfter);
                return (
                  <div>
                    <Tooltip title="查看项目中的证书记录">
                      <Button type="link" className="h-auto! p-0!" onClick={() => setCertificateId(record.ssl!.id)}>
                        <Tag color={status.color}>{status.label}</Tag>
                      </Button>
                    </Tooltip>
                    <div className="mt-1 text-xs">{dateText(record.ssl.validityNotAfter)}</div>
                    {badge && (
                      <div className="mt-1">
                        <Tag color={badge.color}>{badge.text}</Tag>
                      </div>
                    )}
                  </div>
                );
              },
            },
            {
              key: "actions",
              title: "操作",
              width: "12%",
              onCell: () => ({ "aria-label": "操作", className: "asset-list-cell-actions" }),
              render: (_, record) => (
                <Space size={2} wrap>
                  <Button
                    type="link"
                    size="small"
                    className="px-1!"
                    aria-label="展开域名详情"
                    aria-expanded={expandedKeys.includes(record.id)}
                    onClick={() => setExpandedKeys((current) => (current.includes(record.id) ? [] : [record.id]))}
                  >
                    {expandedKeys.includes(record.id) ? "收起" : "详情"}
                  </Button>
                  <Tooltip title={record.autoLookup ? "同步注册信息，同一主域名一分钟内复用结果" : "编辑域名并启用自动获取后可同步"}>
                    <Button
                      aria-label="同步注册信息"
                      type="text"
                      size="small"
                      disabled={!record.autoLookup || (!!syncingId && syncingId !== record.id)}
                      loading={syncingId === record.id}
                      onClick={() => syncRegistration(record)}
                    >
                      同步
                    </Button>
                  </Tooltip>
                  <Button aria-label="编辑域名" type="text" size="small" icon={<IconEdit size="1.25em" />} onClick={() => setEditor({ record })} />
                  <Button aria-label="删除域名" type="text" danger size="small" icon={<IconTrash size="1.25em" />} onClick={() => remove(record)} />
                </Space>
              ),
            },
          ]}
        />
      </div>
      {editor && (
        <DomainForm
          record={editor.record}
          onSuccess={() => {
            setEditor(undefined);
            refresh();
          }}
          onOpenChange={(open) => {
            if (!open) setEditor(undefined);
          }}
        />
      )}
      {certificateId && (
        <Suspense fallback={<div className="p-4">加载证书…</div>}>
          <CertificateDrawer key={certificateId} id={certificateId} onClose={() => setCertificateId(undefined)} />
        </Suspense>
      )}
    </div>
  );
}
