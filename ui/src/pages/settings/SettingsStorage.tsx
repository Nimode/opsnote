import { useState } from "react";
import { useRequest } from "ahooks";
import { Alert, App, Button, Card, Col, Descriptions, Divider, Form, Input, Row, Skeleton, Space, Tag, Typography } from "antd";

import { getSecurityStatus } from "@/api/security";
import { getStorageInfo, setStorageLocation } from "@/api/storage";
import { unwrapErrMsg } from "@/utils/error";

const formatBytes = (bytes: number) => {
  if (!bytes) return "0 B";
  const unit = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), 4);
  return `${(bytes / 1024 ** unit).toFixed(unit ? 2 : 0)} ${["B", "KB", "MB", "GB", "TB"][unit]}`;
};
const labels: Record<string, string> = {
  database: "主数据库（证书、资产和工作流）",
  logs: "系统日志数据库",
  backups: "备份文件",
  storage: "上传文件",
  temporary: "临时文件",
};

export default function SettingsStorage() {
  const { message, notification } = App.useApp();
  const [form] = Form.useForm<{ path: string }>();
  const [saving, setSaving] = useState(false);
  const { data, loading, error, refreshAsync } = useRequest(getStorageInfo);
  const { data: security } = useRequest(getSecurityStatus);
  const save = async (path: string) => {
    setSaving(true);
    try {
      await setStorageLocation(path);
      message.success(path ? "已保存，重启后端时迁移数据并生效" : "已取消待生效的路径变更");
      form.resetFields();
      await refreshAsync().catch(() => message.warning("变更已保存，存储信息刷新失败，请稍后刷新"));
    } catch (err) {
      notification.error({ title: "存储位置保存失败", description: unwrapErrMsg(err) });
    } finally {
      setSaving(false);
    }
  };
  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h2 className="mb-0!">存储位置管理</h2>
        <Button loading={loading} disabled={saving} onClick={() => void refreshAsync().catch(() => undefined)}>
          刷新信息
        </Button>
      </div>
      {error && <Alert type="error" showIcon title="无法读取存储信息" description={unwrapErrMsg(error)} className="mb-4" />}
      {!data ? (
        loading && <Skeleton active />
      ) : (
        <>
          {data.offlineRestoreOnly && (
            <Alert
              type="info"
              showIcon
              className="mb-4"
              title="Windows 备份恢复步骤"
              description={
                <ol className="my-0 pl-5">
                  <li>停止后端，保留当前数据目录和备份文件的副本。</li>
                  <li>将业务备份完整解压到新的数据目录。</li>
                  <li>恢复匹配的原主密钥，并将 OPSNOTE_MASTER_KEY_FILE 指向该密钥文件。使用解压后的目录启动后端，确认可以读取证书和授权。</li>
                </ol>
              }
            />
          )}
          {security?.masterKeyFile && (
            <Alert
              type="info"
              showIcon
              className="mb-4"
              title="独立主密钥需要单独备份"
              description={
                <span>
                  主密钥不包含在业务备份中，请另行安全保存；恢复数据库时必须同时恢复原主密钥。
                  <br />
                  <span className="break-all">{security.masterKeyFile}</span>
                </span>
              }
            />
          )}
          {data.lastError && <Alert type="error" showIcon title="上次迁移失败，当前继续使用原数据目录" description={data.lastError} className="mb-4" />}
          {data.warning && <Alert type="warning" showIcon title="部分占用统计未完成" description={data.warning} className="mb-4" />}
          <Row gutter={[12, 12]} className="mb-4">
            <Col xs={24} sm={8}>
              <Card size="small" title="数据目录占用">
                <Typography.Text strong>
                  {formatBytes(data.usage.bytes)}
                  {!data.usage.complete && "（部分）"}
                </Typography.Text>
                <div>{data.usage.files} 个文件</div>
              </Card>
            </Col>
            <Col xs={24} sm={8}>
              <Card size="small" title="当前磁盘可用">
                <Typography.Text strong>{formatBytes(data.free)}</Typography.Text>
              </Card>
            </Col>
            <Col xs={24} sm={8}>
              <Card size="small" title="当前磁盘容量">
                <Typography.Text strong>{formatBytes(data.total)}</Typography.Text>
              </Card>
            </Col>
          </Row>
          <Descriptions
            bordered
            column={1}
            size="small"
            className="mb-4"
            items={[
              {
                key: "current",
                label: "当前数据目录",
                children: (
                  <Typography.Text copyable className="break-all">
                    {data.current}
                  </Typography.Text>
                ),
              },
              { key: "anchor", label: "启动配置目录", children: <span className="break-all">{data.anchor}</span> },
              {
                key: "pending",
                label: "待生效目录",
                children: data.pending ? (
                  <span className="break-all">
                    {data.pending} <Tag color="orange">重启后迁移</Tag>
                  </span>
                ) : (
                  "无待生效变更"
                ),
              },
              { key: "scannedAt", label: "统计时间", children: new Date(data.scannedAt).toLocaleString() },
            ]}
          />
          <div className="space-y-3">
            {data.items.map((item) => (
              <Card key={item.kind} size="small" title={labels[item.kind] || item.kind}>
                <div className="break-all">
                  <Typography.Text copyable>{item.path}</Typography.Text>
                </div>
                <div className="mt-2">
                  {formatBytes(item.usage.bytes)} · {item.usage.files} 个文件{!item.usage.complete && " · 部分统计"}
                  {item.remote && (
                    <Tag color="blue" className="ml-2!">
                      已配置 S3，此处仅统计本地
                    </Tag>
                  )}
                </div>
              </Card>
            ))}
          </div>

          <Divider />
          <h3>修改数据目录</h3>
          <Alert
            type="info"
            showIcon
            className="mb-4"
            title="保存后重启后端生效"
            description="请输入运行服务器上的绝对路径，目标目录必须为空且可写，父目录也需可写以便原子切换。重启时完整复制现有本地数据，成功后切换到新目录，原目录保留。迁移后继续使用原启动参数，并保留启动配置目录。迁移期间请预留足够磁盘空间。"
          />
          <Form form={form} layout="vertical" disabled={saving} onFinish={(values) => save(values.path.trim())}>
            <Form.Item name="path" label="新的数据目录" rules={[{ required: true, whitespace: true, message: "请输入新的绝对路径" }]}>
              <Input placeholder={data.pending || "输入新目录的绝对路径"} autoComplete="off" />
            </Form.Item>
            <Space wrap>
              <Button type="primary" htmlType="submit" loading={saving}>
                保存，重启后迁移
              </Button>
              {data.pending && (
                <Button disabled={saving} onClick={() => void save("")}>
                  取消待生效变更
                </Button>
              )}
            </Space>
          </Form>
        </>
      )}
    </>
  );
}
