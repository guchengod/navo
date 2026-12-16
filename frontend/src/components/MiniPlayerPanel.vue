<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from "vue";
import OverlayMotion from "./base/OverlayMotion.vue";
import MusicDisc from "./MusicDisc.vue";
import type { MusicMetaMap } from "../utils/musicMeta";
import { musicDisplayName } from "../utils/musicMeta";

type PlaybackMode = "sequence" | "random" | "single";

const props = withDefaults(
  defineProps<{
    open: boolean;
    tracks: string[];
    currentName: string;
    isPlaying: boolean;
    currentTime: number;
    duration: number;
    volume: number;
    upNext: string[];
    playbackMode: PlaybackMode;
    artClass: string;
    discInitial: string;
    lyricsRaw?: string;
    musicMeta?: MusicMetaMap;
  }>(),
  { lyricsRaw: "", musicMeta: () => ({}) },
);

const emit = defineEmits<{
  (e: "close"): void;
  (e: "toggle"): void;
  (e: "prev"): void;
  (e: "next"): void;
  (e: "seek", pct: number): void;
  (e: "setVolume", v: number): void;
  (e: "playIndex", i: number): void;
  (e: "addUpNext", i: number): void;
  (e: "upPlay", pos: number): void;
  (e: "upMove", pos: number, dir: number): void;
  (e: "upClear"): void;
  (e: "playAll"): void;
  (e: "shuffleAll"): void;
  (e: "cycleMode"): void;
}>();

function baseName(name: string) {
  return musicDisplayName(name);
}
function displayTitle(name: string) {
  return baseName(name).replace(/\.(mp3|flac|wav|m4a|ogg|aac|opus|webm)$/i, "");
}
function extOf(name: string) {
  const m = baseName(name).match(/\.([^.]+)$/);
  return m ? m[1].toUpperCase() : "";
}
function fmt(sec: number) {
  if (!Number.isFinite(sec) || sec <= 0) return "0:00";
  const m = Math.floor(sec / 60);
  const s = Math.floor(sec % 60);
  return `${m}:${String(s).padStart(2, "0")}`;
}

const currentIndex = computed(() => props.tracks.indexOf(props.currentName));
const progressPct = computed(() =>
  props.duration > 0 ? Math.min(100, Math.max(0, (props.currentTime / props.duration) * 100)) : 0,
);
const modeLabel = computed(() =>
  props.playbackMode === "sequence"
    ? "顺序播放"
    : props.playbackMode === "single"
      ? "单曲循环"
      : "随机播放",
);
const modeAria = computed(() => `播放模式：${modeLabel.value}`);
const subText = computed(() => {
  const meta = props.musicMeta?.[props.currentName];
  const parts = [meta?.artist || "", meta?.album || "", extOf(props.currentName)];
  if (currentIndex.value >= 0) parts.push(`${currentIndex.value + 1} / ${props.tracks.length}`);
  return parts.filter(Boolean).join(" · ");
});

/** Filled portion of a range track, consumed by the scoped ::-webkit-slider styles. */
function rangeStyle(pct: number): Record<string, string> {
  const clamped = Math.min(100, Math.max(0, pct));
  return { "--val": `${Math.round(clamped * 10) / 10}%` };
}

const panelView = ref<"list" | "lyrics">("list");
const activeTab = ref<"up" | "all">("up");
const searchQuery = ref("");
type GroupMode = "all" | "album" | "artist";
const groupMode = ref<GroupMode>("all");
const groupModeOptions: Array<{ value: GroupMode; label: string }> = [
  { value: "all", label: "全部" },
  { value: "album", label: "按专辑" },
  { value: "artist", label: "按歌手" },
];

function parseTrackMeta(name: string) {
  const base = displayTitle(name);
  const m = base.match(/^\s*(.+?)\s*[-–—]\s*(.+)$/);
  if (m) return { artist: m[1].trim(), title: m[2].trim() };
  return { artist: "", title: base };
}
function trackTitle(name: string) {
  return props.musicMeta?.[name]?.title || parseTrackMeta(name).title;
}
function trackArtist(name: string) {
  return props.musicMeta?.[name]?.artist || parseTrackMeta(name).artist || "未知歌手";
}
function trackAlbum(name: string) {
  return props.musicMeta?.[name]?.album || "未知专辑";
}
function trackSub(name: string) {
  if (groupMode.value === "album") return trackArtist(name);
  if (groupMode.value === "artist") return trackAlbum(name);
  return `${trackArtist(name)} · ${trackAlbum(name)}`;
}

interface TrackEntry {
  name: string;
  srcIdx: number;
}
interface TrackGroup {
  key: string;
  items: TrackEntry[];
}
function trackMatches(name: string) {
  const q = searchQuery.value.trim().toLowerCase();
  if (!q) return true;
  const meta = props.musicMeta?.[name];
  const parsed = parseTrackMeta(name);
  return `${meta?.title || parsed.title} ${meta?.artist || parsed.artist} ${trackAlbum(name)} ${name}`.toLowerCase().includes(q);
}
const filteredEntries = computed<TrackEntry[]>(() =>
  props.tracks.map((name, srcIdx) => ({ name, srcIdx })).filter((e) => trackMatches(e.name)),
);

// --- pagination: queue and all-songs list page through fixed-size slices ---
const QUEUE_PAGE_SIZE = 5;
const SONGS_PAGE_SIZE = 5;
const queuePage = ref(1);
const songsPage = ref(1);

const queuePageCount = computed(() => Math.max(1, Math.ceil(props.upNext.length / QUEUE_PAGE_SIZE)));
const pagedUpNext = computed(() => {
  const start = (queuePage.value - 1) * QUEUE_PAGE_SIZE;
  return props.upNext.slice(start, start + QUEUE_PAGE_SIZE).map((name, i) => ({ name, pos: start + i }));
});

const songsPageCount = computed(() => Math.max(1, Math.ceil(filteredEntries.value.length / SONGS_PAGE_SIZE)));
const pagedGroups = computed<TrackGroup[]>(() => {
  const start = (songsPage.value - 1) * SONGS_PAGE_SIZE;
  const slice = filteredEntries.value.slice(start, start + SONGS_PAGE_SIZE);
  if (!slice.length) return [];
  if (groupMode.value === "all") return [{ key: "", items: slice }];
  const map = new Map<string, TrackEntry[]>();
  for (const e of slice) {
    const k = groupMode.value === "album" ? trackAlbum(e.name) : trackArtist(e.name);
    const arr = map.get(k);
    if (arr) arr.push(e);
    else map.set(k, [e]);
  }
  return [...map.entries()].map(([key, items]) => ({ key, items }));
});

/** Page numbers to render, collapsing the middle when there are many pages. */
function pageWindow(cur: number, total: number): Array<number | "gap"> {
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1);
  const out: Array<number | "gap"> = [1];
  const start = Math.max(2, cur - 1);
  const end = Math.min(total - 1, cur + 1);
  if (start > 2) out.push("gap");
  for (let i = start; i <= end; i++) out.push(i);
  if (end < total - 1) out.push("gap");
  out.push(total);
  return out;
}
const queuePageWindow = computed(() => pageWindow(queuePage.value, queuePageCount.value));
const songsPageWindow = computed(() => pageWindow(songsPage.value, songsPageCount.value));

function goQueuePage(n: number) {
  queuePage.value = Math.min(queuePageCount.value, Math.max(1, n));
}
function goSongsPage(n: number) {
  songsPage.value = Math.min(songsPageCount.value, Math.max(1, n));
}

watch(
  () => props.upNext.length,
  () => {
    if (queuePage.value > queuePageCount.value) queuePage.value = queuePageCount.value;
  },
);
watch([searchQuery, groupMode], () => {
  songsPage.value = 1;
});
watch(
  () => filteredEntries.value.length,
  () => {
    if (songsPage.value > songsPageCount.value) songsPage.value = songsPageCount.value;
  },
);

const coverFailed = ref<Record<string, boolean>>({});
function authToken(): string {
  try {
    return localStorage.getItem("flat-nas-token") || "";
  } catch {
    return "";
  }
}
function withToken(u: string): string {
  if (!u || /^(https?:|data:|blob:)/i.test(u)) return u;
  const t = authToken();
  if (!t) return u;
  return u + (u.includes("?") ? "&" : "?") + "token=" + encodeURIComponent(t);
}
function localCoverUrl(name: string): string {
  if (!name) return "";
  return withToken(`/api/music/cover?file=${encodeURIComponent(name)}`);
}
function rowCoverSrc(name: string): string {
  const meta = props.musicMeta?.[name];
  if (meta?.coverUrl) return withToken(meta.coverUrl);
  if (meta) return localCoverUrl(name);
  return "";
}
function coverBroken(name: string): boolean {
  const s = rowCoverSrc(name);
  return !s || !!coverFailed.value[`${name}|${s}`];
}
function onCoverError(name: string) {
  const s = rowCoverSrc(name);
  if (s) coverFailed.value = { ...coverFailed.value, [`${name}|${s}`]: true };
}
function trackInitial(name: string): string {
  const t = trackTitle(name).trim();
  return t ? [...t][0] || "♪" : "♪";
}
const currentCoverUrl = computed(() => rowCoverSrc(props.currentName) || localCoverUrl(props.currentName));
function upSub(name: string) {
  return props.musicMeta?.[name]?.artist || parseTrackMeta(name).artist || extOf(name);
}
interface LyricLine {
  time: number | null;
  text: string;
}
function parseLrc(raw: string): LyricLine[] {
  const lines: LyricLine[] = [];
  for (const rawLine of raw.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) continue;
    const m = line.match(/^(?:\[(\d{1,2}):(\d{2})(?:\.(\d{1,3}))?\])+([\s\S]*)$/);
    if (m) {
      const frac = m[3] ? Number((m[3] + "00").slice(0, 3)) / 1000 : 0;
      const text = m[4].trim();
      if (text) lines.push({ time: Number(m[1]) * 60 + Number(m[2]) + frac, text });
      continue;
    }
    if (/^\[(ti|ar|al|by|offset|re|ve):/i.test(line)) continue;
    lines.push({ time: null, text: line });
  }
  return lines;
}
const lyricLines = computed<LyricLine[]>(() => parseLrc(props.lyricsRaw || ""));
const currentLyricIdx = computed(() => {
  let cur = -1;
  lyricLines.value.forEach((l, i) => {
    if (l.time !== null && l.time <= props.currentTime) cur = i;
  });
  return cur;
});

const justAdded = ref<number | null>(null);
let addedTimer: ReturnType<typeof setTimeout> | null = null;
function onAdd(i: number) {
  emit("addUpNext", i);
  justAdded.value = i;
  if (addedTimer) clearTimeout(addedTimer);
  addedTimer = setTimeout(() => {
    justAdded.value = null;
  }, 700);
}
onUnmounted(() => {
  if (addedTimer) clearTimeout(addedTimer);
});

function onKey(e: KeyboardEvent) {
  if (e.key === "Escape") emit("close");
}
watch(
  () => props.open,
  (v) => {
    if (v) {
      panelView.value = "list";
      window.addEventListener("keydown", onKey);
    } else window.removeEventListener("keydown", onKey);
  },
);
onUnmounted(() => window.removeEventListener("keydown", onKey));

const iconBtn =
  "grid h-9 w-9 shrink-0 place-items-center rounded-full text-ink-muted transition-colors hover:bg-[rgba(127,140,160,.16)] hover:text-ink dark:text-ink-faint dark:hover:text-white";
const tBtn =
  "mini-tbtn grid shrink-0 place-items-center rounded-full text-ink-secondary transition-colors hover:bg-[rgba(127,140,160,.16)] dark:text-gray-200";
const headBtnPrimary =
  "mini-head-btn grid shrink-0 place-items-center rounded-lg bg-blue-500 text-white transition-colors hover:bg-blue-600 disabled:pointer-events-none disabled:opacity-40";
const headBtnSecondary =
  "mini-head-btn grid shrink-0 place-items-center rounded-lg border border-black/10 bg-surface/60 text-ink-secondary transition-colors hover:bg-surface/85 disabled:pointer-events-none disabled:opacity-40 dark:border-white/15 dark:bg-surface/10 dark:text-gray-200";
const pageBtn =
  "mini-page-btn grid place-items-center rounded-md text-xs font-semibold tabular-nums text-ink-muted transition-colors hover:bg-[rgba(127,140,160,.16)] hover:text-ink disabled:pointer-events-none disabled:opacity-35 dark:text-ink-faint dark:hover:text-white";
</script>

<template>
  <OverlayMotion
    :show="open"
    :z-index="110"
    variant="dialog"
    close-on-overlay
    overlay-class="p-0 sm:p-6"
    panel-class="flex h-full w-full max-w-[53.75rem] flex-col overflow-hidden border-0 bg-surface/85 shadow-2xl dark:bg-[rgba(31,41,55,0.88)] sm:h-[40rem] sm:max-h-[92vh] sm:rounded-2xl sm:border sm:border-black/10 dark:sm:border-white/15"
    @close="emit('close')"
  >
    <header
      class="mini-head flex items-center gap-3 border-b border-black/10 px-4 py-3.5 dark:border-white/10"
    >
      <button
        type="button"
        class="shrink-0 rounded-lg"
        :aria-label="panelView === 'lyrics' ? '返回列表' : '查看歌词'"
        :title="panelView === 'lyrics' ? '返回列表' : '查看歌词'"
        @click="panelView = panelView === 'lyrics' ? 'list' : 'lyrics'"
      >
        <MusicDisc
          class="h-14 w-14"
          :initial="discInitial"
          :art-class="artClass"
          :is-playing="isPlaying"
          :cover-url="currentCoverUrl || undefined"
          label-class="h-[1.625rem] w-[1.625rem] text-xs"
        />
      </button>
      <span class="min-w-0 flex-1">
        <span
          class="block truncate text-base font-bold leading-tight text-ink dark:text-gray-100"
          >{{ displayTitle(currentName) || "暂无歌曲" }}</span
        >
        <span v-if="subText" class="block truncate text-xs text-ink-muted dark:text-ink-faint">{{
          subText
        }}</span>
      </span>

      <div
        v-if="panelView === 'list'"
        class="mini-transport flex items-center gap-1.5"
        role="group"
        aria-label="播放控制"
      >
        <button
          type="button"
          :class="[tBtn, playbackMode !== 'sequence' ? 'bg-[rgba(59,130,246,.14)] text-blue-600 dark:text-blue-400' : 'text-ink-secondary dark:text-gray-200']"
          :aria-label="modeAria"
          :aria-pressed="playbackMode !== 'sequence'"
          :title="modeLabel"
          @click="emit('cycleMode')"
        >
          <svg
            v-if="playbackMode === 'sequence'"
            class="h-[1.125rem] w-[1.125rem]"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="m17 2 4 4-4 4" />
            <path d="M3 11v-1a4 4 0 0 1 4-4h14" />
            <path d="m7 22-4-4 4-4" />
            <path d="M21 13v1a4 4 0 0 1-4 4H3" />
          </svg>
          <svg
            v-else-if="playbackMode === 'random'"
            class="h-[1.125rem] w-[1.125rem]"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M16 3h5v5" />
            <path d="M4 20 21 3" />
            <path d="M21 16v5h-5" />
            <path d="m15 15 6 6" />
            <path d="M4 4l5 5" />
          </svg>
          <svg
            v-else
            class="h-[1.125rem] w-[1.125rem]"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="m17 2 4 4-4 4" />
            <path d="M3 11v-1a4 4 0 0 1 4-4h14" />
            <path d="m7 22-4-4 4-4" />
            <path d="M21 13v1a4 4 0 0 1-4 4H3" />
            <path d="M12 10v4" />
          </svg>
        </button>

        <button type="button" :class="tBtn" aria-label="上一首" title="上一首" @click="emit('prev')">
          <svg class="h-5 w-5" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
            <path d="M3 2.5h1.8v11H3zM13.5 2.8v10.4L6.2 8z" />
          </svg>
        </button>

        <button
          type="button"
          class="mini-play grid h-12 w-12 shrink-0 place-items-center rounded-lg bg-blue-500 text-white transition hover:bg-blue-600 sm:h-[2.875rem] sm:w-[2.875rem]"
          aria-label="播放或暂停"
          @click="emit('toggle')"
        >
          <svg
            v-if="isPlaying"
            class="h-[1.25rem] w-[1.25rem]"
            viewBox="0 0 16 16"
            fill="currentColor"
            aria-hidden="true"
          >
            <path d="M3.5 2.5h3v11h-3zM9.5 2.5h3v11h-3z" />
          </svg>
          <svg
            v-else
            class="h-[1.25rem] w-[1.25rem]"
            viewBox="0 0 16 16"
            fill="currentColor"
            aria-hidden="true"
          >
            <path d="M4 2.6v10.8L13 8z" />
          </svg>
        </button>

        <button type="button" :class="tBtn" aria-label="下一首" title="下一首" @click="emit('next')">
          <svg class="h-5 w-5" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
            <path d="M11.2 2.5H13v11h-1.8zM2.5 2.8v10.4L9.8 8z" />
          </svg>
        </button>

        <span class="mini-volume flex items-center gap-2 text-ink-muted dark:text-ink-faint">
          <svg
            class="h-4 w-4 shrink-0"
            viewBox="0 0 16 16"
            fill="none"
            stroke="currentColor"
            stroke-width="1.4"
            stroke-linecap="round"
            stroke-linejoin="round"
            aria-hidden="true"
          >
            <path d="M2 6v4h2.5L8 13V3L4.5 6H2zM10.5 5.5a3.5 3.5 0 0 1 0 5" />
          </svg>
          <input
            class="mini-range mini-range--volume"
            type="range"
            min="0"
            max="100"
            step="1"
            :value="Math.round(volume * 100)"
            :style="rangeStyle(Math.round(volume * 100))"
            aria-label="音量"
            @input="emit('setVolume', Number(($event.target as HTMLInputElement).value) / 100)"
          />
          <span class="text-xs tabular-nums">{{ Math.round(volume * 100) }}%</span>
        </span>
      </div>

      <button
        type="button"
        :class="[iconBtn, 'mini-close']"
        aria-label="收起面板"
        title="收起面板"
        @click="emit('close')"
      >
        <svg
          class="h-4 w-4"
          viewBox="0 0 16 16"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
          aria-hidden="true"
        >
          <path d="M3 3l10 10M13 3L3 13" />
        </svg>
      </button>
    </header>

    <div
      class="flex items-center gap-2.5 border-b border-black/10 px-4 pb-2 pt-1.5 text-xs tabular-nums text-ink-muted dark:border-white/10 dark:text-ink-faint"
      role="group"
      aria-label="播放进度"
    >
      <span>{{ fmt(currentTime) }}</span>
      <input
        class="mini-range min-w-0 flex-1"
        type="range"
        min="0"
        max="100"
        step="0.1"
        :value="progressPct"
        :style="rangeStyle(progressPct)"
        aria-label="播放进度"
        @input="emit('seek', Number(($event.target as HTMLInputElement).value) / 100)"
      />
      <span>{{ fmt(duration) }}</span>
    </div>

    <div
      v-if="panelView === 'list'"
      class="flex gap-[1.375rem] border-b border-black/10 px-4 dark:border-white/10"
      role="tablist"
      aria-label="播放列表切换"
    >
      <button
        type="button"
        class="-mb-px inline-flex items-center gap-1.5 border-b-2 pb-2.5 pt-3 text-[0.8125rem] font-semibold transition-colors"
        :class="activeTab === 'up' ? 'border-blue-500 text-ink dark:text-gray-100' : 'border-transparent text-ink-muted hover:text-ink dark:text-ink-faint dark:hover:text-white'"
        :aria-pressed="activeTab === 'up'"
        @click="activeTab = 'up'"
      >
        待播放列表
        <span
          class="inline-flex items-center gap-1 rounded-md bg-[rgba(127,140,160,.20)] px-1.5 py-0.5 text-xs font-semibold text-ink-secondary dark:text-gray-200"
          :title="`${upNext.length} 首`"
        >
          <svg class="h-3 w-3 text-ink-muted dark:text-ink-faint" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true">
            <path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01" />
          </svg>
          {{ upNext.length }}
        </span>
      </button>
      <button
        type="button"
        class="-mb-px border-b-2 pb-2.5 pt-3 text-[0.8125rem] font-semibold transition-colors"
        :class="activeTab === 'all' ? 'border-blue-500 text-ink dark:text-gray-100' : 'border-transparent text-ink-muted hover:text-ink dark:text-ink-faint dark:hover:text-white'"
        :aria-pressed="activeTab === 'all'"
        @click="activeTab = 'all'"
      >
        全部歌曲
      </button>
    </div>

    <section v-if="panelView === 'list' && activeTab === 'up'"
      class="mx-4 mb-3 mt-3 flex min-h-0 flex-1 flex-col rounded-xl border border-black/10 bg-[rgba(127,140,160,.10)] px-3 pb-1 pt-2.5 dark:border-white/10"
      aria-label="待播放列表"
    >
      <div class="mb-1 flex items-center gap-2">
        <span class="text-[0.8125rem] font-bold text-ink dark:text-gray-100">待播放列表</span>
        <span
          class="inline-flex items-center gap-1 rounded-md bg-[rgba(127,140,160,.20)] px-1.5 py-0.5 text-xs font-semibold text-ink-secondary dark:text-gray-200"
          :title="`${upNext.length} 首`"
        >
          <svg class="h-3 w-3 text-ink-muted dark:text-ink-faint" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true">
            <path d="M8 6h13M8 12h13M8 18h13M3.5 6h.01M3.5 12h.01M3.5 18h.01" />
          </svg>
          {{ upNext.length }}
        </span>
        <span class="ml-auto flex items-center gap-2">
          <button
            type="button"
            :class="headBtnPrimary"
            :disabled="!tracks.length"
            aria-label="播放全部"
            title="播放全部"
            @click="emit('playAll')"
          >
            <svg class="h-[1.125rem] w-[1.125rem]" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M4.8 5.6v12.8L14.5 12z" fill="currentColor" stroke="none" />
              <path d="M16.8 6.8H21.5M16.8 12H21.5M16.8 17.2H21.5" stroke-width="2.4" />
            </svg>
          </button>
          <button
            type="button"
            :class="headBtnSecondary"
            :disabled="!tracks.length"
            aria-label="随机播放"
            title="随机播放"
            @click="emit('shuffleAll')"
          >
            <svg class="h-[1.125rem] w-[1.125rem]" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="M16 3h5v5" />
              <path d="M4 20 21 3" />
              <path d="M21 16v5h-5" />
              <path d="m15 15 6 6" />
              <path d="M4 4l5 5" />
            </svg>
          </button>
          <button
            v-if="upNext.length"
            type="button"
            class="rounded-lg px-2 py-1 text-xs font-semibold text-ink-muted transition-colors hover:bg-[rgba(127,140,160,.16)] hover:text-ink dark:text-ink-faint dark:hover:text-white"
            @click="emit('upClear')"
          >
            清空待播
          </button>
        </span>
      </div>
      <div class="min-h-0 flex-1 overflow-y-auto">
      <div
        v-for="entry in pagedUpNext"
        :key="`${entry.name}-${entry.pos}`"
        data-queue-row
        class="grid min-h-11 grid-cols-[28px_36px_minmax(0,1fr)_36px_36px_36px] items-center gap-2.5 border-t border-black/5 px-1 dark:border-white/10 sm:grid-cols-[34px_32px_minmax(0,1fr)_32px_32px_32px]"
      >
        <span class="text-xs tabular-nums text-ink-muted">{{ entry.pos + 1 }}</span>
        <span class="relative grid h-9 w-9 shrink-0 place-items-center overflow-hidden rounded-lg bg-[rgba(127,140,160,.18)] text-xs font-bold text-ink-muted dark:bg-surface/10 dark:text-ink-faint sm:h-8 sm:w-8" aria-hidden="true">
          <img decoding="async" loading="lazy" v-if="!coverBroken(entry.name)" data-cover :src="rowCoverSrc(entry.name)" alt="" class="absolute inset-0 h-full w-full object-cover" @error="onCoverError(entry.name)" />
          <span v-else>{{ trackInitial(entry.name) }}</span>
        </span>
        <span v-pressable class="min-w-0 cursor-pointer" @click="emit('upPlay', entry.pos)">
          <b class="block truncate text-[0.8125rem] font-semibold text-ink dark:text-gray-100">{{
            trackTitle(entry.name)
          }}</b>
          <span class="block truncate text-xs text-ink-muted dark:text-ink-faint">{{
            upSub(entry.name)
          }}</span>
        </span>
        <button
          type="button"
          class="grid h-9 w-9 place-items-center rounded-lg text-ink-muted transition-colors hover:bg-[rgba(127,140,160,.16)] hover:text-blue-600 dark:text-ink-faint sm:h-8 sm:w-8"
          aria-label="播放"
          title="播放"
          @click="emit('upPlay', entry.pos)"
        >
          <svg class="h-[0.8125rem] w-[0.8125rem]" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
            <path d="M4 2.6v10.8L13 8z" />
          </svg>
        </button>
        <button
          type="button"
          class="grid h-9 w-9 place-items-center rounded-lg text-ink-muted transition-colors hover:bg-[rgba(127,140,160,.16)] hover:text-ink disabled:pointer-events-none disabled:opacity-35 dark:text-ink-faint dark:hover:text-white sm:h-8 sm:w-8"
          :disabled="entry.pos === 0"
          aria-label="上移"
          title="上移"
          @click="emit('upMove', entry.pos, -1)"
        >
          <svg
            class="h-3.5 w-3.5"
            viewBox="0 0 16 16"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            aria-hidden="true"
          >
            <path d="M4 10.5 8 6.5l4 4" />
          </svg>
        </button>
        <button
          type="button"
          class="grid h-9 w-9 place-items-center rounded-lg text-ink-muted transition-colors hover:bg-[rgba(127,140,160,.16)] hover:text-ink disabled:pointer-events-none disabled:opacity-35 dark:text-ink-faint dark:hover:text-white sm:h-8 sm:w-8"
          :disabled="entry.pos === upNext.length - 1"
          aria-label="下移"
          title="下移"
          @click="emit('upMove', entry.pos, 1)"
        >
          <svg
            class="h-3.5 w-3.5"
            viewBox="0 0 16 16"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            aria-hidden="true"
          >
            <path d="M4 6l4 4 4-4" />
          </svg>
        </button>
      </div>
      <div
        v-if="!upNext.length"
        class="border-t border-black/5 px-1 py-2 text-xs text-ink-muted dark:border-white/10 dark:text-ink-faint"
      >
        暂无待播放歌曲，在「全部歌曲」点 + 加入
      </div>
      </div>

      <div
        v-if="queuePageCount > 1"
        class="flex items-center gap-2 border-t border-black/5 px-1 pb-1 pt-2 dark:border-white/10"
        role="group"
        aria-label="待播放列表分页"
      >
        <span class="text-xs tabular-nums text-ink-muted dark:text-ink-faint"
          >第 {{ queuePage }} / {{ queuePageCount }} 页</span
        >
        <span class="ml-auto flex items-center gap-1">
          <button
            type="button"
            :class="pageBtn"
            :disabled="queuePage === 1"
            aria-label="上一页"
            @click="goQueuePage(queuePage - 1)"
          >
            <svg class="h-3 w-3" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="m15 6-6 6 6 6" />
            </svg>
          </button>
          <template v-for="(p, pi) in queuePageWindow" :key="`q-${p}-${pi}`">
            <span v-if="p === 'gap'" class="px-0.5 text-xs text-ink-muted">…</span>
            <button
              v-else
              type="button"
              :class="[pageBtn, queuePage === p ? 'mini-page-active' : '']"
              :aria-current="queuePage === p ? 'page' : undefined"
              :aria-label="`第 ${p} 页`"
              @click="goQueuePage(p)"
            >
              {{ p }}
            </button>
          </template>
          <button
            type="button"
            :class="pageBtn"
            :disabled="queuePage === queuePageCount"
            aria-label="下一页"
            @click="goQueuePage(queuePage + 1)"
          >
            <svg class="h-3 w-3" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="m9 6 6 6-6 6" />
            </svg>
          </button>
        </span>
      </div>
    </section>

    <div v-if="panelView === 'list' && activeTab === 'all'" class="flex min-h-0 flex-1 flex-col">
      <div class="flex flex-wrap items-center gap-2.5 px-4 pb-2.5 pt-3">
        <label
          class="flex h-9 min-w-[10.625rem] flex-1 items-center gap-2 rounded-lg border border-black/10 bg-surface/60 px-3 text-ink-muted dark:border-white/15 dark:bg-surface/10 dark:text-ink-faint"
        >
          <svg class="h-4 w-4 shrink-0" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
            <circle cx="7" cy="7" r="4.5" />
            <path d="M10.5 10.5 14 14" />
          </svg>
          <input
            v-model="searchQuery"
            type="search"
            placeholder="搜索歌曲 / 歌手 / 专辑"
            aria-label="搜索歌曲"
            class="min-w-0 flex-1 bg-transparent text-sm text-ink outline-none placeholder:text-ink-muted dark:text-gray-100"
          />
        </label>
        <span class="inline-flex overflow-hidden rounded-lg border border-black/10 bg-surface/60 dark:border-white/15 dark:bg-surface/10" role="group" aria-label="全部歌曲查看方式">
          <button
            v-for="(opt, oi) in groupModeOptions"
            :key="opt.value"
            type="button"
            class="px-3 py-1.5 text-xs font-semibold transition-colors"
            :class="[
              oi > 0 && 'border-l border-black/10 dark:border-white/15',
              groupMode === opt.value
                ? 'bg-[rgba(59,130,246,.14)] text-blue-600 dark:text-blue-400'
                : 'text-ink-muted hover:text-ink dark:text-ink-faint dark:hover:text-white',
            ]"
            :aria-pressed="groupMode === opt.value"
            @click="groupMode = opt.value"
          >
            {{ opt.label }}
          </button>
        </span>
      </div>
      <div class="min-h-[7.5rem] flex-1 overflow-y-auto">
        <template v-if="tracks.length">
          <div
            class="songs-head grid items-center gap-2.5 bg-[rgba(127,140,160,.10)] px-4 text-xs font-bold tracking-wide text-ink-muted"
          >
            <span>曲序</span><span>歌曲</span>
            <span class="flex items-center gap-2 justify-self-end">
              <button
                type="button"
                :class="headBtnPrimary"
                :disabled="!tracks.length"
                aria-label="播放全部"
                title="播放全部"
                @click="emit('playAll')"
              >
                <svg class="h-[1.125rem] w-[1.125rem]" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M4.8 5.6v12.8L14.5 12z" fill="currentColor" stroke="none" />
                  <path d="M16.8 6.8H21.5M16.8 12H21.5M16.8 17.2H21.5" stroke-width="2.4" />
                </svg>
              </button>
              <button
                type="button"
                :class="headBtnSecondary"
                :disabled="!tracks.length"
                aria-label="随机播放"
                title="随机播放"
                @click="emit('shuffleAll')"
              >
                <svg class="h-[1.125rem] w-[1.125rem]" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M16 3h5v5" />
                  <path d="M4 20 21 3" />
                  <path d="M21 16v5h-5" />
                  <path d="m15 15 6 6" />
                  <path d="M4 4l5 5" />
                </svg>
              </button>
            </span>
          </div>
          <template v-for="group in pagedGroups" :key="group.key || '__all__'">
            <div
              v-if="groupMode !== 'all'"
              class="flex items-baseline gap-2 px-4 pb-1.5 pt-3 text-xs font-bold text-ink-muted dark:text-ink-faint"
            >
              <span>{{ group.key }}</span>
              <span class="rounded-md bg-[rgba(127,140,160,.20)] px-2 py-0.5 text-xs font-semibold text-ink-secondary dark:text-gray-200">{{ group.items.length }} 首</span>
            </div>
            <div v-pressable
              v-for="entry in group.items"
              :key="entry.name"
              data-song-row
              class="grid min-h-[3.375rem] w-full cursor-pointer grid-cols-[34px_36px_minmax(0,1fr)_36px_36px] items-center gap-2.5 border-b border-black/5 px-4 hover:bg-[rgba(127,140,160,.12)] dark:border-white/10 sm:grid-cols-[40px_32px_minmax(0,1fr)_32px_32px]"
              :class="entry.name === currentName && 'bg-[rgba(59,130,246,.12)]'"
              @click="emit('playIndex', entry.srcIdx)"
            >
              <span class="flex items-center text-xs tabular-nums text-ink-muted">
                <span
                  v-if="entry.name === currentName"
                  class="flex h-3 items-end gap-[0.125rem]"
                  :class="isPlaying && 'animate-pulse'"
                  aria-hidden="true"
                >
                  <i class="w-[0.1875rem] rounded bg-blue-500" style="height: 11px"></i>
                  <i class="w-[0.1875rem] rounded bg-blue-500" style="height: 7px"></i>
                  <i class="w-[0.1875rem] rounded bg-blue-500" style="height: 9px"></i>
                </span>
                <span v-else>{{ entry.srcIdx + 1 }}</span>
              </span>
              <span class="relative grid h-9 w-9 shrink-0 place-items-center overflow-hidden rounded-lg bg-[rgba(127,140,160,.18)] text-xs font-bold text-ink-muted dark:bg-surface/10 dark:text-ink-faint sm:h-8 sm:w-8" aria-hidden="true">
                <img decoding="async" loading="lazy" v-if="!coverBroken(entry.name)" data-cover :src="rowCoverSrc(entry.name)" alt="" class="absolute inset-0 h-full w-full object-cover" @error="onCoverError(entry.name)" />
                <span v-else>{{ trackInitial(entry.name) }}</span>
              </span>
              <span class="min-w-0">
                <b class="block truncate text-[0.8125rem] font-semibold text-ink dark:text-gray-100">{{ trackTitle(entry.name) }}</b>
                <span class="block truncate text-xs text-ink-muted dark:text-ink-faint">{{ trackSub(entry.name) }}</span>
              </span>
              <span
                role="button"
                tabindex="-1"
                class="grid h-9 w-9 cursor-pointer place-items-center rounded-lg text-ink-muted transition-colors hover:bg-[rgba(127,140,160,.16)] hover:text-blue-600 dark:text-ink-faint sm:h-8 sm:w-8"
                aria-label="播放"
                title="播放"
                @click.stop="emit('playIndex', entry.srcIdx)"
              >
                <svg class="h-[0.8125rem] w-[0.8125rem]" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
                  <path d="M4 2.6v10.8L13 8z" />
                </svg>
              </span>
              <span
                role="button"
                tabindex="-1"
                class="grid h-9 w-9 cursor-pointer place-items-center rounded-lg border border-black/10 text-base leading-none transition-colors dark:border-white/15 sm:h-8 sm:w-8"
                :class="
                  justAdded === entry.srcIdx
                    ? 'border-blue-500 bg-blue-500 text-white'
                    : 'bg-surface/60 text-ink-secondary hover:border-blue-500/50 hover:text-blue-600 dark:bg-surface/10 dark:text-ink-faint'
                "
                :aria-label="justAdded === entry.srcIdx ? '已加入待播放列表' : '加入待播放列表'"
                :title="justAdded === entry.srcIdx ? '已加入待播放' : '加入待播放'"
                @click.stop="onAdd(entry.srcIdx)"
              >
                {{ justAdded === entry.srcIdx ? "✓" : "+" }}
              </span>
            </div>
          </template>
          <div
            v-if="!filteredEntries.length"
            class="px-5 py-10 text-center text-xs text-ink-muted dark:text-ink-faint"
          >
            没有匹配的歌曲，换个关键词试试
          </div>
        </template>
        <div v-else class="px-5 py-10 text-center">
          <div
            class="mx-auto mb-3 grid h-[3.75rem] w-[3.75rem] place-items-center rounded-full border border-dashed border-line-strong text-ink-muted dark:border-white/20"
          >
            <svg
              class="h-6 w-6"
              viewBox="0 0 16 16"
              fill="none"
              stroke="currentColor"
              stroke-width="1.3"
              aria-hidden="true"
            >
              <circle cx="5.5" cy="12" r="2.3" />
              <circle cx="12" cy="10.5" r="2.3" />
              <path d="M7.8 12V3.5L14.3 2v8.5" />
            </svg>
          </div>
          <div class="text-[0.9375rem] font-bold text-ink dark:text-gray-100">还没有歌曲</div>
          <p class="mt-1 text-xs text-ink-muted dark:text-ink-faint">
            先到「设置」里添加，歌曲会自动出现在这里。
          </p>
        </div>
      </div>

      <div
        v-if="tracks.length && filteredEntries.length && songsPageCount > 1"
        class="flex items-center gap-2 border-t border-black/10 px-4 py-2 text-ink-muted dark:border-white/10 dark:text-ink-faint"
        role="group"
        aria-label="全部歌曲分页"
      >
        <span class="text-xs tabular-nums"
          >共 {{ filteredEntries.length }} 首 · 第 {{ songsPage }} / {{ songsPageCount }} 页</span
        >
        <span class="ml-auto flex items-center gap-1">
          <button
            type="button"
            :class="pageBtn"
            :disabled="songsPage === 1"
            aria-label="上一页"
            @click="goSongsPage(songsPage - 1)"
          >
            <svg class="h-3 w-3" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="m15 6-6 6 6 6" />
            </svg>
          </button>
          <template v-for="(p, pi) in songsPageWindow" :key="`s-${p}-${pi}`">
            <span v-if="p === 'gap'" class="px-0.5 text-xs text-ink-muted">…</span>
            <button
              v-else
              type="button"
              :class="[pageBtn, songsPage === p ? 'mini-page-active' : '']"
              :aria-current="songsPage === p ? 'page' : undefined"
              :aria-label="`第 ${p} 页`"
              @click="goSongsPage(p)"
            >
              {{ p }}
            </button>
          </template>
          <button
            type="button"
            :class="pageBtn"
            :disabled="songsPage === songsPageCount"
            aria-label="下一页"
            @click="goSongsPage(songsPage + 1)"
          >
            <svg class="h-3 w-3" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
              <path d="m9 6 6 6-6 6" />
            </svg>
          </button>
        </span>
      </div>
    </div>

    <section
      v-if="panelView === 'lyrics'"
      class="flex min-h-0 flex-1 flex-col"
      aria-label="歌词"
    >
      <div class="flex items-center gap-1 px-4 pt-3 text-xs font-bold text-ink-muted dark:text-ink-faint">
        <button
          type="button"
          class="rounded-lg px-2 py-1 text-xs font-semibold text-ink-muted transition-colors hover:bg-[rgba(127,140,160,.16)] hover:text-ink dark:text-ink-faint dark:hover:text-white"
          @click="panelView = 'list'"
        >
          ‹ 返回列表
        </button>
        <span>歌词</span>
      </div>
      <div v-if="lyricLines.length" class="min-h-0 flex-1 overflow-y-auto px-6 py-6 text-center">
        <p
          v-for="(line, li) in lyricLines"
          :key="li"
          class="py-1.5 text-[0.9375rem] leading-relaxed"
          :class="li === currentLyricIdx ? 'font-bold text-blue-600 dark:text-blue-400' : 'text-ink-secondary dark:text-ink-faint'"
        >
          {{ line.text }}
        </p>
      </div>
      <div v-else class="flex flex-1 flex-col items-center justify-center px-5 py-10 text-center">
        <div
          class="mb-3 grid h-[3.75rem] w-[3.75rem] place-items-center rounded-full border border-dashed border-line-strong text-ink-muted dark:border-white/20"
        >
          <svg
            class="h-6 w-6"
            viewBox="0 0 16 16"
            fill="none"
            stroke="currentColor"
            stroke-width="1.3"
            aria-hidden="true"
          >
            <circle cx="5.5" cy="12" r="2.3" />
            <circle cx="12" cy="10.5" r="2.3" />
            <path d="M7.8 12V3.5L14.3 2v8.5" />
          </svg>
        </div>
        <div class="text-[0.9375rem] font-bold text-ink dark:text-gray-100">暂无歌词信息</div>
        <p class="mt-1 text-xs text-ink-muted dark:text-ink-faint">该歌曲暂无歌词</p>
      </div>
    </section>
  </OverlayMotion>
</template>

<style scoped>
/* Header wraps so the transport cluster can drop below the title row on narrow screens. */
.mini-head {
  flex-wrap: wrap;
}
/* Transport cluster: inline with the title row on desktop, wrapped below it on narrow screens. */
.mini-transport {
  margin-left: auto;
}
.mini-tbtn {
  width: 40px;
  height: 40px;
}
.mini-volume .mini-range {
  width: 112px;
}
.mini-head-btn {
  width: 32px;
  height: 32px;
}
.mini-page-btn {
  min-width: 28px;
  height: 28px;
  padding: 0 6px;
}
.mini-page-btn.mini-page-active {
  background: #3b82f6;
  color: #fff;
}
.mini-page-btn.mini-page-active:hover {
  background: #2563eb;
  color: #fff;
}

/* All-songs table header: aligned with the row grid, visible on mobile too. */
.songs-head {
  grid-template-columns: 40px minmax(0, 1fr) auto;
  min-height: 34px;
}

/* Thin range tracks (3px) with a filled portion driven by --val. */
.mini-range {
  -webkit-appearance: none;
  appearance: none;
  height: 16px;
  background: transparent;
  cursor: pointer;
  accent-color: #3b82f6;
}
.mini-range::-webkit-slider-runnable-track {
  height: 3px;
  border-radius: 999px;
  background: linear-gradient(
    to right,
    #3b82f6 var(--val, 50%),
    rgba(127, 140, 160, 0.35) var(--val, 50%)
  );
}
.mini-range::-webkit-slider-thumb {
  -webkit-appearance: none;
  width: 12px;
  height: 12px;
  margin-top: -4.5px;
  border-radius: 999px;
  background: #fff;
  border: 2px solid #3b82f6;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.18);
  transition: transform 0.16s cubic-bezier(0.16, 1, 0.3, 1);
}
.mini-range:active::-webkit-slider-thumb {
  transform: scale(1.15);
}
.mini-range::-moz-range-track {
  height: 3px;
  border-radius: 999px;
  background: rgba(127, 140, 160, 0.35);
}
.mini-range::-moz-range-progress {
  height: 3px;
  border-radius: 999px;
  background: #3b82f6;
}
.mini-range::-moz-range-thumb {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  background: #fff;
  border: 2px solid #3b82f6;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.18);
}
:global(.dark) .mini-range::-webkit-slider-runnable-track {
  background: linear-gradient(
    to right,
    #3b82f6 var(--val, 50%),
    rgba(255, 255, 255, 0.25) var(--val, 50%)
  );
}
:global(.dark) .mini-range::-moz-range-track {
  background: rgba(255, 255, 255, 0.25);
}

@media (max-width: 767px) {
  .mini-head {
    row-gap: 8px;
  }
  .mini-close {
    order: 3;
  }
  .mini-transport {
    order: 4;
    flex: 0 0 100%;
    width: 100%;
    margin-left: 0;
    flex-wrap: wrap;
  }
  .mini-volume {
    flex: 1;
    justify-content: flex-end;
  }
  .mini-volume .mini-range {
    flex: 1 1 52px;
    width: auto;
    max-width: 96px;
    min-width: 52px;
  }
  .mini-transport .mini-tbtn {
    width: 44px;
    height: 44px;
  }
}

@media (max-width: 639px) {
  .songs-head {
    grid-template-columns: 28px minmax(0, 1fr) auto;
    min-height: 44px;
  }
  .mini-head-btn {
    width: 36px;
    height: 36px;
  }
  .mini-page-btn {
    min-width: 32px;
    height: 32px;
  }
  .mini-volume .mini-range {
    flex: 1 1 52px;
    width: 96px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .mini-range::-webkit-slider-thumb {
    transition: none;
  }
}
</style>
