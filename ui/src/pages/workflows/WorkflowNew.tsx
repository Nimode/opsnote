import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useSearchParams } from "react-router-dom";
import { IconArrowRight, IconCertificate, IconSquarePlus2, IconUpload } from "@tabler/icons-react";
import { App, Button, Card, Spin } from "antd";

import Show from "@/components/Show";
import WorkflowGraphCover from "@/components/workflow/WorkflowGraphCover";
import WorkflowGraphImportModal from "@/components/workflow/WorkflowGraphImportModal";
import { type WorkflowModel } from "@/domain/workflow";
import { WORKFLOW_TEMPLATE_KEYS, type WorkflowTemplateKey, newWorkflowFromTemplate } from "@/domain/workflow-templates";
import { save as saveWorkflow } from "@/repository/workflow";
import { unwrapErrMsg } from "@/utils/error";

import WorkflowCertificateApplication from "./WorkflowCertificateApplication";

const WorkflowNew = () => {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();

  const { i18n, t } = useTranslation();

  const { notification } = App.useApp();

  const templates = useMemo(
    () =>
      WORKFLOW_TEMPLATE_KEYS.map((key) => ({
        key,
        name: t(`workflow.new.templates.template.${key}.title`),
        description: t(`workflow.new.templates.template.${key}.description`),
        graph: newWorkflowFromTemplate(key, { i18n }).graphDraft,
      })),
    [i18n, t]
  );
  const [templateSelectKey, setTemplateSelectKey] = useState<WorkflowTemplateKey>();
  const [templatePending, setTemplatePending] = useState(false);

  const renderTemplateCard = ({ key, name, description, graph }: (typeof templates)[number]) => {
    return (
      <Card key={key} className="group/card size-full" cover={<WorkflowGraphCover graph={graph} />} hoverable onClick={() => handleTemplateClick(key)}>
        <div className="flex w-full items-center gap-4">
          <Card.Meta
            className="grow"
            title={
              <div className="flex w-full items-center justify-between gap-4 overflow-hidden transition-colors group-hover/card:text-primary">
                <div className="flex-1 truncate">{name}</div>
                <Show when={templatePending} fallback={<IconArrowRight className="opacity-0 transition-opacity group-hover/card:opacity-100" size="1.25em" />}>
                  <Spin spinning={templateSelectKey === key} />
                </Show>
              </div>
            }
            description={description}
          />
        </div>
      </Card>
    );
  };

  const { modalProps: workflowImportModalProps, ...workflowImportModal } = WorkflowGraphImportModal.useModal();

  const handleTemplateClick = async (key: WorkflowTemplateKey) => {
    if (templatePending) return;

    setTemplateSelectKey(key);
    setTemplatePending(true);

    try {
      const workflow = await saveWorkflow(newWorkflowFromTemplate(key, { i18n }));
      navigate(`/workflows/${workflow.id}`, { replace: true });
    } catch (err) {
      notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

      throw err;
    } finally {
      setTemplatePending(false);
      setTemplateSelectKey(void 0);
    }
  };

  const handleImportClick = async () => {
    if (templatePending) return;

    workflowImportModal.open().then(async (graph) => {
      setTemplatePending(true);

      try {
        let workflow = {} as WorkflowModel;
        workflow.name = t("workflow.new.templates.default_name");
        workflow.description = t("workflow.new.templates.default_description");
        workflow.graphDraft = graph;
        workflow.hasDraft = true;
        workflow = await saveWorkflow(workflow);
        navigate(`/workflows/${workflow.id}`, { replace: true });
      } catch (err) {
        notification.error({ title: t("common.text.request_error"), description: unwrapErrMsg(err) });

        throw err;
      } finally {
        setTemplatePending(false);
      }
    });
  };

  if (searchParams.get("template") === "certificate") return <WorkflowCertificateApplication />;

  return (
    <div className="p-4 sm:px-6">
      <div className="container">
        <h1>{t("workflow.new.heading")}</h1>
      </div>

      <div className="container">
        <div className="my-1.5">
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
            <Card className="size-full" styles={{ body: { padding: "1rem 0.5rem" } }} variant="borderless">
              <div className="flex flex-col gap-3">
                <Button
                  block
                  icon={<IconCertificate size="1.25em" />}
                  type="text"
                  disabled={templatePending}
                  onClick={() => navigate("/workflows/new?template=certificate")}
                >
                  <div className="w-full text-left">{t("workflow.new.button.apply_certificate")}</div>
                </Button>
                <Button block icon={<IconSquarePlus2 size="1.25em" />} type="text" onClick={() => handleTemplateClick("blank")}>
                  <div className="w-full text-left">{t("workflow.new.button.create")}</div>
                </Button>
                <Button block icon={<IconUpload size="1.25em" />} type="text" onClick={handleImportClick}>
                  <div className="w-full text-left">{t("workflow.new.button.import")}</div>
                </Button>
              </div>
            </Card>

            <WorkflowGraphImportModal {...workflowImportModalProps} />
          </div>
        </div>

        <div className="mt-8">
          <h3>{t("workflow.new.templates.title")}</h3>

          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
            {templates.map((template) => renderTemplateCard(template))}
          </div>
        </div>
      </div>
    </div>
  );
};

export default WorkflowNew;
