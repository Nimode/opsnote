import { useTranslation } from "react-i18next";
import { Collapse } from "antd";

import type { BuiltinPreset } from "@/domain/preset-templates";

export default function BuiltinPresetList({ templates }: { templates: BuiltinPreset[] }) {
  const { t } = useTranslation();

  return (
    <section className="mb-6">
      <h2 className="mb-3 text-base!">{t("preset.dropdown.option_group.builtin")}</h2>
      <Collapse
        accordion
        items={templates.map((template) => ({
          key: template.id,
          label: template.name,
          children: (
            <div className="space-y-3">
              <p>{template.description}</p>
              {"subject" in template && <div className="font-medium">{template.subject}</div>}
              <pre className="m-0 wrap-break-word whitespace-pre-wrap">{"message" in template ? template.message : template.command}</pre>
            </div>
          ),
        }))}
      />
    </section>
  );
}
