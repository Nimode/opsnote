import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { IconEdit, IconPlus, IconReload, IconServer, IconTrash } from "@tabler/icons-react";
import { useMount, useRequest } from "ahooks";
import { App, Button, DatePicker, Form, Input, InputNumber, Segmented, Select, Skeleton, Space, Table, Tag, Typography } from "antd";
import type { Dayjs } from "dayjs";
import dayjs from "dayjs";

import Empty from "@/components/Empty";
import ModalForm from "@/components/ModalForm";
import { type AssetListQuery, type ServerModel, UNGROUPED_LABEL, expiryBadge } from "@/domain/asset";
import { createServer, listServerGroups, listServers, removeServer, updateServer } from "@/repository/asset";
import { usePersistenceSettingsStore } from "@/stores/settings";
import { unwrapErrMsg } from "@/utils/error";

/** 每页展示的记录数 */
const PAGE_SIZE = 15;

interface ServerFormValues {
  name: string;
  host: string;
  sshPort?: number;
  provider?: string;
  region?: string;
  groupName?: string;
  expireAt?: Dayjs;
  tags?: string[];
  remark?: string;
}

export const ServerForm = ({
  record,
  onSuccess,
  onOpenChange,
}: {
  record?: ServerModel;
  onSuccess: (record: ServerModel) => void;
  onOpenChange: (open: boolean) => void;
}) => {
  const { notification } = App.useApp();

  const initialValues: Partial<ServerFormValues> = record
    ? {
        name: record.name,
        host: record.host,
        sshPort: record.sshPort ?? 22,
        provider: record.provider,
        region: record.region,
        groupName: record.groupName,
        expireAt: record.expireAt ? dayjs(record.expireAt) : undefined,
        tags: record.tags ?? [],
        remark: record.remark,
      }
    : { sshPort: 22, tags: [] };

  return (
    <ModalForm<ServerFormValues>
      title={record ? "编辑服务器" : "新增服务器"}
      open
      onOpenChange={onOpenChange}
      width={600}
      initialValues={initialValues}
      onFinish={async (values) => {
        const payload = {
          name: values.name?.trim(),
          host: values.host?.trim(),
          sshPort: values.sshPort ?? 22,
          provider: values.provider?.trim() ?? "",
          region: values.region?.trim() ?? "",
          groupName: values.groupName?.trim() ?? "",
          expireAt: values.expireAt ? values.expireAt.toISOString() : "",
          tags: values.tags ?? [],
          remark: values.remark ?? "",
        };

        try {
          const saved = record ? await updateServer(record.id, payload) : await createServer(payload);
          onSuccess(saved);
        } catch (err) {
          console.error(err);
          notification.error({ title: "保存失败", description: unwrapErrMsg(err) });
          throw err;
        }
      }}
    >
      <Form.Item name="name" label="名称" rules={[{ required: true, message: "请输入名称" }, { max: 64 }]}>
        <Input placeholder="例如：生产-Web-01" />
      </Form.Item>
      <Form.Item name="host" label="主机" rules={[{ required: true, message: "请输入 IP 或主机名" }]}>
        <Input placeholder="例如：192.168.3.125" />
      </Form.Item>
      <Form.Item name="sshPort" label="SSH 端口">
        <InputNumber min={1} max={65535} style={{ width: "100%" }} />
      </Form.Item>
      <Form.Item name="provider" label="厂商">
        <Input placeholder="华为云 / 阿里云 / 自建" />
      </Form.Item>
      <Form.Item name="region" label="地域">
        <Input placeholder="例如：华北-北京四" />
      </Form.Item>
      <Form.Item name="groupName" label="分组" tooltip="留空即为「未分组」">
        <Input placeholder={UNGROUPED_LABEL} />
      </Form.Item>
      <Form.Item name="expireAt" label="到期日">
        <DatePicker style={{ width: "100%" }} placeholder="选择到期日期" />
      </Form.Item>
      <Form.Item name="tags" label="标签">
        <Select mode="tags" placeholder="输入后回车添加" tokenSeparators={[","]} />
      </Form.Item>
      <Form.Item name="remark" label="备注">
        <Input.TextArea rows={3} placeholder="用途、配置摘要等" />
      </Form.Item>
    </ModalForm>
  );
};

const ServerList = () => {
  const { modal, notification } = App.useApp();

  const [searchParams] = useSearchParams();
  const [query, setQuery] = useState<AssetListQuery>({ page: 1, keyword: searchParams.get("keyword") || "" });
  const [editor, setEditor] = useState<{ record?: ServerModel }>();
  const warningDays = usePersistenceSettingsStore((state) => state.settings.assetsWarningDaysBeforeExpire);
  const loadSettings = usePersistenceSettingsStore((state) => state.loadSettings);
  useMount(() => loadSettings(false));
  const { data, loading, error, refresh } = useRequest(() => listServers({ ...query, warningDays }), {
    refreshDeps: [query, warningDays],
    onSuccess: (result) => {
      const lastPage = Math.max(1, result.totalPages);
      if (query.page > lastPage) setQuery((current) => ({ ...current, page: lastPage }));
    },
  });
  const { data: groups, refresh: refreshGroups } = useRequest(listServerGroups);
  const updateQuery = (patch: Partial<AssetListQuery>) => setQuery((current) => ({ ...current, ...patch, page: 1 }));
  const saved = () => {
    setEditor(undefined);
    refresh();
    refreshGroups();
  };

  const handleDelete = (record: ServerModel) => {
    modal.confirm({
      title: <span className="text-error">删除服务器</span>,
      content: `确定要删除「${record.name}」吗？关联的域名将失去服务器归属。`,
      icon: (
        <span className="anticon" role="img">
          <IconTrash className="text-error" size="1em" />
        </span>
      ),
      okText: "确认删除",
      cancelText: "取消",
      okButtonProps: { danger: true },
      onOk: async () => {
        try {
          await removeServer(record.id);
          refresh();
          refreshGroups();
        } catch (err) {
          console.error(err);
          notification.error({ title: "删除失败", description: unwrapErrMsg(err) });
        }
      },
    });
  };

  return (
    <div className="asset-list-page p-4 sm:px-6">
      <div className="container">
        <h1>服务器</h1>
      </div>

      <div className="container">
        <div className="asset-list-filters flex flex-wrap items-center justify-between gap-x-2 gap-y-3">
          <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2 md:max-w-200">
            <div>
              <Segmented
                options={[
                  { label: <span className="text-sm">全部</span>, value: "" },
                  { label: <span className="text-sm">30 天内到期</span>, value: "expiringSoon" },
                  { label: <span className="text-sm">已过期</span>, value: "expired" },
                ]}
                size="large"
                value={query.state ?? ""}
                onChange={(value) => updateQuery({ state: value as string })}
              />
            </div>
            <div className="min-w-0 flex-1 basis-48">
              <Input.Search
                className="text-sm placeholder:text-sm"
                allowClear
                placeholder="搜索名称、主机、厂商、标签"
                defaultValue={query.keyword}
                size="large"
                onSearch={(keyword) => updateQuery({ keyword })}
                onChange={(e) => {
                  if (!e.target.value) updateQuery({ keyword: "" });
                }}
              />
            </div>
            <div>
              <Button icon={<IconReload size="1.25em" />} size="large" onClick={refresh} />
            </div>
          </div>
          <div className="flex max-w-full flex-wrap items-center gap-2">
            <Select
              allowClear
              placeholder="按分组筛选"
              size="large"
              style={{ width: 160 }}
              options={(groups ?? []).map((group) => ({ label: group, value: group }))}
              value={query.group}
              onChange={(group) => updateQuery({ group })}
            />
            <Button type="primary" size="large" icon={<IconPlus size="1.25em" />} onClick={() => setEditor({})}>
              新增服务器
            </Button>
          </div>
        </div>

        <div className="relative mt-4">
          <Table<ServerModel>
            className="asset-list-table"
            rowKey={(record) => record.id}
            loading={loading}
            dataSource={data?.items ?? []}
            tableLayout="fixed"
            locale={{
              emptyText: loading ? (
                <Skeleton />
              ) : (
                <Empty
                  className="py-24"
                  title={error ? "加载失败" : "还没有记录服务器"}
                  description={error ? unwrapErrMsg(error) : "添加服务器后可跟踪到期时间，临近到期会在列表中高亮提醒。"}
                  icon={<IconServer size={24} />}
                  extra={
                    <Button icon={<IconPlus size="1.25em" />} type="primary" onClick={() => setEditor({})}>
                      新增服务器
                    </Button>
                  }
                />
              ),
            }}
            pagination={{
              current: query.page,
              total: data?.totalItems ?? 0,
              pageSize: PAGE_SIZE,
              showSizeChanger: false,
              hideOnSinglePage: false,
            }}
            onChange={(pagination, _, sorter) => {
              const active = Array.isArray(sorter) ? sorter[0] : sorter;
              const sort = active.order ? `${active.order === "descend" ? "-" : ""}expireAt,id` : undefined;
              setQuery((current) => ({ ...current, page: sort !== current.sort ? 1 : (pagination.current ?? 1), sort }));
            }}
            columns={[
              {
                key: "name",
                title: "名称",
                width: "21%",
                onCell: () => ({ "aria-label": "名称", className: "asset-list-cell-primary" }),
                render: (_, record) => (
                  <div className="flex flex-col">
                    <Typography.Text strong className="wrap-break-word">
                      {record.name}
                    </Typography.Text>
                    <Typography.Text type="secondary" className="text-xs! wrap-break-word">
                      {record.groupName?.trim() || UNGROUPED_LABEL}
                    </Typography.Text>
                  </div>
                ),
              },
              {
                key: "host",
                title: "主机",
                width: "20%",
                onCell: () => ({ "aria-label": "主机" }),
                render: (_, record) => (
                  <Typography.Text className="break-all">
                    {record.host}
                    {record.sshPort && record.sshPort !== 22 ? `:${record.sshPort}` : ""}
                  </Typography.Text>
                ),
              },
              {
                key: "provider",
                title: "厂商 / 地域",
                width: "18%",
                onCell: () => ({ "aria-label": "厂商 / 地域" }),
                render: (_, record) => {
                  return record.provider || record.region ? (
                    <div>
                      <div>{record.provider || "—"}</div>
                      {record.region && <div className="text-xs text-gray-500">{record.region}</div>}
                    </div>
                  ) : (
                    <Typography.Text type="secondary">—</Typography.Text>
                  );
                },
              },
              {
                key: "expireAt",
                title: "到期",
                width: "18%",
                onCell: () => ({ "aria-label": "到期" }),
                sorter: true,
                sortOrder: query.sort?.startsWith("-expireAt") ? "descend" : query.sort?.startsWith("expireAt") ? "ascend" : null,
                render: (_, record) => {
                  if (!record.expireAt) return <Typography.Text type="secondary">—</Typography.Text>;
                  const badge = expiryBadge(record.expireAt);
                  return (
                    <div className="space-y-1">
                      <div>{dayjs(record.expireAt).format("YYYY-MM-DD")}</div>
                      {badge && <Tag color={badge.color}>{badge.text}</Tag>}
                    </div>
                  );
                },
              },
              {
                key: "tags",
                title: "标签",
                width: "14%",
                onCell: () => ({ "aria-label": "标签" }),
                render: (_, record) =>
                  record.tags && record.tags.length > 0 ? (
                    <Space size={4} wrap>
                      {record.tags.map((tag) => (
                        <Tag key={tag}>{tag}</Tag>
                      ))}
                    </Space>
                  ) : (
                    <Typography.Text type="secondary">—</Typography.Text>
                  ),
              },
              {
                key: "actions",
                title: "操作",
                width: "9%",
                onCell: () => ({ "aria-label": "操作", className: "asset-list-cell-actions" }),
                render: (_, record) => (
                  <Space size={2} wrap>
                    <Button type="text" size="small" icon={<IconEdit size="1.25em" />} onClick={() => setEditor({ record })} />
                    <Button type="text" size="small" danger icon={<IconTrash size="1.25em" />} onClick={() => handleDelete(record)} />
                  </Space>
                ),
              },
            ]}
          />
        </div>
      </div>
      {editor && (
        <ServerForm
          record={editor.record}
          onSuccess={saved}
          onOpenChange={(open) => {
            if (!open) setEditor(undefined);
          }}
        />
      )}
    </div>
  );
};

export default ServerList;
