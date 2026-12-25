import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { IconActivity, IconCertificate, IconClock, IconHierarchy3, IconPlus, IconReload, IconServer, IconShieldCheck, IconWorld } from "@tabler/icons-react";
import { useRequest } from "ahooks";
import { Alert, App, Button, Card, Empty, Segmented, Skeleton, Tag, Tooltip, Typography } from "antd";
import dayjs from "dayjs";

import { get as getStatistics } from "@/api/statistics";
import WorkflowRunDetailDrawer from "@/components/workflow/WorkflowRunDetailDrawer";
import WorkflowStatus from "@/components/workflow/WorkflowStatus";
import { type DashboardRun } from "@/domain/statistics";
import { get as getWorkflowRun } from "@/repository/workflowRun";
import { unwrapErrMsg } from "@/utils/error";

const kindLabels = { domain: "域名", server: "服务器", certificate: "SSL 证书" };
const paths = { domain: "/domains", server: "/servers", certificate: "/certificates" };

function Metric({ label, value, detail, icon, onClick }: { label: string; value?: number; detail?: string; icon: React.ReactNode; onClick: () => void }) {
  return (
    <button
      className="flex min-w-0 cursor-pointer flex-col items-stretch rounded-xl border border-stone-200/60 bg-transparent p-4 text-left transition-colors hover:border-orange-400 focus-visible:outline-2 focus-visible:outline-orange-500 sm:p-5 dark:border-stone-700"
      onClick={onClick}
    >
      <div className="flex items-center justify-between gap-3">
        <span className="text-sm text-stone-500 dark:text-stone-400">{label}</span>
        <span className="text-primary">{icon}</span>
      </div>
      <div className="my-2 text-3xl font-semibold tabular-nums sm:text-4xl">{value ?? "—"}</div>
      {detail && <div className="text-sm text-stone-500 dark:text-stone-400">{detail}</div>}
    </button>
  );
}

export default function Dashboard() {
  const navigate = useNavigate();
  const { notification } = App.useApp();
  const [runView, setRunView] = useState("recent");
  const { data: response, loading, error, refresh } = useRequest(getStatistics, { pollingInterval: 60000, pollingWhenHidden: false });
  const data = response?.data;
  const { drawerProps, ...runDrawer } = WorkflowRunDetailDrawer.useDrawer();
  const openRun = async (run: DashboardRun) => {
    const drawer = runDrawer.open({
      data: {
        id: run.id,
        workflowRef: run.workflowId,
        status: run.status,
        startedAt: run.startedAt,
        endedAt: run.endedAt,
        trigger: "",
        created: run.startedAt,
        updated: run.startedAt,
      },
      loading: true,
    });
    try {
      drawer.safeUpdate({ data: await getWorkflowRun(run.id), loading: false });
    } catch (err) {
      drawer.safeUpdate({ loading: false });
      notification.error({ title: "运行详情加载失败", description: unwrapErrMsg(err) });
    }
  };
  const expired = data ? data.domainExpired + data.serverExpired + data.certificateExpired : undefined;
  const expiring = data ? data.domainExpiringSoon + data.serverExpiringSoon + data.certificateExpiringSoon : undefined;
  const runs = runView === "recent" ? data?.recentRuns : data?.failedRuns;
  const risks = data
    ? [
        { name: "域名", expired: data.domainExpired, soon: data.domainExpiringSoon, path: "/domains" },
        { name: "服务器", expired: data.serverExpired, soon: data.serverExpiringSoon, path: "/servers" },
        { name: "SSL 证书", expired: data.certificateExpired, soon: data.certificateExpiringSoon, path: "/certificates" },
      ]
    : [];
  return (
    <div className="p-4 md:px-6">
      <div className="container space-y-5">
        <header className="flex flex-wrap items-center justify-between gap-4">
          <h1 className="mb-0!">仪表盘</h1>
          <div className="flex items-center gap-3">
            <span className="text-sm text-stone-500 dark:text-stone-400">{data ? `${dayjs(data.updatedAt).format("HH:mm:ss")} 更新` : "正在获取数据"}</span>
            <Button icon={<IconReload size="1em" />} loading={loading} onClick={refresh}>
              刷新
            </Button>
          </div>
        </header>
        {error && (
          <Alert
            showIcon
            type="error"
            title={data ? "数据更新失败，当前显示上次结果" : "仪表盘加载失败"}
            description={unwrapErrMsg(error)}
            action={
              <Button size="small" onClick={refresh}>
                重试
              </Button>
            }
          />
        )}
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <Metric
            label="域名"
            value={data?.domainTotal}
            detail={data ? `${data.domainUnknown} 个未登记到期日期` : undefined}
            icon={<IconWorld size={22} />}
            onClick={() => navigate("/domains")}
          />
          <Metric
            label="服务器"
            value={data?.serverTotal}
            detail={data ? `${data.serverUnknown} 个未登记到期日期` : undefined}
            icon={<IconServer size={22} />}
            onClick={() => navigate("/servers")}
          />
          <Metric
            label="SSL 证书"
            value={data?.certificateTotal}
            detail={data ? `${data.certificateExpiringSoon} 个即将到期 · ${data.certificateExpired} 个已过期` : undefined}
            icon={<IconCertificate size={22} />}
            onClick={() => navigate("/certificates")}
          />
          <Metric
            label="工作流"
            value={data?.workflowTotal}
            detail={data ? `${data.workflowScheduled} 个定时启用 · ${data.workflowDisabled} 个未启用` : undefined}
            icon={<IconHierarchy3 size={22} />}
            onClick={() => navigate("/workflows")}
          />
        </div>
        <div className="grid gap-5 xl:grid-cols-2">
          <Card
            title="到期风险"
            extra={
              <Tooltip title={data ? `域名 / 服务器 ${data.assetsWarningDays} 天，证书 ${data.certificatesWarningDays} 天` : undefined}>
                <IconClock size={18} className="text-stone-400" />
              </Tooltip>
            }
            className="h-full min-w-0"
          >
            <div className="mb-5 grid grid-cols-2 gap-4">
              {[
                ["已过期", expired, "text-error"],
                ["即将到期", expiring, "text-warning"],
              ].map(([label, value, color]) => (
                <div key={String(label)}>
                  <div className="text-sm text-stone-500 dark:text-stone-400">{label}</div>
                  <div className={`mt-1 text-3xl font-semibold tabular-nums ${value ? color : ""}`}>
                    {value ?? "—"}
                    <span className="ml-2 text-sm font-normal text-stone-400">项</span>
                  </div>
                </div>
              ))}
            </div>
            <Skeleton active loading={!data && loading} paragraph={{ rows: 3 }}>
              <div className="space-y-3">
                {risks.map((row) => (
                  <div key={row.name} className="flex items-center justify-between gap-2 text-sm">
                    <Typography.Link onClick={() => navigate(row.path)}>{row.name}</Typography.Link>
                    <span className="text-stone-500 dark:text-stone-400">
                      <span className={row.expired ? "font-medium text-error" : ""}>{row.expired} 已过期</span>
                      <span className="mx-3 text-stone-300 dark:text-stone-600">/</span>
                      <span className={row.soon ? "font-medium text-warning" : ""}>{row.soon} 即将到期</span>
                    </span>
                  </div>
                ))}
              </div>
            </Skeleton>
          </Card>
          <Card title="工作流状态" extra={<IconActivity size={18} className="text-stone-400" />} className="h-full min-w-0">
            <div className="mb-5">
              <div className="text-sm text-stone-500 dark:text-stone-400">近 24 小时启动</div>
              <div className="mt-1 text-3xl font-semibold tabular-nums">
                {data?.runs24h ?? "—"}
                <span className="ml-2 text-sm font-normal text-stone-400">次</span>
              </div>
            </div>
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
              {[
                ["运行中", data?.running, "text-primary"],
                ["等待中", data?.pending, "text-stone-500"],
                ["24h 成功", data?.succeeded24h, "text-success"],
                ["24h 失败", data?.failed24h, data?.failed24h ? "text-error" : "text-stone-500"],
                ["24h 取消", data?.canceled24h, "text-stone-500"],
              ].map(([label, value, color]) => (
                <div key={String(label)} className="rounded-lg bg-stone-100/60 p-3 dark:bg-stone-800/60">
                  <div className="text-sm text-stone-500 dark:text-stone-400">{label}</div>
                  <div className={`mt-1 text-xl font-semibold tabular-nums ${color}`}>{value ?? "—"}</div>
                </div>
              ))}
            </div>
          </Card>
        </div>
        <div className="grid gap-5 xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]">
          <Card title="到期待处理" className="h-full min-w-0">
            {!data && loading ? (
              <Skeleton active />
            ) : !data?.expiryItems.length ? (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={data ? "当前提醒范围内没有到期事项" : "暂无可展示的数据"} />
            ) : (
              <div className="divide-y divide-stone-200/60 dark:divide-stone-700/60">
                {data.expiryItems.map((item) => {
                  const isExpired = dayjs(item.expiresAt).valueOf() <= dayjs(data.updatedAt).valueOf();
                  return (
                    <button
                      key={`${item.kind}-${item.id}`}
                      className="flex w-full min-w-0 cursor-pointer items-start justify-between gap-3 border-0 bg-transparent py-3 text-left first:pt-0 last:pb-0"
                      onClick={() => navigate(`${paths[item.kind]}?keyword=${encodeURIComponent(item.kind === "certificate" ? item.id : item.name)}`)}
                    >
                      <div className="min-w-0">
                        <div className="truncate text-sm font-medium" title={item.name}>
                          {item.name || item.id}
                        </div>
                        <div className="mt-1 text-sm text-stone-500 dark:text-stone-400">
                          {kindLabels[item.kind]} · {dayjs(item.expiresAt).format("YYYY-MM-DD")}
                        </div>
                      </div>
                      <Tag className="m-0! shrink-0" color={isExpired ? "red" : "gold"}>
                        {isExpired ? "已过期" : `${Math.max(1, Math.ceil(dayjs(item.expiresAt).diff(dayjs(data.updatedAt), "hour", true) / 24))} 天内到期`}
                      </Tag>
                    </button>
                  );
                })}
              </div>
            )}
          </Card>
          <Card
            title="运行记录"
            extra={
              <Segmented
                size="small"
                value={runView}
                onChange={setRunView}
                options={[
                  { label: "最近", value: "recent" },
                  { label: "24h 失败", value: "failed" },
                ]}
              />
            }
            className="h-full min-w-0"
          >
            {!data && loading ? (
              <Skeleton active />
            ) : !runs?.length ? (
              <Empty
                image={Empty.PRESENTED_IMAGE_SIMPLE}
                description={!data ? "暂无可展示的数据" : runView === "failed" ? "近 24 小时没有失败记录" : "暂无运行记录"}
              />
            ) : (
              <div className="divide-y divide-stone-200/60 dark:divide-stone-700/60">
                {runs.map((run) => (
                  <button
                    key={run.id}
                    className="flex w-full min-w-0 cursor-pointer items-center justify-between gap-3 border-0 bg-transparent py-3 text-left first:pt-0 last:pb-0"
                    onClick={() => void openRun(run)}
                  >
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium" title={run.name}>
                        {run.name}
                      </div>
                      <div className="mt-1 text-sm text-stone-500 dark:text-stone-400">{dayjs(run.startedAt).format("MM-DD HH:mm:ss")}</div>
                    </div>
                    <span className="shrink-0">
                      <WorkflowStatus type="filled" value={run.status} />
                    </span>
                  </button>
                ))}
              </div>
            )}
          </Card>
        </div>
        <section>
          <h3 className="mb-3 text-sm! font-medium!">常用操作</h3>
          <div className="flex flex-wrap gap-3">
            <Button icon={<IconCertificate size="1em" />} onClick={() => navigate("/workflows/new?template=certificate")}>
              申请证书
            </Button>
            <Button icon={<IconPlus size="1em" />} onClick={() => navigate("/workflows/new")}>
              新建工作流
            </Button>
            <Button icon={<IconShieldCheck size="1em" />} onClick={() => navigate("/settings/security")}>
              安全设置
            </Button>
          </div>
        </section>
      </div>
      <WorkflowRunDetailDrawer {...drawerProps} />
    </div>
  );
}
