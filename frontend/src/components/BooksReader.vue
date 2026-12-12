<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { booksApi, type BookEntry, type BooksSettings } from "@/utils/booksApi";

const props = defineProps<{
  entry: BookEntry;
  settings: BooksSettings | null;
}>();

type Emit = {
  (e: "close", changed: boolean): void;
};
const emit = defineEmits<Emit>();

const book = computed(() => props.entry.book);
const links = computed(() => props.entry.links);
const chapters = computed(() => book.value.chapters ?? []);
const pages = computed(() => links.value.pages ?? []);
const isDark = () =>
  typeof document !== "undefined" && document.documentElement.classList.contains("dark");
const theme = () => (isDark() ? "dark" : "light");

const chapter = ref(props.entry.progress?.chapter ?? 0);
const page = ref(0);
const percent = ref(props.entry.progress?.percent ?? 0);
const loading = ref(false);
const error = ref("");
const tocOpen = ref(false);
const text = ref("");
const textEl = ref<HTMLElement | null>(null);
let saveTimer: number | null = null;
let dirty = false;

const fontSize = computed(() => props.settings?.fontSize ?? 17);
const lineHeight = computed(() => props.settings?.lineHeight ?? 1.9);

const src = computed(() => {
  const b = book.value;
  if (b.format === "epub") {
    const url = links.value.chapters?.[chapter.value];
    if (!url) return "";
    return `${url}&theme=${theme()}&fs=${fontSize.value}`;
  }
  if (b.format === "pdf") return `${links.value.file}#toolbar=1&view=FitH`;
  return "";
});

const currentPageSrc = computed(() => pages.value[page.value] ?? "");
const chapterTitle = computed(() => {
  const c = chapters.value[chapter.value];
  return c?.title || `第 ${chapter.value + 1} 章`;
});

function clampChapter(next: number) {
  if (!chapters.value.length) return;
  chapter.value = Math.max(0, Math.min(chapters.value.length - 1, next));
  percent.value = ((chapter.value + 1) / chapters.value.length) * 100;
  markDirty();
  if (typeof window !== "undefined" && window.innerWidth < 640) tocOpen.value = false;
}

function clampPage(next: number) {
  if (!pages.value.length) return;
  page.value = Math.max(0, Math.min(pages.value.length - 1, next));
  percent.value = ((page.value + 1) / pages.value.length) * 100;
  markDirty();
}

function nextUnit() {
  if (book.value.format === "epub") clampChapter(chapter.value + 1);
  else if (book.value.format === "cbz") clampPage(page.value + 1);
}

function prevUnit() {
  if (book.value.format === "epub") clampChapter(chapter.value - 1);
  else if (book.value.format === "cbz") clampPage(page.value - 1);
}

function markDirty() {
  dirty = true;
  if (saveTimer !== null) window.clearTimeout(saveTimer);
  saveTimer = window.setTimeout(() => void persist(), 800);
}

async function persist(force = false) {
  if (!force && !dirty) return;
  dirty = false;
  try {
    await booksApi.saveProgress(book.value.id, {
      chapter: chapter.value,
      percent: Math.round(percent.value * 10) / 10,
      locator: book.value.format === "cbz" ? `page:${page.value}` : `chapter:${chapter.value}`,
    });
  } catch {
    // A failed save is not worth interrupting the reading session.
  }
}

function onTextScroll() {
  const el = textEl.value;
  if (!el) return;
  const max = el.scrollHeight - el.clientHeight;
  if (max > 0) {
    percent.value = Math.min(100, (el.scrollTop / max) * 100);
    markDirty();
  }
}

function close() {
  void persist(true);
  emit("close", true);
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === "Escape") {
    close();
    return;
  }
  if (event.key === "ArrowRight" || event.key === "PageDown") {
    nextUnit();
    event.preventDefault();
  }
  if (event.key === "ArrowLeft" || event.key === "PageUp") {
    prevUnit();
    event.preventDefault();
  }
}

async function loadText() {
  if (book.value.format !== "txt" || !links.value.text) return;
  loading.value = true;
  error.value = "";
  try {
    const res = await fetch(links.value.text);
    if (!res.ok) throw new Error(`读取失败 (${res.status})`);
    text.value = await res.text();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "读取失败";
  } finally {
    loading.value = false;
  }
}

watch(chapter, () => {
  if (book.value.format === "epub") percent.value = ((chapter.value + 1) / chapters.value.length) * 100;
});

onMounted(() => {
  window.addEventListener("keydown", onKeydown);
  void loadText();
  // Opening a book counts as reading it: this puts it on the shelf even when
  // the reader is closed before a page turn, which is the normal case for PDF.
  void persist(true);
});

onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKeydown);
  if (saveTimer !== null) window.clearTimeout(saveTimer);
  void persist(true);
});
</script>

<template>
  <Teleport to="body">
    <div class="fixed inset-0 z-[120] flex flex-col bg-white text-gray-900 dark:bg-[#1f2937] dark:text-gray-100">
      <header
        class="flex items-center gap-1.5 border-b border-gray-200 px-2 pb-1.5 pt-[max(0.5rem,env(safe-area-inset-top))] sm:gap-2 sm:px-3 sm:py-2 dark:border-white/10"
      >
        <button
          type="button"
          class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-base text-gray-600 transition-colors hover:bg-gray-50 sm:h-8 sm:w-auto sm:px-2.5 sm:text-xs sm:font-medium dark:text-gray-300 dark:hover:bg-white/5"
          aria-label="返回书库"
          @click="close"
        >
          <span aria-hidden="true">←</span>
          <span class="ml-1 hidden sm:inline">返回</span>
        </button>
        <div class="min-w-0 flex-1">
          <h2 class="truncate text-[13px] font-bold leading-tight sm:text-sm">{{ book.title }}</h2>
          <p class="truncate text-[10px] text-gray-500 sm:text-[11px]">
            {{ book.author || book.series || "未知作者" }}
            <template v-if="book.format === 'epub'"> · {{ chapterTitle }}</template>
            <template v-else-if="book.format === 'cbz'">
              · 第 {{ page + 1 }} / {{ pages.length }} 页
            </template>
          </p>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <button
            v-if="book.format === 'epub' && chapters.length"
            type="button"
            class="flex h-10 items-center rounded-lg border border-gray-200 px-2.5 text-xs text-gray-600 transition-colors hover:bg-gray-50 sm:h-8 dark:border-white/15 dark:text-gray-300 dark:hover:bg-white/5"
            :aria-expanded="tocOpen"
            @click="tocOpen = !tocOpen"
          >
            目录
          </button>
          <a
            v-if="links.file"
            :href="links.file"
            class="flex h-10 w-10 items-center justify-center rounded-lg border border-gray-200 text-xs text-gray-600 transition-colors hover:bg-gray-50 sm:h-8 sm:w-auto sm:px-2.5 dark:border-white/15 dark:text-gray-300 dark:hover:bg-white/5"
            download
            aria-label="下载原文件"
          >
            <span aria-hidden="true" class="sm:hidden">⤓</span>
            <span class="hidden sm:inline">下载</span>
          </a>
        </div>
      </header>

      <div class="h-0.5 bg-gray-100 dark:bg-white/10">
        <div
          class="h-full bg-blue-500 transition-[width] duration-200"
          :style="{ width: `${Math.max(1, Math.min(100, percent))}%` }"
        ></div>
      </div>

      <div
        v-if="book.format === 'pdf'"
        class="flex items-center gap-2 border-b border-amber-200 bg-amber-50 px-3 py-1.5 text-[11px] leading-tight text-amber-900 sm:hidden"
      >
        <span class="min-w-0 flex-1">手机浏览器里 PDF 可能只显示部分页面。</span>
        <a :href="links.file" target="_blank" rel="noopener" class="shrink-0 font-semibold underline">
          新窗口打开
        </a>
      </div>

      <div class="relative flex min-h-0 flex-1">
        <div
          v-if="tocOpen && chapters.length"
          class="fixed inset-0 z-[130] sm:hidden"
          role="dialog"
          aria-modal="true"
          aria-label="目录"
        >
          <div class="absolute inset-0 bg-black/40 backdrop-blur-sm" @click="tocOpen = false"></div>
          <aside
            id="reader-toc"
            class="relative flex h-full w-[84vw] max-w-[320px] flex-col overflow-y-auto bg-white pb-4 pl-1 pr-2 pt-[max(0.5rem,env(safe-area-inset-top))] shadow-xl dark:bg-[#182028]"
          >
            <div class="flex items-center justify-between px-2 pb-1">
              <span class="text-[11px] font-bold tracking-wide text-gray-400">目录</span>
              <button
                type="button"
                class="flex h-9 w-9 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:hover:bg-white/5"
                aria-label="关闭目录"
                @click="tocOpen = false"
              >
                <span aria-hidden="true">✕</span>
              </button>
            </div>
            <button
              v-for="c in chapters"
              :key="c.index"
              type="button"
              class="flex min-h-10 w-full items-center rounded-lg px-2.5 text-left text-[13px] transition-colors hover:bg-gray-100 dark:hover:bg-white/5"
              :class="c.index === chapter ? 'bg-gray-100 font-bold text-gray-900 dark:bg-white/10 dark:text-white' : 'text-gray-600 dark:text-gray-400'"
              @click="clampChapter(c.index)"
            >
              {{ c.title }}
            </button>
          </aside>
        </div>

        <aside
          v-if="tocOpen && chapters.length"
          class="hidden w-60 shrink-0 overflow-y-auto border-r border-gray-200 bg-[#f8fafc] p-2 sm:block dark:border-white/10 dark:bg-[#182028]"
        >
          <button
            v-for="c in chapters"
            :key="c.index"
            type="button"
            class="block w-full rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors hover:bg-gray-100 dark:hover:bg-white/5"
            :class="c.index === chapter ? 'bg-white font-bold text-gray-900 shadow-sm dark:bg-white/10 dark:text-white' : 'text-gray-600 dark:text-gray-400'"
            @click="clampChapter(c.index)"
          >
            {{ c.title }}
          </button>
        </aside>

        <div class="flex min-h-0 min-w-0 flex-1 flex-col">
          <div v-if="error" class="flex flex-1 flex-col items-center justify-center gap-2 text-center">
            <p class="text-sm text-gray-600">{{ error }}</p>
            <button type="button" class="rounded-lg border border-gray-200 px-3 py-1.5 text-xs" @click="loadText">
              重试
            </button>
          </div>

          <div v-else-if="loading" class="flex flex-1 items-center justify-center">
            <span class="text-xs text-gray-500">载入中</span>
          </div>

          <iframe
            v-else-if="book.format === 'epub' && src"
            :key="src"
            :src="src"
            class="min-h-0 flex-1 border-0"
            sandbox="allow-same-origin"
            referrerpolicy="no-referrer"
            title="chapter"
          ></iframe>

          <iframe
            v-else-if="book.format === 'pdf' && src"
            :src="src"
            class="min-h-0 flex-1 border-0"
            title="pdf"
          ></iframe>

          <div
            v-else-if="book.format === 'cbz' && currentPageSrc"
            class="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-[#0f1319]"
          >
            <img
              :key="currentPageSrc"
              :src="currentPageSrc"
              :alt="`第 ${page + 1} 页`"
              class="max-h-full max-w-full select-none object-contain"
            />
            <button
              type="button"
              class="absolute inset-y-0 left-0 w-1/3"
              aria-label="上一页"
              @click="prevUnit"
            ></button>
            <button
              type="button"
              class="absolute inset-y-0 right-0 w-2/3"
              aria-label="下一页"
              @click="nextUnit"
            ></button>
            <span
              class="pointer-events-none absolute bottom-2 left-1/2 -translate-x-1/2 rounded-full bg-black/55 px-2 py-0.5 text-[11px] tabular-nums text-white/85"
            >
              {{ page + 1 }} / {{ pages.length }}
            </span>
          </div>

          <article
            v-else-if="book.format === 'txt'"
            ref="textEl"
            class="min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-10 sm:py-6"
            :style="{ fontSize: `${fontSize}px`, lineHeight: String(lineHeight) }"
            @scroll.passive="onTextScroll"
          >
            <p v-for="(para, i) in text.split(/\n{2,}/)" :key="i" class="mx-auto mb-4 max-w-[68ch] text-gray-700 dark:text-gray-300">
              {{ para }}
            </p>
          </article>

          <div v-else class="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center">
            <p class="text-sm font-semibold">这个格式无法在浏览器里打开</p>
            <p class="max-w-[46ch] text-xs text-gray-500">
              {{ book.note || "可以在设置里开启转换，或直接下载到本地阅读器。" }}
            </p>
            <a v-if="links.file" :href="links.file" class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white" download>
              下载原文件
            </a>
          </div>

          <footer
            v-if="book.format === 'epub' || book.format === 'cbz'"
            class="flex items-center gap-1.5 border-t border-gray-200 px-2 pb-[max(0.375rem,env(safe-area-inset-bottom))] pt-1.5 text-[11px] text-gray-500 sm:gap-2 sm:px-3 sm:py-2 dark:border-white/10"
          >
            <button
              type="button"
              class="h-10 flex-1 rounded-lg border border-gray-200 text-[13px] transition-colors hover:bg-gray-50 disabled:opacity-40 sm:h-8 sm:flex-none sm:px-2.5 sm:text-[11px] dark:border-white/15 dark:hover:bg-white/5"
              :disabled="book.format === 'epub' ? chapter <= 0 : page <= 0"
              @click="prevUnit"
            >
              上一{{ book.format === "epub" ? "章" : "页" }}
            </button>
            <button
              type="button"
              class="h-10 flex-1 rounded-lg border border-gray-200 text-[13px] transition-colors hover:bg-gray-50 disabled:opacity-40 sm:h-8 sm:flex-none sm:px-2.5 sm:text-[11px] dark:border-white/15 dark:hover:bg-white/5"
              :disabled="
                book.format === 'epub' ? chapter >= chapters.length - 1 : page >= pages.length - 1
              "
              @click="nextUnit"
            >
              下一{{ book.format === "epub" ? "章" : "页" }}
            </button>
            <span class="shrink-0 tabular-nums sm:ml-auto">{{ Math.round(percent) }}%</span>
          </footer>
        </div>
      </div>
    </div>
  </Teleport>
</template>
