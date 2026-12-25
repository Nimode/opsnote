import { FlowNodeBaseType, FlowNodeSplitType } from "@flowgram.ai/fixed-layout-editor";

import { WORKFLOW_NODE_TYPES } from "@/domain/workflow";

export const conditionLayout = {
  type: WORKFLOW_NODE_TYPES.CONDITION,
  extend: FlowNodeSplitType.DYNAMIC_SPLIT,
};

export const branchBlockLayout = {
  type: WORKFLOW_NODE_TYPES.BRANCHBLOCK,
  extend: FlowNodeBaseType.BLOCK,
};
