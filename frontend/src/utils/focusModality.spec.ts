import { afterEach, describe, expect, it } from "vitest";
import { installFocusModality } from "./focusModality";

const read = () => document.documentElement.dataset.inputModality;

const reset = () => {
  delete document.documentElement.dataset.inputModality;
};

describe("focus modality", () => {
  afterEach(reset);

  it("starts on pointer so a field never opens with a ring", () => {
    reset();
    installFocusModality();
    expect(read()).toBe("pointer");
  });

  it("switches to keyboard on Tab", () => {
    reset();
    installFocusModality();
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab" }));
    expect(read()).toBe("keyboard");
  });

  it("ignores modifier-only presses", () => {
    reset();
    installFocusModality();
    for (const key of ["Shift", "Control", "Alt", "Meta"]) {
      window.dispatchEvent(new KeyboardEvent("keydown", { key }));
    }
    expect(read()).toBe("pointer");
  });

  it("returns to pointer on the next click", () => {
    reset();
    installFocusModality();
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab" }));
    expect(read()).toBe("keyboard");
    window.dispatchEvent(new Event("pointerdown"));
    expect(read()).toBe("pointer");
  });
});
