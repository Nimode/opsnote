import { useId, useMemo } from "react";
import { useTranslation } from "react-i18next";
import {
  ConstantKeys,
  Container,
  EntityManager,
  FixedLayoutContainerModule,
  FlowDocument,
  FlowDocumentContainerModule,
  FlowDocumentOptions,
  FlowLayoutDefault,
  FlowNodeBaseType,
  type FlowNodeEntity,
  type FlowNodeRegistry,
  FlowNodeTransitionData,
  type FlowTransitionLine,
  FlowTransitionLineEnum,
  PlaygroundContainerModule,
} from "@flowgram.ai/fixed-layout-editor";

import { DEPLOYMENT_PROVIDERS } from "@/domain/provider";
import { type Expr, ExprType, WORKFLOW_NODE_TYPES, WORKFLOW_TRIGGERS, type WorkflowGraph, type WorkflowNode } from "@/domain/workflow";

import { branchBlockLayout, conditionLayout } from "./designer/branch-layout";
import WorkflowGraphCoverSymbol, { type WorkflowGraphCoverSymbolName } from "./WorkflowGraphCoverSymbol";

const NODE = WORKFLOW_NODE_TYPES;
const WIDTH = 720;
const HEIGHT = 405;
const GRID_WIDTH = 100;
const GRID_HEIGHT = 58;
const COVER_SLOPE = GRID_HEIGHT / GRID_WIDTH;
const BRANCH_AXIS_SCALE = 0.82;
const ARTWORK_SCALE = 1.15;
const ARTWORK_PADDING = 8;

const colors = {
  normal: "#003db9",
  branch: "#d36400",
  invalid: "#9a3756",
  failure: "#b0090d",
};

type Tone = keyof typeof colors;
type Point = { x: number; y: number };
type NodeState = { node: WorkflowNode; tone: Tone; disabled: boolean };
type CoverNode = NodeState & { point: Point };
type CoverEdge = { points: Point[]; tone: Tone; label?: string; disabled: boolean; arrow: boolean };
type CoverMarker = { point: Point; tone: Tone; disabled: boolean };

const symbolWidths: Record<WorkflowGraphCoverSymbolName, number> = {
  manual: 49,
  scheduled: 49,
  end: 51,
  delay: 43,
  condition: 84,
  handler: 84,
  apply: 42,
  upload: 61,
  monitor: 57,
  deploy: 59,
  local: 57,
  ssh: 100,
  notify: 42,
};

function projectCoverPoint({ x, y }: Point): Point {
  const branchOffset = y * BRANCH_AXIS_SCALE;
  return { x: x + branchOffset, y: (branchOffset - x) * COVER_SLOPE };
}

const pointKey = ({ x, y }: Point) => `${Math.round(x * 1000)},${Math.round(y * 1000)}`;

function anchorArtworkPort(port: Point, center: Point): Point {
  return { x: port.x + (center.x - port.x) * 0.48, y: port.y };
}

function getCoverBounds(nodes: CoverNode[], edges: CoverEdge[], markers: CoverMarker[]) {
  let left = 0;
  let right = 0;
  let top = 0;
  let bottom = 0;

  function include(point: Point, paddingX: number, paddingY: number) {
    left = Math.min(left, point.x - paddingX);
    right = Math.max(right, point.x + paddingX);
    top = Math.min(top, point.y - paddingY);
    bottom = Math.max(bottom, point.y + paddingY);
  }

  for (const { node, point } of nodes) {
    const { symbol } = getNodeArtwork(node);
    include(point, (symbolWidths[symbol] * ARTWORK_SCALE) / 2 + ARTWORK_PADDING, 41);
  }
  for (const edge of edges) {
    for (const point of edge.points) include(point, ARTWORK_PADDING, ARTWORK_PADDING);
  }
  for (const { point } of markers) include(point, ARTWORK_PADDING, ARTWORK_PADDING);

  return { x: left, y: top, width: right - left, height: bottom - top };
}

function getBranchTone(parent: Tone, block: WorkflowNode): Tone {
  if (parent === "failure" || block.type === NODE.CATCHBLOCK) return "failure";
  if (parent === "invalid") return "invalid";
  const expression = block.data?.config?.expression as Expr | undefined;
  const checksInvalidCertificate =
    expression?.type === ExprType.Comparison &&
    expression.operator === "eq" &&
    expression.left?.type === ExprType.Variant &&
    expression.left.selector?.name === "certificate.validity" &&
    expression.right?.type === ExprType.Constant &&
    expression.right.valueType === "boolean" &&
    expression.right.value === "false";
  return checksInvalidCertificate ? "invalid" : "branch";
}

function collectNodeStates(graph: WorkflowGraph) {
  const states = new Map<string, NodeState>();
  function collect(nodes: WorkflowNode[], parentTone: Tone, parentDisabled: boolean) {
    for (const node of nodes) {
      const isBranch = node.type === NODE.TRYBLOCK || node.type === NODE.CATCHBLOCK || node.type === NODE.BRANCHBLOCK;
      const tone = isBranch ? getBranchTone(parentTone, node) : parentTone;
      const disabled = parentDisabled || !!node.data?.disabled;
      states.set(node.id, { node, tone, disabled });
      if (node.blocks?.length) collect(node.blocks, tone, disabled);
    }
  }
  collect(graph.nodes, "normal", false);
  return states;
}

function layoutGraph(graph?: WorkflowGraph) {
  const nodes: CoverNode[] = [];
  const edges: CoverEdge[] = [];
  const markers: CoverMarker[] = [];
  if (!graph?.nodes?.length) return { nodes, edges, markers, bounds: { x: 0, y: 0, width: 0, height: 0 } };

  const container = new Container();
  container.load(PlaygroundContainerModule, FlowDocumentContainerModule, FixedLayoutContainerModule);
  container.bind(FlowDocumentOptions).toConstantValue({
    defaultLayout: FlowLayoutDefault.HORIZONTAL_FIXED_LAYOUT,
    allNodesDefaultExpanded: true,
    constants: { [ConstantKeys.NODE_SPACING]: 56, [ConstantKeys.BRANCH_SPACING]: 96 },
  });
  const manager = container.get(EntityManager);
  const document = container.get(FlowDocument);
  const states = collectNodeStates(graph);
  const getState = (entity: FlowNodeEntity): NodeState | undefined => {
    for (let current: FlowNodeEntity | undefined = entity; current; current = current.parent) {
      const state = states.get(current.id);
      if (state) return state;
    }
  };

  try {
    manager.init();
    document.init();
    document.registerFlowNodes<FlowNodeRegistry>(conditionLayout, branchBlockLayout);
    document.fromJSON(graph, false);

    // Let the editor place the same node types and branches using thumbnail-sized bounds.
    const visuals = document.getAllNodes().flatMap((entity) => {
      const state = getState(entity);
      if (!state || entity.hidden) return [];
      const branchMarker = entity.flowNodeType === FlowNodeBaseType.BLOCK_ORDER_ICON;
      if (!branchMarker && entity.flowNodeType !== FlowNodeBaseType.BLOCK_ICON && entity.id !== state.node.id) return [];
      const { symbol } = getNodeArtwork(state.node);
      entity.transform.size = branchMarker ? { width: 12, height: 28 } : { width: symbolWidths[symbol], height: 60 };
      return [{ entity, state, branchMarker }];
    });
    document.transformer.refresh();
    document.layout.update();

    const arrowSources = new Set<string>();
    const inputs = new Map<string, Point>();
    const outputs = new Map<string, Point>();
    for (const { entity, state, branchMarker } of visuals) {
      const { x, y, width, height } = entity.bounds;
      const center = { x: x + width / 2, y: y + height / 2 };
      const point = projectCoverPoint(center);
      if (branchMarker) {
        markers.push({ point, tone: state.tone, disabled: state.disabled });
      } else {
        nodes.push({ ...state, point });
        arrowSources.add(entity.id);
        const { inputPoint, outputPoint } = entity.transform;
        inputs.set(pointKey(inputPoint), anchorArtworkPort(inputPoint, center));
        outputs.set(pointKey(outputPoint), anchorArtworkPort(outputPoint, center));
      }
    }

    for (const transition of document.getRenderDatas(FlowNodeTransitionData)) {
      const entity = transition.entity;
      const state = getState(entity);
      const tone = entity.flowNodeType === "catchInlineBlocks" ? "failure" : (state?.tone ?? "normal");
      for (const line of transition.lines) {
        if (line.type === FlowTransitionLineEnum.DRAGGING_LINE || line.isDraggingLine) continue;
        const label = state?.node.id === entity.id && line.type === FlowTransitionLineEnum.DIVERGE_LINE ? state.node.data?.name : undefined;
        const points = routeEdge(line);
        const input = inputs.get(pointKey(line.to));
        const output = outputs.get(pointKey(line.from));
        if (output) extendArtworkConnection(points, output, true);
        if (input) extendArtworkConnection(points, input, false);
        edges.push({
          points: points.map(projectCoverPoint),
          tone,
          label,
          disabled: state?.disabled ?? false,
          arrow: line.arrow !== false && (arrowSources.has(entity.id) || line.type === FlowTransitionLineEnum.DIVERGE_LINE),
        });
      }
    }

    return { nodes, edges, markers, bounds: getCoverBounds(nodes, edges, markers) };
  } finally {
    document.dispose();
    manager.dispose();
  }
}

const artworkByType = {
  [NODE.END]: { symbol: "end", name: "end" },
  [NODE.DELAY]: { symbol: "delay", name: "delay" },
  [NODE.CONDITION]: { symbol: "condition", name: "condition" },
  [NODE.TRYCATCH]: { symbol: "handler", name: "try_catch" },
  [NODE.BIZ_APPLY]: { symbol: "apply", name: "apply" },
  [NODE.BIZ_UPLOAD]: { symbol: "upload", name: "upload" },
  [NODE.BIZ_MONITOR]: { symbol: "monitor", name: "monitor" },
  [NODE.BIZ_DEPLOY]: { symbol: "deploy", name: "deploy" },
  [NODE.BIZ_NOTIFY]: { symbol: "notify", name: "notify" },
} satisfies Partial<Record<WorkflowNode["type"], { symbol: WorkflowGraphCoverSymbolName; name: string }>>;

function getNodeArtwork(node: WorkflowNode): { symbol: WorkflowGraphCoverSymbolName; name: string } {
  if (node.type === NODE.START) {
    const scheduled = node.data?.config?.trigger === WORKFLOW_TRIGGERS.SCHEDULED;
    return { symbol: scheduled ? "scheduled" : "manual", name: "start" };
  }
  if (node.type === NODE.BIZ_DEPLOY) {
    switch (node.data?.config?.provider) {
      case DEPLOYMENT_PROVIDERS.LOCAL:
        return { symbol: "local", name: "deploy" };
      case DEPLOYMENT_PROVIDERS.SSH:
        return { symbol: "ssh", name: "deploy" };
    }
  }
  return artworkByType[node.type as keyof typeof artworkByType] ?? { symbol: "condition", name: "branch_block" };
}

function routeEdge({ from, to, type, vertices }: FlowTransitionLine): Point[] {
  const start = { x: from.x, y: from.y };
  const end = { x: to.x, y: to.y };
  if (vertices?.length) return [start, ...vertices.map(({ x, y }) => ({ x, y })), end];
  if (from.x === to.x || from.y === to.y) return [start, end];

  const inset = Math.sign(to.x - from.x) * Math.min(20, Math.abs(to.x - from.x) / 2);
  const turnX = type === FlowTransitionLineEnum.DIVERGE_LINE ? from.x + inset : type === FlowTransitionLineEnum.MERGE_LINE ? to.x - inset : (from.x + to.x) / 2;
  return [start, { x: turnX, y: from.y }, { x: turnX, y: to.y }, end];
}

function extendArtworkConnection(points: Point[], port: Point, atStart: boolean) {
  const endpoint = atStart ? 0 : points.length - 1;
  const adjacent = atStart ? 1 : points.length - 2;
  if (points[adjacent].y === port.y) {
    points[endpoint] = port;
  } else if (atStart) {
    points.unshift(port);
  } else {
    points.push(port);
  }
}

function roundedPath(points: Point[]) {
  const [start, ...rest] = points;
  let path = `M${start.x} ${start.y}`;
  for (const [index, point] of rest.entries()) {
    const next = rest[index + 1];
    if (!next) return path + `L${point.x} ${point.y}`;
    const previous = points[index];
    const incomingLength = Math.hypot(previous.x - point.x, previous.y - point.y);
    const outgoingLength = Math.hypot(next.x - point.x, next.y - point.y);
    const radius = Math.min(10, incomingLength / 2, outgoingLength / 2);
    if (radius === 0) continue;
    const beforeX = point.x + ((previous.x - point.x) * radius) / incomingLength;
    const beforeY = point.y + ((previous.y - point.y) * radius) / incomingLength;
    const afterX = point.x + ((next.x - point.x) * radius) / outgoingLength;
    const afterY = point.y + ((next.y - point.y) * radius) / outgoingLength;
    path += `L${beforeX} ${beforeY}Q${point.x} ${point.y} ${afterX} ${afterY}`;
  }
  return path;
}

function CoverConnection({ edge }: { edge: CoverEdge }) {
  const { points, tone, label, disabled, arrow } = edge;
  let arrowPoint: (Point & { angle: number }) | undefined;
  let arrowSpan = 39;
  if (arrow) {
    for (let i = 1; i < points.length; i++) {
      const start = points[i - 1];
      const end = points[i];
      const dx = end.x - start.x;
      const dy = end.y - start.y;
      const span = Math.hypot(dx, dy);
      if (span >= arrowSpan) {
        arrowPoint = { x: start.x + dx / 2, y: start.y + dy / 2, angle: (Math.atan2(dy, dx) * 180) / Math.PI };
        arrowSpan = span;
      }
    }
  }
  return (
    <g opacity={disabled ? 0.45 : 1}>
      {label && <title>{label}</title>}
      <path d={roundedPath(points)} fill="none" stroke={colors[tone]} strokeWidth={5} strokeLinecap="round" strokeDasharray={disabled ? "5 4" : undefined} />
      {arrowPoint && (
        <path
          transform={`translate(${arrowPoint.x} ${arrowPoint.y}) rotate(${arrowPoint.angle})`}
          d="M-7-5 8 0-7 5Z"
          fill="#111821"
          stroke="#fff"
          strokeWidth={1.6}
        />
      )}
    </g>
  );
}

const WorkflowGraphCover = ({ graph, label }: { graph?: WorkflowGraph; label?: string }) => {
  const { t } = useTranslation();
  const gridId = useId();
  const { nodes, edges, markers, bounds } = useMemo(() => layoutGraph(graph), [graph]);
  const width = bounds.width + 2 * ARTWORK_PADDING;
  const height = bounds.height + 2 * ARTWORK_PADDING;
  const scale = Math.min(1.38, (WIDTH - 48) / width, (HEIGHT - 44) / height);
  const offsetX = (WIDTH - width * scale) / 2 + (ARTWORK_PADDING - bounds.x) * scale;
  const offsetY = (HEIGHT - height * scale) / 2 + (ARTWORK_PADDING - bounds.y) * scale;

  const renderNode = ({ node, point, tone, disabled }: CoverNode) => {
    const { symbol, name: type } = getNodeArtwork(node);
    const defaultName = t(`workflow_node.${type}.default_name`);
    const name =
      node.type === NODE.START && (!node.data?.name || node.data.name === defaultName)
        ? t(`workflow_node.start.form.trigger.option.${symbol}.label`)
        : node.data?.name || defaultName;
    return (
      <g key={node.id} data-cover-symbol={symbol} opacity={disabled ? 0.48 : 1} transform={`translate(${point.x} ${point.y})`}>
        <title>{name}</title>
        <g transform={`scale(${ARTWORK_SCALE})`}>
          <WorkflowGraphCoverSymbol symbol={symbol} alert={tone === "invalid" || tone === "failure" ? tone : undefined} />
        </g>
      </g>
    );
  };

  return (
    <svg
      aria-hidden={label ? undefined : true}
      aria-label={label}
      className="block h-auto w-full rounded-[inherit]"
      role={label ? "img" : undefined}
      viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
    >
      <defs>
        <pattern id={gridId} width={GRID_WIDTH} height={GRID_HEIGHT} patternUnits="userSpaceOnUse">
          <path
            d={`M0 ${GRID_HEIGHT / 2} ${GRID_WIDTH / 2} 0 ${GRID_WIDTH} ${GRID_HEIGHT / 2} ${GRID_WIDTH / 2} ${GRID_HEIGHT}Z`}
            fill="none"
            stroke="#cad2da"
            strokeWidth={0.8}
          />
        </pattern>
      </defs>
      <rect width={WIDTH} height={HEIGHT} fill="#f3f8fc" />
      <rect width={WIDTH} height={HEIGHT} fill={`url(#${gridId})`} />
      <g transform={`translate(${offsetX} ${offsetY}) scale(${scale})`}>
        {edges.map((edge, index) => (
          <CoverConnection key={index} edge={edge} />
        ))}
        {markers.map(({ point, tone, disabled }, index) => (
          <circle key={index} cx={point.x} cy={point.y} r={6.8} fill={colors[tone]} opacity={disabled ? 0.45 : 1} stroke="#fff" strokeWidth={1.4} />
        ))}
        {nodes.map(renderNode)}
      </g>
    </svg>
  );
};

export default WorkflowGraphCover;
