import { get, post } from "./_api";
export const getAccessTestCapabilities = async () => (await get<string[]>({ url: "/api/accesses/test-capabilities" })).data!;
export const testAccess = async (id: string) => (await post<{ message: string }>({ url: `/api/accesses/${encodeURIComponent(id)}/test`, body: {} })).data!;
