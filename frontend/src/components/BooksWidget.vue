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
const shelf = computed<BookEntry[]>(() => {
  const fromServer = summary.value?.shelf;
  if (fromServer?.length) return fromServer.slice(0, 6);
  const out: BookEntry[] = [];
  const seen = new Set<string>();
  const push = (entry: BookEntry | null) => {
    if (entry && !seen.has(entry.book.id)) {
      seen.add(entry.book.id);
      out.push(entry);
    }
  };
  push(current.value);
  for (const book of summary.value?.recent ?? []) push({ book, links: { file: "" } });
  return out.slice(0, 6);
});
function percentOf(entry: BookEntry) {
  return Math.max(0, Math.min(100, entry.progress?.percent ?? 0));
}
function statusText(entry: BookEntry) {
  if (!entry.progress) return "未开始";
  if (Math.round(percentOf(entry)) >= 100) return "已读完";
  const p = Math.round(percentOf(entry));
  const total = entry.book.chapters?.length;
  if (total) return `第 ${(entry.progress.chapter ?? 0) + 1}/${total} 章 · ${p}%`;
  return `${p}% · 继续阅读`;
}
const sources = computed(() => summary.value?.sources ?? []);
const scan = computed(() => summary.value?.scan ?? null);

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
    class="relative flex h-full w-full min-h-0 flex-col overflow-hidden rounded-2xl border border-media-10 text-media transition-shadow"
    :style="{ backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${Math.min(0.85, Math.max(0.15, props.widget.opacity ?? 0.35))} * 100%), transparent)` }"
  >
    <div class="flex items-center gap-1.5 px-2.5 pb-1 pt-2">
      <span class="truncate text-[0.8125rem] font-semibold">书库</span>
      <span
        v-if="stats && stats.total"
        class="shrink-0 rounded-full border border-media-10 bg-surface/10 px-1 text-xs tabular-nums text-media-70"
      >
        {{ stats.total }}
      </span>
      <button
        type="button"
        class="ml-auto flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-media-60 transition-colors hover:bg-surface/10 hover:text-media"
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

    <div v-if="loading" class="flex min-h-0 flex-1 flex-col px-2.5 pb-2">
      <div class="grid min-h-0 flex-1 grid-cols-3 [grid-auto-rows:minmax(0,1fr)] gap-x-2.5 gap-y-3">
        <div v-for="n in 6" :key="n" class="flex min-h-0 flex-col gap-1.5">
          <div class="min-h-0 flex-1 animate-pulse rounded-md bg-surface/10"></div>
          <div class="h-2 w-3/4 animate-pulse rounded bg-surface/10"></div>
          <div class="h-1 w-full animate-pulse rounded-full bg-surface/10"></div>
        </div>
      </div>
    </div>

    <div
      v-else-if="needLogin"
      class="flex flex-1 flex-col items-center justify-center gap-1 px-3 text-center"
    >
      <span class="text-[0.75rem] font-semibold text-media-85">登录后查看书库</span>
      <span class="text-xs leading-relaxed text-media-50">书库读取需要账号权限</span>
    </div>

    <div
      v-else-if="error"
      class="flex flex-1 flex-col items-center justify-center gap-2 px-3 text-center"
    >
      <span class="text-xs leading-relaxed text-media-60">{{ error }}</span>
      <button
        type="button"
        class="rounded-md border border-media-15 px-2 py-0.5 text-xs text-media-80 hover:bg-surface/10"
        @click="load"
      >
        重试
      </button>
    </div>

    <div
      v-else-if="!sources.length"
      class="flex flex-1 flex-col items-center justify-center gap-1 px-3 text-center"
    >
      <span class="text-[0.75rem] font-semibold text-media-85">还没有数据源</span>
      <span class="text-xs leading-relaxed text-media-50">
        在 设置 → 组件 → 书库 里添加本地目录或 S3 桶
      </span>
    </div>

    <div v-else-if="scan?.running" class="flex flex-1 flex-col justify-center gap-2 px-2.5 pb-2">
      <span class="text-xs font-semibold text-media-85">正在扫描书库</span>
      <div class="h-0.5 overflow-hidden rounded-full bg-surface/15">
        <span class="block h-full w-1/2 animate-pulse rounded-full bg-surface/60"></span>
      </div>
      <span class="text-xs leading-relaxed text-media-55">
        已发现 {{ scan.scanned }} 个文件 · 新增 {{ scan.added }} · 更新 {{ scan.updated }}
      </span>
    </div>

    <div v-else class="flex min-h-0 flex-1 flex-col px-2.5 pb-1.5">
      <div
        v-if="shelf.length"
        v-fade-in
        class="grid min-h-0 flex-1 grid-cols-3 [grid-auto-rows:minmax(0,1fr)] gap-x-2.5 gap-y-2.5"
      >
        <button
          v-for="entry in shelf"
          :key="entry.book.id"
          type="button"
          class="group flex min-h-0 min-w-0 flex-col text-left"
          :aria-label="`打开《${entry.book.title}》，${statusText(entry)}`"
          @click="openReader(entry)"
        >
          <span
            class="relative block min-h-0 flex-1 overflow-hidden rounded-md border border-media-15 bg-surface/10 shadow-[0_10px_18px_var(--color-ref-000000-28)] transition-transform duration-200 group-hover:-translate-y-0.5"
          >
            <img decoding="async"
              v-if="entry.book.cover && entry.links.cover"
              :src="entry.links.cover"
              :alt="entry.book.title"
              class="absolute inset-0 h-full w-full object-cover"
              loading="lazy"
            />
            <span
              v-else
              class="absolute inset-0 flex flex-col items-center justify-center gap-1 bg-surface/10 px-1 text-center"
            >
              <span class="text-xs font-bold tracking-wide text-media-75">
                {{ FORMAT_LABEL[entry.book.format] ?? "书" }}
              </span>
              <span class="line-clamp-3 text-xs leading-tight text-media-60">
                {{ entry.book.title }}
              </span>
            </span>
            <span
              v-if="entry.progress && percentOf(entry) >= 100"
              class="absolute right-1 top-1 rounded-full bg-overlay-55 px-1 py-px text-xs leading-tight text-media-90"
            >
              已读完
            </span>
          </span>
          <span
            class="mt-1 block w-full truncate text-xs font-semibold leading-tight"
            :title="entry.book.title"
          >
            {{ entry.book.title }}
          </span>
          <span class="mt-1 block h-1 w-full overflow-hidden rounded-full bg-surface/15">
            <span
              v-if="entry.progress"
              class="block h-full rounded-full bg-surface/75 transition-[width] duration-200"
              :style="{ width: `${percentOf(entry)}%` }"
            ></span>
          </span>
          <span class="mt-0.5 block w-full truncate text-xs tabular-nums leading-tight text-media-50">
            {{ statusText(entry) }}
          </span>
        </button>
      </div>

      <div v-else class="flex flex-1 flex-col items-center justify-center gap-1 text-center">
        <span class="text-[0.75rem] font-semibold text-media-85">书库还没有书</span>
        <span class="text-xs leading-relaxed text-media-50">在设置里添加目录或 S3 桶后扫描</span>
        <button
          type="button"
          class="mt-0.5 rounded-md border border-media-15 px-2 py-0.5 text-xs text-media-80 hover:bg-surface/10"
          @click="openPanel"
        >
          打开书库
        </button>
      </div>

      <div
        v-if="shelf.length"
        class="flex items-center justify-between pt-1.5 text-xs tabular-nums text-media-60"
      >
        <span>最近阅读</span>
        <span>{{ stats?.reading ?? 0 }} 本在读 · 共 {{ stats?.total ?? 0 }} 本</span>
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
