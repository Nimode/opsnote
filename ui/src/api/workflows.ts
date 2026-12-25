import { WORKFLOW_TRIGGERS, type WorkflowGraph } from "@/domain/workflow";

import { get as httpGet, post as httpPost } from "./_api";

export const validateWorkflowGraph = (graph: WorkflowGraph) => httpPost({ url: "/api/workflows/validate", body: { graph } });

export const previewCronExecutions = (expressions: string[], count = 1, signal?: AbortSignal) =>
  httpPost<{ items: (string[] | null)[] }>({
    url: "/api/workflows/cron-preview",
    body: { expressions, count },
    requestKey: null,
    signal,
  });

export const getStats = () => {
  type RespData = {
    concurrency: number;
    pendingRunIds: string[];
    processingRunIds: string[];
  };

  return httpGet<RespData>({
    url: `/api/workflows/stats`,
  });
};

export const startRun = (workflowId: string) => {
  return httpPost({
    url: `/api/workflows/${encodeURIComponent(workflowId)}/runs`,
    body: {
      trigger: WORKFLOW_TRIGGERS.MANUAL,
    },
  });
};

export const cancelRun = (workflowId: string, runId: string) => {
  return httpPost({
    url: `/api/workflows/${encodeURIComponent(workflowId)}/runs/${encodeURIComponent(runId)}/cancel`,
  });
};
