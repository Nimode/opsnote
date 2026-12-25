import { get, post } from "./_api";

export interface StorageUsage {
  bytes: number;
  files: number;
  complete: boolean;
}
export interface StorageInfo {
  current: string;
  anchor: string;
  pending: string;
  free: number;
  total: number;
  usage: StorageUsage;
  scannedAt: string;
  warning?: string;
  lastError?: string;
  offlineRestoreOnly: boolean;
  items: { kind: string; path: string; usage: StorageUsage; remote: boolean }[];
}
export const getStorageInfo = async () => (await get<StorageInfo>({ url: "/api/storage" })).data!;
export const setStorageLocation = async (path: string) => post({ url: "/api/storage/location", body: { path } });
