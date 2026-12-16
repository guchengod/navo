<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import type { WidgetConfig } from "@/types";
import {
  GalleryAuthError,
  formatTime,
  galleryApi,
  type GalleryItem,
  type GallerySource,
  type GalleryTag,
} from "@/utils/galleryApi";
import GalleryViewer from "./GalleryViewer.vue";
import GalleryCarousel from "./GalleryCarousel.vue";
import GalleryPanel from "./GalleryPanel.vue";

interface GalleryWidgetData {
  sourceId?: string;
  tagId?: string;
  sort?: "mtime-desc" | "mtime-asc" | "name";
  limit?: number;
  thumbWidth?: number;
  groupByDate?: boolean;
  showNames?: boolean;
  carouselInterval?: number;
  carouselTransition?: "fade" | "slide";
  carouselLoop?: boolean;
  carouselShuffle?: boolean;
  carouselProgress?: boolean;
  carouselPause?: boolean;
  carouselReduced?: "pause" | "keep";
}

const props = defineProps<{ widget: WidgetConfig }>();
const widgetData = computed(() => (props.widget.data || {}) as GalleryWidgetData);

const sources = ref<GallerySource[]>([]);
const tags = ref<GalleryTag[]>([]);
const items = ref<GalleryItem[]>([]);
const source = ref<GallerySource | null>(null);
const total = ref(0);
const loading = ref(true);
const error = ref("");
const needLogin = ref(false);

const viewerIndex = ref(-1);
const carouselOpen = ref(false);
const carouselStart = ref(0);
const panelOpen = ref(false);

const cols = computed(() => {
  const w = props.widget.w ?? 2;
  if (w >= 4) return 6;
  if (w <= 1) return 2;
  return 4;
});
const rows = computed(() => (props.widget.h && props.widget.h <= 1 ? 1 : 2));
const visibleCount = computed(() => cols.value * rows.value);
const tiles = computed(() => items.value.slice(0, visibleCount.value));
const photoItems = computed(() => items.value.filter((item) => item.kind === "photo"));
const background = computed(
  () => `color-mix(in srgb, var(--color-overlay) calc(${Math.min(0.85, Math.max(0.15, props.widget.opacity ?? 0.35))} * 100%), transparent)`,
);

function ext(item: GalleryItem): string {
  return (item.name.split(".").pop() || "IMG").toUpperCase();
}

async function load() {
  loading.value = true;
  error.value = "";
  needLogin.value = false;
  try {
    const res = await galleryApi.sources();
    sources.value = res.sources ?? [];
    tags.value = res.tags ?? [];
    const sourceId = widgetData.value.sourceId || "";
    if (!(res.sources ?? []).length) {
      items.value = [];
      total.value = 0;
      source.value = null;
      return;
    }
    const list = await galleryApi.list({
      source: sourceId,
      tag: widgetData.value.tagId,
      sort: widgetData.value.sort,
      limit: Math.max(visibleCount.value, 12),
    });
    items.value = list.items;
    total.value = list.total;
    source.value = list.source;
  } catch (e: unknown) {
    if (e instanceof GalleryAuthError) {
      needLogin.value = true;
    } else {
      error.value = e instanceof Error ? e.message : "加载失败";
    }
  } finally {
    loading.value = false;
  }
}

function openViewer(index: number) {
  viewerIndex.value = index;
}

function openCarousel() {
  if (!photoItems.value.length) return;
  carouselStart.value = 0;
  carouselOpen.value = true;
}

function onPanelClosed(changed: boolean) {
  panelOpen.value = false;
  if (changed) void load();
}

onMounted(() => {
  void load();
});

watch(
  () => props.widget.data,
  () => {
    void load();
  },
  { deep: true },
);
</script>

<template>
  <div
    class="relative flex h-full w-full min-h-0 flex-col overflow-hidden rounded-2xl border border-media-10 text-media transition-shadow"
    :style="{ backgroundColor: background }"
  >
    <div class="flex items-center gap-2 px-3 pb-1 pt-2.5">
      <span class="truncate text-sm font-semibold">图库</span>
      <span
        v-if="total"
        class="rounded-full border border-media-10 bg-surface/10 px-1.5 text-xs tabular-nums text-media-70"
      >
        {{ total }}
      </span>
      <div class="ml-auto flex items-center gap-0.5">
        <button
          type="button"
          class="flex h-6 w-6 items-center justify-center rounded-md text-media-60 transition-colors hover:bg-surface/10 hover:text-media"
          aria-label="进入轮播"
          title="轮播"
          @click.stop="openCarousel"
        >
          <svg viewBox="0 0 16 16" class="h-3.5 w-3.5" fill="currentColor" aria-hidden="true">
            <path d="M5 3v10l8.5-5L5 3Z" />
          </svg>
        </button>
      </div>
    </div>

    <div
      v-if="loading"
      class="grid min-h-0 flex-1 gap-1 px-2 pb-1"
      :style="{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))`, gridTemplateRows: `repeat(${rows}, minmax(0, 1fr))` }"
    >
      <span
        v-for="n in visibleCount"
        :key="n"
        class="min-h-0 animate-pulse rounded-sm bg-surface/10"
      ></span>
    </div>

    <div v-else-if="needLogin" class="flex flex-1 flex-col items-center justify-center gap-1 px-4 text-center">
      <span class="text-sm font-semibold text-media-85">登录后查看图库</span>
      <span class="text-xs text-media-50">图库读取需要账号权限</span>
    </div>

    <div v-else-if="error" class="flex flex-1 flex-col items-center justify-center gap-2 px-4 text-center">
      <span class="text-xs text-media-60">{{ error }}</span>
      <button
        type="button"
        class="rounded-md border border-media-15 px-2.5 py-1 text-xs text-media-80 hover:bg-surface/10"
        @click="load"
      >
        重试
      </button>
    </div>

    <div v-else-if="!sources.length" class="flex flex-1 flex-col items-center justify-center gap-1 px-4 text-center">
      <span class="text-sm font-semibold text-media-85">还没有数据源</span>
      <span class="text-xs leading-relaxed text-media-50">在 设置 → 组件 → 图库 里添加本地目录或 S3</span>
    </div>

    <div
      v-else-if="tiles.length"
      class="grid min-h-0 flex-1 gap-1 px-2 pb-1"
      :style="{ gridTemplateColumns: `repeat(${cols}, minmax(0, 1fr))`, gridTemplateRows: `repeat(${rows}, minmax(0, 1fr))` }"
    >
      <button
        v-for="(item, index) in tiles"
        :key="item.key"
        type="button"
        class="group relative block h-full min-h-0 w-full overflow-hidden rounded-sm bg-surface/5 focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-400"
        :aria-label="`${item.name}，${formatTime(item.mtime)}`"
        @click="openViewer(index)"
      >
        <img
          v-if="item.kind === 'photo' && item.thumb"
          :src="item.thumb"
          :alt="item.name"
          class="h-full w-full object-cover"
          loading="lazy"
          decoding="async"
        />
        <span v-else class="flex h-full w-full items-center justify-center text-xs text-media-50">
          {{ item.kind === "video" ? "视频" : ext(item) }}
        </span>
        <span class="pointer-events-none absolute inset-0 ring-1 ring-inset ring-media-10 transition-colors group-hover:ring-media-35"></span>
        <span
          v-if="item.kind === 'video'"
          class="absolute bottom-1 right-1 rounded bg-overlay-70 px-1 text-xs tabular-nums"
        >
          视频
        </span>
      </button>
    </div>

    <div v-else class="flex flex-1 flex-col items-center justify-center gap-1 px-4 text-center">
      <span class="text-sm font-semibold text-media-85">这个目录还没有照片</span>
      <span class="text-xs text-media-50">支持 jpg、png、webp、gif、mp4</span>
    </div>

    <div class="flex items-center gap-2 px-3 pb-2 pt-1 text-xs text-media-55">
      <span class="truncate">{{ source?.name || "未选择数据源" }}</span>
      <button
        type="button"
        class="ml-auto shrink-0 font-medium text-media-70 transition-colors hover:text-media"
        @click="panelOpen = true"
      >
        全部 {{ total }} →
      </button>
    </div>

    <GalleryViewer
      v-if="viewerIndex >= 0"
      v-model:index="viewerIndex"
      :items="items"
      @close="viewerIndex = -1"
    />
    <GalleryCarousel
      v-if="carouselOpen"
      :items="photoItems"
      :start="carouselStart"
      :interval="widgetData.carouselInterval ?? 5000"
      :loop="widgetData.carouselLoop ?? true"
      :shuffle="widgetData.carouselShuffle ?? false"
      :transition="widgetData.carouselTransition || 'fade'"
      :show-progress="widgetData.carouselProgress ?? true"
      :pause-on-hover="widgetData.carouselPause ?? true"
      :reduced-mode="widgetData.carouselReduced || 'pause'"
      @close="carouselOpen = false"
    />
    <GalleryPanel
      v-if="panelOpen"
      :sources="sources"
      :tags="tags"
      :initial-source="source?.id || ''"
      :initial-tag="widgetData.tagId || ''"
      :initial-sort="widgetData.sort || 'mtime-desc'"
      :thumb-width="widgetData.thumbWidth ?? 440"
      :show-names="widgetData.showNames ?? true"
      :group-by-date="widgetData.groupByDate ?? false"
      :limit="widgetData.limit ?? 60"
      @close="onPanelClosed(false)"
      @changed="onPanelClosed(true)"
    />
  </div>
</template>
