/**
 * Literal mirrors of the semantic design tokens in src/assets/main.css.
 * Use these only where a real color literal is required (native color inputs,
 * canvas drawing, stored widget config defaults). Visual styling must use CSS
 * classes / var(--color-*) tokens instead.
 */
export const TOKEN_COLORS = {
  white: "#ffffff",
  black: "#000000",
  ink: "#111827",
  inkSecondary: "#374151",
  inkFaint: "#6b7280",
  surfaceRaised: "#f3f4f6",
  borderHoverOnMedia: "rgba(255, 255, 255, 0.35)",
  borderHoverOnLight: "rgba(15, 23, 42, 0.12)",
  customCssExampleFrom: "#e0eafc",
  customCssExampleTo: "#cfdef3",
  customCssExampleText: "#333333",
} as const;

export const RSS_SOURCE_COLORS = [
  "#7fb4e8",
  "#b79ce8",
  "#e2a06a",
  "#8fd3b6",
  "#e88ea0",
  "#c9c37a",
] as const;

export function formatRgbaChannels(r: number, g: number, b: number, alpha: number): string {
  const a = Math.max(0, Math.min(1, Number.isFinite(alpha) ? alpha : 1));
  return `rgba(${r}, ${g}, ${b}, ${a})`;
}
