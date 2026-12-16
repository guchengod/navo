<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { booksApi, type BookEntry, type BooksSettings } from "@/utils/booksApi";
import {
  buildLocator,
  clamp01,
  initialOffset,
  initialPage,
  overallPercent,
  pagePercent,
  scrollFraction,
} from "@/utils/booksProgress";
import type { PDFDocumentLoadingTask, PDFDocumentProxy, RenderTask } from "pdfjs-dist";

type PdfJsModule = typeof import("pdfjs-dist");
let pdfJsPromise: Promise<PdfJsModule> | null = null;
const loadPdfJs = (): Promise<PdfJsModule> => {
  if (!pdfJsPromise) {
    pdfJsPromise = Promise.all([
      import("pdfjs-dist"),
      import("pdfjs-dist/build/pdf.worker.min.mjs?url"),
    ]).then(([lib, worker]) => {
      lib.GlobalWorkerOptions.workerSrc = worker.default;
      return lib;
    });
  }
  return pdfJsPromise;
};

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

const initialProgress = props.entry.progress;
const chapter = ref(initialProgress?.chapter ?? 0);
const page = ref(
  pages.value.length
    ? Math.min(initialPage(initialProgress), pages.value.length - 1)
    : initialPage(initialProgress),
);
const offset = ref(
  book.value.format === "txt"
    ? initialOffset(initialProgress, 1)
    : initialOffset(initialProgress, chapters.value.length),
);
const pdfPercent = ref(initialProgress?.percent ?? 0);
const pdfEl = ref<HTMLElement | null>(null);
const pdfTotal = ref(0);
const pdfPage = ref(book.value.format === "pdf" ? initialPage(initialProgress) : 0);
const pdfSizes = ref<Array<{ w: number; h: number }>>([]);
let pdfDoc: PDFDocumentProxy | null = null;
let pdfLoadingTask: PDFDocumentLoadingTask | null = null;
let pdfObserver: IntersectionObserver | null = null;
const pdfPageEls = new Map<number, HTMLElement>();
const pdfCanvases = new Map<number, HTMLCanvasElement>();
const pdfRendered = new Set<number>();
const pdfTasks = new Map<number, RenderTask>();
const loading = ref(false);
const error = ref("");
const tocOpen = ref(false);
const text = ref("");
const textEl = ref<HTMLElement | null>(null);
const chapterFrame = ref<HTMLIFrameElement | null>(null);
let saveTimer: number | null = null;
let dirty = false;
let frameWin: Window | null = null;
let restoreToken = 0;
let userScrolled = false;
let restoring = false;

const fontSize = computed(() => props.settings?.fontSize ?? 17);
const lineHeight = computed(() => props.settings?.lineHeight ?? 1.9);
const percent = computed(() => {
  switch (book.value.format) {
    case "epub":
      return overallPercent(chapter.value, chapters.value.length, offset.value);
    case "cbz":
      return pagePercent(page.value, pages.value.length);
    case "txt":
      return clamp01(offset.value) * 100;
    case "pdf":
      return pdfTotal.value > 0
        ? overallPercent(pdfPage.value, pdfTotal.value, offset.value)
        : pdfPercent.value;
    default:
      return pdfPercent.value;
  }
});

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
  detachFrame();
  restoreToken++;
  chapter.value = Math.max(0, Math.min(chapters.value.length - 1, next));
  offset.value = 0;
  markDirty();
  if (typeof window !== "undefined" && window.innerWidth < 640) tocOpen.value = false;
}

function clampPage(next: number) {
  if (!pages.value.length) return;
  page.value = Math.max(0, Math.min(pages.value.length - 1, next));
  markDirty();
}

function nextUnit() {
  if (book.value.format === "epub") clampChapter(chapter.value + 1);
  else if (book.value.format === "cbz") clampPage(page.value + 1);
  else if (book.value.format === "pdf") gotoPdfPage(pdfPage.value + 1);
}

function prevUnit() {
  if (book.value.format === "epub") clampChapter(chapter.value - 1);
  else if (book.value.format === "cbz") clampPage(page.value - 1);
  else if (book.value.format === "pdf") gotoPdfPage(pdfPage.value - 1);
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
      chapter:
        book.value.format === "cbz"
          ? page.value
          : book.value.format === "pdf"
            ? pdfPage.value
            : chapter.value,
      percent: Math.round(percent.value * 10) / 10,
      offset: Math.round(clamp01(offset.value) * 10000) / 10000,
      locator: buildLocator(
        book.value.format,
        book.value.format === "pdf" ? pdfPage.value : chapter.value,
        page.value,
        offset.value,
      ),
    });
  } catch {
    // A failed save is not worth interrupting the reading session; keep the
    // dirty flag so the next scroll, close, or unmount retries the save.
    dirty = true;
  }
}

function onTextScroll() {
  const el = textEl.value;
  if (!el) return;
  const frac = scrollFraction(el.scrollTop, el.scrollHeight, el.clientHeight);
  if (Math.abs(frac - offset.value) > 0.0005) {
    offset.value = frac;
    markDirty();
  }
}

function setPdfPageEl(i: number, el: unknown) {
  const node = el as HTMLElement | null;
  if (node) pdfPageEls.set(i, node);
  else pdfPageEls.delete(i);
}

function setPdfCanvas(i: number, el: unknown) {
  const node = el as HTMLCanvasElement | null;
  if (node) pdfCanvases.set(i, node);
  else pdfCanvases.delete(i);
}

function currentPdfPosition() {
  const el = pdfEl.value;
  if (!el || !pdfTotal.value) return null;
  const centerY = el.getBoundingClientRect().top + el.clientHeight / 2;
  for (let i = 0; i < pdfTotal.value; i++) {
    const p = pdfPageEls.get(i);
    if (!p) continue;
    const r = p.getBoundingClientRect();
    if (centerY < r.top) return { page: i, frac: 0 };
    if (centerY <= r.bottom) return { page: i, frac: clamp01((centerY - r.top) / r.height) };
  }
  return { page: pdfTotal.value - 1, frac: 1 };
}

function onPdfScroll() {
  const pos = currentPdfPosition();
  if (!pos) return;
  if (pos.page !== pdfPage.value || Math.abs(pos.frac - offset.value) > 0.0005) {
    pdfPage.value = pos.page;
    offset.value = pos.frac;
    markDirty();
  }
}

function scrollToPdfPage(i: number, frac: number) {
  const el = pdfEl.value;
  const p = pdfPageEls.get(i);
  if (!el || !p) return;
  const cRect = el.getBoundingClientRect();
  const r = p.getBoundingClientRect();
  el.scrollTop += r.top - cRect.top + frac * r.height - el.clientHeight / 2;
}

async function renderPdfPage(i: number) {
  if (!pdfDoc || pdfRendered.has(i)) return;
  const canvas = pdfCanvases.get(i);
  const wrap = pdfPageEls.get(i);
  if (!canvas || !wrap) return;
  pdfRendered.add(i);
  try {
    const page = await pdfDoc.getPage(i + 1);
    const base = page.getViewport({ scale: 1 });
    pdfSizes.value[i] = { w: base.width, h: base.height };
    const containerW = pdfEl.value?.clientWidth || wrap.clientWidth || 800;
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    const viewport = page.getViewport({ scale: (containerW * dpr) / base.width });
    canvas.width = Math.floor(viewport.width);
    canvas.height = Math.floor(viewport.height);
    const task = page.render({ canvas, viewport });
    pdfTasks.set(i, task);
    await task.promise;
  } catch {
    pdfRendered.delete(i);
  }
}

function teardownPdf() {
  pdfObserver?.disconnect();
  pdfObserver = null;
  for (const task of pdfTasks.values()) {
    try {
      task.cancel();
    } catch {
      // already settled
    }
  }
  pdfTasks.clear();
  pdfRendered.clear();
  if (pdfLoadingTask) {
    void pdfLoadingTask.destroy();
    pdfLoadingTask = null;
  }
  pdfDoc = null;
}

async function loadPdf() {
  if (book.value.format !== "pdf" || !links.value.file) return;
  teardownPdf();
  pdfTotal.value = 0;
  loading.value = true;
  error.value = "";
  try {
    const pdfjsLib = await loadPdfJs();
    const loadingTask = pdfjsLib.getDocument({ url: links.value.file });
    pdfLoadingTask = loadingTask;
    const doc = await loadingTask.promise;
    pdfDoc = doc;
    pdfTotal.value = doc.numPages;
    pdfPage.value = Math.min(pdfPage.value, Math.max(0, doc.numPages - 1));
    const first = await doc.getPage(1);
    const vp = first.getViewport({ scale: 1 });
    pdfSizes.value = Array.from({ length: doc.numPages }, () => ({ w: vp.width, h: vp.height }));
    loading.value = false;
    await nextTick();
    pdfObserver?.disconnect();
    pdfObserver = new IntersectionObserver(
      (entries) => {
        for (const en of entries) {
          if (en.isIntersecting) void renderPdfPage(Number((en.target as HTMLElement).dataset.page));
        }
      },
      { root: pdfEl.value, rootMargin: "800px 0px" },
    );
    pdfPageEls.forEach((el) => pdfObserver?.observe(el));
    await renderPdfPage(pdfPage.value);
    await nextTick();
    if (pdfPage.value > 0 || offset.value > 0) scrollToPdfPage(pdfPage.value, clamp01(offset.value));
    void renderPdfPage(Math.max(0, pdfPage.value - 1));
    void renderPdfPage(pdfPage.value + 1);
  } catch {
    error.value = "PDF 载入失败";
    loading.value = false;
  }
}

function gotoPdfPage(next: number) {
  if (!pdfTotal.value) return;
  const target = Math.max(0, Math.min(pdfTotal.value - 1, next));
  const frac = target > pdfPage.value ? 0 : target < pdfPage.value ? 1 : clamp01(offset.value);
  pdfPage.value = target;
  offset.value = frac;
  void renderPdfPage(target);
  requestAnimationFrame(() => scrollToPdfPage(target, frac));
  markDirty();
}

function onUserScroll() {
  userScrolled = true;
}

function onChapterScroll() {
  if (restoring) return;
  const win = frameWin;
  if (!win) return;
  const frac = scrollFraction(
    win.scrollY,
    win.document.documentElement.scrollHeight,
    win.innerHeight,
  );
  if (Math.abs(frac - offset.value) > 0.0005) {
    offset.value = frac;
    markDirty();
  }
}

function detachFrame() {
  if (frameWin) {
    frameWin.removeEventListener("scroll", onChapterScroll);
    frameWin.removeEventListener("wheel", onUserScroll);
    frameWin.removeEventListener("touchstart", onUserScroll);
  }
  frameWin = null;
}

async function onChapterLoad() {
  const win = chapterFrame.value?.contentWindow;
  if (!win) return;
  detachFrame();
  frameWin = win;
  userScrolled = false;
  win.addEventListener("scroll", onChapterScroll, { passive: true });
  win.addEventListener("wheel", onUserScroll, { passive: true });
  win.addEventListener("touchstart", onUserScroll, { passive: true });
  const target = clamp01(offset.value);
  if (target <= 0) return;
  const token = ++restoreToken;
  restoring = true;
  try {
    // Images can still grow the chapter after load; re-apply the saved
    // fraction until the position settles or the user takes over.
    for (let i = 0; i < 16; i++) {
      if (token !== restoreToken || userScrolled) break;
      const max = win.document.documentElement.scrollHeight - win.innerHeight;
      if (max > 0) {
        const y = max * target;
        win.scrollTo(0, y);
        if (Math.abs(win.scrollY - y) <= 2) break;
      }
      await new Promise<void>((resolve) => {
        window.setTimeout(() => resolve(), 50);
      });
    }
  } finally {
    if (token === restoreToken) restoring = false;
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
watch(text, async () => {
  if (book.value.format !== "txt") return;
  await nextTick();
  const el = textEl.value;
  if (el && offset.value > 0) {
    el.scrollTop = offset.value * (el.scrollHeight - el.clientHeight);
  }
});

onMounted(() => {
  window.addEventListener("keydown", onKeydown);
  if (book.value.format === "pdf") void loadPdf();
  else void loadText();
  // Opening a book counts as reading it: this puts it on the shelf even when
  // the reader is closed before a page turn, which is the normal case for PDF.
  void persist(true);
});

onBeforeUnmount(() => {
  window.removeEventListener("keydown", onKeydown);
  if (saveTimer !== null) window.clearTimeout(saveTimer);
  detachFrame();
  restoreToken++;
  teardownPdf();
  void persist(true);
});
</script>

<template>
  <Teleport to="body">
    <div class="fixed inset-0 z-[120] flex flex-col bg-surface text-ink dark:bg-[#1f2937] dark:text-gray-100">
      <header
        class="flex items-center gap-1.5 border-b border-line px-2 pb-1.5 pt-[max(0.5rem,env(safe-area-inset-top))] sm:gap-2 sm:px-3 sm:py-2 dark:border-white/10"
      >
        <button
          type="button"
          class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-base text-ink-secondary transition-colors hover:bg-surface-muted sm:h-8 sm:w-auto sm:px-2.5 sm:text-xs sm:font-medium dark:text-ink-faint dark:hover:bg-surface/5"
          aria-label="返回书库"
          @click="close"
        >
          <span aria-hidden="true">←</span>
          <span class="ml-1 hidden sm:inline">返回</span>
        </button>
        <div class="min-w-0 flex-1">
          <h2 class="truncate text-[0.8125rem] font-bold leading-tight sm:text-sm">{{ book.title }}</h2>
          <p class="truncate text-xs text-ink-muted sm:text-xs">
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
            class="flex h-10 items-center rounded-lg border border-line px-2.5 text-xs text-ink-secondary transition-colors hover:bg-surface-muted sm:h-8 dark:border-white/15 dark:text-ink-faint dark:hover:bg-surface/5"
            :aria-expanded="tocOpen"
            @click="tocOpen = !tocOpen"
          >
            目录
          </button>
          <a
            v-if="links.file"
            :href="links.file"
            class="flex h-10 w-10 items-center justify-center rounded-lg border border-line text-xs text-ink-secondary transition-colors hover:bg-surface-muted sm:h-8 sm:w-auto sm:px-2.5 dark:border-white/15 dark:text-ink-faint dark:hover:bg-surface/5"
            download
            aria-label="下载原文件"
          >
            <span aria-hidden="true" class="sm:hidden">⤓</span>
            <span class="hidden sm:inline">下载</span>
          </a>
        </div>
      </header>

      <div class="h-0.5 bg-surface-raised dark:bg-surface/10">
        <div
          class="h-full bg-blue-500 transition-[width] duration-200"
          :style="{ width: `${Math.max(1, Math.min(100, percent))}%` }"
        ></div>
      </div>

      <div
        v-if="book.format === 'pdf'"
        class="flex items-center gap-2 border-b border-amber-200 bg-amber-50 px-3 py-1.5 text-xs leading-tight text-amber-900 sm:hidden"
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
          <div class="absolute inset-0 bg-black/40" @click="tocOpen = false"></div>
          <aside
            id="reader-toc"
            class="relative flex h-full w-[84vw] max-w-[20rem] flex-col overflow-y-auto bg-surface pb-4 pl-1 pr-2 pt-[max(0.5rem,env(safe-area-inset-top))] shadow-xl dark:bg-[#182028]"
          >
            <div class="flex items-center justify-between px-2 pb-1">
              <span class="text-xs font-bold tracking-wide text-ink-muted">目录</span>
              <button
                type="button"
                class="flex h-9 w-9 items-center justify-center rounded-lg text-ink-muted hover:bg-surface-raised dark:hover:bg-surface/5"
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
              class="flex min-h-10 w-full items-center rounded-lg px-2.5 text-left text-[0.8125rem] transition-colors hover:bg-surface-raised dark:hover:bg-surface/5"
              :class="c.index === chapter ? 'bg-surface-raised font-bold text-ink dark:bg-surface/10 dark:text-white' : 'text-ink-secondary dark:text-ink-faint'"
              @click="clampChapter(c.index)"
            >
              {{ c.title }}
            </button>
          </aside>
        </div>

        <aside
          v-if="tocOpen && chapters.length"
          class="hidden w-60 shrink-0 overflow-y-auto border-r border-line bg-[#f8fafc] p-2 sm:block dark:border-white/10 dark:bg-[#182028]"
        >
          <button
            v-for="c in chapters"
            :key="c.index"
            type="button"
            class="block w-full rounded-lg px-2.5 py-1.5 text-left text-xs transition-colors hover:bg-surface-raised dark:hover:bg-surface/5"
            :class="c.index === chapter ? 'bg-surface font-bold text-ink shadow-sm dark:bg-surface/10 dark:text-white' : 'text-ink-secondary dark:text-ink-faint'"
            @click="clampChapter(c.index)"
          >
            {{ c.title }}
          </button>
        </aside>

        <div class="flex min-h-0 min-w-0 flex-1 flex-col">
          <div v-if="error" class="flex flex-1 flex-col items-center justify-center gap-2 text-center">
            <p class="text-sm text-ink-secondary">{{ error }}</p>
            <button type="button" class="rounded-lg border border-line px-3 py-1.5 text-xs" @click="book.format === 'pdf' ? loadPdf() : loadText()">
              重试
            </button>
          </div>

          <div v-else-if="loading" class="flex flex-1 items-center justify-center">
            <span class="text-xs text-ink-muted">载入中</span>
          </div>

          <iframe
            v-else-if="book.format === 'epub' && src"
            :key="src"
            :src="src"
            class="min-h-0 flex-1 border-0"
            sandbox="allow-same-origin"
            referrerpolicy="no-referrer"
            ref="chapterFrame"
            title="chapter"
            @load="onChapterLoad"
          ></iframe>

          <div
            v-else-if="book.format === 'pdf'"
            ref="pdfEl"
            class="relative min-h-0 flex-1 overflow-y-auto bg-[#525659] dark:bg-[#1b1f24]"
            @scroll="onPdfScroll"
          >
            <div class="flex flex-col items-center gap-3 py-3">
              <div
                v-for="n in pdfTotal"
                :key="n"
                :ref="(el) => setPdfPageEl(n - 1, el)"
                :data-page="n - 1"
                class="relative w-full max-w-[56.25rem] bg-surface shadow"
                :style="{ aspectRatio: pdfSizes[n - 1] ? `${pdfSizes[n - 1].w} / ${pdfSizes[n - 1].h}` : '1 / 1.294' }"
              >
                <canvas :ref="(el) => setPdfCanvas(n - 1, el)" class="absolute inset-0 h-full w-full"></canvas>
              </div>
            </div>
          </div>

          <div
            v-else-if="book.format === 'cbz' && currentPageSrc"
            class="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden bg-[#0f1319]"
          >
            <img decoding="async" loading="lazy"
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
              class="pointer-events-none absolute bottom-2 left-1/2 -translate-x-1/2 rounded-full bg-black/55 px-2 py-0.5 text-xs tabular-nums text-white/85"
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
            <p v-for="(para, i) in text.split(/\n{2,}/)" :key="i" class="mx-auto mb-4 max-w-[68ch] text-ink-secondary dark:text-ink-faint">
              {{ para }}
            </p>
          </article>

          <div v-else class="flex flex-1 flex-col items-center justify-center gap-2 px-6 text-center">
            <p class="text-sm font-semibold">这个格式无法在浏览器里打开</p>
            <p class="max-w-[46ch] text-xs text-ink-muted">
              {{ book.note || "可以在设置里开启转换，或直接下载到本地阅读器。" }}
            </p>
            <a v-if="links.file" :href="links.file" class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white" download>
              下载原文件
            </a>
          </div>

          <footer
            v-if="book.format === 'epub' || book.format === 'cbz' || book.format === 'pdf'"
            class="flex items-center gap-1.5 border-t border-line px-2 pb-[max(0.375rem,env(safe-area-inset-bottom))] pt-1.5 text-xs text-ink-muted sm:gap-2 sm:px-3 sm:py-2 dark:border-white/10"
          >
            <button
              type="button"
              class="h-10 flex-1 rounded-lg border border-line text-[0.8125rem] transition-colors hover:bg-surface-muted disabled:opacity-40 sm:h-8 sm:flex-none sm:px-2.5 sm:text-xs dark:border-white/15 dark:hover:bg-surface/5"
              :disabled="book.format === 'epub' ? chapter <= 0 : book.format === 'pdf' ? pdfPage <= 0 : page <= 0"
              @click="prevUnit"
            >
              上一{{ book.format === "epub" ? "章" : "页" }}
            </button>
            <button
              type="button"
              class="h-10 flex-1 rounded-lg border border-line text-[0.8125rem] transition-colors hover:bg-surface-muted disabled:opacity-40 sm:h-8 sm:flex-none sm:px-2.5 sm:text-xs dark:border-white/15 dark:hover:bg-surface/5"
              :disabled="
                book.format === 'epub'
                  ? chapter >= chapters.length - 1
                  : book.format === 'pdf'
                    ? pdfPage >= pdfTotal - 1
                    : page >= pages.length - 1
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
