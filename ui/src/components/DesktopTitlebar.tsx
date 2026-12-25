import { useEffect, useState } from "react";
import { IconCopy, IconMinus, IconMoon, IconSquare, IconSun, IconX } from "@tabler/icons-react";

import { useBrowserTheme } from "@/hooks";
import { getDesktopSettings, getDesktopWindow } from "@/utils/desktop";
import { withBasePath } from "@/utils/url";

const DesktopTitlebar = () => {
  const win = getDesktopWindow();
  const { theme, setThemeMode } = useBrowserTheme();
  const [maximized, setMaximized] = useState(false);
  const [minimizeToTray, setMinimizeToTray] = useState<boolean>();

  useEffect(() => {
    if (!win) return;
    let active = true;
    let unlisten: (() => void) | undefined;

    const syncMaximized = () => {
      void win
        .isMaximized()
        .then((next) => {
          if (active) setMaximized(Boolean(next));
        })
        .catch(() => undefined);
    };

    const syncSettings = () => {
      void getDesktopSettings()
        .then((cfg) => {
          if (active) setMinimizeToTray(cfg.minimizeToTray);
        })
        .catch(() => undefined);
    };

    syncMaximized();
    syncSettings();
    window.addEventListener("focus", syncSettings);

    if (typeof win.onResized === "function") {
      void win
        .onResized(syncMaximized)
        .then((fn) => {
          if (active) unlisten = fn;
          else fn();
        })
        .catch(() => undefined);
    }

    return () => {
      active = false;
      window.removeEventListener("focus", syncSettings);
      unlisten?.();
    };
  }, [win]);

  if (!win) return null;

  const closeTitle = minimizeToTray === false ? "关闭并退出 OpsNote" : "隐藏到系统托盘（后台常驻）";

  return (
    <header
      className="z-50 flex h-9 shrink-0 items-center justify-between border-b border-stone-200/80 bg-white/90 pl-3 backdrop-blur-md select-none dark:border-white/10 dark:bg-[#14171c]/95"
      data-tauri-drag-region
    >
      <div className="flex h-full min-w-0 flex-1 items-center gap-2" data-tauri-drag-region>
        <img src={withBasePath("/logo.svg")} className="size-4 shrink-0" alt="OpsNote" data-tauri-drag-region />
        <span className="truncate text-xs font-semibold tracking-wide text-stone-700 dark:text-stone-200" data-tauri-drag-region>
          OpsNote 运维手记
        </span>
      </div>

      <div className="flex h-full shrink-0 items-stretch">
        <button
          type="button"
          aria-label="切换深浅色主题"
          title={theme === "dark" ? "切换为浅色" : "切换为深色"}
          className="inline-flex h-full w-10 cursor-pointer items-center justify-center border-0 bg-transparent text-stone-500 transition-colors hover:bg-stone-200/70 hover:text-stone-900 dark:text-stone-400 dark:hover:bg-white/10 dark:hover:text-white"
          onClick={(e) => setThemeMode(theme === "dark" ? "light" : "dark", e.nativeEvent)}
        >
          {theme === "dark" ? <IconSun size="1em" stroke="1.75" /> : <IconMoon size="1em" stroke="1.75" />}
        </button>
        <button
          type="button"
          aria-label="最小化"
          className="inline-flex h-full w-11 cursor-pointer items-center justify-center border-0 bg-transparent text-stone-500 transition-colors hover:bg-stone-200/70 hover:text-stone-900 dark:text-stone-400 dark:hover:bg-white/10 dark:hover:text-white"
          onClick={() => void win.minimize()}
        >
          <IconMinus size="0.95em" stroke="1.75" />
        </button>
        <button
          type="button"
          aria-label={maximized ? "还原" : "最大化"}
          className="inline-flex h-full w-11 cursor-pointer items-center justify-center border-0 bg-transparent text-stone-500 transition-colors hover:bg-stone-200/70 hover:text-stone-900 dark:text-stone-400 dark:hover:bg-white/10 dark:hover:text-white"
          onClick={() => void win.toggleMaximize()}
        >
          {maximized ? <IconCopy size="0.88em" stroke="1.75" /> : <IconSquare size="0.85em" stroke="1.75" />}
        </button>
        <button
          type="button"
          aria-label={closeTitle}
          title={closeTitle}
          className="inline-flex h-full w-11 cursor-pointer items-center justify-center border-0 bg-transparent text-stone-500 transition-colors hover:bg-[#e81123] hover:text-white dark:text-stone-400 dark:hover:bg-[#e81123] dark:hover:text-white"
          onClick={() => void win.close()}
        >
          <IconX size="0.98em" stroke="1.75" />
        </button>
      </div>
    </header>
  );
};

export default DesktopTitlebar;
