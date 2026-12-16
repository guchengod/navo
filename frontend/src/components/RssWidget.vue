<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from "vue";
import { useMainStore } from "../stores/main";
import { RSS_SOURCE_COLORS as SOURCE_COLORS } from "@/utils/designTokens";
import type { RssFeed, WidgetConfig } from "@/types";
import { useResumeRefresh } from "@/composables/useResumeRefresh";
import RssArticleModal from "./RssArticleModal.vue";

defineProps<{ widget: WidgetConfig }>();
const store = useMainStore();

interface FeedItem {
  title: string;
  link: string;
  pubDate?: string;
  contentSnippet?: string;
}

interface FeedEntry {
  items: FeedItem[];
  loading: boolean;
  error: string;
  fetchedAt: number;
}

interface RssApiResponse {
  success?: boolean;
  error?: string;
  data?: { items?: FeedItem[] };
}

const PAGE_SIZE = 30;
const FEED_TTL = 5 * 60 * 1000;
const FETCH_TIMEOUT_MS = 10000;
const CONCURRENCY = 4;
const REFRESH_INTERVAL_MS = 15 * 60 * 1000;


const feedData = reactive<Record<string, FeedEntry>>({});
const activeFeedId = ref<string>("all");
const activeCategory = ref<string>("");
const visibleCount = ref(PAGE_SIZE);
const loadingMore = ref(false);
const listEl = ref<HTMLElement | null>(null);
let loadMoreTimer: number | undefined;
const refreshing = ref(false);
const readerItem = ref<{ link: string; title: string; feedTitle?: string } | null>(null);
const pickerOpen = ref(false);
const pickerQuery = ref("");
const pickerTab = ref<"feeds" | "categories">("feeds");
const controllers = new Map<string, AbortController>();
let refreshTimer: number | undefined;

const openInApp = computed(() => store.appConfig.rssOpenInApp === true);

const enabledFeeds = computed<RssFeed[]>(() =>
  Array.isArray(store.rssFeeds) ? store.rssFeeds.filter((feed) => feed.enable) : [],
);

const categories = computed<string[]>(() => {
  const names = new Set<string>();
  for (const feed of enabledFeeds.value) {
    const name = (feed.category || "").trim();
    if (name) names.add(name);
  }
  return Array.from(names);
});

const scopedFeeds = computed<RssFeed[]>(() => {
  if (!activeCategory.value) return enabledFeeds.value;
  return enabledFeeds.value.filter((feed) => (feed.category || "").trim() === activeCategory.value);
});

const activeFeed = computed<RssFeed | null>(
  () => enabledFeeds.value.find((feed) => feed.id === activeFeedId.value) || null,
);

const pickerFeeds = computed<RssFeed[]>(() => {
  const query = pickerQuery.value.trim().toLowerCase();
  if (!query) return scopedFeeds.value;
  return scopedFeeds.value.filter(
    (feed) =>
      feed.title.toLowerCase().includes(query) ||
      feed.url.toLowerCase().includes(query) ||
      (feed.category || "").toLowerCase().includes(query),
  );
});

const categoryCounts = computed<Record<string, number>>(() => {
  const counts: Record<string, number> = {};
  for (const feed of enabledFeeds.value) {
    const name = (feed.category || "").trim();
    if (!name) continue;
    counts[name] = (counts[name] ?? 0) + 1;
  }
  return counts;
});

const pickerCategories = computed<string[]>(() => {
  const query = pickerQuery.value.trim().toLowerCase();
  if (!query) return categories.value;
  return categories.value.filter((name) => name.toLowerCase().includes(query));
});

const filterActive = computed(() => activeFeedId.value !== "all" || activeCategory.value !== "");

const sourceColor = (id: string) => {
  let hash = 0;
  for (let i = 0; i < id.length; i += 1) {
    hash = (hash * 31 + id.charCodeAt(i)) % 9973;
  }
  return SOURCE_COLORS[hash % SOURCE_COLORS.length] ?? SOURCE_COLORS[0] ?? SOURCE_COLORS[0];
};

const toTimestamp = (value?: string) => {
  if (!value) return 0;
  const time = new Date(value).getTime();
  return Number.isNaN(time) ? 0 : time;
};

const formatWhen = (value?: string) => {
  if (!value) return "";
  const time = toTimestamp(value);
  if (!time) return value;
  const diffMinutes = Math.floor((Date.now() - time) / 60000);
  if (diffMinutes < 1) return "刚刚";
  if (diffMinutes < 60) return `${diffMinutes} 分钟前`;
  const hours = Math.floor(diffMinutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days === 1) return "昨天";
  if (days < 7) return `${days} 天前`;
  const date = new Date(time);
  return `${date.getMonth() + 1}/${date.getDate()}`;
};

const ensureEntry = (id: string): FeedEntry => {
  const existing = feedData[id];
  if (existing) return existing;
  const created: FeedEntry = { items: [], loading: false, error: "", fetchedAt: 0 };
  feedData[id] = created;
  return created;
};

const fetchFeed = async (feed: RssFeed, force = false) => {
  const entry = ensureEntry(feed.id);
  if (entry.loading) return;
  if (!force && entry.fetchedAt > 0 && Date.now() - entry.fetchedAt < FEED_TTL) return;

  entry.loading = true;
  entry.error = "";
  const controller = new AbortController();
  controllers.set(feed.id, controller);
  const timer = window.setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);
  try {
    const res = await fetch(`/api/rss?url=${encodeURIComponent(feed.url)}${force ? "&force=1" : ""}`, {
      signal: controller.signal,
      cache: "no-store",
    });
    const payload = (await res.json()) as RssApiResponse;
    if (!res.ok || !payload.success || !payload.data) {
      throw new Error(payload.error || `HTTP ${res.status}`);
    }
    entry.items = (payload.data.items || []).map((item) => ({
      title: item.title || "",
      link: item.link || "#",
      pubDate: item.pubDate,
      contentSnippet: item.contentSnippet,
    }));
    entry.fetchedAt = Date.now();
  } catch (error) {
    entry.error = controller.signal.aborted ? "请求超时" : error instanceof Error ? error.message : "加载失败";
  } finally {
    window.clearTimeout(timer);
    entry.loading = false;
    controllers.delete(feed.id);
  }
};

interface RssBatchResult {
  url: string;
  ok: boolean;
  error?: string;
  items?: FeedItem[];
  fromCache?: boolean;
}

interface RssBatchResponse {
  success?: boolean;
  data?: { feeds?: RssBatchResult[] };
}

const BATCH_MAX = 24;

const feedNeedsFetch = (feed: RssFeed, force: boolean) => {
  const entry = feedData[feed.id];
  if (!entry || entry.fetchedAt === 0) return true;
  return force || Date.now() - entry.fetchedAt >= FEED_TTL;
};

const applyItems = (entry: FeedEntry, items: FeedItem[]) => {
  entry.items = items.map((item) => ({
    title: item.title || "",
    link: item.link || "#",
    pubDate: item.pubDate,
    contentSnippet: item.contentSnippet,
  }));
  entry.fetchedAt = Date.now();
  entry.error = "";
};

const runPool = async (feeds: RssFeed[], force: boolean) => {
  const queue = [...feeds];
  const size = Math.min(CONCURRENCY, queue.length);
  const workers = Array.from({ length: size }, async () => {
    for (;;) {
      const next = queue.shift();
      if (!next) break;
      await fetchFeed(next, force);
    }
  });
  await Promise.all(workers);
};

// 一次请求拉全部源：后端逐源隔离失败，前端只做分块与回填
const fetchBatch = async (feeds: RssFeed[], force: boolean) => {
  const chunks: RssFeed[][] = [];
  for (let index = 0; index < feeds.length; index += BATCH_MAX) {
    chunks.push(feeds.slice(index, index + BATCH_MAX));
  }
  for (const chunk of chunks) {
    chunk.forEach((feed) => {
      ensureEntry(feed.id).loading = true;
    });
    try {
      const urls = chunk.map((feed) => feed.url).join(",");
      const res = await fetch(`/api/rss/batch?urls=${encodeURIComponent(urls)}${force ? "&force=1" : ""}`, {
        cache: "no-store",
      });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const payload = (await res.json()) as RssBatchResponse;
      const results = payload.data?.feeds;
      if (!payload.success || !Array.isArray(results)) throw new Error("批量接口返回异常");
      for (const result of results) {
        const feed = chunk.find((candidate) => candidate.url === result.url);
        if (!feed) continue;
        const entry = ensureEntry(feed.id);
        if (result.ok) {
          applyItems(entry, result.items || []);
        } else {
          entry.error = result.error || "加载失败";
        }
      }
    } catch {
      // 批量接口不可用（旧后端或网络异常）时退回逐源接口
      await runPool(chunk, force);
    } finally {
      chunk.forEach((feed) => {
        ensureEntry(feed.id).loading = false;
      });
    }
  }
};

const refreshAll = async (force = false) => {
  const feeds = enabledFeeds.value;
  if (!feeds.length || refreshing.value) return;
  refreshing.value = true;
  try {
    await fetchBatch(feeds, force);
  } finally {
    refreshing.value = false;
  }
};

const loadScoped = async (force = false) => {
  const target = activeFeed.value ? [activeFeed.value] : scopedFeeds.value;
  const pending = force ? target : target.filter((feed) => feedNeedsFetch(feed, false));
  if (!pending.length) return;
  const first = pending[0];
  if (pending.length === 1 && first) {
    await fetchFeed(first, force);
    return;
  }
  await fetchBatch(pending, force);
};

const aggregateItems = computed(() => {
  const merged: Array<FeedItem & { feedId: string; feedTitle: string }> = [];
  for (const feed of scopedFeeds.value) {
    const entry = feedData[feed.id];
    if (!entry) continue;
    for (const item of entry.items) {
      merged.push({ ...item, feedId: feed.id, feedTitle: feed.title });
    }
  }
  return merged.sort((left, right) => toTimestamp(right.pubDate) - toTimestamp(left.pubDate));
});

const currentItems = computed(() => {
  if (activeFeedId.value === "all") return aggregateItems.value;
  const feed = activeFeed.value;
  if (!feed) return [];
  const entry = feedData[feed.id];
  if (!entry) return [];
  return entry.items.map((item) => ({ ...item, feedId: feed.id, feedTitle: feed.title }));
});

const visibleItems = computed(() => currentItems.value.slice(0, visibleCount.value));
const hasMore = computed(() => currentItems.value.length > visibleCount.value);
const endReached = computed(() => !hasMore.value && currentItems.value.length > 0);

function stopLoadMoreTimer() {
  if (loadMoreTimer) {
    window.clearTimeout(loadMoreTimer);
    loadMoreTimer = undefined;
  }
}

// 触底自动翻页：不弹按钮，滚到底直接补一页，加载中给底部动画
const loadMore = () => {
  if (!hasMore.value || loadingMore.value) return;
  loadingMore.value = true;
  stopLoadMoreTimer();
  loadMoreTimer = window.setTimeout(() => {
    visibleCount.value += PAGE_SIZE;
    loadingMore.value = false;
    loadMoreTimer = undefined;
  }, 220);
};

const onListScroll = (event: Event) => {
  const el = event.target as HTMLElement | null;
  if (!el) return;
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - 120) loadMore();
};

const loading = computed(() => {
  if (activeFeedId.value === "all") {
    const entries = scopedFeeds.value.map((feed) => feedData[feed.id]).filter(Boolean) as FeedEntry[];
    return entries.length > 0 && entries.every((entry) => entry.loading) && currentItems.value.length === 0;
  }
  const entry = activeFeed.value ? feedData[activeFeed.value.id] : undefined;
  return !!entry?.loading && entry.items.length === 0;
});

const failedFeeds = computed(() => {
  return scopedFeeds.value
    .map((feed) => ({ feed, entry: feedData[feed.id] }))
    .filter(({ entry }) => !!entry?.error)
    .map(({ feed, entry }) => ({ feed, error: entry?.error || "" }));
});

const lastUpdatedText = computed(() => {
  const stamps = scopedFeeds.value
    .map((feed) => feedData[feed.id]?.fetchedAt ?? 0)
    .filter((value) => value > 0);
  if (!stamps.length) return "";
  return formatWhen(new Date(Math.max(...stamps)).toISOString());
});

const totalCount = computed(() => currentItems.value.length);

const feedCountLabel = computed(() => {
  if (activeFeedId.value !== "all" && activeFeed.value) return activeFeed.value.title;
  return activeCategory.value ? `${activeCategory.value} · ${scopedFeeds.value.length} 源` : `全部 ${scopedFeeds.value.length} 源`;
});

const openItem = (item: FeedItem & { feedId: string; feedTitle: string }, event: MouseEvent) => {
  if (!openInApp.value) return;
  event.preventDefault();
  readerItem.value = { link: item.link, title: item.title, feedTitle: item.feedTitle };
};

const closeReader = () => {
  readerItem.value = null;
};

const closePicker = () => {
  pickerOpen.value = false;
  pickerQuery.value = "";
};

const togglePicker = () => {
  if (pickerOpen.value) {
    closePicker();
    return;
  }
  pickerTab.value = activeCategory.value && activeFeedId.value === "all" ? "categories" : "feeds";
  pickerOpen.value = true;
};

const selectFeed = (id: string) => {
  activeFeedId.value = id;
  closePicker();
};

const selectCategory = (name: string) => {
  activeCategory.value = name;
  if (activeFeedId.value !== "all") {
    const stillVisible = enabledFeeds.value.some(
      (feed) => feed.id === activeFeedId.value && (!name || (feed.category || "").trim() === name),
    );
    if (!stillVisible) activeFeedId.value = "all";
  }
  closePicker();
};

const startRefreshTimer = () => {
  stopRefreshTimer();
  if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
  refreshTimer = window.setInterval(() => {
    void refreshAll(false);
  }, REFRESH_INTERVAL_MS);
};

function stopRefreshTimer() {
  if (refreshTimer) {
    window.clearInterval(refreshTimer);
    refreshTimer = undefined;
  }
}

watch([activeFeedId, activeCategory], () => {
  visibleCount.value = PAGE_SIZE;
  loadingMore.value = false;
  stopLoadMoreTimer();
  void loadScoped(false);
});

watch(
  () => enabledFeeds.value.map((feed) => feed.id).join(","),
  () => {
    if (activeFeedId.value !== "all" && !activeFeed.value) activeFeedId.value = "all";
    if (activeCategory.value && !categories.value.includes(activeCategory.value)) activeCategory.value = "";
    void loadScoped(false);
  },
);

useResumeRefresh({
  onHidden: () => stopRefreshTimer(),
  onVisible: () => {
    void refreshAll(true);
    startRefreshTimer();
  },
  onOnline: () => {
    void refreshAll(true);
    startRefreshTimer();
  },
});

onMounted(() => {
  if (enabledFeeds.value.length) void loadScoped(false);
  startRefreshTimer();
});

onUnmounted(() => {
  stopRefreshTimer();
  stopLoadMoreTimer();
  for (const controller of controllers.values()) controller.abort();
  controllers.clear();
});
</script>

<template>
  <div
    class="relative flex h-full w-full flex-col overflow-hidden rounded-2xl border border-media-10 text-media transition-shadow"
    :style="{ backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${Math.min(0.85, Math.max(0.15, widget?.opacity ?? 0.35))} * 100%), transparent)` }"
  >
    <!-- Header -->
    <div class="flex items-center gap-2 px-3 pb-1 pt-2.5">
      <span class="h-3.5 w-[0.1875rem] rounded-sm bg-orange-400"></span>
      <span class="truncate text-sm font-semibold">{{ feedCountLabel }}</span>
      <span v-if="totalCount" class="rounded-full border border-media-10 bg-surface/10 px-1.5 text-xs tabular-nums text-media-70">
        {{ totalCount }}
      </span>
      <div class="ml-auto flex items-center gap-0.5">
        <button
          class="flex h-6 w-6 items-center justify-center rounded-md text-media-60 transition-colors hover:bg-surface/10 hover:text-media"
          :class="{ 'animate-spin': refreshing }"
          aria-label="刷新订阅"
          @click="refreshAll(true)"
        >
          <svg viewBox="0 0 24 24" class="h-3.5 w-3.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
            <path d="M20 11a8 8 0 1 0-2.3 5.7" />
            <path d="M20 5v6h-6" />
          </svg>
        </button>
        <button
          class="flex h-6 w-6 items-center justify-center rounded-md transition-colors"
          :class="
            pickerOpen || filterActive
              ? 'bg-orange-400/15 text-orange-300 hover:bg-orange-400/20'
              : 'text-media-60 hover:bg-surface/10 hover:text-media'
          "
          aria-label="按订阅源或标签筛选"
          :aria-expanded="pickerOpen"
          @click="togglePicker"
        >
          <svg viewBox="0 0 24 24" class="h-3.5 w-3.5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
            <path d="M4 6h16M7 12h10M10 18h4" />
          </svg>
        </button>
      </div>
    </div>

    <!-- 筛选层：订阅 / 标签 -->
    <div
      v-if="pickerOpen"
      class="absolute inset-x-2 top-[2.375rem] z-20 rounded-xl border border-media-10 bg-[var(--color-ref-14161b)] p-2 shadow-2xl"
      @keydown.esc="closePicker"
    >
      <div
        v-if="categories.length"
        class="flex gap-0.5 rounded-lg border border-media-10 bg-surface/5 p-0.5"
        role="tablist"
        aria-label="筛选类型"
      >
        <button
          role="tab"
          :aria-selected="pickerTab === 'feeds'"
          class="flex-1 rounded-md py-[0.1875rem] text-[0.71875rem] font-semibold transition-colors"
          :class="pickerTab === 'feeds' ? 'bg-surface/15 text-media' : 'text-media-55 hover:text-media'"
          @click="pickerTab = 'feeds'"
        >
          订阅<span class="ml-1 font-normal tabular-nums text-media-60">{{ enabledFeeds.length }}</span>
        </button>
        <button
          role="tab"
          :aria-selected="pickerTab === 'categories'"
          class="flex-1 rounded-md py-[0.1875rem] text-[0.71875rem] font-semibold transition-colors"
          :class="pickerTab === 'categories' ? 'bg-surface/15 text-media' : 'text-media-55 hover:text-media'"
          @click="pickerTab = 'categories'"
        >
          标签<span class="ml-1 font-normal tabular-nums text-media-60">{{ categories.length }}</span>
        </button>
      </div>
      <input aria-label="筛选订阅源"
        v-model="pickerQuery"
        class="w-full rounded-lg border border-media-10 bg-surface/5 px-2 py-1.5 text-xs text-media placeholder-media-35 outline-none focus:border-orange-400/60"
        :class="categories.length ? 'mt-1.5' : ''"
        :placeholder="pickerTab === 'feeds' ? '搜索订阅源' : '搜索标签'"
      />
      <div class="mt-1.5 max-h-44 overflow-y-auto custom-scrollbar">
        <template v-if="pickerTab === 'feeds'">
          <button
            class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors"
            :class="activeFeedId === 'all' ? 'bg-surface/10 text-media' : 'text-media-70 hover:bg-surface/10 hover:text-media'"
            @click="selectFeed('all')"
          >
            <span class="min-w-0 flex-1 truncate">聚合全部（{{ scopedFeeds.length }} 源）</span>
            <span class="shrink-0 text-xs text-media-60">不分源</span>
            <span class="w-2.5 shrink-0 text-right text-xs text-orange-300">{{ activeFeedId === 'all' ? '✓' : '' }}</span>
          </button>
          <button
            v-for="feed in pickerFeeds"
            :key="feed.id"
            class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors"
            :class="activeFeedId === feed.id ? 'bg-surface/10 text-media' : 'text-media-70 hover:bg-surface/10 hover:text-media'"
            @click="selectFeed(feed.id)"
          >
            <span class="h-1.5 w-1.5 shrink-0 rounded-full" :style="{ backgroundColor: sourceColor(feed.id) }"></span>
            <span class="min-w-0 flex-1 truncate">{{ feed.title }}</span>
            <span class="shrink-0 text-xs text-media-60">{{ feed.category || "" }}</span>
            <span class="w-2.5 shrink-0 text-right text-xs text-orange-300">{{ activeFeedId === feed.id ? '✓' : '' }}</span>
          </button>
          <p v-if="!pickerFeeds.length" class="px-2 py-3 text-center text-xs text-media-60">没有匹配的订阅源</p>
        </template>
        <template v-else>
          <button
            class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors"
            :class="activeCategory === '' ? 'bg-surface/10 text-media' : 'text-media-70 hover:bg-surface/10 hover:text-media'"
            @click="selectCategory('')"
          >
            <span class="min-w-0 flex-1 truncate">全部标签</span>
            <span class="shrink-0 text-xs text-media-60">{{ enabledFeeds.length }} 源</span>
            <span class="w-2.5 shrink-0 text-right text-xs text-orange-300">{{ activeCategory === '' ? '✓' : '' }}</span>
          </button>
          <button
            v-for="name in pickerCategories"
            :key="name"
            class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors"
            :class="activeCategory === name ? 'bg-surface/10 text-media' : 'text-media-70 hover:bg-surface/10 hover:text-media'"
            @click="selectCategory(name)"
          >
            <span class="min-w-0 flex-1 truncate">{{ name }}</span>
            <span class="shrink-0 text-xs text-media-60">{{ categoryCounts[name] ?? 0 }} 源</span>
            <span class="w-2.5 shrink-0 text-right text-xs text-orange-300">{{ activeCategory === name ? '✓' : '' }}</span>
          </button>
          <p v-if="!pickerCategories.length" class="px-2 py-3 text-center text-xs text-media-60">没有匹配的标签</p>
        </template>
      </div>
    </div>

    <!-- 异常提示 -->
    <div
      v-if="failedFeeds.length"
      class="flex items-center gap-1.5 border-y border-amber-400/20 bg-amber-400/10 px-3 py-1 text-xs text-amber-200/90"
    >
      <svg viewBox="0 0 24 24" class="h-3 w-3 shrink-0" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
        <path d="M12 3.5 21 19H3z" />
        <path d="M12 9.5v4M12 16.5h.01" />
      </svg>
      <span class="truncate">{{ failedFeeds.length }} 个源更新失败：{{ failedFeeds.map((item) => item.feed.title).join("、") }}</span>
      <button class="ml-auto shrink-0 underline underline-offset-2 hover:text-amber-100" @click="runPool(failedFeeds.map((item) => item.feed), true)">
        重试
      </button>
    </div>

    <!-- 列表 -->
    <div
      ref="listEl"
      class="min-h-0 flex-1 overflow-y-auto custom-scrollbar"
      :aria-busy="loadingMore"
      @wheel.stop
      @scroll.passive="onListScroll"
    >
      <div v-if="!enabledFeeds.length" class="flex h-full flex-col items-center justify-center gap-2 p-4 text-center">
        <span class="text-xs font-semibold tracking-wider text-media-60">RSS</span>
        <p class="text-xs text-media-60">还没有订阅源</p>
        <p class="text-xs text-media-60">在设置里添加 RSS 地址，或直接导入 OPML。</p>
      </div>

      <div v-else-if="loading" class="space-y-3 p-4" aria-busy="true">
        <div v-for="row in 4" :key="row" class="space-y-1.5">
          <div class="h-3 animate-pulse rounded bg-surface/10" :style="{ width: row % 2 ? '68%' : '84%' }"></div>
          <div class="h-2.5 w-1/3 animate-pulse rounded bg-surface/5"></div>
        </div>
      </div>

      <div v-else-if="activeFeed && feedData[activeFeed.id]?.error && !currentItems.length" class="flex h-full flex-col items-center justify-center gap-2 p-4 text-center">
        <p class="text-xs text-media-70">{{ activeFeed.title }} 加载失败</p>
        <p class="text-xs text-media-60">{{ feedData[activeFeed.id]?.error }}</p>
        <button class="rounded-md border border-media-15 px-2.5 py-1 text-xs text-media-80 hover:bg-surface/10" @click="fetchFeed(activeFeed, true)">
          重试
        </button>
      </div>

      <div v-else-if="!currentItems.length" class="flex h-full flex-col items-center justify-center gap-1 p-4 text-center">
        <p class="text-xs text-media-60">这个源最近没有新内容</p>
        <p class="text-xs text-media-60">已成功抓取，稍后会自动再试。</p>
      </div>

      <div v-else class="flex flex-col">
        <a
          v-for="(item, index) in visibleItems"
          :key="`${item.feedId}-${index}-${item.link}`"
          :href="item.link"
          target="_blank"
          rel="noopener noreferrer"
          class="group/item block border-b border-media-10 px-3 py-2 transition-colors last:border-0 hover:bg-surface/10"
          @click="openItem(item, $event)"
        >
          <p class="mb-0.5 line-clamp-2 text-[0.84375rem] font-medium leading-snug text-media-85 group-hover/item:text-media">
            {{ item.title }}
          </p>
          <div class="flex items-center gap-1.5 text-[0.65625rem] text-media-60">
            <span v-if="activeFeedId === 'all'" class="flex items-center gap-1 text-media-55">
              <span class="h-1 w-1 rounded-full" :style="{ backgroundColor: sourceColor(item.feedId) }"></span>
              {{ item.feedTitle }}
            </span>
            <span v-if="activeFeedId === 'all' && item.pubDate" class="opacity-50">·</span>
            <span v-if="item.contentSnippet" class="min-w-0 flex-1 truncate text-media-60">{{ item.contentSnippet }}</span>
            <span v-if="item.pubDate" class="shrink-0 tabular-nums">{{ formatWhen(item.pubDate) }}</span>
          </div>
        </a>

        <div
          v-if="loadingMore"
          class="flex h-[2.125rem] items-center justify-center gap-1.5 text-[0.65625rem] text-media-60"
          role="status"
          aria-live="polite"
        >
          <span
            class="h-3 w-3 shrink-0 animate-spin rounded-full border-[0.09375rem] border-media-20 border-t-orange-400 motion-reduce:animate-none"
          ></span>
          加载中…
        </div>
        <div
          v-else-if="endReached"
          class="flex h-8 items-center justify-center gap-2 text-[0.65625rem] text-media-60"
          role="status"
        >
          <span class="h-px w-[1.375rem] bg-surface/15"></span>
          已经全部加载 · 共 {{ currentItems.length }} 条
          <span class="h-px w-[1.375rem] bg-surface/15"></span>
        </div>
      </div>
    </div>

    <!-- Footer -->
    <div class="flex items-center gap-2 border-t border-media-10 px-3 py-1.5 text-[0.65625rem] text-media-60">
      <span class="truncate">
        <template v-if="lastUpdatedText">更新于 {{ lastUpdatedText }}</template>
        <template v-else>等待更新</template>
        <span v-if="scopedFeeds.length" class="ml-1 text-media-25">· {{ scopedFeeds.length - failedFeeds.length }}/{{ scopedFeeds.length }} 源正常</span>
      </span>
      <span class="ml-auto shrink-0 text-media-60">{{ openInApp ? "站内打开" : "新标签打开" }}</span>
    </div>

    <RssArticleModal
      v-if="readerItem"
      :url="readerItem.link"
      :title="readerItem.title"
      :feed-title="readerItem.feedTitle"
      @close="closeReader"
    />
  </div>
</template>

<style scoped>
.custom-scrollbar::-webkit-scrollbar {
  width: 4px;
  height: 4px;
}
.custom-scrollbar::-webkit-scrollbar-track {
  background: transparent;
}
.custom-scrollbar::-webkit-scrollbar-thumb {
  background-color: var(--color-ref-ffffff-12);
  border-radius: 4px;
}
.no-scrollbar::-webkit-scrollbar {
  display: none;
}
.no-scrollbar {
  -ms-overflow-style: none;
  scrollbar-width: none;
}
</style>
