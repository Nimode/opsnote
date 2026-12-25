import { WORKFLOW_NODE_TYPES, WORKFLOW_TRIGGERS, type WorkflowModel, type WorkflowNodeConfigForBizApply, newNode } from "./workflow";

export function newCertificateApplication(config: WorkflowNodeConfigForBizApply, autoRenew: boolean): Partial<WorkflowModel> {
  const start = newNode(WORKFLOW_NODE_TYPES.START, {});
  const apply = newNode(WORKFLOW_NODE_TYPES.BIZ_APPLY, {});
  const end = newNode(WORKFLOW_NODE_TYPES.END, {});
  start.data.config = autoRenew ? { trigger: WORKFLOW_TRIGGERS.SCHEDULED, triggerCron: "0 9 * * *" } : { trigger: WORKFLOW_TRIGGERS.MANUAL };
  apply.data.name = "申请 SSL 证书";
  apply.data.config = structuredClone(config);
  const graph = { nodes: [start, apply, end] };
  const target = (config.identifier === "ip" ? config.ipaddrs : config.domains).split(";")[0];
  return {
    name: `证书申请 · ${target}`.slice(0, 100),
    description: "申请 SSL 证书，并按工作流的触发设置执行续签。",
    trigger: autoRenew ? WORKFLOW_TRIGGERS.SCHEDULED : WORKFLOW_TRIGGERS.MANUAL,
    triggerCron: autoRenew ? "0 9 * * *" : "",
    enabled: autoRenew,
    hasContent: true,
    hasDraft: false,
    graphContent: graph,
    graphDraft: structuredClone(graph),
  };
}
