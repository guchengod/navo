type InputModality = "pointer" | "keyboard";

const MODIFIER_KEYS = new Set(["Shift", "Control", "Alt", "Meta", "CapsLock"]);

/**
 * Records which device drove the current focus on <html data-input-modality>.
 *
 * The focus layer in main.css reads it: pointer focus gives fields a border
 * plus halo, keyboard focus keeps the offset ring. Without this, text inputs
 * and selects match :focus-visible on click and draw both marks at once.
 */
export function installFocusModality(): void {
  if (typeof document === "undefined" || typeof window === "undefined") return;

  const root = document.documentElement;
  if (root.dataset.inputModality) return;

  const mark = (modality: InputModality) => {
    if (root.dataset.inputModality === modality) return;
    root.dataset.inputModality = modality;
  };

  mark("pointer");

  window.addEventListener(
    "pointerdown",
    () => mark("pointer"),
    { capture: true, passive: true },
  );

  window.addEventListener(
    "keydown",
    (event) => {
      if (MODIFIER_KEYS.has(event.key)) return;
      mark("keyboard");
    },
    { capture: true },
  );
}
