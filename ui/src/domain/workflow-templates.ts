import { getI18n } from "react-i18next";

import { CERTIFICATE_FORMATS } from "./certificate";
import { POST_DEPLOY_SCRIPTS, getBuiltinNotifyTemplate } from "./preset-templates";
import { DEPLOYMENT_PROVIDERS } from "./provider";
import {
  type ComparisonExpr,
  ExprType,
  type LogicalExpr,
  WORKFLOW_NODE_TYPES,
  WORKFLOW_TRIGGERS,
  type WorkflowModel,
  type WorkflowNode,
  type WorkflowNodeConfigForBizDeploy,
  type WorkflowNodeConfigForBizNotify,
  type WorkflowNodeConfigForBranchBlock,
  newNode,
} from "./workflow";

const CERTIFICATE_ALERT_WINDOW_SECONDS = String(30 * 24 * 60 * 60);

export const CERTIFICATE_DEPLOYMENT_TEMPLATE_KEYS = ["localnginx", "sshnginx", "existingdeploy"] as const;
export type CertificateDeploymentTemplateKey = (typeof CERTIFICATE_DEPLOYMENT_TEMPLATE_KEYS)[number];

export function newCertificateDeploymentWorkflow(key: CertificateDeploymentTemplateKey, { i18n = getI18n() } = {}) {
  const { t } = i18n;
  const node = (type: Parameters<typeof newNode>[0]) => newNode(type, { i18n });
  const scheduledRenewal = key !== "existingdeploy";
  const start = node(WORKFLOW_NODE_TYPES.START);
  const source = node(scheduledRenewal ? WORKFLOW_NODE_TYPES.BIZ_APPLY : WORKFLOW_NODE_TYPES.BIZ_UPLOAD);
  const deploy = node(WORKFLOW_NODE_TYPES.BIZ_DEPLOY);
  const guard = node(WORKFLOW_NODE_TYPES.TRYCATCH);

  deploy.data.config = { ...deploy.data.config, certificateOutputNodeId: source.id };
  if (scheduledRenewal) {
    const local = key === "localnginx";
    start.data.config = { trigger: WORKFLOW_TRIGGERS.SCHEDULED, triggerCron: "0 9 * * *" };
    source.data.config = { ...source.data.config, identifier: "domain" };
    deploy.data.name = t(`workflow.new.templates.template.${key}.deploy_node`);
    deploy.data.config = {
      ...deploy.data.config,
      provider: local ? DEPLOYMENT_PROVIDERS.LOCAL : DEPLOYMENT_PROVIDERS.SSH,
      providerConfig: {
        fileFormat: CERTIFICATE_FORMATS.PEM,
        filePathForCrt: "",
        filePathForKey: "",
        postCommand: POST_DEPLOY_SCRIPTS.nginx_reload,
        ...(local && { shellEnv: "sh" }),
      },
    };
  } else {
    source.data.name = t("workflow.new.templates.template.existingdeploy.source");
  }

  const notice = (id: "certificate_deployed" | "workflow_failed") => {
    const { name, subject, message } = getBuiltinNotifyTemplate(t, id);
    const result = node(WORKFLOW_NODE_TYPES.BIZ_NOTIFY);
    result.data.name = name;
    result.data.config = { subject, message };
    return result;
  };
  const check = node(WORKFLOW_NODE_TYPES.CONDITION);
  check.data.name = t("workflow.new.templates.deployment_result");
  const deployed = node(WORKFLOW_NODE_TYPES.BRANCHBLOCK);
  deployed.data.name = t("workflow.new.templates.deployment_completed");
  const wasDeployed: ComparisonExpr = {
    type: ExprType.Comparison,
    left: { type: ExprType.Variant, selector: { id: deploy.id, name: "node.skipped", type: "boolean" } },
    operator: "eq",
    right: { type: ExprType.Constant, value: "false", valueType: "boolean" },
  };
  deployed.data.config = { expression: wasDeployed };
  deployed.blocks = [notice("certificate_deployed")];
  check.blocks = [deployed];

  const [tryBlock, catchBlock] = guard.blocks!;
  tryBlock.blocks = [source, deploy, check];
  catchBlock.blocks!.unshift(notice("workflow_failed"));
  return {
    name: t(`workflow.new.templates.template.${key}.title`),
    description: t(`workflow.new.templates.template.${key}.description`),
    enabled: false,
    hasContent: false,
    hasDraft: true,
    graphDraft: { nodes: [start, guard, node(WORKFLOW_NODE_TYPES.END)] },
  } satisfies Partial<WorkflowModel>;
}

export function newImportedCertificateMonitor({ i18n = getI18n() } = {}) {
  const { t } = i18n;
  const text = (key: string) => t(`workflow.new.templates.template.importedcert.${key}`);
  const node = (type: Parameters<typeof newNode>[0]) => newNode(type, { i18n });
  const start = node(WORKFLOW_NODE_TYPES.START);
  start.data.config = { trigger: WORKFLOW_TRIGGERS.SCHEDULED, triggerCron: "0 9 * * *" };
  const source = node(WORKFLOW_NODE_TYPES.BIZ_UPLOAD);
  source.data.name = text("source");
  source.data.config = { source: "record", certificate: "", privateKey: "", _assetRefs: {} };
  const condition = node(WORKFLOW_NODE_TYPES.CONDITION);
  const invalid: ComparisonExpr = {
    type: ExprType.Comparison,
    left: { type: ExprType.Variant, selector: { id: source.id, name: "certificate.validity", type: "boolean" } },
    operator: "eq",
    right: { type: ExprType.Constant, value: "false", valueType: "boolean" },
  };
  const expiring: LogicalExpr = {
    type: ExprType.Logical,
    left: { ...invalid, right: { type: ExprType.Constant, value: "true", valueType: "boolean" } },
    operator: "and",
    right: {
      type: ExprType.Comparison,
      left: { type: ExprType.Variant, selector: { id: source.id, name: "certificate.secondsLeft", type: "number" } },
      operator: "lte",
      right: { type: ExprType.Constant, value: CERTIFICATE_ALERT_WINDOW_SECONDS, valueType: "number" },
    },
  };
  const notice = (kind: "invalid" | "expiring" | "failure") => {
    const result = node(WORKFLOW_NODE_TYPES.BIZ_NOTIFY);
    result.data.name = text(`${kind}_name`);
    result.data.config = { subject: text(`${kind}_subject`), message: text(`${kind}_message`) };
    return result;
  };
  condition.blocks![0].data.name = text("invalid_name");
  condition.blocks![0].data.config = { expression: invalid };
  condition.blocks![0].blocks = [notice("invalid")];
  condition.blocks![1].data.name = text("expiring_name");
  condition.blocks![1].data.config = { expression: expiring };
  condition.blocks![1].blocks = [notice("expiring")];
  const guard = node(WORKFLOW_NODE_TYPES.TRYCATCH);
  guard.blocks![0].blocks = [source, condition];
  guard.blocks![1].blocks!.unshift(notice("failure"));
  return {
    name: text("title"),
    description: text("description"),
    hasDraft: true,
    graphDraft: { nodes: [start, guard, node(WORKFLOW_NODE_TYPES.END)] },
  };
}

export const WORKFLOW_TEMPLATE_KEYS = [...CERTIFICATE_DEPLOYMENT_TEMPLATE_KEYS, "importedcert", "standard", "certtest"] as const;
export type WorkflowTemplateKey = "blank" | (typeof WORKFLOW_TEMPLATE_KEYS)[number];

export function newWorkflowFromTemplate(key: WorkflowTemplateKey, { i18n = getI18n() } = {}) {
  const { t } = i18n;
  const workflow = {
    name: t("workflow.new.templates.default_name"),
    description: t("workflow.new.templates.default_description"),
    graphDraft: { nodes: [] as WorkflowNode[] },
    hasDraft: true,
  };

  switch (key) {
    case "localnginx":
    case "sshnginx":
    case "existingdeploy":
      return newCertificateDeploymentWorkflow(key, { i18n });
    case "importedcert":
      return newImportedCertificateMonitor({ i18n });
    case "blank":
      {
        const startNode = newNode(WORKFLOW_NODE_TYPES.START, { i18n });
        const endNode = newNode(WORKFLOW_NODE_TYPES.END, { i18n });

        workflow.graphDraft.nodes = [startNode, endNode];
      }
      break;

    case "standard":
      {
        const startNode = newNode(WORKFLOW_NODE_TYPES.START, { i18n });
        const tryCatchNode = newNode(WORKFLOW_NODE_TYPES.TRYCATCH, { i18n });
        const applyNode = newNode(WORKFLOW_NODE_TYPES.BIZ_APPLY, { i18n });
        const deployNode = newNode(WORKFLOW_NODE_TYPES.BIZ_DEPLOY, { i18n });
        const notifyOnFailureNode = newNode(WORKFLOW_NODE_TYPES.BIZ_NOTIFY, { i18n });
        const endNode = newNode(WORKFLOW_NODE_TYPES.END, { i18n });

        deployNode.data.config = {
          ...deployNode.data.config,
          certificateOutputNodeId: applyNode.id,
        } as WorkflowNodeConfigForBizDeploy;

        notifyOnFailureNode.data.config = {
          ...notifyOnFailureNode.data.config,
          subject: "[运维手记] Workflow Failure Alert!",
          message: 'Your workflow "{{ $workflow.name }}" run has failed. Please check the details.',
        } as WorkflowNodeConfigForBizNotify;

        tryCatchNode.blocks!.at(0)!.blocks ??= [];
        tryCatchNode.blocks!.at(0)!.blocks!.push(applyNode, deployNode);
        tryCatchNode.blocks!.at(1)!.blocks ??= [];
        tryCatchNode.blocks!.at(1)!.blocks!.unshift(notifyOnFailureNode);

        workflow.graphDraft.nodes = [startNode, tryCatchNode, endNode];
      }
      break;

    case "certtest":
      {
        const startNode = newNode(WORKFLOW_NODE_TYPES.START, { i18n });
        const tryCatchNode = newNode(WORKFLOW_NODE_TYPES.TRYCATCH, { i18n });
        const monitorNode = newNode(WORKFLOW_NODE_TYPES.BIZ_MONITOR, { i18n });
        const conditionNode = newNode(WORKFLOW_NODE_TYPES.CONDITION, { i18n });
        const notifyOnExpiringSoonNode = newNode(WORKFLOW_NODE_TYPES.BIZ_NOTIFY, { i18n });
        const notifyOnExpiredNode = newNode(WORKFLOW_NODE_TYPES.BIZ_NOTIFY, { i18n });
        const notifyOnFailureNode = newNode(WORKFLOW_NODE_TYPES.BIZ_NOTIFY, { i18n });
        const endNode = newNode(WORKFLOW_NODE_TYPES.END, { i18n });

        notifyOnExpiringSoonNode.data.config = {
          ...notifyOnExpiringSoonNode.data.config,
          subject: "[运维手记] Certificate Expiry Alert!",
          message:
            "The certificate which you are monitoring will be expiring soon. Please pay attention to your website. \r\nDomains: {{ $certificate.subjectAltNames }} \r\nExpiration: {{ $certificate.notAfter }}({{ $certificate.daysLeft }} days left)",
        } as WorkflowNodeConfigForBizNotify;

        notifyOnExpiredNode.data.config = {
          ...notifyOnExpiredNode.data.config,
          subject: "[运维手记] Certificate Expiry Alert!",
          message:
            "The certificate which you are monitoring has already expired. Please pay attention to your website. \r\nDomains: {{ $certificate.subjectAltNames }} \r\nExpiration: {{ $certificate.notAfter }}",
        } as WorkflowNodeConfigForBizNotify;

        notifyOnFailureNode.data.config = {
          ...notifyOnFailureNode.data.config,
          subject: "[运维手记] Workflow Failure Alert!",
          message: 'Your workflow "{{ $workflow.name }}" run has failed. Please check the details.',
        } as WorkflowNodeConfigForBizNotify;

        tryCatchNode.blocks!.at(0)!.blocks ??= [];
        tryCatchNode.blocks!.at(0)!.blocks!.push(monitorNode, conditionNode);
        tryCatchNode.blocks!.at(1)!.blocks ??= [];
        tryCatchNode.blocks!.at(1)!.blocks!.unshift(notifyOnFailureNode);

        conditionNode.blocks!.at(0)!.data.name = t("workflow_node.condition.default_name.template_certtest_on_expiring_soon");
        conditionNode.blocks!.at(0)!.data.config = {
          ...conditionNode.blocks!.at(0)!.data.config,
          expression: {
            left: {
              left: {
                selector: {
                  id: monitorNode.id,
                  name: "certificate.validity",
                  type: "boolean",
                },
                type: "var",
              },
              operator: "eq",
              right: {
                type: "const",
                value: "true",
                valueType: "boolean",
              },
              type: "comparison",
            },
            operator: "and",
            right: {
              left: {
                selector: {
                  id: monitorNode.id,
                  name: "certificate.secondsLeft",
                  type: "number",
                },
                type: "var",
              },
              operator: "lte",
              right: {
                type: "const",
                value: CERTIFICATE_ALERT_WINDOW_SECONDS,
                valueType: "number",
              },
              type: "comparison",
            },
            type: "logical",
          },
        } as WorkflowNodeConfigForBranchBlock;
        conditionNode.blocks!.at(0)!.blocks ??= [];
        conditionNode.blocks!.at(0)!.blocks!.push(notifyOnExpiringSoonNode);
        conditionNode.blocks!.at(1)!.data.name = t("workflow_node.condition.default_name.template_certtest_on_expired");
        conditionNode.blocks!.at(1)!.data.config = {
          ...conditionNode.blocks!.at(1)!.data.config,
          expression: {
            left: {
              selector: {
                id: monitorNode.id,
                name: "certificate.validity",
                type: "boolean",
              },
              type: "var",
            },
            operator: "eq",
            right: {
              type: "const",
              value: "false",
              valueType: "boolean",
            },
            type: "comparison",
          },
        } as WorkflowNodeConfigForBranchBlock;
        conditionNode.blocks!.at(1)!.blocks ??= [];
        conditionNode.blocks!.at(1)!.blocks!.push(notifyOnExpiredNode);

        workflow.graphDraft.nodes = [startNode, tryCatchNode, endNode];
      }
      break;
  }
  return workflow;
}
