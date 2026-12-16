<script setup lang="ts">
import { overlayEnter, overlayLeave } from "@/utils/motion";
import { isTopOverlay, popOverlay, pushOverlay, type OverlayToken } from "@/utils/overlayStack";
import { computed, nextTick, onBeforeUnmount, ref, watch } from "vue";

const props = withDefaults(
  defineProps<{
    show: boolean;
    zIndex?: number | string;
    closeOnOverlay?: boolean;
    teleportTo?: string;
    teleportDisabled?: boolean;
    overlayClass?: string;
    panelClass?: string;
    panelStyle?: string | Record<string, string | number>;
    variant?: "dialog" | "sheet" | "popover" | "context-menu";
    appear?: boolean;
    panelTag?: string;
  }>(),
  {
    zIndex: 50,
    closeOnOverlay: false,
    teleportTo: "body",
    teleportDisabled: false,
    overlayClass: "",
    panelClass: "",
    panelStyle: undefined,
    variant: "dialog",
    appear: true,
    panelTag: "div",
  },
);

const emit = defineEmits<{
  (e: "close"): void;
  (e: "overlay-click", event: MouseEvent): void;
  (e: "overlay-mousedown", event: MouseEvent): void;
  (e: "overlay-mouseup", event: MouseEvent): void;
}>();

const startedOnPanel = ref(false);

const onEnter = (el: Element, done: () => void) => overlayEnter(el, props.variant, done);
const onLeave = (el: Element, done: () => void) => overlayLeave(el, props.variant, done);

const handleOverlayClick = (event: MouseEvent) => {
  if (event.target !== event.currentTarget) return;
  if (startedOnPanel.value) return;
  emit("overlay-click", event);
  if (props.closeOnOverlay) {
    emit("close");
  }
};

const handleOverlayMouseDown = (event: MouseEvent) => {
  if (event.target !== event.currentTarget) return;
  startedOnPanel.value = false;
  emit("overlay-mousedown", event);
};

const handleOverlayMouseUp = (event: MouseEvent) => {
  if (event.target !== event.currentTarget) return;
  emit("overlay-mouseup", event);
};

const handlePanelMouseDown = () => {
  startedOnPanel.value = true;
};

const handlePanelMouseUp = () => {
  startedOnPanel.value = false;
};

const variantRootClass = computed(() => {
  if (props.variant === "popover" || props.variant === "context-menu") {
    return "pointer-events-none items-start justify-start";
  }
  return "items-center justify-center";
});

const variantPanelClass = computed(() => {
  if (props.variant === "popover" || props.variant === "context-menu") {
    return "pointer-events-auto";
  }
  return "";
});

const panelRole = computed(() =>
  props.variant === "dialog" || props.variant === "sheet" ? "dialog" : undefined,
);

const panelRef = ref<unknown>(null);
const overlayToken: OverlayToken = Symbol("overlay");
let previouslyFocused: HTMLElement | null = null;
const focusableSelector =
  'a[href], button:not([disabled]), textarea:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), [tabindex]:not([tabindex="-1"])';

const getPanelEl = (): HTMLElement | null =>
  panelRef.value instanceof HTMLElement ? panelRef.value : null;

const getFocusable = (): HTMLElement[] => {
  const panel = getPanelEl();
  if (!panel) return [];
  return Array.from(panel.querySelectorAll<HTMLElement>(focusableSelector)).filter(
    (el) => el.getClientRects().length > 0 && !el.hasAttribute("aria-hidden"),
  );
};

const isModalVariant = () => props.variant === "dialog" || props.variant === "sheet";

const onDocumentKeydown = (event: KeyboardEvent) => {
  if (!props.show || !isTopOverlay(overlayToken)) return;
  if (event.key === "Escape") {
    if (event.defaultPrevented) return;
    event.preventDefault();
    emit("close");
    return;
  }
  if (event.key !== "Tab" || !isModalVariant()) return;
  const panel = getPanelEl();
  if (!panel) return;
  const items = getFocusable();
  if (items.length === 0) {
    event.preventDefault();
    panel.focus();
    return;
  }
  const first = items[0];
  const last = items[items.length - 1];
  const active = document.activeElement as HTMLElement | null;
  if (event.shiftKey) {
    if (active === first || !panel.contains(active)) {
      event.preventDefault();
      last.focus();
    }
  } else if (active === last || !panel.contains(active)) {
    event.preventDefault();
    first.focus();
  }
};

watch(
  () => props.show,
  async (show) => {
    if (typeof document === "undefined") return;
    if (show) {
      previouslyFocused = document.activeElement as HTMLElement | null;
      pushOverlay(overlayToken);
      document.addEventListener("keydown", onDocumentKeydown, true);
      if (isModalVariant()) {
        await nextTick();
        const items = getFocusable();
        if (items.length > 0) items[0].focus();
        else getPanelEl()?.focus();
      }
    } else {
      popOverlay(overlayToken);
      document.removeEventListener("keydown", onDocumentKeydown, true);
      if (previouslyFocused && document.contains(previouslyFocused)) {
        previouslyFocused.focus();
      }
      previouslyFocused = null;
    }
  },
  { immediate: true },
);

onBeforeUnmount(() => {
  popOverlay(overlayToken);
  if (typeof document !== "undefined") {
    document.removeEventListener("keydown", onDocumentKeydown, true);
    if (previouslyFocused && document.contains(previouslyFocused)) {
      previouslyFocused.focus();
    }
    previouslyFocused = null;
  }
});
</script>

<template>
  <Teleport :to="teleportTo" :disabled="teleportDisabled">
    <Transition :css="false" :appear="appear" @enter="onEnter" @leave="onLeave">
      <div
        v-if="show"
        :style="{ zIndex }"
        :data-motion-variant="variant"
        :class="[
          'overlay-motion-root fixed inset-0 flex',
          variantRootClass,
          overlayClass,
        ]"
        @click="handleOverlayClick"
        @mousedown="handleOverlayMouseDown"
        @mouseup="handleOverlayMouseUp"
      >
        <component
          :is="panelTag"
          ref="panelRef"
          :role="panelRole"
          :aria-modal="panelRole ? 'true' : undefined"
          :tabindex="panelRole ? -1 : undefined"
          :class="['overlay-motion-panel', variantPanelClass, panelClass]"
          :style="panelStyle"
          @click.stop
          @mousedown="handlePanelMouseDown"
          @mouseup="handlePanelMouseUp"
        >
          <slot />
        </component>
      </div>
    </Transition>
  </Teleport>
</template>
