import type { AssetListQuery } from "@/domain/asset";

type EscapeFilter = (expression: string, params: Record<string, unknown>) => string;

export function assetFilter(collection: "servers" | "websites" | "domains", query: AssetListQuery, escape: EscapeFilter, now = new Date()): string {
  const filters: string[] = [];
  if (query.keyword?.trim()) {
    const fields =
      collection === "servers"
        ? ["name", "host", "provider", "region", "remark", "tags"]
        : collection === "domains"
          ? ["domain", "remark", "tags", "serverRef.name", "serverRef.host"]
          : ["name", "url", "loginUsername", "remark", "tags"];
    filters.push(`(${fields.map((field) => escape(`${field} ~ {:keyword}`, { keyword: query.keyword!.trim() })).join(" || ")})`);
  }
  if (collection === "servers" || collection === "domains") {
    const expiryField = collection === "servers" ? "expireAt" : "expiresAt";
    const timestamp = now.toISOString().replace("T", " ");
    if (query.state === "expired") filters.push(escape(`${expiryField} != "" && ${expiryField} <= {:now}`, { now: timestamp }));
    if (query.state === "expiringSoon") {
      const warningDays = query.warningDays && query.warningDays > 0 ? Math.min(query.warningDays, 365) : 30;
      const until = new Date(now.getTime() + warningDays * 86400000).toISOString().replace("T", " ");
      filters.push(escape(`${expiryField} > {:now} && ${expiryField} <= {:until}`, { now: timestamp, until }));
    }
  }
  if (collection === "servers") {
    if (query.group) filters.push(escape("groupName = {:group}", { group: query.group }));
  } else {
    if (query.state === "unbound") filters.push('serverRef = ""');
    if (query.state === "withCredential") filters.push('(loginUsername != "" || loginPassword != "")');
    if (query.serverId) filters.push(escape("serverRef = {:id}", { id: query.serverId }));
  }
  return filters.map((filter) => `(${filter})`).join(" && ");
}
