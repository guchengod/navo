import type { Directive } from "vue";

type PressableEl = HTMLElement & {
  __pressableKeydown?: (event: KeyboardEvent) => void;
};

function moveMenuFocus(el: HTMLElement, direction: 1 | -1 | "first" | "last") {
  const menu = el.closest('[role="menu"]');
  if (!menu) return;
  const items = Array.from(
    menu.querySelectorAll<HTMLElement>('[role="menuitem"]:not([aria-disabled="true"])'),
  );
  if (!items.length) return;
  const current = items.indexOf(el);
  let next = 0;
  if (direction === "first") next = 0;
  else if (direction === "last") next = items.length - 1;
  else next = (current + direction + items.length) % items.length;
  items[next]?.focus();
}

export const vPressable: Directive<PressableEl> = {
  mounted(el) {
    if (!el.hasAttribute("tabindex")) el.setAttribute("tabindex", "0");
    if (!el.hasAttribute("role")) el.setAttribute("role", "button");
    const onKeydown = (event: KeyboardEvent) => {
      if (event.target !== el) return;
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        el.click();
        return;
      }
      if (el.getAttribute("role") !== "menuitem") return;
      if (event.key === "ArrowDown") {
        event.preventDefault();
        moveMenuFocus(el, 1);
      } else if (event.key === "ArrowUp") {
        event.preventDefault();
        moveMenuFocus(el, -1);
      } else if (event.key === "Home") {
        event.preventDefault();
        moveMenuFocus(el, "first");
      } else if (event.key === "End") {
        event.preventDefault();
        moveMenuFocus(el, "last");
      }
    };
    el.addEventListener("keydown", onKeydown);
    el.__pressableKeydown = onKeydown;
  },
  unmounted(el) {
    if (el.__pressableKeydown) {
      el.removeEventListener("keydown", el.__pressableKeydown);
      delete el.__pressableKeydown;
    }
  },
};
