<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { formatBytes, formatTime, type GalleryItem } from "@/utils/galleryApi";

const props = defineProps<{ items: GalleryItem[]; index: number }>();
const emit = defineEmits<{
  (e: "update:index", value: number): void;
  (e: "close"): void;
}>();

const closeRef = ref<HTMLButtonElement | null>(null);
const previousFocus = typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;
const infoOpen = ref(false);
const zoom = ref(1);
const origin = ref("50% 50%");
const tx = ref(0);
const ty = ref(0);
let drag: { x: number; y: number; tx: number; ty: number; moved: boolean } | null = null;

const current = computed<GalleryItem | null>(() => props.items[props.index] || null);
const hasPrev = computed(() => props.index > 0);
const hasNext = computed(() => props.index < props.items.length - 1);
const isZoomed = computed(() => zoom.value > 1);

const imageStyle = computed(() => ({
  transform: `translate(${tx.value}px, ${ty.value}px) scale(${zoom.value})`,
  transformOrigin: origin.value,
}));

function close() {
  emit("close");
}

function go(delta: number) {
  const next = props.index + delta;
  if (next < 0 || next >= props.items.length) return;
  resetZoom();
  emit("update:index", next);
}

function resetZoom() {
  zoom.value = 1;
  tx.value = 0;
  ty.value = 0;
  origin.value = "50% 50%";
}

function onImageClick(event: MouseEvent) {
  if (!current.value || current.value.kind !== "photo") return;
  if (isZoomed.value) {
    resetZoom();
    return;
  }
  const target = event.currentTarget as HTMLElement;
  const rect = target.getBoundingClientRect();
  if (!rect.width || !rect.height) return;
  origin.value = `${(((event.clientX - rect.left) / rect.width) * 100).toFixed(2)}% ${(
    ((event.clientY - rect.top) / rect.height) * 100
  ).toFixed(2)}%`;
  zoom.value = 2.5;
}

function onPointerDown(event: PointerEvent) {
  if (!isZoomed.value) return;
  drag = { x: event.clientX, y: event.clientY, tx: tx.value, ty: ty.value, moved: false };
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}

function onPointerMove(event: PointerEvent) {
  if (!drag) return;
  const dx = event.clientX - drag.x;
  const dy = event.clientY - drag.y;
  if (Math.abs(dx) + Math.abs(dy) > 3) drag.moved = true;
  tx.value = drag.tx + dx;
  ty.value = drag.ty + dy;
}

function onPointerUp(event: PointerEvent) {
  if (drag?.moved) event.preventDefault();
  drag = null;
}

function copyPath() {
  if (!current.value) return;
  void navigator.clipboard?.writeText(current.value.key).catch(() => undefined);
}

function onKey(event: KeyboardEvent) {
  if (event.key === "Escape") {
    event.preventDefault();
    close();
    return;
  }
  if (event.key === "ArrowRight") {
    event.preventDefault();
    go(1);
    return;
  }
  if (event.key === "ArrowLeft") {
    event.preventDefault();
    go(-1);
    return;
  }
  if (event.key === "+" || event.key === "=") {
    event.preventDefault();
    if (current.value?.kind === "photo") zoom.value = 2.5;
    return;
  }
  if (event.key === "-") {
    event.preventDefault();
    resetZoom();
    return;
  }
  if (event.key === "0") {
    event.preventDefault();
    resetZoom();
    return;
  }
  if (event.key.toLowerCase() === "i") {
    event.preventDefault();
    infoOpen.value = !infoOpen.value;
    return;
  }
  if (event.key === "Tab") {
    const host = document.querySelector<HTMLElement>("[data-gallery-viewer]");
    if (!host) return;
    const focusables = Array.from(
      host.querySelectorAll<HTMLElement>("button:not([disabled]), a[href], [tabindex]:not([tabindex='-1'])"),
    ).filter((el) => el.offsetParent !== null);
    if (!focusables.length) return;
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  }
}

watch(
  () => props.index,
  () => {
    resetZoom();
    infoOpen.value = false;
  },
);

onMounted(() => {
  document.documentElement.style.overflow = "hidden";
  window.addEventListener("keydown", onKey);
  closeRef.value?.focus();
});

onBeforeUnmount(() => {
  document.documentElement.style.overflow = "";
  window.removeEventListener("keydown", onKey);
  previousFocus?.focus?.();
});
</script>

<template>
  <Teleport to="body">
    <div
      data-gallery-viewer
      class="fixed inset-0 z-[120] flex flex-col bg-[var(--color-ref-0b0f14)] text-[var(--color-ref-e8edf3)] md:flex-row"
      role="dialog"
      aria-modal="true"
      aria-label="照片查看器"
    >
      <div class="relative flex min-h-0 flex-1 flex-col">
        <div class="relative z-10 flex items-center gap-2 px-3 py-2.5 md:px-4">
          <button
            ref="closeRef"
            type="button"
            class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 hover:bg-surface/10 hover:text-media focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-400"
            aria-label="关闭查看器"
            @click="close"
          >
            ✕
          </button>
          <div class="min-w-0">
            <p class="truncate font-mono text-xs text-media-90">{{ current?.name }}</p>
            <p class="font-mono text-xs text-media-60">
              {{ current ? formatTime(current.mtime) : "" }} · {{ index + 1 }} / {{ items.length }}
            </p>
          </div>
          <div class="ml-auto flex items-center gap-1">
            <button
              type="button"
              class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 disabled:opacity-30 hover:bg-surface/10 hover:text-media"
              aria-label="上一张"
              :disabled="!hasPrev"
              @click="go(-1)"
            >
              ‹
            </button>
            <button
              type="button"
              class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 disabled:opacity-30 hover:bg-surface/10 hover:text-media"
              aria-label="下一张"
              :disabled="!hasNext"
              @click="go(1)"
            >
              ›
            </button>
            <button
              v-if="current?.kind === 'photo'"
              type="button"
              class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 hover:bg-surface/10 hover:text-media"
              aria-label="放大"
              @click="zoom = 2.5"
            >
              +
            </button>
            <button
              v-if="current?.kind === 'photo'"
              type="button"
              class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 hover:bg-surface/10 hover:text-media"
              aria-label="缩小"
              @click="resetZoom"
            >
              −
            </button>
            <button
              type="button"
              class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 hover:bg-surface/10 hover:text-media md:hidden"
              aria-label="显示信息"
              :aria-pressed="infoOpen"
              @click="infoOpen = !infoOpen"
            >
              i
            </button>
          </div>
        </div>

        <div class="relative flex min-h-0 flex-1 items-center justify-center px-2 pb-4">
          <template v-if="current?.kind === 'photo'">
            <img aria-label="切换图片显示" v-pressable decoding="async" loading="lazy"
              :src="current.file"
              :alt="current.name"
              class="max-h-full max-w-full select-none object-contain transition-transform duration-200"
              :class="isZoomed ? 'cursor-grab active:cursor-grabbing' : 'cursor-zoom-in'"
              :style="imageStyle"
              draggable="false"
              @click="onImageClick"
              @pointerdown="onPointerDown"
              @pointermove="onPointerMove"
              @pointerup="onPointerUp"
            />
          </template>
          <template v-else-if="current?.kind === 'video'">
            <video
              :src="current.file"
              class="max-h-full max-w-full"
              controls
              autoplay
              playsinline
            ></video>
          </template>
          <template v-else-if="current">
            <div class="flex max-w-md flex-col items-center gap-3 rounded-xl border border-media-10 bg-surface/5 p-6 text-center">
              <span class="rounded border border-media-15 px-2 py-1 font-mono text-xs text-media-60">
                {{ (current.name.split(".").pop() || "IMG").toUpperCase() }}
              </span>
              <h3 class="text-sm font-semibold">这个格式不能在浏览器里直接预览</h3>
              <p class="text-xs leading-relaxed text-media-55">HEIC 与 RAW 需要服务端转码。原文件仍可下载。</p>
              <a
                :href="current.file"
                :download="current.name"
                class="rounded-lg bg-surface px-3 py-1.5 text-xs font-semibold text-ink"
              >
                下载原图
              </a>
            </div>
          </template>

          <button
            v-if="hasPrev"
            type="button"
            class="absolute left-2 top-1/2 flex h-14 w-10 -translate-y-1/2 items-center justify-center rounded-lg border border-media-10 bg-overlay-50 text-media-80 hover:bg-surface/10 md:left-4"
            aria-label="上一张"
            @click="go(-1)"
          >
            ‹
          </button>
          <button
            v-if="hasNext"
            type="button"
            class="absolute right-2 top-1/2 flex h-14 w-10 -translate-y-1/2 items-center justify-center rounded-lg border border-media-10 bg-overlay-50 text-media-80 hover:bg-surface/10 md:right-4"
            aria-label="下一张"
            @click="go(1)"
          >
            ›
          </button>
          <div class="absolute bottom-2 left-4 font-mono text-xs text-media-60">
            {{ index + 1 }} / {{ items.length }} · {{ Math.round(zoom * 100) }}%
          </div>
        </div>
      </div>

      <aside
        class="flex min-h-0 flex-col gap-0 overflow-y-auto border-media-10 bg-[var(--color-ref-121820)] p-4 md:w-[18.75rem] md:border-l"
        :class="infoOpen ? 'max-h-[45vh] border-t' : 'hidden md:flex'"
      >
        <p class="break-all font-mono text-sm text-media-90">{{ current?.name }}</p>
        <p class="mb-4 font-mono text-xs text-media-60">
          {{ current ? formatTime(current.mtime) : "" }} · {{ index + 1 }} / {{ items.length }}
        </p>
        <div class="border-t border-media-10 py-3">
          <h3 class="mb-1.5 text-xs font-semibold text-media-60">文件</h3>
          <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1 text-xs">
            <dt class="text-media-60">路径</dt>
            <dd class="break-all text-right font-mono text-xs text-media-85">{{ current?.key }}</dd>
            <dt class="text-media-60">大小</dt>
            <dd class="text-right font-mono text-xs text-media-85">{{ current ? formatBytes(current.size) : "" }}</dd>
            <dt class="text-media-60">类型</dt>
            <dd class="text-right font-mono text-xs text-media-85">{{ current?.kind }}</dd>
            <dt v-if="current?.w" class="text-media-60">尺寸</dt>
            <dd v-if="current?.w" class="text-right font-mono text-xs text-media-85">
              {{ current.w }} × {{ current.h }}
            </dd>
          </dl>
        </div>
        <div class="mt-auto flex flex-col gap-1.5 border-t border-media-10 pt-3">
          <a
            v-if="current"
            :href="current.file"
            :download="current.name"
            class="flex h-8 items-center justify-center rounded-lg bg-surface text-xs font-semibold text-ink hover:bg-surface-raised"
          >
            下载原图
          </a>
          <button
            type="button"
            class="flex h-8 items-center justify-center rounded-lg border border-media-10 text-xs text-media-80 hover:bg-surface/10"
            @click="copyPath"
          >
            复制路径
          </button>
        </div>
      </aside>
    </div>
  </Teleport>
</template>
