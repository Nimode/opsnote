import { useState } from "react";
import { useRequest } from "ahooks";
import { Alert, App, Button, Card, Col, Descriptions, Divider, Form, Input, Row, Skeleton, Space, Switch, Tag, Typography } from "antd";

import { getSecurityStatus } from "@/api/security";
import { getStorageInfo, setStorageLocation } from "@/api/storage";
import {
  type DesktopDirKind,
  getDesktopSettings,
  isTauriDesktop,
  openDesktopDir,
  quitDesktopApp,
  restartDesktopSidecar,
  setDesktopMinimizeToTray,
} from "@/utils/desktop";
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
  const inDesktop = isTauriDesktop();
  const [form] = Form.useForm<{ path: string }>();
  const [saving, setSaving] = useState(false);
  const [savingDesktop, setSavingDesktop] = useState(false);
  const { data, loading, error, refreshAsync } = useRequest(getStorageInfo);
  const { data: security } = useRequest(getSecurityStatus);
  const { data: desktopCfg, refresh: refreshDesktop } = useRequest(getDesktopSettings, { ready: inDesktop });

  const toggleMinimizeToTray = async (checked: boolean) => {
    setSavingDesktop(true);
    try {
      await setDesktopMinimizeToTray(checked);
      refreshDesktop();
      message.success(checked ? "已开启后台常驻：关闭窗口将隐藏到托盘" : "已关闭后台常驻：点击关闭将直接退出应用");
    } catch (err) {
      notification.error({ title: "桌面设置保存失败", description: unwrapErrMsg(err) });
    } finally {
      setSavingDesktop(false);
    }
  };

  const openDir = async (kind: DesktopDirKind) => {
    try {
      await openDesktopDir(kind);
    } catch (err) {
      notification.error({ title: "打开目录失败", description: unwrapErrMsg(err) });
    }
  };

  const restartSidecar = async () => {
    setSavingDesktop(true);
    try {
      await restartDesktopSidecar();
    } catch (err) {
      notification.error({ title: "重启核心服务失败", description: unwrapErrMsg(err) });
      setSavingDesktop(false);
    }
  };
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
      {inDesktop && desktopCfg && (
        <Card size="small" className="mb-4!" title="桌面端运行与路径适配">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <div className="min-w-0 flex-1">
              <div className="font-medium">后台常驻（关闭窗口时最小化到系统托盘）</div>
              <div className="text-xs text-stone-500 dark:text-stone-400">
                开启后点击右上角关闭会保留托盘并继续自动续签；关闭后点击关闭按钮将直接停止服务并退出。
              </div>
            </div>
            <Space wrap>
              <Switch checked={desktopCfg.minimizeToTray} loading={savingDesktop} onChange={(checked) => void toggleMinimizeToTray(checked)} />
              <Button size="small" loading={savingDesktop} onClick={() => void restartSidecar()}>
                重启核心服务
              </Button>
              <Button size="small" danger disabled={savingDesktop} onClick={() => void quitDesktopApp()}>
                退出桌面端
              </Button>
            </Space>
          </div>
          <Descriptions
            bordered
            column={1}
            size="small"
            items={[
              {
                key: "configFile",
                label: "桌面配置 (desktop-config.json)",
                children: (
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="break-all">{desktopCfg.configFile}</span>
                    <Button size="small" type="link" className="px-0!" onClick={() => void openDir("config")}>
                      打开配置目录
                    </Button>
                  </div>
                ),
              },
              {
                key: "activeData",
                label: "业务数据目录",
                children: (
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="break-all">{desktopCfg.activeDataDir}</span>
                    <Button size="small" type="link" className="px-0!" onClick={() => void openDir("data")}>
                      打开数据目录
                    </Button>
                  </div>
                ),
              },
              {
                key: "secretDir",
                label: "主密钥目录",
                children: (
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="break-all">{desktopCfg.secretDir}</span>
                    <Button size="small" type="link" className="px-0!" onClick={() => void openDir("secrets")}>
                      打开密钥目录
                    </Button>
                  </div>
                ),
              },
              {
                key: "logsDir",
                label: "桌面运行日志目录",
                children: (
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="break-all">{desktopCfg.logsDir}</span>
                    <Button size="small" type="link" className="px-0!" onClick={() => void openDir("logs")}>
                      打开日志目录
                    </Button>
                  </div>
                ),
              },
            ]}
          />
        </Card>
      )}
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
            title={inDesktop ? "保存后重启核心服务生效" : "保存后重启后端生效"}
            description={
              inDesktop
                ? "桌面端默认将数据与配置存放在软件安装目录（若安装目录不可写则回退到系统本地应用目录），主密钥和桌面配置分开存放。如需迁往其他位置，请输入本机新的空目录绝对路径（父目录需可写），保存后点击「立即重启核心服务并迁移」即可生效。"
                : "请输入运行服务器上的绝对路径，目标目录必须为空且可写，父目录也需可写以便原子切换。重启时完整复制现有本地数据，成功后切换到新目录，原目录保留。迁移后继续使用原启动参数，并保留启动配置目录。迁移期间请预留足够磁盘空间。"
            }
          />
          <Form form={form} layout="vertical" disabled={saving} onFinish={(values) => save(values.path.trim())}>
            <Form.Item name="path" label="新的数据目录" rules={[{ required: true, whitespace: true, message: "请输入新的绝对路径" }]}>
              <Input placeholder={data.pending || "输入新目录的绝对路径"} autoComplete="off" />
            </Form.Item>
            <Space wrap>
              <Button type="primary" htmlType="submit" loading={saving}>
                保存，重启后迁移
              </Button>
              {inDesktop && data.pending && (
                <Button loading={savingDesktop} onClick={() => void restartSidecar()}>
                  立即重启核心服务并迁移
                </Button>
              )}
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
