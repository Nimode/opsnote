import { useTranslation } from "react-i18next";
export const useAppLocaleMenuItems = () => {
  const { i18n } = useTranslation();

  const items = Object.keys(i18n.store.data).map((key) => {
    return {
      key: key as string,
      label: i18n.store.data[key].name as string,
      onClick: () => {
        if (key !== (i18n.resolvedLanguage ?? i18n.language)) {
          i18n.changeLanguage(key);
          window.location.reload();
        }
      },
    };
  });

  return items;
};
