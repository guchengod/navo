<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { formatTime, type GalleryItem } from "@/utils/galleryApi";
import { MOTION, trackTo } from "@/utils/motion";

const props = defineProps<{
  items: GalleryItem[];
  start?: number;
  interval?: number;
  loop?: boolean;
  shuffle?: boolean;
  transition?: "fade" | "slide";
  showProgress?: boolean;
  pauseOnHover?: boolean;
  reducedMode?: "pause" | "keep";
}>();
const emit = defineEmits<{ (e: "close"): void }>();

const order = ref<GalleryItem[]>([]);
const index = ref(0);
const playing = ref(false);
const progress = ref(0);
const speed = ref(props.interval ?? 5000);
const loaded = ref(false);
const closeRef = ref<HTMLButtonElement | null>(null);
const previousFocus = typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;
const reduced =
  typeof window !== "undefined" && window.matchMedia
    ? window.matchMedia("(prefers-reduced-motion: reduce)").matches
    : false;
let ticker: number | undefined;
let pausedByHover = false;
const openedAt = Date.now();

const current = computed<GalleryItem | null>(() => order.value[index.value] || null);
const canPrev = computed(() => props.loop || index.value > 0);
const canNext = computed(() => props.loop || index.value < order.value.length - 1);

function buildOrder() {
  const list = props.items.slice();
  if (props.shuffle) {
    for (let i = list.length - 1; i > 0; i -= 1) {
      const j = Math.floor(Math.random() * (i + 1));
      [list[i], list[j]] = [list[j], list[i]];
    }
  }
  order.value = list;
  index.value = Math.min(Math.max(props.start ?? 0, 0), Math.max(0, list.length - 1));
}

function preload(next: GalleryItem | undefined) {
  if (!next?.file) return;
  const img = new Image();
  img.src = next.file;
}

function go(delta: number) {
  if (!order.value.length) return;
  let next = index.value + delta;
  if (next < 0) next = props.loop ? order.value.length - 1 : 0;
  if (next >= order.value.length) next = props.loop ? 0 : order.value.length - 1;
  if (next === index.value) return;
  index.value = next;
  slideDir.value = delta >= 0 ? 1 : -1;
  progress.value = 0;
  loaded.value = false;
  preload(order.value[(next + 1) % order.value.length]);
}

function tick() {
  if (!playing.value || (reduced && (props.reducedMode ?? "pause") !== "keep")) return;
  progress.value = Math.min(100, progress.value + (100 * 100) / speed.value);
  if (progress.value >= 100) {
    if (!props.loop && index.value >= order.value.length - 1) {
      playing.value = false;
      progress.value = 100;
      return;
    }
    go(1);
  }
}

const slideDir = ref(1);

function togglePlay() {
  playing.value = !playing.value;
}

function onImageLoad() {
  loaded.value = true;
  if ((props.transition ?? "fade") !== "slide") return;
  const img = document.querySelector<HTMLImageElement>("[data-carousel-img]");
  if (!img) return;
  img.style.transform = `translate3d(${slideDir.value * 60}px,0,0)`;
  trackTo(img, 0, MOTION.base);
}

function setSpeed(value: number) {
  speed.value = value;
  progress.value = 0;
}

function onEnter() {
  if (props.pauseOnHover === false) return;
  if (Date.now() - openedAt < 600) return;
  pausedByHover = playing.value;
  playing.value = false;
}

function onLeave() {
  if (pausedByHover) {
    playing.value = true;
    pausedByHover = false;
  }
}

function onKey(event: KeyboardEvent) {
  if (event.key === "Escape") {
    event.preventDefault();
    emit("close");
    return;
  }
  if (event.key === " ") {
    event.preventDefault();
    togglePlay();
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
  }
}

watch(index, () => {
  preload(order.value[(index.value + 1) % order.value.length]);
});

onMounted(() => {
  buildOrder();
  playing.value = !(reduced && (props.reducedMode ?? "pause") !== "keep");
  ticker = window.setInterval(tick, 100);
  document.documentElement.style.overflow = "hidden";
  window.addEventListener("keydown", onKey);
  closeRef.value?.focus();
  preload(order.value[1]);
});

onBeforeUnmount(() => {
  if (ticker) window.clearInterval(ticker);
  document.documentElement.style.overflow = "";
  window.removeEventListener("keydown", onKey);
  previousFocus?.focus?.();
});
</script>

<template>
  <Teleport to="body">
    <div
      class="fixed inset-0 z-[130] flex flex-col bg-[var(--color-ref-0b0f14)] text-[var(--color-ref-e8edf3)]"
      role="dialog"
      aria-modal="true"
      aria-label="照片轮播"
      @mouseenter="onEnter"
      @mouseleave="onLeave"
    >
      <header class="flex items-center gap-3 border-b border-media-10 px-4 py-2.5">
        <button
          ref="closeRef"
          type="button"
          class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 hover:bg-surface/10 hover:text-media"
          aria-label="关闭轮播"
          @click="emit('close')"
        >
          ✕
        </button>
        <div class="min-w-0">
          <p class="text-xs font-semibold">轮播</p>
          <p class="font-mono text-xs text-media-60">
            {{ order.length }} 张 · {{ reduced ? "减少动效：默认暂停" : "空格暂停 · ← → 切换" }}
          </p>
        </div>
        <span class="ml-auto font-mono text-xs text-media-50">
          {{ index + 1 }} / {{ order.length }}
        </span>
      </header>

      <div class="relative flex min-h-0 flex-1 items-center justify-center px-3 pb-10 pt-2 md:px-16">
        <img decoding="async" loading="lazy"
          v-if="current"
          :key="current.key"
          :src="current.file"
          :alt="current.name"
          class="max-h-full max-w-full select-none object-contain transition-opacity duration-300"
          :class="loaded ? 'opacity-100' : 'opacity-0'"
          draggable="false"
          data-carousel-img
          @load="onImageLoad"
        />
        <button
          v-if="canPrev"
          type="button"
          class="absolute left-2 top-1/2 flex h-16 w-10 -translate-y-1/2 items-center justify-center rounded-lg border border-media-10 bg-overlay-50 text-media-80 hover:bg-surface/10 md:left-4"
          aria-label="上一张"
          @click="go(-1)"
        >
          ‹
        </button>
        <button
          v-if="canNext"
          type="button"
          class="absolute right-2 top-1/2 flex h-16 w-10 -translate-y-1/2 items-center justify-center rounded-lg border border-media-10 bg-overlay-50 text-media-80 hover:bg-surface/10 md:right-4"
          aria-label="下一张"
          @click="go(1)"
        >
          ›
        </button>
        <div v-if="current" class="absolute bottom-3 left-1/2 flex w-[calc(100%-2rem)] max-w-xl -translate-x-1/2 items-baseline gap-2 text-xs text-media-60">
          <b class="truncate font-mono text-xs font-medium text-media-85">{{ current.name }}</b>
          <span class="shrink-0">{{ formatTime(current.mtime) }}</span>
        </div>
      </div>

      <footer class="border-t border-media-10 px-4 pb-3.5 pt-2.5">
        <div v-if="showProgress !== false" class="h-0.5 overflow-hidden rounded bg-surface/10">
          <span
            class="block h-full bg-surface/80"
            :style="{ width: `${progress}%`, transition: playing ? 'width 100ms linear' : 'none' }"
          ></span>
        </div>
        <div class="mt-2.5 flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 hover:bg-surface/10"
            aria-label="上一张"
            :disabled="!canPrev"
            @click="go(-1)"
          >
            ‹
          </button>
          <button
            type="button"
            class="flex h-9 items-center gap-1.5 rounded-lg border border-media-10 bg-overlay-40 px-2.5 text-xs font-semibold text-media-85 hover:bg-surface/10"
            :aria-pressed="playing"
            @click="togglePlay"
          >
            {{ playing ? "暂停" : "播放" }}
          </button>
          <button
            type="button"
            class="flex h-9 w-9 items-center justify-center rounded-lg border border-media-10 bg-overlay-40 text-media-80 hover:bg-surface/10"
            aria-label="下一张"
            :disabled="!canNext"
            @click="go(1)"
          >
            ›
          </button>
          <span class="ml-1 font-mono text-xs text-media-60">{{ index + 1 }} / {{ order.length }}</span>
          <div class="ml-auto flex items-center gap-1">
            <button
              v-for="value in [3000, 5000, 8000]"
              :key="value"
              type="button"
              class="rounded-md border px-2 py-1 text-xs font-medium"
              :class="
                speed === value
                  ? 'border-media-30 bg-surface/15 text-media'
                  : 'border-media-10 text-media-55 hover:bg-surface/10'
              "
              :aria-pressed="speed === value"
              @click="setSpeed(value)"
            >
              {{ value / 1000 }} 秒
            </button>
          </div>
        </div>
      </footer>
    </div>
  </Teleport>
</template>
