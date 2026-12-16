<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, nextTick } from "vue";
import { useStorage } from "@vueuse/core";
import { useMainStore } from "../stores/main";
import MiniPlayerPanel from "./MiniPlayerPanel.vue";
import MusicDisc from "./MusicDisc.vue";
import type { MusicMetaMap } from "../utils/musicMeta";
import {
  buildMusicStreamUrl,
  musicDisplayName,
  stripMusicMountPrefix,
} from "../utils/musicMeta";

type PlaybackMode = "sequence" | "random" | "single";

const store = useMainStore();
const isPlaying = ref(false);
const audioRef = ref<HTMLAudioElement | null>(null);
const musicVolume = useStorage<number>("flat-nas-music-volume", 0.7);
const musicList = ref<string[]>([]);
const streamUrls = ref<Record<string, string>>({});
const currentSongName = ref("加载中...");
const currentTime = ref(0);
const duration = ref(0);
const panelOpen = ref(false);
// 待播放列表：只存文件名，加载列表时自动剪掉已不存在的条目
const upNext = useStorage<string[]>("flat-nas-music-upnext", []);
const playbackMode = useStorage<PlaybackMode>("flat-nas-music-mode", "random");
const musicMeta = ref<MusicMetaMap>({});
const lyricsRaw = ref("");

// 同步全局播放状态
watch(
  () => store.activeMusicPlayer,
  (val) => {
    if (val !== "mini-player" && isPlaying.value) {
      if (audioRef.value) audioRef.value.pause();
      isPlaying.value = false;
    }
  },
);

// 播放历史管理
const history = ref<string[]>([]);
const historyIndex = ref(-1);

// 智能 URL 处理
const getMusicUrl = (fileName: string) => {
  if (!fileName || fileName === "加载中..." || fileName === "无音乐") return undefined;
  const direct = streamUrls.value[fileName];
  if (direct) return store.getAssetUrl(direct);
  const streamed = buildMusicStreamUrl(fileName);
  if (streamed) return store.getAssetUrl(streamed);
  // Support nested paths by encoding each segment separately
  const url = `/music/${stripMusicMountPrefix(fileName)
    .split("/")
    .map((part) => encodeURIComponent(part).replace(/'/g, "%27"))
    .join("/")}`;
  return store.getAssetUrl(url);
};

const hasTrack = computed(() => musicList.value.includes(currentSongName.value));
const baseName = computed(() => musicDisplayName(currentSongName.value));
const displayTitle = computed(() =>
  hasTrack.value
    ? baseName.value.replace(/\.(mp3|flac|wav|m4a|ogg|aac|opus|webm)$/i, "")
    : currentSongName.value,
);
const fileExt = computed(() => {
  if (!hasTrack.value) return "";
  const m = baseName.value.match(/\.([^.]+)$/);
  return m ? m[1].toUpperCase() : "";
});
const discInitial = computed(() => {
  if (!hasTrack.value) return "♪";
  const s = displayTitle.value.trim();
  return s ? [...s][0] || "♪" : "♪";
});
const currentCoverUrl = computed(() => {
  const name = currentSongName.value;
  if (!name || name === "加载中..." || name === "无音乐") return "";
  const meta = musicMeta.value[name];
  if (meta?.coverUrl) return meta.coverUrl;
  if (!meta?.embeddedCover) return "";
  const token = localStorage.getItem("flat-nas-token") || "";
  return `/api/music/cover?file=${encodeURIComponent(name)}${token ? `&token=${encodeURIComponent(token)}` : ""}`;
});
async function fetchMusicMeta() {
  try {
    const token = localStorage.getItem("flat-nas-token") || "";
    const headers: Record<string, string> = {};
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await fetch("/api/music/meta-list", { headers });
    if (!res.ok) return;
    musicMeta.value = await res.json();
  } catch {
    // Completed metadata is an optional enhancement.
  }
}
async function fetchCurrentLyrics() {
  if (!hasTrack.value) {
    lyricsRaw.value = "";
    return;
  }
  try {
    const token = localStorage.getItem("flat-nas-token") || "";
    const headers: Record<string, string> = {};
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await fetch(`/api/music/lyrics?file=${encodeURIComponent(currentSongName.value)}`, { headers });
    if (!res.ok) {
      lyricsRaw.value = "";
      return;
    }
    const data = await res.json();
    lyricsRaw.value = typeof data.text === "string" ? data.text : "";
  } catch {
    lyricsRaw.value = "";
  }
}
const ART_PALETTE = ["art--clay", "art--slate", "art--teal", "art--moss", "art--plum", "art--rust"];
const discArtClass = computed(() => {
  if (!hasTrack.value) return "art--idle";
  const name = currentSongName.value;
  let h = 0;
  for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) >>> 0;
  return ART_PALETTE[h % ART_PALETTE.length];
});
const progress = computed(() =>
  duration.value > 0 ? Math.min(1, Math.max(0, currentTime.value / duration.value)) : 0,
);

// 获取列表
const fetchMusicList = async () => {
  try {
    const token = localStorage.getItem("flat-nas-token") || "";
    const headers: Record<string, string> = {};
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await fetch("/api/music-list", { headers });
    const raw = await res.json().catch(() => []);
    const entries: unknown[] = Array.isArray(raw) ? raw : [];
    const keys = entries
      .map((x) => {
        if (x && typeof x === "object") {
          const e = x as { path?: unknown; mountId?: string; builtin?: boolean };
          const p = String(e.path || "");
          return e.builtin || !e.mountId ? p : `${e.mountId}:${p}`;
        }
        return String(x);
      })
      .filter(Boolean);
    const urlMap: Record<string, string> = {};
    entries.forEach((x, i) => {
      if (x && typeof x === "object") {
        const e = x as { streamUrl?: string };
        if (e.streamUrl && keys[i]) urlMap[keys[i]] = e.streamUrl;
      }
    });
    streamUrls.value = urlMap;
    if (keys.length > 0) {
      musicList.value = keys;
      upNext.value = upNext.value.filter((n) => keys.includes(n));
      void fetchMusicMeta();
      // 初始化播放第一首
      const firstSong = keys[Math.floor(Math.random() * keys.length)];
      currentSongName.value = firstSong;
      history.value = [firstSong];
      historyIndex.value = 0;

      if (store.appConfig.autoPlayMusic) {
        setTimeout(() => {
          playAudio();
        }, 1000);
      }
    } else {
      currentSongName.value = "无音乐";
    }
  } catch {
    currentSongName.value = "获取失败";
  }
};

let playRequestId = 0;
let switchTimer: ReturnType<typeof setTimeout> | null = null;
const scheduleSwitch = (fn: () => void | Promise<void>) => {
  if (switchTimer) clearTimeout(switchTimer);
  switchTimer = setTimeout(() => {
    void fn();
  }, 120);
};

// 按文件名播放（面板点选、待播播放、播放全部共用）
const playName = (name: string) => {
  if (!name) return;
  if (history.value[historyIndex.value] !== name) {
    history.value = history.value.slice(0, historyIndex.value + 1);
    history.value.push(name);
    historyIndex.value++;
  }
  currentSongName.value = name;
  scheduleSwitch(async () => {
    await nextTick();
    playAudio();
  });
};

// 切歌 (下一首)：优先消费待播放列表
const playNext = () => {
  if (upNext.value.length) {
    const name = upNext.value[0];
    upNext.value = upNext.value.slice(1);
    if (name) playName(name);
    return;
  }
  if (musicList.value.length <= 1) return;
  if (playbackMode.value === "sequence") {
    const i = musicList.value.indexOf(currentSongName.value);
    const next = musicList.value[(i + 1) % musicList.value.length];
    if (next) playName(next);
    return;
  }

  scheduleSwitch(async () => {
    if (historyIndex.value < history.value.length - 1) {
      historyIndex.value++;
      currentSongName.value = history.value[historyIndex.value] || "";
    } else {
      let nextSong = currentSongName.value;
      while (nextSong === currentSongName.value) {
        nextSong =
          musicList.value[Math.floor(Math.random() * musicList.value.length)] || "";
      }
      currentSongName.value = nextSong;
      history.value.push(nextSong);
      historyIndex.value++;
    }

    await nextTick();
    playAudio();
  });
};

// 上一首
const playPrev = () => {
  if (historyIndex.value > 0) {
    scheduleSwitch(async () => {
      historyIndex.value--;
      currentSongName.value = history.value[historyIndex.value] || "";
      await nextTick();
      playAudio();
    });
  }
};

// 播放逻辑封装
const playAudio = async () => {
  const player = audioRef.value;
  if (!player) return;
  const requestId = ++playRequestId;
  try {
    player.pause();
    player.load();
    const promise = player.play();
    if (promise !== undefined) await promise;
    if (requestId !== playRequestId) return;
    isPlaying.value = true;
    store.activeMusicPlayer = "mini-player";
  } catch (e) {
    if (requestId !== playRequestId) return;
    const msg = (e as Error)?.message || "";
    if (
      msg.includes("interrupted by a new load request") ||
      msg.includes("play() request was interrupted")
    ) {
      return;
    }
    console.error("[MiniPlayer] Play failed:", e);
    isPlaying.value = false;
  }
};

const handleError = (e: Event) => {
  const target = e.target as HTMLAudioElement;
  console.error("[MiniPlayer] Audio error:", target.error, target.src);
  isPlaying.value = false;
};

// 播放控制
const toggleMusic = async () => {
  const player = audioRef.value;
  if (!player) return;
  if (isPlaying.value) {
    player.pause();
    isPlaying.value = false;
    playRequestId++;
  } else {
    // 如果是暂停状态直接 play，如果是出错状态可能需要 load
    let requestId = 0;
    try {
      if (player.error) player.load();
      requestId = ++playRequestId;
      const promise = player.play();
      if (promise !== undefined) await promise;
      if (requestId !== playRequestId) return;
      isPlaying.value = true;
      store.activeMusicPlayer = "mini-player";
    } catch (e) {
      if (requestId !== playRequestId) return;
      const msg = (e as Error)?.message || "";
      if (
        msg.includes("interrupted by a new load request") ||
        msg.includes("play() request was interrupted")
      ) {
        return;
      }
      console.error("[MiniPlayer] Toggle play failed:", e);
      player.load(); // 失败尝试重载
      // 再次尝试播放可能会导致死循环，这里只 load
    }
  }
};

// 进度同步（进度环与面板进度条共用）
const onTimeUpdate = () => {
  const player = audioRef.value;
  if (!player) return;
  currentTime.value = player.currentTime;
  if (Number.isFinite(player.duration) && player.duration > 0) duration.value = player.duration;
};
const onLoadedMetadata = () => {
  const player = audioRef.value;
  if (player && Number.isFinite(player.duration) && player.duration > 0) {
    duration.value = player.duration;
  }
};
const onEnded = () => {
  if (playbackMode.value === "single") {
    void playAudio();
    return;
  }
  playNext();
};
const seekTo = (pct: number) => {
  const player = audioRef.value;
  if (!player || duration.value <= 0) return;
  const t = Math.min(1, Math.max(0, pct)) * duration.value;
  player.currentTime = t;
  currentTime.value = t;
};
const setVolumeValue = (v: number) => {
  musicVolume.value = Math.min(1, Math.max(0, v));
};
const cycleMode = () => {
  const order: PlaybackMode[] = ["sequence", "random", "single"];
  const i = order.indexOf(playbackMode.value);
  playbackMode.value = order[(i + 1) % order.length];
};

// 待播放列表操作
const addToUpNext = (i: number) => {
  const name = musicList.value[i];
  if (name) upNext.value = [...upNext.value, name];
};
const playUpNext = (pos: number) => {
  const name = upNext.value[pos];
  if (!name) return;
  upNext.value = upNext.value.filter((_, p) => p !== pos);
  playName(name);
};
const moveUpNext = (pos: number, dir: number) => {
  const to = pos + dir;
  if (to < 0 || to >= upNext.value.length) return;
  const next = [...upNext.value];
  const tmp = next[pos];
  next[pos] = next[to];
  next[to] = tmp;
  upNext.value = next;
};
const clearUpNext = () => {
  upNext.value = [];
};
const playByIndex = (i: number) => {
  const name = musicList.value[i];
  if (name) playName(name);
};
const playAll = () => {
  const first = musicList.value[0];
  if (first) playName(first);
};
const shuffleAll = () => {
  if (!musicList.value.length) return;
  let name = currentSongName.value;
  if (musicList.value.length > 1) {
    while (name === currentSongName.value) {
      name = musicList.value[Math.floor(Math.random() * musicList.value.length)] || "";
    }
  }
  playName(name);
};

// 歌曲切换时重置进度
watch(currentSongName, () => {
  currentTime.value = 0;
  duration.value = 0;
  void fetchCurrentLyrics();
});

// 面板打开时刷新补全元数据与当前歌词（设置页可能刚完成一键补全）
watch(panelOpen, (v) => {
  if (v) {
    void fetchMusicMeta();
    void fetchCurrentLyrics();
  }
});

// 监听音量变化
watch(
  musicVolume,
  (val) => {
    if (audioRef.value) {
      audioRef.value.volume = Math.max(0, Math.min(1, val));
    }
  },
  { immediate: true },
);

let mountTimer: ReturnType<typeof setTimeout>;
let gestureHandlerAttached = false;

const tryAutoplay = async () => {
  if (!store.appConfig.autoPlayMusic) return;
  const player = audioRef.value;
  if (!player) return;
  try {
    player.load();
    await player.play();
    isPlaying.value = true;
  } catch {
    attachGestureAutoplay();
  }
};

const attachGestureAutoplay = () => {
  if (gestureHandlerAttached) return;
  gestureHandlerAttached = true;
  const handler = async () => {
    await tryAutoplay();
    detach();
  };
  const detach = () => {
    window.removeEventListener("pointerdown", handler);
    window.removeEventListener("touchstart", handler);
    window.removeEventListener("keydown", handler);
    document.removeEventListener("click", handler);
  };
  window.addEventListener("pointerdown", handler, { once: true });
  window.addEventListener("touchstart", handler, { once: true });
  window.addEventListener("keydown", handler, { once: true });
  document.addEventListener("click", handler, { once: true });
};

onMounted(() => {
  console.log("[MiniPlayer] Mounted");
  // 延迟加载，避免因父组件重渲染导致的快速卸载重挂引发的请求 Abort
  mountTimer = setTimeout(() => {
    fetchMusicList();
  }, 500);
  if (store.appConfig.autoPlayMusic) attachGestureAutoplay();
});

onUnmounted(() => {
  console.log("[MiniPlayer] Unmounted");
  if (mountTimer) clearTimeout(mountTimer);
});

watch(
  () => store.appConfig.autoPlayMusic,
  async (val) => {
    if (val) await tryAutoplay();
  },
  { immediate: false },
);
</script>

<template>
  <div class="relative flex select-none items-center">
    <audio
      ref="audioRef"
      preload="none"
      :src="getMusicUrl(currentSongName)"
      @ended="onEnded"
      @error="handleError"
      @timeupdate="onTimeUpdate"
      @loadedmetadata="onLoadedMetadata"
    ></audio>

    <div
      class="flex items-center gap-2 px-1 py-1 text-media 2xl:gap-2.5"
      role="group"
      aria-label="音乐迷你播放器"
    >
      <button
        type="button"
        class="relative shrink-0 rounded-lg"
        aria-label="展开播放面板"
        title="展开面板"
        @click="panelOpen = true"
      >
        <MusicDisc
          class="h-10 w-10 2xl:h-[3.25rem] 2xl:w-[3.25rem]"
          :initial="discInitial"
          :art-class="discArtClass"
          :is-playing="isPlaying && hasTrack"
          :cover-url="currentCoverUrl || undefined"
          :progress="hasTrack ? progress : null"
        />
      </button>

      <div class="hidden w-[6.5rem] min-w-0 flex-col 2xl:flex">
        <span class="truncate text-[0.8125rem] font-bold leading-tight [text-shadow:0_1px_8px_var(--color-overlay-45)]" :title="displayTitle">{{
          displayTitle
        }}</span>
        <span
          v-if="fileExt"
          class="truncate text-xs leading-tight text-media-70 [text-shadow:0_1px_8px_var(--color-overlay-45)]"
          >{{ fileExt }}</span
        >
      </div>

      <div class="flex items-center gap-0.5">
        <button
          type="button"
          class="hidden h-8 w-8 place-items-center rounded-lg text-current/70 transition hover:bg-surface/20 disabled:opacity-30 2xl:grid"
          title="上一首"
          aria-label="上一首"
          :disabled="!hasTrack || historyIndex <= 0"
          @click="playPrev"
        >
          <svg class="h-4 w-4" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            <path
              d="M9.195 18.44c1.25.713 2.805-.19 2.805-1.629v-2.81l7.82 4.466c1.25.713 2.805-.19 2.805-1.629V7.162c0-1.44-1.555-2.342-2.805-1.628l-7.82 4.466v-2.81c0-1.44-1.555-2.343-2.805-1.629l-7.108 4.062c-1.26.72-1.26 2.536 0 3.256l7.108 4.061z"
            />
          </svg>
        </button>
        <button
          type="button"
          class="grid h-10 w-10 shrink-0 place-items-center rounded-lg border border-media-30 bg-transparent text-media transition hover:bg-surface/20 active:scale-95 disabled:opacity-40"
          aria-label="播放或暂停"
          title="播放 / 暂停"
          :disabled="!hasTrack"
          @click="toggleMusic"
        >
          <svg
            v-if="isPlaying"
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 24 24"
            fill="currentColor"
            class="h-6 w-6"
            aria-hidden="true"
          >
            <path
              fill-rule="evenodd"
              d="M6.75 5.25a.75.75 0 01.75-.75H9a.75.75 0 01.75.75v13.5a.75.75 0 01-.75.75H7.5a.75.75 0 01-.75-.75V5.25zm7.5 0A.75.75 0 0115 4.5h1.5a.75.75 0 01.75.75v13.5a.75.75 0 01-.75.75H15a.75.75 0 01-.75-.75V5.25z"
              clip-rule="evenodd"
            />
          </svg>
          <svg
            v-else
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 24 24"
            fill="currentColor"
            class="h-6 w-6 pl-0.5"
            aria-hidden="true"
          >
            <path
              fill-rule="evenodd"
              d="M4.5 5.653c0-1.426 1.529-2.33 2.779-1.643l11.54 6.348c1.295.712 1.295 2.573 0 3.285L7.28 19.991c-1.25.687-2.779-.217-2.779-1.643V5.653z"
              clip-rule="evenodd"
            />
          </svg>
        </button>
        <button
          type="button"
          class="hidden h-8 w-8 place-items-center rounded-lg text-current/70 transition hover:bg-surface/20 disabled:opacity-30 2xl:grid"
          title="下一首"
          aria-label="下一首"
          :disabled="!hasTrack"
          @click="playNext"
        >
          <svg class="h-4 w-4" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            <path
              d="M5.055 7.06C3.805 6.347 2.25 7.25 2.25 8.69v8.122c0 1.44 1.555 2.342 2.805 1.628L12.875 14v2.81c0 1.44 1.555 2.343 2.805 1.629l7.108-4.061c1.26-.72 1.26-2.536 0-3.256l-7.108-4.062c-1.25-.713-2.805.19-2.805 1.629V11.5L5.055 7.06z"
            />
          </svg>
        </button>
      </div>
    </div>

    <MiniPlayerPanel
      :open="panelOpen"
      :tracks="musicList"
      :current-name="currentSongName"
      :is-playing="isPlaying"
      :current-time="currentTime"
      :duration="duration"
      :volume="musicVolume"
      :up-next="upNext"
      :playback-mode="playbackMode"
      :art-class="discArtClass"
      :disc-initial="discInitial"
      :music-meta="musicMeta"
      :lyrics-raw="lyricsRaw"
      @close="panelOpen = false"
      @toggle="toggleMusic"
      @prev="playPrev"
      @next="playNext"
      @seek="seekTo"
      @set-volume="setVolumeValue"
      @play-index="playByIndex"
      @add-up-next="addToUpNext"
      @up-play="playUpNext"
      @up-move="moveUpNext"
      @up-clear="clearUpNext"
      @play-all="playAll"
      @shuffle-all="shuffleAll"
      @cycle-mode="cycleMode"
    />
  </div>
</template>
