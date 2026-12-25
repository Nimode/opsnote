import type { TFunction } from "i18next";

const NOTIFICATION_TEMPLATE_IDS = ["certificate_issued", "certificate_expiring", "certificate_expired", "certificate_deployed", "workflow_failed"] as const;

export const POST_DEPLOY_SCRIPTS = {
  nginx_reload: "nginx -t && nginx -s reload",
  apache_reload: "apachectl configtest && apachectl graceful",
  caddy_reload: "caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile && systemctl reload caddy",
} as const;

export const getBuiltinNotifyTemplate = (t: TFunction, id: (typeof NOTIFICATION_TEMPLATE_IDS)[number]) => ({
  id,
  name: t(`preset.builtin.notification.${id}.name`),
  description: t(`preset.builtin.notification.${id}.description`),
  subject: t(`preset.builtin.notification.${id}.subject`, { skipInterpolation: true }),
  message: t(`preset.builtin.notification.${id}.message`, { skipInterpolation: true }),
});

export const getBuiltinNotifyTemplates = (t: TFunction) => NOTIFICATION_TEMPLATE_IDS.map((id) => getBuiltinNotifyTemplate(t, id));

export const getBuiltinPostDeployTemplates = (t: TFunction) =>
  Object.entries(POST_DEPLOY_SCRIPTS).map(([id, command]) => ({
    id,
    name: t(`preset.builtin.script.${id}.name`),
    description: t(`preset.builtin.script.${id}.description`),
    command,
  }));

export type BuiltinPreset = ReturnType<typeof getBuiltinNotifyTemplates>[number] | ReturnType<typeof getBuiltinPostDeployTemplates>[number];
