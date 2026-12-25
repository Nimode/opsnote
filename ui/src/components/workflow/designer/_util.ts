import { type FlowNodeEntity } from "@flowgram.ai/fixed-layout-editor";

import { type WorkflowNode as _WorkflowNode, duplicateNode as _duplicateNode } from "@/domain/workflow";

import { type DocumentJSON, type NodeJSON } from "./nodes/typings";

/** 克隆节点及子节点，并重新分配 ID。 */
export const duplicateNodeJSON = (node: NodeJSON, options?: { withCopySuffix?: boolean }) => {
  return _duplicateNode(node as _WorkflowNode, options);
};

/** 返回当前执行路径的前序节点，排除旁路分支的输出及停用节点。 */
export const getAllPreviousNodes = (node: FlowNodeEntity): FlowNodeEntity[] => {
  if (node == null) return [];
  const graph = node.document.toJSON() as DocumentJSON;
  const find = (nodes: NodeJSON[], inherited: string[], depth = 0): string[] | undefined => {
    if (depth > 64) return;
    const available = [...inherited];
    for (const current of nodes) {
      if (current.id === node.id) return available;
      const nested = find((current.blocks ?? []) as NodeJSON[], current.data?.disabled ? [] : available, depth + 1);
      if (nested) return nested;
      if (!current.data?.disabled) available.push(current.id);
    }
  };
  return (find(graph.nodes, []) ?? [])
    .toReversed()
    .map((id) => node.document.getNode(id))
    .filter((value): value is FlowNodeEntity => value != null && !value.isStart);
};
