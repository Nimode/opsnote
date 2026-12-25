import { isEqual } from "radash";
import { create } from "zustand";

import { WORKFLOW_NODE_TYPES, type WorkflowGraph, type WorkflowModel, type WorkflowNodeConfigForStart } from "@/domain/workflow";
import { get as getWorkflow, save as saveWorkflow, subscribe as subscribeWorkflow } from "@/repository/workflow";

import { type WorkflowStore } from "./types";

export const useWorkflowStore = create<WorkflowStore>((set, get) => {
  const currentWorkflow = () => {
    const { initialized, workflow } = get();
    if (!initialized) throw new Error("Workflow not initialized yet");
    return workflow;
  };

  let session = 0;
  let draftRevision = 0;
  let unsubscribe: (() => void) | undefined;
  const graphWrites = new Map<string, Promise<WorkflowModel>>();
  let scheduledDraft: { timer: ReturnType<typeof setTimeout>; save: () => void } | undefined;

  const isCurrent = (id: string, requestSession: number) => requestSession === session && get().workflow.id === id;

  const cancelScheduledDraft = () => {
    const pending = scheduledDraft;
    if (pending) clearTimeout(pending.timer);
    scheduledDraft = undefined;
    return pending;
  };

  const flushDraft = () => cancelScheduledDraft()?.save();

  const resetView = () => {
    flushDraft();
    session++;
    unsubscribe?.();
    unsubscribe = undefined;
    set({ workflow: {} as WorkflowModel, initialized: false });
  };

  const enqueueGraphWrite = (workflow: WorkflowModel, revision: number, patch: (previous: WorkflowModel) => Partial<WorkflowModel>) => {
    const id = workflow.id;
    const requestSession = session;
    const previous = graphWrites.get(id);
    const pending = (previous?.catch(() => getWorkflow(id)) ?? Promise.resolve(workflow)).then((current) => saveWorkflow({ ...patch(current), id }));
    graphWrites.set(id, pending);
    const finish = () => {
      if (graphWrites.get(id) === pending) graphWrites.delete(id);
    };

    return pending.then(
      (response) => {
        finish();
        if (!isCurrent(id, requestSession)) return;

        set(({ workflow }) => {
          const graphDraft = revision === draftRevision ? response.graphDraft : workflow.graphDraft;
          return {
            workflow: {
              ...workflow,
              trigger: response.trigger,
              triggerCron: response.triggerCron,
              graphContent: response.graphContent,
              hasContent: response.hasContent,
              graphDraft,
              hasDraft: revision === draftRevision ? response.hasDraft : !isEqual(graphDraft, response.graphContent),
              updated: response.updated,
            },
          };
        });
      },
      (error) => {
        finish();
        throw error;
      }
    );
  };

  const saveDraft = (workflow: WorkflowModel, graph: WorkflowGraph, revision: number) =>
    enqueueGraphWrite(workflow, revision, (previous) => ({ graphDraft: graph, hasDraft: !isEqual(graph, previous.graphContent) }));

  const updateField = async <K extends "name" | "description" | "enabled">(key: K, value: WorkflowModel[K]) => {
    const { id } = currentWorkflow();
    const requestSession = session;
    const response = await saveWorkflow({ id, [key]: value });
    if (isCurrent(id, requestSession)) set(({ workflow }) => ({ workflow: { ...workflow, [key]: response[key] } }));
  };

  const startConfig = (graph?: WorkflowGraph) => {
    if (graph?.nodes?.[0]?.type !== WORKFLOW_NODE_TYPES.START) throw new Error("Workflow graph is missing a start node");
    return graph.nodes[0].data.config as WorkflowNodeConfigForStart;
  };

  return {
    workflow: {} as WorkflowModel,
    initialized: false,

    init: async (id) => {
      resetView();
      const requestSession = session;
      try {
        await graphWrites.get(id)?.catch(() => {});
        if (requestSession !== session) return;
        const data = await getWorkflow(id);
        if (requestSession !== session) return;
        set({ workflow: data, initialized: true });

        const stop = await subscribeWorkflow(id, ({ record }) => {
          if (!isCurrent(id, requestSession) || record.id !== id) return;
          set(({ workflow }) => {
            if (record.updated && workflow.updated && record.updated < workflow.updated) return { workflow };
            if (scheduledDraft || graphWrites.has(id)) {
              return { workflow: { ...record, graphDraft: workflow.graphDraft, hasDraft: workflow.hasDraft } };
            }
            return { workflow: record };
          });
        });
        if (isCurrent(id, requestSession)) unsubscribe = stop;
        else stop?.();
      } catch (error) {
        if (requestSession === session) throw error;
      }
    },

    destroy: resetView,
    flushDraft,
    setName: (name) => updateField("name", name || ""),
    setDescription: (description) => updateField("description", description || ""),
    setEnabled: (enabled) => updateField("enabled", enabled),

    scheduleDraft: (graph, onError) => {
      const workflow = currentWorkflow();
      if (isEqual(workflow.graphDraft, graph)) return;
      const snapshot = structuredClone(graph);
      const revision = ++draftRevision;
      cancelScheduledDraft();
      set({ workflow: { ...workflow, graphDraft: snapshot, hasDraft: !isEqual(snapshot, workflow.graphContent) } });
      scheduledDraft = {
        timer: setTimeout(flushDraft, 300),
        save: () => void saveDraft(workflow, snapshot, revision).catch(onError),
      };
    },

    orchestrate: async (graph) => {
      const workflow = currentWorkflow();
      cancelScheduledDraft();
      await saveDraft(workflow, graph, ++draftRevision);
    },

    publish: async (graph) => {
      const workflow = currentWorkflow();
      const config = startConfig(graph);
      cancelScheduledDraft();
      await enqueueGraphWrite(workflow, ++draftRevision, () => ({
        trigger: config.trigger,
        triggerCron: config.triggerCron,
        graphDraft: graph,
        graphContent: graph,
        hasContent: true,
        hasDraft: false,
      }));
    },

    rollback: async () => {
      const workflow = currentWorkflow();
      cancelScheduledDraft();
      await enqueueGraphWrite(workflow, ++draftRevision, (previous) => {
        const graphDraft = previous.graphContent;
        const config = startConfig(graphDraft);
        return {
          trigger: config.trigger,
          triggerCron: config.triggerCron,
          hasContent: true,
          graphDraft,
          hasDraft: false,
        };
      });
    },
  };
});
