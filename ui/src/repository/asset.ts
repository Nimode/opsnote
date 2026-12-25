import { get as apiGet, post as apiPost } from "@/api/_api";
import type { AssetListQuery, DomainCertificate, DomainModel, ServerModel, ServerOption, WebsiteModel } from "@/domain/asset";
import { getPocketBase } from "@/repository/_pocketbase";
import { assetFilter } from "@/utils/asset-query";

const pb = getPocketBase();

export const COLLECTION_SERVERS = "servers";
export const COLLECTION_WEBSITES = "websites";

export async function listDomains(query: AssetListQuery) {
  const result = await pb.collection("domains").getList<DomainModel>(query.page, 15, {
    sort: query.sort || "domain,id",
    filter: assetFilter("domains", query, (expression, params) => pb.filter(expression, params)),
    expand: "serverRef",
    fields:
      "id,domain,serverRef,registeredAt,expiresAt,autoLookup,registrationInfo,tags,remark,created,updated,expand.serverRef.id,expand.serverRef.name,expand.serverRef.host",
    requestKey: "asset-domains",
  });
  if (result.items.length) {
    const ids = result.items.map((record) => record.id).join(",");
    const response = await apiGet<Record<string, DomainCertificate | null>>({ url: `/api/assets/domain-certificates?ids=${encodeURIComponent(ids)}` });
    result.items = result.items.map((record) => ({ ...record, ssl: response.data?.[record.id] ?? null }));
  }
  return result;
}

export type DomainInput = Pick<DomainModel, "domain" | "serverRef" | "registeredAt" | "expiresAt" | "autoLookup" | "tags" | "remark">;

function domainPayload(data: DomainInput): DomainInput {
  return {
    domain: data.domain.trim(),
    serverRef: data.serverRef || "",
    registeredAt: data.registeredAt || "",
    expiresAt: data.expiresAt || "",
    autoLookup: data.autoLookup ?? true,
    tags: data.tags ?? [],
    remark: data.remark ?? "",
  };
}

export async function createDomain(data: DomainInput): Promise<DomainModel> {
  return await pb.collection("domains").create<DomainModel>(domainPayload(data), { expand: "serverRef" });
}

export async function updateDomain(id: string, data: DomainInput): Promise<DomainModel> {
  return await pb.collection("domains").update<DomainModel>(id, domainPayload(data));
}

export async function removeDomain(id: string): Promise<void> {
  await pb.collection("domains").delete(id);
}

export async function refreshDomainRegistration(id: string): Promise<DomainModel> {
  const response = await apiPost<DomainModel>({ url: `/api/assets/domains/${encodeURIComponent(id)}/refresh-registration`, body: {} });
  return response.data!;
}

// ---------- 服务器 ----------

export async function listServers(query: AssetListQuery) {
  return await pb.collection(COLLECTION_SERVERS).getList<ServerModel>(query.page, 15, {
    sort: query.sort || "groupName,expireAt,name,id",
    filter: assetFilter("servers", query, (expression, params) => pb.filter(expression, params)),
    requestKey: "asset-servers",
  });
}

export async function listServerOptions(keyword = "") {
  return await pb.collection(COLLECTION_SERVERS).getList<ServerOption>(1, 50, {
    fields: "id,name,host",
    sort: "name,id",
    filter: keyword.trim() ? pb.filter("name ~ {:keyword} || host ~ {:keyword}", { keyword: keyword.trim() }) : "",
    requestKey: null,
  });
}

export async function listServerGroups(): Promise<string[]> {
  const response = await apiGet<{ groups: string[] }>({ url: "/api/assets/server-groups" });
  return response.data?.groups ?? [];
}

export async function createServer(data: Partial<ServerModel>): Promise<ServerModel> {
  return await pb.collection(COLLECTION_SERVERS).create<ServerModel>(data);
}

export async function updateServer(id: string, data: Partial<ServerModel>): Promise<ServerModel> {
  return await pb.collection(COLLECTION_SERVERS).update<ServerModel>(id, data);
}

export async function removeServer(id: string): Promise<void> {
  await pb.collection(COLLECTION_SERVERS).delete(id);
}

// ---------- 网址 ----------

export async function listWebsites(query: AssetListQuery) {
  return await pb.collection(COLLECTION_WEBSITES).getList<WebsiteModel>(query.page, 15, {
    sort: query.sort || "name,id",
    filter: assetFilter("websites", query, (expression, params) => pb.filter(expression, params)),
    expand: "serverRef",
    fields:
      "id,name,url,port,serverRef,loginUsername,loginPassword,domainExpireAt,tags,remark,created,updated,expand.serverRef.id,expand.serverRef.name,expand.serverRef.host",
    requestKey: "asset-websites",
  });
}

type WebsiteInput = Omit<Partial<WebsiteModel>, "port"> & { port?: number | null };

export async function createWebsite(data: WebsiteInput): Promise<WebsiteModel> {
  const { expand: _expand, created: _c, updated: _u, ...payload } = data;
  return await pb.collection(COLLECTION_WEBSITES).create<WebsiteModel>(payload);
}

export async function updateWebsite(id: string, data: WebsiteInput): Promise<WebsiteModel> {
  const { expand: _expand, created: _c, updated: _u, ...payload } = data;
  return await pb.collection(COLLECTION_WEBSITES).update<WebsiteModel>(id, payload);
}

export async function removeWebsite(id: string): Promise<void> {
  await pb.collection(COLLECTION_WEBSITES).delete(id);
}

/**
 * 获取单条网址的明文密码。
 * 这是唯一返回明文的接口，调用方应为已登录的超级用户。
 */
export async function revealWebsitePassword(id: string): Promise<string> {
  const resp = await apiGet<{ password: string }>({
    url: `/api/assets/websites/${id}/reveal`,
  });
  return resp.data?.password ?? "";
}
