import { get, post } from "./_api";
export const getSecurityStatus = async () => (await get<{ mustChangePassword: boolean; masterKeyFile?: string }>({ url: "/api/security/status" })).data!;
export const changeSecurityPassword = (body: { oldPassword: string; password: string; passwordConfirm: string }) =>
  post({ url: "/api/security/password", body });
export const revealPrivateKey = async (id: string) =>
  (await post<{ privateKey: string }>({ url: `/api/security/certificates/${encodeURIComponent(id)}/reveal`, body: {} })).data!.privateKey;

export interface NetworkPolicy {
  enabled: boolean;
  allowedIPs: string[];
  trustedProxies: string[];
}
export interface NetworkSecurity {
  policy: NetworkPolicy;
  currentIP: string;
  peerIP: string;
}
export interface LoginProtection {
  persistentCooldown: boolean;
  accountConcurrency: number;
  globalConcurrency: number;
  mfaEnabled: boolean;
  smtpConfigured: boolean;
  emailConfigured: boolean;
  publicRegistrationEnabled: boolean;
}
export const getNetworkSecurity = async () => (await get<NetworkSecurity>({ url: "/api/security/network" })).data!;
export const saveNetworkSecurity = async (body: NetworkPolicy) => (await post<NetworkSecurity>({ url: "/api/security/network", body })).data!;
export const getLoginProtection = async () => (await get<LoginProtection>({ url: "/api/security/protection" })).data!;

export interface AccessReference {
  kind: string;
  id: string;
  name: string;
  location: string;
}
export const getAccessReferences = async (id: string) =>
  (await get<AccessReference[]>({ url: `/api/security/accesses/${encodeURIComponent(id)}/references` })).data!;

export interface SystemSMTP {
  enabled: boolean;
  host: string;
  port: number;
  username: string;
  hasPassword: boolean;
  tls: boolean;
  authMethod: string;
  localName: string;
  senderName: string;
  senderAddress: string;
}
export interface MFASettings {
  email: string;
  mfaEnabled: boolean;
  otpEnabled: boolean;
  smtp: SystemSMTP;
}
export const getMFASettings = async () => (await get<MFASettings>({ url: "/api/security/mfa" })).data!;
export const saveSystemSMTP = (body: Omit<SystemSMTP, "hasPassword"> & { password?: string; clearPassword?: boolean; currentPassword: string }) =>
  post({ url: "/api/security/smtp", body });
export const sendMFATest = async (body: { email: string; purpose: "enable" | "disable"; currentPassword: string }) =>
  (await post<{ challengeId: string; email: string; expiresIn: number; resendAfter: number }>({ url: "/api/security/mfa/test", body })).data!;
export const confirmMFA = async (body: { challengeId: string; code: string; currentPassword: string }) =>
  (await post<{ mfaEnabled: boolean; reauthenticate: boolean; email: string }>({ url: "/api/security/mfa/confirm", body })).data!;

export interface IPRecord {
  id: number;
  kind: "login" | "access";
  ip: string;
  peerIP: string;
  account: string;
  method: string;
  path: string;
  status: number;
  result: string;
  firstSeen: number;
  lastSeen: number;
  count: number;
}
export interface IPRecords {
  items: IPRecord[];
  total: number;
  page: number;
  pageSize: number;
  retentionDays: number;
  maxPerKind: number;
  dropped: number;
  writeErrors: number;
}
export const getIPRecords = async (filter: { kind: string; page: number; ip: string; result: string }) => {
  const query = new URLSearchParams({ ...filter, page: String(filter.page) });
  return (await get<IPRecords>({ url: `/api/security/ip-records?${query}` })).data!;
};
