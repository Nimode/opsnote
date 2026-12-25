import { useState } from "react";
import { useRequest } from "ahooks";
import { Alert, Button, Card, Descriptions, Input, Select, Space, Table, Tabs, Tag } from "antd";

import { type IPRecord, getIPRecords } from "@/api/security";
import { unwrapErrMsg } from "@/utils/error";

const results: Record<string, { label: string; color: string }> = {
  success: { label: "登录成功", color: "success" },
  failed: { label: "失败", color: "error" },
  blocked: { label: "已拦截", color: "warning" },
  mfa_required: { label: "待完成 MFA", color: "processing" },
  allowed: { label: "正常访问", color: "success" },
};
const formatTime = (value: number) => new Date(value).toLocaleString("zh-CN", { hour12: false });

export default function SettingsIPRecords() {
  const [kind, setKind] = useState("login");
  const [page, setPage] = useState(1);
  const [ip, setIP] = useState("");
  const [result, setResult] = useState("");
  const records = useRequest(() => getIPRecords({ kind, page, ip, result }), {
    refreshDeps: [kind, page, ip, result],
    pollingInterval: 15000,
    pollingWhenHidden: false,
  });
  return (
    <Card
      className="mt-4! min-w-0"
      title="IP 记录"
      extra={
        <Button loading={records.loading} onClick={() => void records.refreshAsync().catch(() => undefined)}>
          刷新记录
        </Button>
      }
    >
      <p className="text-sm text-gray-500">
        记录登录尝试和到达服务端的访问，每 15 秒刷新。保留最近 7 天，登录与访问各最多 10000
        条；同一分钟内相同来源、账号、入口和结果的重复访问合并计数。展开记录查看代理来源及接口入口。
      </p>
      <Tabs
        activeKey={kind}
        onChange={(key) => {
          setKind(key);
          setPage(1);
          setResult("");
        }}
        items={[
          { key: "login", label: "登录记录" },
          { key: "access", label: "访问记录" },
        ]}
      />
      <Space className="mb-4 flex w-full flex-wrap" wrap>
        <Input.Search
          className="w-full sm:w-[250px]"
          allowClear
          placeholder="按完整 IP 查询"
          aria-label="按完整 IP 查询"
          onSearch={(value) => {
            setIP(value.trim());
            setPage(1);
          }}
        />
        <Select
          className="w-full sm:w-[160px]"
          aria-label="筛选记录结果"
          value={result}
          onChange={(value) => {
            setResult(value);
            setPage(1);
          }}
          options={[
            { value: "", label: "全部结果" },
            ...(kind === "login" ? ["success", "failed", "blocked", "mfa_required"] : ["allowed", "failed", "blocked"]).map((value) => ({
              value,
              label: results[value].label,
            })),
          ]}
        />
      </Space>
      {records.error && <Alert className="mb-4" showIcon type="error" title="IP 记录读取失败" description={unwrapErrMsg(records.error)} />}
      {records.data && (records.data.dropped > 0 || records.data.writeErrors > 0) && (
        <Alert
          className="mb-4"
          showIcon
          type="warning"
          title="部分请求未能写入记录"
          description={`本次服务启动后，因记录队列满或写入失败，已有 ${records.data.dropped} 次请求未记录，写入失败 ${records.data.writeErrors} 次。`}
        />
      )}
      <Table<IPRecord>
        size="small"
        rowKey="id"
        scroll={{ x: "max-content" }}
        loading={records.loading}
        dataSource={records.data?.items ?? []}
        locale={{ emptyText: "暂无符合条件的 IP 记录" }}
        columns={[
          { title: "最近时间", dataIndex: "lastSeen", render: formatTime, responsive: ["sm"] },
          { title: "来源 IP", dataIndex: "ip", render: (value: string) => <span className="break-all">{value}</span> },
          {
            title: "账号",
            dataIndex: "account",
            responsive: ["md"],
            render: (value: string) => <span className="break-all">{value || "未登录 / 未识别"}</span>,
          },
          { title: "结果", dataIndex: "result", render: (value: string) => <Tag color={results[value]?.color}>{results[value]?.label || value}</Tag> },
          ...(kind === "access" ? [{ title: "次数", dataIndex: "count", width: 64 }] : []),
        ]}
        expandable={{
          expandedRowRender: (record) => (
            <Descriptions
              column={1}
              size="small"
              items={[
                { key: "time", label: "首次 / 最近", children: `${formatTime(record.firstSeen)} / ${formatTime(record.lastSeen)}` },
                { key: "peer", label: "直接连接来源", children: record.peerIP },
                { key: "account", label: "账号", children: record.account || "未登录 / 未识别" },
                {
                  key: "path",
                  label: "入口",
                  children: (
                    <span className="break-all">
                      {record.method} {record.path}
                    </span>
                  ),
                },
                { key: "status", label: "HTTP 状态", children: record.status },
              ]}
            />
          ),
        }}
        pagination={{
          current: page,
          pageSize: 20,
          total: records.data?.total ?? 0,
          showSizeChanger: false,
          onChange: setPage,
          showTotal: (total) => `共 ${total} 条`,
        }}
      />
    </Card>
  );
}
