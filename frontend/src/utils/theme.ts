export type ThemePreference = "light" | "dark" | "system";
export type ResolvedTheme = "light" | "dark";

export const THEME_STORAGE_KEY = "navo-theme";

function getMediaQuery(): MediaQueryList | null {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") return null;
  return window.matchMedia("(prefers-color-scheme: dark)");
}

export function getThemePreference(): ThemePreference {
  if (typeof localStorage === "undefined") return "system";
  try {
    const stored = localStorage.getItem(THEME_STORAGE_KEY);
    if (stored === "light" || stored === "dark" || stored === "system") return stored;
  } catch {
    // Storage can be unavailable in private mode.
  }
  return "system";
}

export function resolveThemePreference(pref: ThemePreference): ResolvedTheme {
  if (pref === "light" || pref === "dark") return pref;
  return getMediaQuery()?.matches ? "dark" : "light";
}

export function applyTheme(pref: ThemePreference): ResolvedTheme {
  const resolved = resolveThemePreference(pref);
  if (typeof document !== "undefined") {
    document.documentElement.dataset.theme = resolved;
    document.documentElement.style.colorScheme = resolved;
  }
  return resolved;
}

let mediaListenerAttached = false;

export function initTheme(): ResolvedTheme {
  const resolved = applyTheme(getThemePreference());
  if (!mediaListenerAttached) {
    mediaListenerAttached = true;
    const mq = getMediaQuery();
    const onChange = () => {
      if (getThemePreference() === "system") applyTheme("system");
    };
    if (mq?.addEventListener) mq.addEventListener("change", onChange);
    else if (mq && typeof (mq as MediaQueryList & { addListener?: (cb: () => void) => void }).addListener === "function") {
      (mq as MediaQueryList & { addListener: (cb: () => void) => void }).addListener(onChange);
    }
  }
  return resolved;
}

export function setThemePreference(pref: ThemePreference): ResolvedTheme {
  try {
    localStorage.setItem(THEME_STORAGE_KEY, pref);
  } catch {
    // Ignore storage quota / privacy errors; the in-memory theme still applies.
  }
  return applyTheme(pref);
}
