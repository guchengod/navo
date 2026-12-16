<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import {
  formatBytes,
  galleryApi,
  GalleryAuthError,
  uploadGalleryFile,
  type GalleryItem,
  type GallerySource,
  type GalleryTag,
} from "@/utils/galleryApi";
import GalleryViewer from "./GalleryViewer.vue";

const props = defineProps<{
  sources: GallerySource[];
  tags: GalleryTag[];
  initialSource: string;
  initialTag: string;
  initialSort?: "mtime-desc" | "mtime-asc" | "name";
  thumbWidth?: number;
  showNames?: boolean;
  groupByDate?: boolean;
  limit: number;
}>();
const emit = defineEmits<{ (e: "close"): void; (e: "changed"): void }>();

type Filter = "all" | "photo" | "video" | "unsupported";

interface UploadTask {
  file: File;
  pct: number;
  status: "wait" | "uploading" | "done" | "error";
  error?: string;
}

const sourceId = ref(props.initialSource || "");
const uploadSourceId = ref(
  props.sources.find((s) => s.id === props.initialSource && s.writeable)?.id ||
    props.sources.find((s) => s.writeable)?.id ||
    "",
);
const tagId = ref(props.initialTag || "");
const sort = ref(props.initialSort || "mtime-desc");
const filter = ref<Filter>("all");
const items = ref<GalleryItem[]>([]);
const total = ref(0);
const offset = ref(0);
const loading = ref(false);
const error = ref("");
const needLogin = ref(false);
const viewerIndex = ref(-1);
const gridEl = ref<HTMLElement | null>(null);
const fileInput = ref<HTMLInputElement | null>(null);
const width = ref(0);
const queue = ref<UploadTask[]>([]);
const uploading = ref(false);
let ro: ResizeObserver | null = null;
const previousFocus = typeof document !== "undefined" ? (document.activeElement as HTMLElement | null) : null;

const currentSource = computed(() => props.sources.find((s) => s.id === sourceId.value) || null);
const pathLabel = computed(() => {
  const s = currentSource.value;
  if (!s) return sourceId.value ? "未选择数据源" : "全部数据源";
  if (s.type === "s3") return `${s.bucket || ""} / ${s.prefix || ""}`;
  return s.root || "";
});
const filtered = computed(() => {
  if (filter.value === "all") return items.value;
  return items.value.filter((item) => item.kind === filter.value);
});
const counts = computed(() => ({
  all: items.value.length,
  photo: items.value.filter((i) => i.kind === "photo").length,
  video: items.value.filter((i) => i.kind === "video").length,
  unsupported: items.value.filter((i) => i.kind === "unsupported").length,
}));
const canUpload = computed(() => props.sources.some((s) => s.id === uploadSourceId.value && s.writeable));
const filters: { key: Filter; label: string }[] = [
  { key: "all", label: "全部" },
  { key: "photo", label: "照片" },
  { key: "video", label: "视频" },
  { key: "unsupported", label: "无法预览" },
];
function setFilter(value: Filter) {
  filter.value = value;
}
function countFor(value: Filter): number {
  return counts.value[value];
}
function onFileChange(event: Event) {
  const input = event.target as HTMLInputElement;
  void onFiles(input.files);
  input.value = "";
}
const doneCount = computed(() => queue.value.filter((t) => t.status === "done").length);

interface Cell {
  item: GalleryItem;
  w: number;
  h: number;
}

function ratio(item: GalleryItem): number {
  if (item.w && item.h) return Math.min(3.4, Math.max(0.45, item.w / item.h));
  return 1.5;
}

function justifiedRows(list: GalleryItem[], containerWidth: number): Cell[][] {
  const gap = 6;
  const target = 220;
  const tol = 0.22;
  const targetAR = containerWidth / target;
  const minAR = targetAR * (1 - tol);
  const maxAR = targetAR * (1 + tol);
  const rows: { items: GalleryItem[]; sum: number }[] = [];
  let row: GalleryItem[] = [];
  let sum = 0;

  list.forEach((item) => {
    const ar = ratio(item);
    if (!row.length) {
      row = [item];
      sum = ar;
      return;
    }
    const n = row.length + 1;
    const next = sum + ar;
    if (next < minAR) {
      row.push(item);
      sum = next;
      return;
    }
    if (next > maxAR) {
      const driftNew = Math.abs(next - (containerWidth - (n - 1) * gap) / target);
      const driftOld = Math.abs(sum - (containerWidth - (row.length - 1) * gap) / target);
      if (driftNew > driftOld) {
        rows.push({ items: row, sum });
        row = [item];
        sum = ar;
        return;
      }
    }
    row.push(item);
    sum = next;
    rows.push({ items: row, sum });
    row = [];
    sum = 0;
  });
  if (row.length) rows.push({ items: row, sum });

  return rows.map((r) => {
    const n = r.items.length;
    let h = (containerWidth - (n - 1) * gap) / r.sum;
    h = Math.min(Math.max(h, target * 0.52), target * 2);
    if (r.items.length === 1 && h > target * 1.5) h = target * 1.5;
    const cells = r.items.map((item) => ({ item, w: ratio(item) * h, h }));
    if (cells.length) cells[cells.length - 1].w = Math.max(24, cells[cells.length - 1].w - 0.6);
    return cells;
  });
}

function mosaicRows(list: GalleryItem[], containerWidth: number): Cell[][] {
  const cols = 3;
  const gap = 4;
  const size = (containerWidth - (cols - 1) * gap) / cols;
  const rows: Cell[][] = [];
  for (let i = 0; i < list.length; i += cols) {
    rows.push(
      list.slice(i, i + cols).map((item) => ({ item, w: size - 0.6, h: size - 0.6 })),
    );
  }
  return rows;
}

function buildRows(list: GalleryItem[], containerWidth: number): Cell[][] {
  if (!containerWidth) return [];
  return containerWidth < 620 ? mosaicRows(list, containerWidth) : justifiedRows(list, containerWidth);
}

const rows = computed(() => buildRows(filtered.value, width.value));

function dayLabel(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getFullYear()}年${d.getMonth() + 1}月${d.getDate()}日`;
}

/** 缩略图宽度写进 thumb URL 的 w 参数，后端按该宽度生成/命中缓存 */
function thumbSrc(item: GalleryItem): string {
  const url = item.thumb || "";
  const w = props.thumbWidth ?? 440;
  if (!url) return url;
  if (/[?&]w=\d+/.test(url)) return url.replace(/([?&]w=)\d+/, `$1${w}`);
  return `${url}${url.includes("?") ? "&" : "?"}w=${w}`;
}

const groups = computed<{ label: string; rows: Cell[][] }[]>(() => {
  if (!props.groupByDate) return [{ label: "", rows: rows.value }];
  const out: { label: string; rows: Cell[][] }[] = [];
  let bucket: GalleryItem[] = [];
  let label = "";
  const flush = () => {
    if (!bucket.length) return;
    out.push({ label, rows: buildRows(bucket, width.value) });
    bucket = [];
  };
  for (const item of filtered.value) {
    const day = dayLabel(item.mtime);
    if (day !== label) {
      flush();
      label = day;
    }
    bucket.push(item);
  }
  flush();
  return out;
});

async function load(reset = true) {
  loading.value = true;
  error.value = "";
  needLogin.value = false;
  if (reset) {
    items.value = [];
    offset.value = 0;
  }
  try {
    const res = await galleryApi.list({
      source: sourceId.value,
      tag: tagId.value || undefined,
      sort: sort.value,
      offset: offset.value,
      limit: Math.max(24, props.limit || 60),
    });
    const incoming = res.items ?? [];
    items.value = reset ? incoming : [...items.value, ...incoming];
    total.value = res.total ?? 0;
    offset.value = res.nextOffset ?? 0;
  } catch (e: unknown) {
    if (e instanceof GalleryAuthError) needLogin.value = true;
    else error.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loading.value = false;
  }
}

function selectSource(id: string) {
  if (sourceId.value === id) return;
  sourceId.value = id;
  void load(true);
}

function selectTag(id: string) {
  tagId.value = tagId.value === id ? "" : id;
  void load(true);
}

function onThumbLoad(item: GalleryItem, event: Event) {
  if (item.w && item.h) return;
  const img = event.target as HTMLImageElement;
  if (img.naturalWidth && img.naturalHeight) {
    item.w = img.naturalWidth;
    item.h = img.naturalHeight;
  }
}

async function onFiles(list: FileList | null) {
  if (!list || !canUpload.value) return;
  for (const file of Array.from(list)) {
    queue.value.push({ file, pct: 0, status: "wait" });
  }
  if (uploading.value) return;
  uploading.value = true;
  for (const task of queue.value) {
    if (task.status !== "wait") continue;
    task.status = "uploading";
    try {
      await uploadGalleryFile(task.file, uploadSourceId.value, "", (pct) => {
        task.pct = pct;
      });
      task.status = "done";
    } catch (e: unknown) {
      task.status = "error";
      task.error = e instanceof Error ? e.message : "上传失败";
    }
  }
  uploading.value = false;
  await load(true);
  emit("changed");
}

function clearQueue() {
  queue.value = queue.value.filter((t) => t.status === "uploading");
}

onMounted(() => {
  document.documentElement.style.overflow = "hidden";
  if (gridEl.value) {
    width.value = gridEl.value.clientWidth;
    ro = new ResizeObserver((entries) => {
      const next = entries[0]?.contentRect.width ?? 0;
      if (next > 0) width.value = next;
    });
    ro.observe(gridEl.value);
  }
  void load(true);
});

onBeforeUnmount(() => {
  document.documentElement.style.overflow = "";
  ro?.disconnect();
  previousFocus?.focus?.();
});
</script>

<template>
  <Teleport to="body">
    <div class="fixed inset-0 z-[110] flex flex-col bg-[var(--color-ref-f8fafc)] text-ink">
      <header class="flex flex-wrap items-start gap-3 border-b border-line bg-surface px-4 py-3">
        <button
          type="button"
          class="rounded-lg border border-line px-2.5 py-1.5 text-xs font-medium text-ink-secondary hover:bg-surface-muted"
          @click="emit('close')"
        >
          ← 返回
        </button>
        <div class="min-w-0">
          <h2 class="text-xl font-bold leading-tight">图库</h2>
          <p class="truncate font-mono text-xs text-ink-muted">{{ pathLabel }}</p>
        </div>
        <span class="pt-1 font-mono text-xs text-ink-muted">{{ total }} 项</span>
        <div class="ml-auto flex flex-wrap items-center gap-2">
          <select
            v-model="sort"
            class="h-8 rounded-lg border border-line bg-surface px-2 text-xs text-ink-secondary"
            aria-label="排序"
            @change="load(true)"
          >
            <option value="mtime-desc">最新在前</option>
            <option value="mtime-asc">最早在前</option>
            <option value="name">文件名</option>
          </select>
          <select
            v-if="sources.filter((s) => s.writeable).length"
            v-model="uploadSourceId"
            class="h-8 rounded-lg border border-line bg-surface px-2 text-xs text-ink-secondary"
            aria-label="上传目标数据源"
            title="上传目标数据源"
          >
            <option v-for="s in sources.filter((x) => x.writeable)" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
          <button
            type="button"
            class="h-8 rounded-lg bg-blue-500 px-3 text-xs font-semibold text-media hover:bg-blue-600 disabled:cursor-not-allowed disabled:bg-line disabled:text-ink-muted"
            :disabled="!canUpload"
            :title="canUpload ? '上传图片' : '没有可写的数据源'"
            @click="fileInput?.click()"
          >
            上传
          </button>
          <button
            type="button"
            class="flex h-8 w-8 items-center justify-center rounded-lg border border-line text-ink-muted hover:bg-surface-muted"
            aria-label="关闭图库"
            @click="emit('close')"
          >
            ✕
          </button>
        </div>
      </header>

      <div class="flex flex-wrap items-center gap-1.5 border-b border-line bg-surface px-4 py-2">
        <button
          v-for="item in filters"
          :key="item.key"
          type="button"
          class="rounded-md px-2 py-1 text-xs font-semibold"
          :class="
            filter === item.key
              ? 'bg-preview-900 text-media'
              : 'bg-surface-raised text-ink-secondary hover:bg-line'
          "
          @click="setFilter(item.key)"
        >
          {{ item.label }}
          <span class="ml-1 font-mono text-xs">{{ countFor(item.key) }}</span>
        </button>
        <span class="mx-1 h-4 w-px bg-line"></span>
        <button
          v-for="tag in tags"
          :key="tag.id"
          type="button"
          class="rounded-md border px-2 py-1 text-xs"
          :class="
            tagId === tag.id
              ? 'border-ink bg-preview-900 text-media'
              : 'border-line text-ink-muted hover:border-line-strong'
          "
          @click="selectTag(tag.id)"
        >
          {{ tag.name }}
        </button>
        <button
          type="button"
          class="rounded-md border px-2 py-1 text-xs"
          :class="sourceId === '' ? 'border-blue-500 bg-blue-50 text-blue-700' : 'border-line text-ink-muted hover:border-line-strong'"
          title="聚合全部数据源"
          @click="selectSource('')"
        >
          全部
        </button>
        <button
          v-for="s in sources"
          :key="s.id"
          type="button"
          class="rounded-md border px-2 py-1 text-xs"
          :class="
            sourceId === s.id
              ? 'border-blue-500 bg-blue-50 text-blue-700'
              : 'border-line text-ink-muted hover:border-line-strong'
          "
          :title="s.type === 's3' ? s.endpoint : s.root"
          @click="selectSource(s.id)"
        >
          {{ s.name }}
        </button>
      </div>

      <div class="flex-1 overflow-y-auto px-4 py-3">
        <div ref="gridEl" class="w-full">
          <div v-if="needLogin" class="flex flex-col items-center gap-2 py-24 text-center">
            <p class="text-sm font-semibold">登录后查看图库</p>
            <p class="text-xs text-ink-muted">图库读取需要账号权限</p>
          </div>
          <div v-else-if="error" class="flex flex-col items-center gap-2 py-24 text-center">
            <p class="text-sm text-ink-secondary">{{ error }}</p>
            <button class="rounded-lg border border-line px-3 py-1.5 text-xs" @click="load(true)">
              重试
            </button>
          </div>
          <div
            v-else-if="loading && !items.length"
            class="grid grid-cols-4 gap-1.5"
            aria-label="加载中"
          >
            <span v-for="n in 12" :key="n" class="aspect-square animate-pulse rounded-sm bg-line"></span>
          </div>
          <div v-else-if="!sources.length" class="flex flex-col items-center gap-2 py-24 text-center">
            <p class="text-sm font-semibold">还没有数据源</p>
            <p class="text-xs text-ink-muted">在设置 → 组件 → 图库 里添加本地目录或 S3</p>
          </div>
          <div v-else-if="!filtered.length" class="flex flex-col items-center gap-2 py-24 text-center">
            <p class="text-sm font-semibold">这里还没有照片</p>
            <p class="text-xs text-ink-muted">切换筛选，或点击上传</p>
          </div>
          <div v-else class="flex flex-col gap-1.5">
            <template v-for="(group, gi) in groups" :key="gi">
              <p v-if="group.label" class="mt-2 px-1 text-xs font-medium text-ink-muted">{{ group.label }}</p>
              <div v-for="(row, ri) in group.rows" :key="ri" class="flex gap-1.5">
                <button
                  v-for="cell in row"
                  :key="cell.item.key"
                  type="button"
                  class="group relative shrink-0 overflow-hidden rounded-sm bg-surface-raised focus:outline-none focus-visible:ring-2 focus-visible:ring-blue-500"
                  :style="{ width: `${cell.w}px`, height: `${cell.h}px` }"
                  :aria-label="`${cell.item.name}，${formatBytes(cell.item.size)}`"
                  @click="viewerIndex = filtered.indexOf(cell.item)"
                >
                  <img
                    v-if="cell.item.kind === 'photo' && cell.item.thumb"
                    :src="thumbSrc(cell.item)"
                    :alt="cell.item.name"
                    class="h-full w-full object-cover transition-opacity"
                    loading="lazy"
                    decoding="async"
                    @load="onThumbLoad(cell.item, $event)"
                  />
                  <span v-else class="flex h-full w-full items-center justify-center font-mono text-xs text-ink-muted">
                    {{ cell.item.kind === "video" ? "视频" : (cell.item.name.split(".").pop() || "IMG").toUpperCase() }}
                  </span>
                  <span class="pointer-events-none absolute inset-0 ring-1 ring-inset ring-overlay-5 group-hover:ring-overlay-30"></span>
                  <span
                    v-if="showNames !== false"
                    class="absolute bottom-1 left-1 hidden max-w-[calc(100%-8px)] truncate rounded bg-overlay-70 px-1 py-0.5 font-mono text-xs text-media group-hover:block"
                  >
                    {{ cell.item.name }}
                  </span>
                  <span
                    v-if="cell.item.kind === 'video'"
                    class="absolute bottom-1 right-1 rounded bg-overlay-70 px-1 text-xs text-media"
                  >
                    视频
                  </span>
                </button>
              </div>
            </template>
          </div>
        </div>

        <div v-if="items.length && offset < total" class="flex justify-center py-4">
          <button
            type="button"
            class="rounded-lg border border-line bg-surface px-3 py-1.5 text-xs font-medium text-ink-secondary hover:bg-surface-muted disabled:opacity-50"
            :disabled="loading"
            @click="load(false)"
          >
            {{ loading ? "加载中…" : `加载更多（${offset} / ${total}）` }}
          </button>
        </div>
      </div>

      <div v-if="queue.length" class="border-t border-line bg-surface px-4 py-2">
        <div class="flex items-center gap-2 text-xs text-ink-muted">
          <span>上传 {{ doneCount }} / {{ queue.length }}</span>
          <button type="button" class="ml-auto hover:text-ink" @click="clearQueue">
            清除已完成
          </button>
        </div>
        <div
          v-for="task in queue.slice(-3)"
          :key="task.file.name + task.status"
          class="mt-1 flex items-center gap-2 text-xs"
        >
          <span class="w-40 truncate text-ink-secondary">{{ task.file.name }}</span>
          <span class="h-1 flex-1 overflow-hidden rounded bg-surface-raised">
            <span
              class="block h-full bg-preview-800 transition-[width]"
              :style="{ width: `${task.pct}%` }"
            ></span>
          </span>
          <span class="w-16 text-right font-mono" :class="task.status === 'error' ? 'text-red-500' : 'text-ink-muted'">
            {{ task.status === "error" ? task.error : task.status === "done" ? "已上传" : `${task.pct}%` }}
          </span>
        </div>
      </div>

      <input aria-label="上传图片"
        ref="fileInput"
        class="sr-only"
        type="file"
        multiple
        accept="image/jpeg,image/png,image/webp,image/gif"
        @change="onFileChange"
      />

      <GalleryViewer
        v-if="viewerIndex >= 0"
        v-model:index="viewerIndex"
        :items="filtered"
        @close="viewerIndex = -1"
      />
    </div>
  </Teleport>
</template>
