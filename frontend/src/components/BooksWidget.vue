<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import type { WidgetConfig } from "@/types";
import {
  BooksAuthError,
  booksApi,
  FORMAT_LABEL,
  type BookEntry,
  type BooksSettings,
  type BooksSummary,
  type Book,
} from "@/utils/booksApi";
import BooksPanel from "./BooksPanel.vue";
import BooksReader from "./BooksReader.vue";

const props = defineProps<{ widget: WidgetConfig }>();

const summary = ref<BooksSummary | null>(null);
const loading = ref(true);
const error = ref("");
const needLogin = ref(false);
const panelOpen = ref(false);
const openEntry = ref<BookEntry | null>(null);
const readerSettings = ref<BooksSettings | null>(null);

const stats = computed(() => summary.value?.stats ?? null);
const current = computed(() => {
  const c = summary.value?.current;
  if (!c || !("book" in c) || !c.book) return null;
  return c as BookEntry;
});
const featured = computed<BookEntry | null>(() => {
  if (current.value) return current.value;
  const first = summary.value?.recent?.[0];
  return first ? { book: first, links: { file: "" } } : null;
});
const sources = computed(() => summary.value?.sources ?? []);
const scan = computed(() => summary.value?.scan ?? null);
const progressPercent = computed(() => {
  const entry = current.value;
  if (!entry) return 0;
  return Math.max(0, Math.min(100, entry.progress?.percent ?? 0));
});

async function load() {
  loading.value = true;
  error.value = "";
  needLogin.value = false;
  try {
    summary.value = await booksApi.summary();
  } catch (e: unknown) {
    if (e instanceof BooksAuthError) needLogin.value = true;
    else error.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loading.value = false;
  }
}

function openPanel() {
  panelOpen.value = true;
}

async function openReader(entry: BookEntry) {
  try {
    const full = await booksApi.get(entry.book.id);
    openEntry.value = full.progress ? full : { ...full, progress: entry.progress };
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "无法打开这本书";
    return;
  }
  readerSettings.value = summary.value?.config ?? null;
  panelOpen.value = false;
}


function onPanelClosed(changed: boolean) {
  panelOpen.value = false;
  if (changed) void load();
}

function onReaderClosed(changed: boolean) {
  openEntry.value = null;
  if (changed) void load();
}

function onBook(book: Book) {
  void openReader({ book, links: { file: "" } });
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
    class="relative flex h-full w-full min-h-0 flex-col overflow-hidden rounded-2xl border border-white/10 text-white backdrop-blur transition-shadow"
    :style="{ backgroundColor: `rgba(0,0,0,${Math.min(0.85, Math.max(0.15, props.widget.opacity ?? 0.35))})` }"
  >
    <div class="flex items-center gap-1.5 px-2.5 pb-1 pt-2">
      <span class="truncate text-[13px] font-semibold">书库</span>
      <span
        v-if="stats && stats.total"
        class="shrink-0 rounded-full border border-white/10 bg-white/10 px-1 text-[10px] tabular-nums text-white/70"
      >
        {{ stats.total }}
      </span>
      <button
        type="button"
        class="ml-auto flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-white/60 transition-colors hover:bg-white/10 hover:text-white"
        aria-label="打开书库"
        title="打开书库"
        @click.stop="openPanel"
      >
        <svg viewBox="0 0 16 16" class="h-3.5 w-3.5" fill="none" stroke="currentColor" stroke-width="1.4">
          <path d="M2.5 3.5h4a1.5 1.5 0 0 1 1.5 1.5v8a1.2 1.2 0 0 0-1.2-1.2H2.5z" />
          <path d="M13.5 3.5h-4A1.5 1.5 0 0 0 8 5v8a1.2 1.2 0 0 1 1.2-1.2h4.3z" />
        </svg>
      </button>
    </div>

    <div v-if="loading" class="flex min-h-0 flex-1 flex-col items-center gap-2 px-2.5 pb-2">
      <div class="mt-1 w-2/3 animate-pulse rounded bg-white/10" style="aspect-ratio: 2 / 3"></div>
      <div class="h-2.5 w-3/4 animate-pulse rounded bg-white/10"></div>
      <div class="h-2 w-1/2 animate-pulse rounded bg-white/10"></div>
    </div>

    <div
      v-else-if="needLogin"
      class="flex flex-1 flex-col items-center justify-center gap-1 px-3 text-center"
    >
      <span class="text-[12px] font-semibold text-white/85">登录后查看书库</span>
      <span class="text-[10px] leading-relaxed text-white/50">书库读取需要账号权限</span>
    </div>

    <div
      v-else-if="error"
      class="flex flex-1 flex-col items-center justify-center gap-2 px-3 text-center"
    >
      <span class="text-[10px] leading-relaxed text-white/60">{{ error }}</span>
      <button
        type="button"
        class="rounded-md border border-white/15 px-2 py-0.5 text-[10px] text-white/80 hover:bg-white/10"
        @click="load"
      >
        重试
      </button>
    </div>

    <div
      v-else-if="!sources.length"
      class="flex flex-1 flex-col items-center justify-center gap-1 px-3 text-center"
    >
      <span class="text-[12px] font-semibold text-white/85">还没有数据源</span>
      <span class="text-[10px] leading-relaxed text-white/50">
        在 设置 → 组件 → 书库 里添加本地目录或 S3 桶
      </span>
    </div>

    <div v-else-if="scan?.running" class="flex flex-1 flex-col justify-center gap-2 px-2.5 pb-2">
      <span class="text-[11px] font-semibold text-white/85">正在扫描书库</span>
      <div class="h-0.5 overflow-hidden rounded-full bg-white/15">
        <span class="block h-full w-1/2 animate-pulse rounded-full bg-white/60"></span>
      </div>
      <span class="text-[10px] leading-relaxed text-white/55">
        已发现 {{ scan.scanned }} 个文件 · 新增 {{ scan.added }} · 更新 {{ scan.updated }}
      </span>
    </div>

    <div v-else class="flex min-h-0 flex-1 flex-col px-2.5 pb-2">
      <button
        v-if="featured"
        type="button"
        class="group flex min-h-0 flex-1 flex-col items-center justify-center gap-1.5 rounded-lg px-0.5 pb-1 pt-0.5 text-center transition-colors hover:bg-white/5"
        @click="openReader(featured)"
      >
        <span
          class="relative block w-[62%] max-w-[104px] shrink-0 overflow-hidden rounded border border-white/10"
          style="aspect-ratio: 2 / 3"
        >
          <img
            v-if="featured.book.cover && featured.links.cover"
            :src="featured.links.cover"
            :alt="featured.book.title"
            class="h-full w-full object-cover"
            loading="lazy"
          />
          <span
            v-else
            class="flex h-full w-full items-center justify-center bg-white/10 px-1 text-[9px] font-semibold leading-tight text-white/70"
          >
            {{ FORMAT_LABEL[featured.book.format] ?? "书" }}
          </span>
        </span>
        <span class="line-clamp-2 w-full text-[12px] font-semibold leading-tight">
          {{ featured.book.title }}
        </span>
        <span class="w-full truncate text-[10px] text-white/55">
          {{ featured.book.author || featured.book.series || "未知作者" }}
          <template v-if="featured.book.chapters?.length">
            · {{ (featured.progress?.chapter ?? 0) + 1 }}/{{ featured.book.chapters.length }} 章
          </template>
        </span>
        <template v-if="featured.progress">
          <span class="mt-0.5 block h-0.5 w-full overflow-hidden rounded-full bg-white/15">
            <span
              class="block h-full rounded-full bg-white/70 transition-[width] duration-200"
              :style="{ width: `${progressPercent}%` }"
            ></span>
          </span>
          <span class="text-[10px] tabular-nums text-white/45">
            {{ Math.round(progressPercent) }}% · 继续阅读
          </span>
        </template>
        <span
          v-else
          class="rounded-md border border-white/15 px-2 py-0.5 text-[10px] text-white/80 group-hover:bg-white/10"
        >
          开始阅读
        </span>
      </button>

      <div v-else class="flex flex-1 flex-col items-center justify-center gap-1 text-center">
        <span class="text-[12px] font-semibold text-white/85">书库还没有书</span>
        <span class="text-[10px] leading-relaxed text-white/50">在设置里添加目录或 S3 桶后扫描</span>
        <button
          type="button"
          class="mt-0.5 rounded-md border border-white/15 px-2 py-0.5 text-[10px] text-white/80 hover:bg-white/10"
          @click="openPanel"
        >
          打开书库
        </button>
      </div>
    </div>

    <BooksPanel
      v-if="panelOpen"
      :sources="sources"
      :settings="summary?.config ?? null"
      @close="onPanelClosed"
      @open-reader="openReader"
      @open-book="onBook"
    />
    <BooksReader
      v-if="openEntry"
      :entry="openEntry"
      :settings="readerSettings"
      @close="onReaderClosed"
    />
  </div>
</template>
