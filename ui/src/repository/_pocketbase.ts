import PocketBase, { BaseAuthStore } from "pocketbase";

import { getBasePath } from "@/utils/url";

const SESSION_KEY = "opsnote_session";
const DESKTOP_PERSISTENT_KEY = "opsnote_desktop_session";

const isDesktopEnvironment = () => typeof window !== "undefined" && Boolean((window as { __TAURI__?: unknown }).__TAURI__);

let desktopRememberLogin = true;

export const setDesktopRememberLogin = (remember: boolean) => {
  desktopRememberLogin = remember;
  if (!remember && isDesktopEnvironment() && typeof localStorage?.removeItem === "function") {
    localStorage.removeItem(DESKTOP_PERSISTENT_KEY);
  }
};

let pb: PocketBase;
class SessionAuthStore extends BaseAuthStore {
  constructor() {
    super();
    localStorage.removeItem("pocketbase_auth");
    try {
      const sessionRaw = sessionStorage.getItem(SESSION_KEY);
      if (sessionRaw) {
        const value = JSON.parse(sessionRaw);
        if (value) super.save(value.token, value.record);
        return;
      }
      if (isDesktopEnvironment() && typeof localStorage?.getItem === "function") {
        const desktopRaw = localStorage.getItem(DESKTOP_PERSISTENT_KEY);
        if (desktopRaw) {
          const value = JSON.parse(desktopRaw);
          if (value) {
            super.save(value.token, value.record);
            if (this.isValid) {
              sessionStorage.setItem(SESSION_KEY, desktopRaw);
            } else {
              super.clear();
              localStorage.removeItem(DESKTOP_PERSISTENT_KEY);
            }
          }
        }
      }
    } catch {
      sessionStorage.removeItem(SESSION_KEY);
      if (isDesktopEnvironment() && typeof localStorage?.removeItem === "function") {
        localStorage.removeItem(DESKTOP_PERSISTENT_KEY);
      }
    }
  }
  save(token: string, record: Parameters<BaseAuthStore["save"]>[1]) {
    super.save(token, record);
    const payload = JSON.stringify({ token, record });
    sessionStorage.setItem(SESSION_KEY, payload);
    if (isDesktopEnvironment() && typeof localStorage?.setItem === "function") {
      if (desktopRememberLogin) {
        localStorage.setItem(DESKTOP_PERSISTENT_KEY, payload);
      } else {
        localStorage.removeItem(DESKTOP_PERSISTENT_KEY);
      }
    }
  }
  clear() {
    super.clear();
    sessionStorage.removeItem(SESSION_KEY);
    if (isDesktopEnvironment() && typeof localStorage?.removeItem === "function") {
      localStorage.removeItem(DESKTOP_PERSISTENT_KEY);
    }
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
