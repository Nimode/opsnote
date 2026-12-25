import PocketBase, { BaseAuthStore } from "pocketbase";

import { getBasePath } from "@/utils/url";

let pb: PocketBase;
class SessionAuthStore extends BaseAuthStore {
  constructor() {
    super();
    localStorage.removeItem("pocketbase_auth");
    try {
      const value = JSON.parse(sessionStorage.getItem("opsnote_session") || "null");
      if (value) super.save(value.token, value.record);
    } catch {
      sessionStorage.removeItem("opsnote_session");
    }
  }
  save(token: string, record: Parameters<BaseAuthStore["save"]>[1]) {
    super.save(token, record);
    sessionStorage.setItem("opsnote_session", JSON.stringify({ token, record }));
  }
  clear() {
    super.clear();
    sessionStorage.removeItem("opsnote_session");
  }
}
export const getPocketBase = () => {
  if (pb) return pb;
  pb = new PocketBase(getBasePath(), new SessionAuthStore());
  pb.afterSend = (res, data) => {
    if (res.status === 428 && data?.data?.code === "password_change_required") location.hash = "/security/password";
    if ((res.status === 401 || res.status === 403) && pb.authStore?.isValid) {
      pb.authStore.clear();
      location.reload();
    }
    return data;
  };
  const expire = () => {
    if (pb.authStore.token && !pb.authStore.isValid) {
      pb.authStore.clear();
      location.hash = "/login";
    }
  };
  setInterval(expire, 30000);
  window.addEventListener("focus", expire);
  return pb;
};

export const COLLECTION_NAME_ADMIN = "_superusers";
export const COLLECTION_NAME_ACCESS = "access";
export const COLLECTION_NAME_CERTIFICATE = "certificate";
export const COLLECTION_NAME_SETTINGS = "settings";
export const COLLECTION_NAME_WORKFLOW = "workflow";
export const COLLECTION_NAME_WORKFLOW_RUN = "workflow_run";
export const COLLECTION_NAME_WORKFLOW_OUTPUT = "workflow_output";
export const COLLECTION_NAME_WORKFLOW_LOG = "workflow_logs";
