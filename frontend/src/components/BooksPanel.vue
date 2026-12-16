<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import {
  BooksAuthError,
  booksApi,
  FORMAT_LABEL,
  formatBytes,
  uploadBook,
  type BookEntry,
  type BooksSettings,
  type BookSource,
  type ScanStats,
} from "@/utils/booksApi";

const props = defineProps<{
  sources: BookSource[];
  settings: BooksSettings | null;
}>();

type Emit = {
  (e: "close", changed: boolean): void;
  (e: "open-reader", entry: BookEntry): void;
  (e: "open-book", book: BookEntry["book"]): void;
};
const emit = defineEmits<Emit>();

type Filter = "all" | "reading" | "unread" | "readable";

const filter = ref<Filter>("all");
const format = ref("");
const query = ref("");
const view = ref<"grid" | "list">("grid");
const items = ref<BookEntry[]>([]);
const total = ref(0);
const loading = ref(false);
const error = ref("");
const needLogin = ref(false);
const scan = ref<ScanStats | null>(null);
const uploading = ref(false);
const uploadPercent = ref(0);
const uploadError = ref("");
const fileInput = ref<HTMLInputElement | null>(null);
let pollTimer: number | null = null;
let searchTimer: number | null = null;

const filters: { id: Filter; label: string }[] = [
  { id: "all", label: "全部" },
  { id: "reading", label: "在读" },
  { id: "unread", label: "未读" },
  { id: "readable", label: "可在线读" },
];

const formats = computed(() => {
  const seen = new Set<string>();
  for (const item of items.value) seen.add(item.book.format);
  return Array.from(seen).sort();
});

const writableSource = computed(() => props.sources.find((s) => s.writeable) ?? null);
const canUpload = computed(
  () => !!writableSource.value && (props.settings?.allowedUpload ?? true) && !uploading.value,
);

async function load() {
  loading.value = true;
  error.value = "";
  needLogin.value = false;
  try {
    const res = await booksApi.list({
      query: query.value.trim(),
      filter: filter.value === "all" ? "" : filter.value,
      format: format.value,
      limit: 60,
    });
    items.value = res.items ?? [];
    total.value = res.total;
  } catch (e: unknown) {
    if (e instanceof BooksAuthError) needLogin.value = true;
    else error.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loading.value = false;
  }
}

async function refreshScan() {
  try {
    const res = await booksApi.scanStatus();
    scan.value = res.scan;
    if (res.scan.running) {
      scheduleScanPoll();
    } else if (scan.value && scan.value.added + scan.value.updated > 0) {
      await load();
    }
  } catch {
    // status polling is best effort
  }
}

function scheduleScanPoll() {
  if (pollTimer !== null) return;
  pollTimer = window.setTimeout(async () => {
    pollTimer = null;
    await refreshScan();
  }, 1200);
}

async function startScan() {
  try {
    const res = await booksApi.scanStart();
    scan.value = res.scan;
    if (res.scan.running) scheduleScanPoll();
    else await load();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "扫描失败";
  }
}

function chooseFiles() {
  fileInput.value?.click();
}

async function onFilesPicked(event: Event) {
  const input = event.target as HTMLInputElement;
  const files = Array.from(input.files ?? []);
  input.value = "";
  if (!files.length) return;
  uploading.value = true;
  uploadError.value = "";
  for (const file of files) {
    uploadPercent.value = 0;
    try {
      await uploadBook(file, (p) => (uploadPercent.value = p));
    } catch (e: unknown) {
      uploadError.value = e instanceof Error ? e.message : "上传失败";
      break;
    }
  }
  uploading.value = false;
  await startScan();
}

function setFilter(next: Filter) {
  filter.value = next;
  void load();
}

function setFormat(next: string) {
  format.value = format.value === next ? "" : next;
  void load();
}

function onSearchInput() {
  if (searchTimer !== null) window.clearTimeout(searchTimer);
  searchTimer = window.setTimeout(() => void load(), 250);
}

function open(entry: BookEntry) {
  emit("open-reader", entry);
}

function close() {
  emit("close", true);
}

onMounted(() => {
  void load();
  void refreshScan();
});

onBeforeUnmount(() => {
  if (pollTimer !== null) window.clearTimeout(pollTimer);
  if (searchTimer !== null) window.clearTimeout(searchTimer);
});
</script>

<template>
  <Teleport to="body">
    <div
      class="fixed inset-0 z-[110] flex items-center justify-center sm:p-6"
      role="dialog"
      aria-modal="true"
      aria-label="书库"
    >
      <div class="absolute inset-0 bg-overlay-60" @click="close"></div>
      <div
        class="relative flex h-full w-full max-w-[73.75rem] flex-col overflow-hidden bg-surface text-ink shadow-2xl sm:h-auto sm:max-h-[92vh] sm:rounded-2xl sm:border sm:border-line"
      >
      <header class="flex flex-wrap items-center gap-2 border-b border-line bg-surface px-4 py-3">
        <button
          type="button"
          class="rounded-lg border border-line px-2.5 py-1.5 text-xs font-medium text-ink-secondary transition-colors hover:bg-surface-muted"
          @click="close"
        >
          ← 返回
        </button>
        <h2 class="text-lg font-bold leading-tight">书库</h2>
        <span class="font-mono text-xs text-ink-muted">{{ total }} 本</span>

        <label class="ml-2 flex h-8 min-w-0 items-center gap-1.5 rounded-lg border border-line bg-surface px-2">
          <span class="text-xs text-ink-muted">⌕</span>
          <input aria-label="⌕"
            v-model="query"
            type="search"
            placeholder="书名、作者、系列"
            class="w-36 bg-transparent text-xs outline-none placeholder:text-ink-muted sm:w-52"
            @input="onSearchInput"
          />
        </label>

        <div class="ml-auto flex flex-wrap items-center gap-1.5">
          <div class="flex overflow-hidden rounded-lg border border-line">
            <button
              type="button"
              class="px-2.5 py-1.5 text-xs transition-colors"
              :class="view === 'grid' ? 'bg-surface font-semibold text-ink' : 'text-ink-muted hover:bg-surface-muted'"
              :aria-pressed="view === 'grid'"
              @click="view = 'grid'"
            >
              封面
            </button>
            <button
              type="button"
              class="border-l border-line px-2.5 py-1.5 text-xs transition-colors"
              :class="view === 'list' ? 'bg-surface font-semibold text-ink' : 'text-ink-muted hover:bg-surface-muted'"
              :aria-pressed="view === 'list'"
              @click="view = 'list'"
            >
              列表
            </button>
          </div>
          <button
            type="button"
            class="h-8 rounded-lg border border-line px-3 text-xs font-semibold text-ink-secondary transition-colors hover:bg-surface-muted disabled:opacity-40"
            :disabled="!canUpload"
            :title="canUpload ? '上传图书' : '需要一个可写的数据源'"
            @click="chooseFiles"
          >
            上传
          </button>
          <input aria-label="导入书籍文件"
            ref="fileInput"
            type="file"
            class="hidden"
            accept=".epub,.pdf,.cbz,.txt,.fb2,.mobi,.azw3"
            multiple
            @change="onFilesPicked"
          />
          <button
            type="button"
            class="h-8 rounded-lg bg-blue-500 px-3 text-xs font-semibold text-media transition-colors hover:bg-blue-600 disabled:bg-line disabled:text-ink-muted"
            :disabled="scan?.running"
            @click="startScan"
          >
            {{ scan?.running ? "扫描中" : "扫描" }}
          </button>
        </div>
      </header>

      <div v-if="uploading || uploadError" class="flex items-center gap-2 border-b border-line bg-surface px-4 py-1.5 text-xs">
        <template v-if="uploading">
          <span class="text-ink-secondary">上传中</span>
          <span class="h-0.5 w-32 overflow-hidden rounded-full bg-line">
            <span class="block h-full bg-blue-500 transition-[width]" :style="{ width: `${uploadPercent}%` }"></span>
          </span>
          <span class="tabular-nums text-ink-muted">{{ uploadPercent }}%</span>
        </template>
        <span v-if="uploadError" class="text-red-500">{{ uploadError }}</span>
      </div>

      <div v-if="scan?.running" class="flex items-center gap-2 border-b border-amber-200 bg-amber-50 px-4 py-1.5 text-xs text-amber-900">
        <span class="inline-block h-2 w-2 animate-pulse rounded-full bg-amber-500"></span>
        正在扫描，已发现 {{ scan.scanned }} 个文件，新增 {{ scan.added }}，更新 {{ scan.updated }}
      </div>

      <div class="flex min-h-0 flex-1">
        <aside class="hidden w-44 shrink-0 overflow-y-auto border-r border-line bg-surface px-2 py-3 sm:block">
          <p class="px-2 pb-1 text-xs font-bold uppercase tracking-wide text-ink-muted">状态</p>
          <button
            v-for="f in filters"
            :key="f.id"
            type="button"
            class="mb-0.5 flex w-full items-center rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors"
            :class="filter === f.id ? 'bg-surface-raised font-semibold text-ink' : 'text-ink-secondary hover:bg-surface-muted'"
            :aria-current="filter === f.id"
            @click="setFilter(f.id)"
          >
            {{ f.label }}
          </button>

          <p class="px-2 pb-1 pt-4 text-xs font-bold uppercase tracking-wide text-ink-muted">格式</p>
          <button
            v-for="f in formats"
            :key="f"
            type="button"
            class="mb-0.5 flex w-full items-center rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors"
            :class="format === f ? 'bg-surface-raised font-semibold text-ink' : 'text-ink-secondary hover:bg-surface-muted'"
            @click="setFormat(f)"
          >
            {{ FORMAT_LABEL[f] ?? f }}
          </button>

          <p class="px-2 pb-1 pt-4 text-xs font-bold uppercase tracking-wide text-ink-muted">数据源</p>
          <p v-for="s in sources" :key="s.id" class="truncate px-2.5 py-0.5 text-xs text-ink-muted">
            {{ s.name }}<span v-if="!s.writeable" class="text-ink-muted"> · 只读</span>
          </p>
        </aside>

        <main class="min-w-0 flex-1 overflow-y-auto">
          <div v-if="needLogin" class="flex h-full flex-col items-center justify-center gap-1">
            <p class="text-sm font-semibold">登录后查看书库</p>
            <p class="text-xs text-ink-muted">书库读取需要账号权限</p>
          </div>

          <div v-else-if="error" class="flex h-full flex-col items-center justify-center gap-2">
            <p class="text-xs text-ink-secondary">{{ error }}</p>
            <button type="button" class="rounded-lg border border-line px-3 py-1.5 text-xs" @click="load">
              重试
            </button>
          </div>

          <div v-else-if="loading" class="grid grid-cols-2 gap-4 p-4 sm:grid-cols-4 lg:grid-cols-6">
            <span v-for="n in 12" :key="n" class="aspect-[2/3] animate-pulse rounded-md bg-line"></span>
          </div>

          <div
            v-else-if="!items.length"
            class="flex h-full flex-col items-center justify-center gap-2 px-6 text-center"
          >
            <p class="text-sm font-semibold">{{ total ? "没有匹配的书" : "书库还是空的" }}</p>
            <p class="max-w-[46ch] text-xs leading-relaxed text-ink-muted">
              {{
                total
                  ? "换一个筛选条件，或清空搜索词。"
                  : "在 设置 → 组件 → 书库 里添加本地目录或 S3 桶，然后点扫描。支持 EPUB、PDF、CBZ、TXT、FB2。"
              }}
            </p>
            <button
              v-if="!total"
              type="button"
              class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-media hover:bg-blue-600"
              @click="startScan"
            >
              扫描数据源
            </button>
          </div>

          <div v-else-if="view === 'grid'" class="grid grid-cols-2 gap-x-4 gap-y-5 p-4 sm:grid-cols-4 lg:grid-cols-6">
            <button
              v-for="entry in items"
              :key="entry.book.id"
              type="button"
              class="group flex min-w-0 flex-col gap-1.5 text-left"
              @click="open(entry)"
            >
              <span class="relative block w-full overflow-hidden rounded-md border border-line bg-surface-raised" style="aspect-ratio: 2 / 3">
                <img decoding="async"
                  v-if="entry.book.cover && entry.links.cover"
                  :src="entry.links.cover"
                  :alt="entry.book.title"
                  class="h-full w-full object-cover transition-transform duration-200 group-hover:scale-[1.02]"
                  loading="lazy"
                />
                <span v-else class="flex h-full w-full items-center justify-center px-2 text-center text-xs font-semibold text-ink-muted">
                  {{ entry.book.title }}
                </span>
                <span class="absolute right-1 top-1 rounded bg-surface/90 px-1 text-xs font-bold tracking-wide text-ink-secondary">
                  {{ FORMAT_LABEL[entry.book.format] ?? entry.book.format }}
                </span>
                <span
                  v-if="entry.progress"
                  class="absolute inset-x-0 bottom-0 h-0.5 bg-overlay-10"
                  :title="`${Math.round(entry.progress.percent)}%`"
                >
                  <span class="block h-full bg-blue-500" :style="{ width: `${entry.progress.percent}%` }"></span>
                </span>
              </span>
              <span class="truncate text-xs font-semibold leading-tight">{{ entry.book.title }}</span>
              <span class="truncate text-xs text-ink-muted">
                {{ entry.book.author || entry.book.series || "未知作者" }}
              </span>
              <span v-if="!entry.book.readable" class="text-xs text-amber-700">
                {{ entry.book.note || "仅下载" }}
              </span>
            </button>
          </div>

          <table v-else class="w-full border-collapse text-xs">
            <thead class="sticky top-0 bg-[var(--color-ref-f8fafc)] text-left text-xs uppercase tracking-wide text-ink-muted">
              <tr>
                <th class="px-4 py-2 font-bold">书名</th>
                <th class="px-2 py-2 font-bold">作者</th>
                <th class="px-2 py-2 font-bold">格式</th>
                <th class="hidden px-2 py-2 font-bold sm:table-cell">大小</th>
                <th class="px-2 py-2 font-bold">进度</th>
              </tr>
            </thead>
            <tbody>
              <tr v-pressable
                v-for="entry in items"
                :key="entry.book.id"
                class="cursor-pointer border-b border-line transition-colors hover:bg-surface"
                @click="open(entry)"
              >
                <td class="max-w-[22ch] truncate px-4 py-2 font-semibold">{{ entry.book.title }}</td>
                <td class="max-w-[14ch] truncate px-2 py-2 text-ink-muted">
                  {{ entry.book.author || entry.book.series || "未知作者" }}
                </td>
                <td class="px-2 py-2 text-ink-muted">{{ FORMAT_LABEL[entry.book.format] ?? entry.book.format }}</td>
                <td class="hidden px-2 py-2 tabular-nums text-ink-muted sm:table-cell">{{ formatBytes(entry.book.size) }}</td>
                <td class="px-2 py-2 tabular-nums text-ink-muted">
                  {{ entry.progress ? `${Math.round(entry.progress.percent)}%` : "未读" }}
                </td>
              </tr>
            </tbody>
          </table>
        </main>
      </div>

      <footer class="flex items-center gap-2 border-t border-line bg-surface px-4 py-2 text-xs text-ink-muted">
        <span>{{ items.length }} / {{ total }} 本</span>
        <span class="ml-auto">
          {{ sources.length }} 个数据源 · {{ props.settings?.maxUploadMB ?? 512 }} MB 单文件上限
        </span>
      </footer>
      </div>
    </div>
  </Teleport>
</template>
