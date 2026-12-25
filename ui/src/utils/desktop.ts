export interface TauriCurrentWindow {
  minimize: () => Promise<void>;
  toggleMaximize: () => Promise<void>;
  close: () => Promise<void>;
  isMaximized: () => Promise<boolean>;
  onResized?: (handler: () => void) => Promise<() => void>;
}

export interface DesktopSettings {
  mode: "local_sidecar" | "remote_url";
  remoteUrl: string;
  localPort: number;
  minimizeToTray: boolean;
  configFile: string;
  anchorDataDir: string;
  activeDataDir: string;
  secretDir: string;
  logsDir: string;
}

export type DesktopDirKind = "data" | "anchor" | "secrets" | "logs" | "config";

declare global {
  interface Window {
    __TAURI__?: {
      core?: {
        invoke?: <T = unknown>(cmd: string, args?: Record<string, unknown>) => Promise<T>;
      };
      window?: {
        getCurrentWindow?: () => TauriCurrentWindow;
      };
    };
  }
}

export const getDesktopWindow = (): TauriCurrentWindow | undefined => {
  if (typeof window === "undefined") return undefined;
  return window.__TAURI__?.window?.getCurrentWindow?.();
};

export const isTauriDesktop = () => Boolean(getDesktopWindow() && window.__TAURI__?.core?.invoke);

const invokeDesktop = async <T = unknown>(cmd: string, args?: Record<string, unknown>): Promise<T> => {
  const invoke = window.__TAURI__?.core?.invoke;
  if (!invoke) {
    throw new Error("当前不在桌面端运行环境");
  }
  return invoke<T>(cmd, args);
};

export const getDesktopSettings = () => invokeDesktop<DesktopSettings>("get_desktop_settings");
export const setDesktopMinimizeToTray = (enabled: boolean) => invokeDesktop<void>("set_minimize_to_tray", { enabled });
export const openDesktopDir = (kind: DesktopDirKind) => invokeDesktop<void>("open_runtime_dir", { kind });
export const restartDesktopSidecar = () => invokeDesktop<void>("restart_sidecar");
export const quitDesktopApp = () => invokeDesktop<void>("quit_app");
