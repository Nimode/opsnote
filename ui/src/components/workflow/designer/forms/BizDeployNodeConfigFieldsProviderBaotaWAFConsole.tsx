import type { getI18n } from "react-i18next";
import { useTranslation } from "react-i18next";
import { z } from "zod";

const BizDeployNodeConfigFieldsProviderBaotaWAFConsole = () => {
  useTranslation();

  return <></>;
};

const getInitialValues = (): Nullish<z.infer<ReturnType<typeof getSchema>>> => {
  return {};
};

const getSchema = (_: { i18n?: ReturnType<typeof getI18n> }) => {
  return z.object({});
};

const ExportedComponent = Object.assign(BizDeployNodeConfigFieldsProviderBaotaWAFConsole, {
  getInitialValues,
  getSchema,
});

export default ExportedComponent;
