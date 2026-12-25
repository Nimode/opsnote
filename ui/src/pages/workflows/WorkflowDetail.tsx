import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Outlet, useLocation, useNavigate, useParams } from "react-router-dom";
import { IconEdit, IconHistory, IconPlayerPlay, IconRobot } from "@tabler/icons-react";
import { useSize } from "ahooks";
import { App, Button, Input, type InputRef, Segmented, Skeleton, Spin } from "antd";

import { startRun as startWorkflowRun } from "@/api/workflows";
import Show from "@/components/Show";
import { WORKFLOW_RUN_STATUSES } from "@/domain/workflowRun";
import { useZustandShallowSelector } from "@/hooks";
import { useWorkflowStore } from "@/stores/workflow";
import { mergeCls } from "@/utils/css";
import { unwrapErrMsg } from "@/utils/error";

const WorkflowDetail = () => {
  const location = useLocation();
  const navigate = useNavigate();

  const { t } = useTranslation();

  const { message, modal, notification } = App.useApp();

  const { id: workflowId } = useParams();
  const { workflow, initialized, init, destroy, flushDraft, setEnabled } = useWorkflowStore(
    useZustandShallowSelector(["workflow", "initialized", "init", "destroy", "flushDraft", "setEnabled"])
  );
  const isReady = initialized && workflow.id === workflowId;
  useEffect(() => {
    Promise.try(() => init(workflowId!)).catch((err) => {
      console.error(err);
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
    });

    return () => {
      destroy();
    };
  }, [workflowId, init, destroy, notification, t]);

  const divHeaderRef = useRef<HTMLDivElement>(null);
  const divHeaderSize = useSize(divHeaderRef);

  const tabs = [
    ["design", "workflow.detail.design.tab", <IconRobot size="1em" />],
    ["runs", "workflow.detail.runs.tab", <IconHistory size="1em" />],
  ] satisfies [string, string, React.ReactElement][];
  const tabValue = location.pathname.split("/")[3];
  useEffect(() => {
    const subpath = location.pathname.split("/")[3];
    if (!subpath) {
      navigate(`/workflows/${workflowId}/design`, { replace: true });
      return;
    }
  }, [location.pathname, workflowId, navigate]);

  const handleTabChange = (value: string) => {
    flushDraft();
    navigate(`/workflows/${workflowId}/${value}`);
  };

  const runButtonDisabled = useMemo(() => !workflow.hasContent, [workflow]);
  const [runRequestPending, setRunButtonLoading] = useState(false);
  const runButtonLoading =
    runRequestPending || workflow.lastRunStatus === WORKFLOW_RUN_STATUSES.PENDING || workflow.lastRunStatus === WORKFLOW_RUN_STATUSES.PROCESSING;

  const handleRunClick = () => {
    const { promise, resolve } = Promise.withResolvers();
    if (workflow.hasDraft) {
      modal.confirm({
        title: t("workflow.action.execute.modal.title"),
        content: t("workflow.action.execute.modal.content"),
        onOk: () => resolve(void 0),
      });
    } else {
      resolve(void 0);
    }

    promise.then(async () => {
      if (useWorkflowStore.getState().workflow.id !== workflow.id) return;
      try {
        setRunButtonLoading(true);

        await startWorkflowRun(workflow.id);
        setRunButtonLoading(false);

        message.info(t("workflow.text.running_prompt"));
      } catch (err) {
        setRunButtonLoading(false);

        console.error(err);
        message.warning(t("common.text.operation_failed"));
      }
    });
  };

  const handleActiveClick = async () => {
    try {
      if (!workflow.enabled && !workflow.graphContent) {
        message.warning(t("workflow.text.unpublished_warning"));
        return;
      }

      await setEnabled(!workflow.enabled);
    } catch (err) {
      console.error(err);
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });
    }
  };

  return (
    <div className="flex size-full flex-col">
      <div className="p-4 sm:px-6" ref={divHeaderRef}>
        <div className="relative z-11 container flex justify-between gap-4 not-md:flex-wrap">
          <div className="min-w-0 flex-1 not-md:w-full not-md:flex-none">
            <Show
              when={isReady}
              fallback={
                <h1>
                  <Spin />
                </h1>
              }
            >
              <WorkflowDetailBaseName key={workflow.id} />
              <WorkflowDetailBaseDescription key={workflow.id} />
            </Show>

            <div className="mt-3 flex max-w-full justify-center overflow-x-auto md:absolute md:-bottom-12 md:left-1/2 md:z-1 md:mt-0 md:-translate-x-1/2">
              <Segmented
                className="shadow-sm"
                options={tabs.map(([key, label, icon]) => ({
                  value: key,
                  label: <span className="px-2 text-sm">{t(label)}</span>,
                  icon: (
                    <span className="anticon scale-125" role="img">
                      {icon}
                    </span>
                  ),
                }))}
                size="large"
                value={tabValue}
                onChange={handleTabChange}
              />
            </div>
          </div>
          <div className="not-md:w-full">
            <Show when={isReady}>
              <div className="flex flex-wrap items-center gap-2 not-md:justify-end">
                <Button onClick={handleActiveClick}>{workflow.enabled ? t("workflow.action.disable.button") : t("workflow.action.enable.button")}</Button>
                <Button disabled={runButtonDisabled} icon={<IconPlayerPlay size="1.25em" />} loading={runButtonLoading} type="primary" onClick={handleRunClick}>
                  {t("workflow.action.execute.button")}
                </Button>
              </div>
            </Show>
          </div>
        </div>
      </div>

      <div
        className="min-w-0 flex-1 p-3 sm:p-4"
        style={{
          minHeight: `calc(max(360px, 100% - ${divHeaderSize?.height ?? 0}px))`,
        }}
      >
        <Show
          when={isReady}
          fallback={
            <div className="container pt-12">
              <Skeleton active />
            </div>
          }
        >
          <Outlet />
        </Show>
      </div>
    </div>
  );
};

const WorkflowDetailBaseName = () => {
  const { t } = useTranslation();

  const { notification } = App.useApp();

  const { workflow, initialized, ...workflowStore } = useWorkflowStore(useZustandShallowSelector(["workflow", "initialized", "setName"]));

  const inputRef = useRef<InputRef>(null);
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState("");

  const handleEditClick = () => {
    if (!initialized) return;

    setEditing(true);
    setValue(workflow.name);
    setTimeout(() => {
      inputRef.current?.focus({ cursor: "all" });
    }, 0);
  };

  const handleValueChange = (value: string) => {
    setValue(value);
  };

  const handleValueConfirm = async (value: string) => {
    value = value.trim();
    if (!value || value === (workflow.name || "") || useWorkflowStore.getState().workflow.id !== workflow.id) {
      setEditing(false);
      return;
    }

    setEditing(false);

    try {
      await workflowStore.setName(value);
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

      throw err;
    }
  };

  return (
    <div className="group/input relative flex items-center gap-1">
      <h1 className={mergeCls("break-all", { invisible: editing })} onDoubleClick={handleEditClick}>
        <Show when={initialized} fallback={<Spin />}>
          {workflow.name || t("workflow.detail.baseinfo.name.placeholder")}
        </Show>
      </h1>
      <Show when={initialized}>
        <Button
          className={mergeCls("mb-2 opacity-0 transition-opacity group-hover/input:opacity-100", {
            invisible: editing,
          })}
          icon={<IconEdit size="1.25em" stroke="1.25" />}
          type="text"
          onClick={handleEditClick}
        />
      </Show>
      <Input
        className={mergeCls("absolute top-0 left-0", editing ? "block" : "hidden")}
        ref={inputRef}
        maxLength={100}
        placeholder={t("workflow.detail.baseinfo.name.placeholder")}
        size="large"
        value={value}
        variant="filled"
        onBlur={(e) => handleValueConfirm(e.target.value)}
        onChange={(e) => handleValueChange(e.target.value)}
        onPressEnter={(e) => e.currentTarget.blur()}
      />
    </div>
  );
};

const WorkflowDetailBaseDescription = () => {
  const { t } = useTranslation();

  const { notification } = App.useApp();

  const { workflow, initialized, ...workflowStore } = useWorkflowStore(useZustandShallowSelector(["workflow", "initialized", "setDescription"]));

  const inputRef = useRef<InputRef>(null);
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState("");

  const handleEditClick = () => {
    if (!initialized) return;

    setEditing(true);
    setValue(workflow.description || "");
    setTimeout(() => {
      inputRef.current?.focus({ cursor: "all" });
    }, 0);
  };

  const handleValueChange = (value: string) => {
    setValue(value);
  };

  const handleValueConfirm = async (value: string) => {
    value = value.trim();
    if (!value || value === (workflow.description || "") || useWorkflowStore.getState().workflow.id !== workflow.id) {
      setEditing(false);
      return;
    }

    setEditing(false);

    try {
      await workflowStore.setDescription(value);
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

      throw err;
    }
  };

  return (
    <div className="group/input relative flex items-center gap-1">
      <p className={mergeCls("text-base text-gray-500", { invisible: editing })} onDoubleClick={handleEditClick}>
        <Show when={initialized} fallback={"\u00A0"}>
          {workflow.description || t("workflow.detail.baseinfo.description.placeholder")}
        </Show>
      </p>
      <Show when={initialized}>
        <Button
          className={mergeCls("mb-4 opacity-0 transition-opacity group-hover/input:opacity-100", {
            invisible: editing,
          })}
          icon={<IconEdit size="1.25em" stroke="1.25" />}
          type="text"
          onClick={handleEditClick}
        />
      </Show>
      <Input
        className={mergeCls("absolute top-0 left-0", editing ? "block" : "hidden")}
        ref={inputRef}
        maxLength={100}
        placeholder={t("workflow.detail.baseinfo.description.placeholder")}
        value={value}
        variant="filled"
        onBlur={(e) => handleValueConfirm(e.target.value)}
        onChange={(e) => handleValueChange(e.target.value)}
        onPressEnter={(e) => e.currentTarget.blur()}
      />
    </div>
  );
};

export default WorkflowDetail;
