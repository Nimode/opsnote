import { ClientResponseError } from "pocketbase";

import { get, post } from "@/api/_api";
import type { CertificateModel } from "@/domain/certificate";
import type { WorkflowAssetRefs } from "@/domain/workflow";
import { getPocketBase } from "@/repository/_pocketbase";

export type { WorkflowAssetRefs } from "@/domain/workflow";

export type CatalogKind = "domains" | "servers" | "certificate";
export interface CatalogRecord {
  id: string;
  domain?: string;
  name?: string;
  host?: string;
  sshPort?: number;
  subjectName?: string;
  subjectAltNames?: string;
  issuerOrg?: string;
  validityNotAfter?: string;
  serverRef?: string;
  expand?: { serverRef?: CatalogRecord; workflowRef?: unknown };
}

export async function resolveCertificateReference(id: string) {
  try {
    const response = await get<CatalogRecord>({ url: `/api/assets/certificates/${encodeURIComponent(id)}/resolve` });
    return response.data;
  } catch (error) {
    if (error instanceof ClientResponseError && error.status === 404) return undefined;
    throw error;
  }
}

export async function catalogOptions(kind: CatalogKind, keyword: string, selected: string[] = []) {
  const pb = getPocketBase();
  const fields =
    kind === "domains"
      ? "id,domain,serverRef,expand.serverRef.id,expand.serverRef.name,expand.serverRef.host,expand.serverRef.sshPort"
      : kind === "servers"
        ? "id,name,host,sshPort"
        : "id,subjectName,subjectAltNames,issuerOrg,validityNotAfter";
  const searchFields = kind === "domains" ? ["domain"] : kind === "servers" ? ["name", "host"] : ["subjectName", "subjectAltNames", "issuerOrg"];
  const base = kind === "certificate" ? 'deleted = null && privateKey != ""' : "";
  const filter = keyword.trim() ? `(${searchFields.map((field) => pb.filter(`${field} ~ {:keyword}`, { keyword: keyword.trim() })).join(" || ")})` : "";
  const options = { fields, expand: kind === "domains" ? "serverRef" : undefined, sort: kind === "certificate" ? "-created" : "id", requestKey: null };
  const [result, picked] = await Promise.all([
    pb.collection(kind).getList<CatalogRecord>(1, 50, { ...options, filter: [base, filter].filter(Boolean).join(" && ") }),
    selected.length
      ? pb.collection(kind).getList<CatalogRecord>(1, 100, {
          ...options,
          filter: [base, `(${[...new Set(selected)].map((id) => pb.filter("id = {:id}", { id })).join(" || ")})`].filter(Boolean).join(" && "),
        })
      : Promise.resolve({ items: [] }),
  ]);
  return [...new Map([...picked.items, ...result.items].map((record) => [record.id, record])).values()];
}

export async function prepareWorkflowInputs(nodeType: string | number, config: Record<string, unknown>) {
  nodeType = String(nodeType);
  if (!["bizApply", "bizMonitor", "bizUpload", "bizDeploy"].includes(nodeType)) return config;
  return (await post<Record<string, unknown>>({ url: "/api/assets/workflow-inputs", body: { nodeType, config } })).data!;
}

export async function importCertificate(data: { certificate: string; privateKey: string; id?: string }) {
  return (await post<CertificateModel>({ url: "/api/assets/certificates/import", body: data })).data!;
}

export function clearEditedAssetRefs(changed: Record<string, unknown>, current: WorkflowAssetRefs = {}): WorkflowAssetRefs {
  const refs = { ...current };
  if ("domains" in changed) delete refs.domains;
  if ("host" in changed) delete refs.serverId;
  if ("domain" in changed) delete refs.domainId;
  if ("host" in changed || "domain" in changed) delete refs.followDomainServer;
  if ("source" in changed || "certificate" in changed || "privateKey" in changed) delete refs.certificateId;
  return refs;
}
