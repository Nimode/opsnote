export interface ServerModel {
  id: string;
  name: string;
  host: string;
  sshPort?: number;
  provider?: string;
  region?: string;
  groupName?: string;
  expireAt?: string;
  tags?: string[];
  remark?: string;
  created: string;
  updated: string;
}

export interface WebsiteModel {
  id: string;
  name: string;
  /** 网址是唯一事实来源，域名与端口都从它解析 */
  url: string;
  port?: number;
  serverRef?: string;
  loginUsername?: string;
  /** 接口返回的永远是掩码或空字符串，明文需单独调 reveal 接口 */
  loginPassword?: string;
  domainExpireAt?: string;
  tags?: string[];
  remark?: string;
  created: string;
  updated: string;
  expand?: {
    serverRef?: ServerModel;
  };
}

/** 后端返回的密码掩码占位符 */
export const PASSWORD_MASK = "__encrypted__";

/** 分组为空的展示文案 */
export const UNGROUPED_LABEL = "未分组";

export interface AssetListQuery {
  page: number;
  keyword?: string;
  state?: string;
  warningDays?: number;
  group?: string;
  serverId?: string;
  sort?: string;
}

export type ServerOption = Pick<ServerModel, "id" | "name" | "host">;

export interface DomainCertificate {
  id: string;
  subjectName: string;
  issuerOrg: string;
  validityNotBefore: string;
  validityNotAfter: string;
  isRevoked: boolean;
  status: "valid" | "expired" | "revoked" | "pending" | "unknown";
}

export interface DomainModel {
  id: string;
  domain: string;
  serverRef?: string;
  registeredAt?: string;
  expiresAt?: string;
  autoLookup?: boolean;
  registrationInfo?: {
    domain?: string;
    registrar?: string;
    registeredAt?: string;
    expiresAt?: string;
    registeredSource?: string;
    expiresSource?: string;
    expiryKind?: "registry" | "registrar" | "whois";
    source?: string;
    queriedAt?: string;
    status?: "success" | "partial" | "failed";
    message?: string;
  };
  tags?: string[];
  remark?: string;
  created: string;
  updated: string;
  expand?: { serverRef?: ServerOption };
  ssl?: DomainCertificate | null;
}

/** 计算剩余天数：正数为剩余，负数为已过期，不足一天按一天计算 */
export function daysLeft(date?: string): number | undefined {
  if (!date) return undefined;
  const d = new Date(date);
  if (Number.isNaN(d.getTime())) return undefined;
  const days = (d.getTime() - Date.now()) / 86400000;
  return days < 0 ? Math.floor(days) : Math.ceil(days);
}

/** 到期徽章的颜色与文案 */
export function expiryBadge(date?: string): { color: string; text: string } | undefined {
  const days = daysLeft(date);
  if (days === undefined) return undefined;

  if (days < 0) return { color: "red", text: `已过期 ${Math.abs(days)} 天` };
  if (days <= 7) return { color: "red", text: `${days} 天后` };
  if (days <= 15) return { color: "volcano", text: `${days} 天后` };
  if (days <= 30) return { color: "gold", text: `${days} 天后` };
  return { color: "default", text: `${days} 天后` };
}

/** 是否在提醒阈值内（默认 30 天，不含已过期） */
export function isExpiringSoon(date?: string, threshold = 30): boolean {
  const days = daysLeft(date);
  return days !== undefined && days >= 0 && days <= threshold;
}

/** 是否已过期 */
export function isExpired(date?: string): boolean {
  const days = daysLeft(date);
  return days !== undefined && days < 0;
}

/** 从 URL 中提取域名与端口 */
export function parseUrl(raw: string): { domain: string; port?: number } {
  try {
    const u = new URL(raw.trim());
    const port = u.port ? parseInt(u.port, 10) : undefined;
    return { domain: u.hostname, port };
  } catch {
    return { domain: "" };
  }
}
