import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { nextTick } from "vue";
import OverlayMotion from "../base/OverlayMotion.vue";

function mountOverlay(props: Record<string, unknown> = {}, slot = '<button id="a">A</button><button id="b">B</button>') {
  return mount(OverlayMotion, {
    props: { show: true, ...props },
    slots: { default: slot },
    attachTo: document.body,
    global: { stubs: { teleport: true } },
  });
}

async function flush() {
  await nextTick();
  await nextTick();
}

describe("OverlayMotion accessibility", () => {
  beforeEach(() => {
    vi.spyOn(HTMLElement.prototype, "getClientRects").mockReturnValue(
      [{ width: 10, height: 10 } as DOMRect] as unknown as DOMRectList,
    );
  });
  afterEach(() => {
    vi.restoreAllMocks();
    document.body.innerHTML = "";
  });

  it("applies dialog semantics and focuses the first focusable item", async () => {
    const wrapper = mountOverlay();
    await flush();
    const panel = wrapper.find('[role="dialog"]');
    expect(panel.exists()).toBe(true);
    expect(panel.attributes("aria-modal")).toBe("true");
    expect(document.activeElement?.id).toBe("a");
    wrapper.unmount();
  });

  it("wraps Tab and Shift+Tab focus inside the dialog", async () => {
    const wrapper = mountOverlay();
    await flush();
    const last = document.getElementById("b") as HTMLElement;
    last.focus();
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", bubbles: true }));
    expect(document.activeElement?.id).toBe("a");
    (document.getElementById("a") as HTMLElement).focus();
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", shiftKey: true, bubbles: true }));
    expect(document.activeElement?.id).toBe("b");
    wrapper.unmount();
  });

  it("emits close on Escape and restores focus to the trigger on unmount", async () => {
    const trigger = document.createElement("button");
    trigger.id = "trigger";
    document.body.appendChild(trigger);
    trigger.focus();
    const wrapper = mountOverlay();
    await flush();
    document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    expect(wrapper.emitted("close")).toBeTruthy();
    wrapper.unmount();
    expect(document.activeElement).toBe(trigger);
  });

  it("keeps non-dialog variants without dialog role", async () => {
    const wrapper = mountOverlay({ variant: "popover" });
    await flush();
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false);
    wrapper.unmount();
  });
});
