import { createContext, useContext, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { useTheme } from "ahooks";

const LOCAL_STORAGE_KEY = "certimate-ui-theme";
if (!localStorage.getItem(LOCAL_STORAGE_KEY)) {
  localStorage.setItem(LOCAL_STORAGE_KEY, "dark");
}

type BrowserThemePreference = ReturnType<typeof useTheme>;
type ThemeMode = BrowserThemePreference["themeMode"];

export type UseBrowserThemeReturns = Omit<BrowserThemePreference, "setThemeMode"> & {
  setThemeMode: (mode: ThemeMode, event?: MouseEvent) => void;
};

export const BrowserThemeContext = createContext<UseBrowserThemeReturns | null>(null);

export const useBrowserThemeState = (): UseBrowserThemeReturns => {
  const { theme: requestedTheme, themeMode, setThemeMode: saveThemeMode } = useTheme({ localStorageKey: LOCAL_STORAGE_KEY });
  const [theme, setTheme] = useState(requestedTheme);
  const displayedTheme = useRef(requestedTheme);
  const transitionOrigin = useRef<{ x: number; y: number }>();

  const setThemeMode = (mode: ThemeMode, event?: MouseEvent) => {
    if (mode === themeMode) return;

    if (event?.detail) {
      transitionOrigin.current = { x: event.clientX, y: event.clientY };
    } else if (event?.target instanceof Element) {
      const bounds = event.target.getBoundingClientRect();
      transitionOrigin.current = { x: bounds.left + bounds.width / 2, y: bounds.top + bounds.height / 2 };
    } else {
      transitionOrigin.current = undefined;
    }
    saveThemeMode(mode);
  };

  useLayoutEffect(() => {
    const origin = transitionOrigin.current;
    transitionOrigin.current = undefined;
    if (requestedTheme === displayedTheme.current) return;

    const applyTheme = () => {
      displayedTheme.current = requestedTheme;
      setTheme(requestedTheme);
    };

    if (!document.startViewTransition || window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      applyTheme();
      return;
    }

    const { innerWidth: width, innerHeight: height } = window;
    const x = Math.min(width, Math.max(0, origin?.x ?? width / 2));
    const y = Math.min(height, Math.max(0, origin?.y ?? height / 2));
    const radius = Math.hypot(Math.max(x, width - x), Math.max(y, height - y));
    const style = document.documentElement.style;
    style.setProperty("--theme-reveal-x", `${x}px`);
    style.setProperty("--theme-reveal-y", `${y}px`);
    style.setProperty("--theme-reveal-radius", `${Math.ceil(radius)}px`);

    let superseded = false;
    const transition = document.startViewTransition(() => {
      if (!superseded) flushSync(applyTheme);
    });
    // The browser may skip the animation when a newer theme is selected or the viewport changes.
    void transition.ready.catch(() => {});

    return () => {
      superseded = true;
      transition.skipTransition();
      style.removeProperty("--theme-reveal-x");
      style.removeProperty("--theme-reveal-y");
      style.removeProperty("--theme-reveal-radius");
    };
  }, [requestedTheme, themeMode]);

  return { theme, themeMode, setThemeMode };
};

const useBrowserTheme = (): UseBrowserThemeReturns => {
  const browserTheme = useContext(BrowserThemeContext);
  if (!browserTheme) throw new Error("BrowserThemeContext provider is missing");
  return browserTheme;
};

export default useBrowserTheme;
