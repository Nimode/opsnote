export const isBrowserHappy = () => {
  try {
    if (typeof Promise.withResolvers !== "function") return false;
    if (typeof Promise.try !== "function") return false;
    if (typeof CSS.supports !== "function") return false;
    if (!CSS.supports("color", "oklch(0 0 0)")) return false;
  } catch (_) {
    return false;
  }

  return true;
};

export const isTouchSupported = () => {
  const DocumentTouch = (window as Window & { DocumentTouch?: typeof Document }).DocumentTouch;
  return "ontouchstart" in window || window.navigator.maxTouchPoints > 0 || (!!DocumentTouch && document instanceof DocumentTouch);
};
