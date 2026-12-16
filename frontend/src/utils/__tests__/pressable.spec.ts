import { describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { defineComponent, withDirectives, h } from "vue";
import { vPressable } from "@/utils/pressable";

function renderPressable(tag = "div", attrs: Record<string, unknown> = {}) {
  const onClick = vi.fn();
  const Comp = defineComponent({
    setup() {
      return () => withDirectives(h(tag, { id: "target", onClick, ...attrs }, "Action"), [[vPressable]]);
    },
  });
  const wrapper = mount(Comp, { attachTo: document.body });
  return { wrapper, onClick };
}

describe("v-pressable", () => {
  it("adds role/tabindex and triggers click on Enter and Space", async () => {
    const { wrapper, onClick } = renderPressable();
    const el = wrapper.find("#target");
    expect(el.attributes("role")).toBe("button");
    expect(el.attributes("tabindex")).toBe("0");
    await el.trigger("keydown", { key: "Enter" });
    expect(onClick).toHaveBeenCalledTimes(1);
    await el.trigger("keydown", { key: " " });
    expect(onClick).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });

  it("moves focus between menuitems with arrow keys", async () => {
    const onClick = vi.fn();
    const Comp = defineComponent({
      setup() {
        return () =>
          h("div", { role: "menu" }, [
            withDirectives(h("div", { id: "m1", role: "menuitem", onClick }, "One"), [[vPressable]]),
            withDirectives(h("div", { id: "m2", role: "menuitem", onClick }, "Two"), [[vPressable]]),
            withDirectives(h("div", { id: "m3", role: "menuitem", onClick }, "Three"), [[vPressable]]),
          ]);
      },
    });
    const wrapper = mount(Comp, { attachTo: document.body });
    const m1 = wrapper.find("#m1");
    await m1.trigger("keydown", { key: "ArrowDown" });
    expect(document.activeElement?.id).toBe("m2");
    await wrapper.find("#m2").trigger("keydown", { key: "End" });
    expect(document.activeElement?.id).toBe("m3");
    wrapper.unmount();
  });
});
