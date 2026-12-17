<script setup lang="ts">
import { enterFade, leaveFade, trackSet, trackTo } from "@/utils/motion";
import {
  ref,
  onMounted,
  onUnmounted,
  computed,
  watch,
  nextTick,
  toRef,
  defineAsyncComponent,
  type Component,
  type AsyncComponentLoader,
} from "vue";
import { VueDraggable } from "vue-draggable-plus";
import { GridLayout, GridItem } from "grid-layout-plus";
import { useStorage, useWindowSize, useIntervalFn } from "@vueuse/core";
import { useMainStore } from "../stores/main";
import { useWallpaperRotation } from "../composables/useWallpaperRotation";
import { useDevice } from "../composables/useDevice";
import { useIconPreloader } from "../composables/useIconPreloader";
import { generateLayout, type GridLayoutItem } from "../utils/gridLayout";
import type { NavItem, WidgetConfig, NavGroup } from "@/types";
import OverlayMotion from "@/components/base/OverlayMotion.vue";
import { isInternalNetwork, getNetworkConfig, computeEffectiveNetworkMode } from "@/utils/network";
import { TOKEN_COLORS, formatRgbaChannels } from "@/utils/designTokens";
import DOMPurify from "dompurify";
const CHUNK_RELOAD_KEY = "flatnas:chunk-reload-at";
const loadAsync = <T extends Component>(loader: AsyncComponentLoader<T>) =>
  defineAsyncComponent({
    loader,
    onError(error, retry, fail, attempts) {
      const msg = error instanceof Error ? error.message : String(error ?? "");
      const chunkFailed =
        /Failed to fetch dynamically imported module/i.test(msg) ||
        /Importing a module script failed/i.test(msg) ||
        /ChunkLoadError/i.test(msg) ||
        /Loading chunk [\w-]+ failed/i.test(msg);
      if (chunkFailed && typeof window !== "undefined") {
        const last = Number(sessionStorage.getItem(CHUNK_RELOAD_KEY) || "0");
        const now = Date.now();
        if (!Number.isFinite(last) || now - last > 30000) {
          sessionStorage.setItem(CHUNK_RELOAD_KEY, String(now));
          const url = new URL(window.location.href);
          url.searchParams.set("_r", String(now));
          window.location.replace(url.toString());
          return;
        }
      }
      if (attempts <= 1) {
        retry();
      } else {
        fail();
      }
    },
  });
const EditModal = loadAsync(() => import("./EditModal.vue"));
const SettingsModal = loadAsync(() => import("./SettingsModal.vue"));
const GroupSettingsModal = loadAsync(() => import("./GroupSettingsModal.vue"));
/** 同步导入，避免生产/Docker 下动态 chunk 请求失败导致登录框无法弹出；LoginModal 内已做 store/authMode 防御 */
import LoginModal from "./LoginModal.vue";
const BookmarkWidget = loadAsync(() => import("./BookmarkWidget.vue"));
const MemoWidget = loadAsync(() => import("./MemoWidget.vue"));
const TodoWidget = loadAsync(() => import("./TodoWidget.vue"));
const CalculatorWidget = loadAsync(() => import("./CalculatorWidget.vue"));
const MusicWidget = loadAsync(() => import("./MusicWidget.vue"));
const MiniPlayer = loadAsync(() => import("./MiniPlayer.vue"));
const HotWidget = loadAsync(() => import("./HotWidget.vue"));
const ClockWeatherWidget = loadAsync(() => import("./ClockWeatherWidget.vue"));
const RssWidget = loadAsync(() => import("./RssWidget.vue"));
const IconShape = loadAsync(() => import("./IconShape.vue"));
const IframeWidget = loadAsync(() => import("./IframeWidget.vue"));
const SimpleWeatherWidget = loadAsync(() => import("./SimpleWeatherWidget.vue"));
const CalendarWidget = loadAsync(() => import("./CalendarWidget.vue"));
const ClockWidget = loadAsync(() => import("./ClockWidget.vue"));
const AppSidebar = loadAsync(() => import("./AppSidebar.vue"));
const CountdownWidget = loadAsync(() => import("./CountdownWidget.vue"));
const CountUpWidget = loadAsync(() => import("./CountUpWidget.vue"));
const DockerWidget = loadAsync(() => import("./DockerWidget.vue"));
const SystemStatusWidget = loadAsync(() => import("./SystemStatusWidget.vue"));
const CustomCssWidget = loadAsync(() => import("./CustomCssWidget.vue"));
const AmapWeatherWidget = loadAsync(() => import("./AmapWeatherWidget.vue"));
const FileTransferWidget = loadAsync(() => import("./FileTransferWidget.vue"));
const GalleryWidget = loadAsync(() => import("./GalleryWidget.vue"));
const BooksWidget = loadAsync(() => import("./BooksWidget.vue"));
const SizeSelector = loadAsync(() => import("./SizeSelector.vue"));

const store = useMainStore();
const { apiUpdateError, resetError } = useWallpaperRotation();
const { deviceKey, isMobile, isPhoneLandscape } = useDevice(toRef(store.appConfig, "deviceMode"));
const isPhoneLandscapeMode = computed(() => isPhoneLandscape?.value ?? false);
const { width, height } = useWindowSize();
const isHeaderRowLayout = computed(() => width.value >= 1280);
const gridWidgetTypes = new Set([
  "clock",
  "weather",
  "calendar",
  "memo",
  "todo",
  "music",
  "calculator",
  "ip",
  "div-card",
  "countdown",
  "countup",
  "iframe",
  "bookmarks",
  "hot",
  "clockweather",
  "amap-weather",
  "rss",
  "docker",
  "system-status",
  "custom-css",
  "file-transfer",
  "gallery",
  "books",
]);

const currentHour = ref(new Date().getHours());
let daylightTimer: ReturnType<typeof setInterval> | null = null;
const updateHour = () => {
  currentHour.value = new Date().getHours();
};
const isNightTime = computed(() => currentHour.value >= 18 || currentHour.value < 6);
const effectiveBackgroundMask = computed(() => {
  const base = store.appConfig.backgroundMask ?? 0;
  const daylightMask = store.appConfig.daylightMask ?? 0.5;
  if (store.appConfig.daylightModeEnabled && isNightTime.value) return daylightMask;
  return base;
});
const effectiveMobileBackgroundMask = computed(() => {
  const base = store.appConfig.mobileBackgroundMask ?? 0;
  const daylightMask = store.appConfig.daylightMask ?? 0.5;
  if (store.appConfig.daylightModeEnabled && isNightTime.value) return daylightMask;
  return base;
});

const weatherText = ref("");
const weatherLoading = ref(false);
const weatherEffectEnabled = computed(() => !!store.appConfig.weatherEffectEnabled);
const isRainWeather = computed(() => /雨|雷/.test(weatherText.value || ""));
const isFogWeather = computed(() => /雾|霾/.test(weatherText.value || ""));
const showFogEffect = computed(() => weatherEffectEnabled.value && isFogWeather.value);
const showRainEffect = computed(() => weatherEffectEnabled.value && isRainWeather.value);

const getWeatherCity = () => {
  try {
    const cached = localStorage.getItem("flatnas_auto_city");
    if (cached) {
      const data = JSON.parse(cached);
      if (data?.city) return data.city;
    }
  } catch {
    return "Shanghai";
  }
  return "Shanghai";
};

const buildWeatherUrl = (city: string) => {
  if (store.appConfig.weatherApiUrl) {
    let url = store.appConfig.weatherApiUrl;
    if (url.includes("{city}")) {
      url = url.replace("{city}", encodeURIComponent(city));
    }
    return url;
  }
  const source = store.appConfig.weatherSource || "uapi";
  const key = store.appConfig.amapKey || "";
  const projectId = store.appConfig.qweatherProjectId || "";
  const keyId = store.appConfig.qweatherKeyId || "";
  const privateKey = store.appConfig.qweatherPrivateKey || "";
  let url = `/api/weather?city=${encodeURIComponent(city)}&source=${source}&key=${encodeURIComponent(key)}`;
  if (source === "qweather") {
    url += `&projectId=${encodeURIComponent(projectId)}&keyId=${encodeURIComponent(keyId)}&privateKey=${encodeURIComponent(privateKey)}`;
  }
  return url;
};

const fetchWeatherForEffect = async () => {
  if (!weatherEffectEnabled.value || weatherLoading.value) return;
  weatherLoading.value = true;
  const city = getWeatherCity();
  try {
    const res = await fetch(buildWeatherUrl(city));
    if (!res.ok) throw new Error("weather");
    const data = await res.json();
    if (data?.data?.text) {
      weatherText.value = data.data.text;
    } else if (data?.text) {
      weatherText.value = data.text;
    } else if (data?.weather) {
      weatherText.value = data.weather;
    } else {
      weatherText.value = "";
    }
  } catch {
    weatherText.value = "";
  } finally {
    weatherLoading.value = false;
  }
};

type RainRenderer = { stop: () => void; resize: () => void };
const rainCanvasRef = ref<HTMLCanvasElement | null>(null);
const rainRenderer = ref<RainRenderer | null>(null);

const createRainRenderer = (canvas: HTMLCanvasElement): RainRenderer | null => {
  const gl = canvas.getContext("webgl", { alpha: true, premultipliedAlpha: false });
  if (!gl) return null;

  const vertexSource = `
    attribute vec3 a_position;
    uniform float u_time;
    uniform float u_speed;
    varying float v_alpha;
    void main() {
      float z = a_position.z;
      float speed = mix(0.4, 1.2, z) * u_speed;
      float y = fract(a_position.y - u_time * speed);
      float x = a_position.x * 2.0 - 1.0;
      float py = y * 2.0 - 1.0;
      float depth = mix(0.6, 1.0, z);
      gl_Position = vec4(x * depth, py * depth, 0.0, 1.0);
      gl_PointSize = mix(1.0, 4.0, z);
      v_alpha = mix(0.2, 0.8, z);
    }
  `;

  const fragmentSource = `
    precision mediump float;
    varying float v_alpha;
    void main() {
      vec2 uv = gl_PointCoord;
      float body = smoothstep(0.0, 0.25, uv.y) * (1.0 - smoothstep(0.75, 1.0, uv.y));
      float width = smoothstep(0.5, 0.0, abs(uv.x - 0.5));
      float alpha = body * width * v_alpha;
      gl_FragColor = vec4(0.7, 0.85, 1.0, alpha);
    }
  `;

  const compileShader = (type: number, source: string) => {
    const shader = gl.createShader(type);
    if (!shader) return null;
    gl.shaderSource(shader, source);
    gl.compileShader(shader);
    if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
      gl.deleteShader(shader);
      return null;
    }
    return shader;
  };

  const vertexShader = compileShader(gl.VERTEX_SHADER, vertexSource);
  const fragmentShader = compileShader(gl.FRAGMENT_SHADER, fragmentSource);
  if (!vertexShader || !fragmentShader) return null;

  const program = gl.createProgram();
  if (!program) return null;
  gl.attachShader(program, vertexShader);
  gl.attachShader(program, fragmentShader);
  gl.linkProgram(program);
  if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return null;

  const positionLoc = gl.getAttribLocation(program, "a_position");
  const timeLoc = gl.getUniformLocation(program, "u_time");
  const speedLoc = gl.getUniformLocation(program, "u_speed");

  const count = 1200;
  const positions = new Float32Array(count * 3);
  for (let i = 0; i < count; i++) {
    positions[i * 3] = Math.random();
    positions[i * 3 + 1] = Math.random();
    positions[i * 3 + 2] = Math.random();
  }

  const buffer = gl.createBuffer();
  if (!buffer) return null;
  gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
  gl.bufferData(gl.ARRAY_BUFFER, positions, gl.STATIC_DRAW);

  gl.enable(gl.BLEND);
  gl.blendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA);
  gl.clearColor(0, 0, 0, 0);

  let running = true;
  let frame = 0;
  const start = performance.now();

  const resize = () => {
    const dpr = window.devicePixelRatio || 1;
    const w = Math.max(1, Math.floor(canvas.clientWidth * dpr));
    const h = Math.max(1, Math.floor(canvas.clientHeight * dpr));
    if (canvas.width !== w || canvas.height !== h) {
      canvas.width = w;
      canvas.height = h;
    }
    gl.viewport(0, 0, canvas.width, canvas.height);
  };

  const render = (now: number) => {
    if (!running) return;
    const t = (now - start) / 1000;
    gl.clear(gl.COLOR_BUFFER_BIT);
    gl.useProgram(program);
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
    gl.enableVertexAttribArray(positionLoc);
    gl.vertexAttribPointer(positionLoc, 3, gl.FLOAT, false, 0, 0);
    if (timeLoc) gl.uniform1f(timeLoc, t);
    if (speedLoc) gl.uniform1f(speedLoc, 0.6);
    gl.drawArrays(gl.POINTS, 0, count);
    frame = requestAnimationFrame(render);
  };

  resize();
  frame = requestAnimationFrame(render);

  const stop = () => {
    running = false;
    cancelAnimationFrame(frame);
  };

  return { stop, resize };
};

const initRain = async () => {
  if (!showRainEffect.value || rainRenderer.value) return;
  await nextTick();
  const canvas = rainCanvasRef.value;
  if (!canvas) return;
  const renderer = createRainRenderer(canvas);
  if (!renderer) return;
  rainRenderer.value = renderer;
  renderer.resize();
};

const stopRain = () => {
  rainRenderer.value?.stop();
  rainRenderer.value = null;
};

let weatherTimer: ReturnType<typeof setInterval> | null = null;

watch(
  () => weatherEffectEnabled.value,
  (enabled) => {
    if (enabled) {
      fetchWeatherForEffect();
      if (weatherTimer) clearInterval(weatherTimer);
      weatherTimer = setInterval(fetchWeatherForEffect, 2 * 60 * 60 * 1000);
    } else {
      if (weatherTimer) clearInterval(weatherTimer);
      weatherTimer = null;
      weatherText.value = "";
      stopRain();
    }
  },
  { immediate: true },
);

watch(
  () => [
    store.appConfig.weatherSource,
    store.appConfig.weatherApiUrl,
    store.appConfig.amapKey,
    store.appConfig.qweatherProjectId,
    store.appConfig.qweatherKeyId,
    store.appConfig.qweatherPrivateKey,
  ],
  () => {
    if (weatherEffectEnabled.value) fetchWeatherForEffect();
  },
);

watch([showRainEffect, () => rainCanvasRef.value], ([show]) => {
  if (show) {
    initRain();
  } else {
    stopRain();
  }
});

watch([width, height], () => {
  rainRenderer.value?.resize();
});

const empireBackgroundUrl = `data:image/svg+xml,%3Csvg width='60' height='60' viewBox='0 0 60 60' xmlns='http://www.w3.org/2000/svg'%3E%3Cg fill='none' fill-rule='evenodd'%3E%3Cg fill='%23d4af37' fill-opacity='0.1'%3E%3Cpath d='M36 34v-4h-2v4h-4v2h4v4h2v-4h4v-2h-4zm0-30V0h-2v4h-4v2h4v4h2V6h4V4h-4zM6 34v-4H4v4H0v2h4v4h2v-4h4v-2H6zM6 4V0H4v4H0v2h4v4h2V6h4V4H6z'/%3E%3C/g%3E%3C/g%3E%3C/svg%3E`;

const showEditModal = ref(false);
const showSettingsModal = ref(false);
const showGroupSettingsModal = ref(false);

const showLoginModal = ref(false);
const isEditMode = ref(false);
/** 切换编辑模式；进入编辑时设 layoutEditInProgress，退出时 await 保存后再清空，避免外网竞态导致布局被覆盖 */
const toggleEditMode = async () => {
  if (isEditMode.value) {
    isEditMode.value = false;
    try {
      await store.saveData(true);
    } finally {
      store.layoutEditInProgress = false;
    }
  } else {
    store.layoutEditInProgress = true;
    isEditMode.value = true;
  }
};
const activeResizeWidgetId = ref<string | null>(null);
const currentEditItem = ref<NavItem | null>(null);
const currentGroupId = ref<string>("");
const activePaginationGroupId = computed<string>({
  get: () => store.webPaginationActiveGroupId || "",
  set: (val) => {
    store.webPaginationActiveGroupId = val;
  },
});
const isWebPaginationMode = computed(() => store.appConfig.webGroupPagination);
const mainContainerRef = ref<HTMLElement | null>(null);

const isGridAlive = ref(true);

watch(
  [() => store.groups, isWebPaginationMode],
  ([groups, mode]) => {
    if (mode && groups.length > 0) {
      if (
        !activePaginationGroupId.value ||
        !groups.find((g) => g.id === activePaginationGroupId.value)
      ) {
        const first = groups[0];
        if (first) {
          activePaginationGroupId.value = first.id;
        }
      }
    }
  },
  { immediate: true, deep: true },
);

watch(showGroupSettingsModal, (val) => {
  const wasEditing = isEditMode.value;
  isEditMode.value = val;
  if (val) {
    store.layoutEditInProgress = true;
  } else if (wasEditing) {
    store.markDirty();
    store.layoutEditInProgress = false;
  }
});
const isLanMode = ref(false);
const latency = ref(0);
const isChecking = ref(false);
const networkScope = typeof window !== "undefined" ? window.location.hostname : "default";
const networkConfig = computed(() => getNetworkConfig(store.appConfig, store.forceNetworkMode));
const forceMode = computed({
  get: () => store.forceNetworkMode,
  set: (val) => {
    store.forceNetworkMode = val;
  },
});
const latencyThresholdMs = computed(() => networkConfig.value.latencyThresholdMs);
const lastKnownClientIp = ref("");
const lastKnownClientIpSource = ref("");

const effectiveIsLan = computed(() => {
  if (!store.isLanModeInited) return false;
  const cfg = networkConfig.value;
  const result = computeEffectiveNetworkMode(
    window.location.hostname,
    lastKnownClientIp.value,
    lastKnownClientIpSource.value,
    latency.value,
    {
      internalDomains: cfg.internalDomains,
      networkRules: cfg.networkRules,
      forceNetworkMode: cfg.forceNetworkMode,
      latencyThresholdMs: cfg.latencyThresholdMs,
    },
  );
  return result.isLan;
});

watch(
  [isLanMode, latency, effectiveIsLan],
  ([lan, nextLatency, effective]) => {
    store.isLanMode = lan;
    store.networkLatency = nextLatency;
    store.effectiveIsLan = effective;
  },
  { immediate: true },
);

const sidebarCollapsed = ref(true);
const isSidebarEnabled = computed(() => {
  const w = store.widgets.find((w) => w.type === "sidebar" && w.enable);
  return checkVisible(w) && !(isMobile.value && w?.hideOnMobile);
});

const toggleForceMode = () => {
  if (forceMode.value === "auto") forceMode.value = "lan";
  else if (forceMode.value === "lan") forceMode.value = "wan";
  else if (forceMode.value === "wan") forceMode.value = "latency";
  else forceMode.value = "auto";
};

const searchEngineStored = useStorage("flat-nas-engine", "google");
const engines = computed(
  () =>
    store.appConfig.searchEngines || [
      {
        id: "google",
        key: "google",
        label: "Google",
        urlTemplate: "https://www.google.com/search?q={q}",
      },
      { id: "bing", key: "bing", label: "Bing", urlTemplate: "https://cn.bing.com/search?q={q}" },
      { id: "baidu", key: "baidu", label: "百度", urlTemplate: "https://www.baidu.com/s?wd={q}" },
    ],
);
const sessionEngine = ref<string | null>(null);
const effectiveEngine = computed({
  get: () =>
    sessionEngine.value ||
    (store.appConfig.rememberLastEngine
      ? searchEngineStored.value
      : store.appConfig.defaultSearchEngine || engines.value[0]?.key || "google"),
  set: (val: string) => {
    sessionEngine.value = val;
    if (store.appConfig.rememberLastEngine) {
      searchEngineStored.value = val;
    }
  },
});
const searchText = ref("");
const searchInputRef = ref<HTMLInputElement | null>(null);

const hexToRgb = (hex: string) => {
  let h = hex.trim();
  if (h.startsWith("#")) h = h.slice(1);
  if (h.length === 3)
    h = h
      .split("")
      .map((c) => c + c)
      .join("");
  if (h.length !== 6) return null;
  const n = Number.parseInt(h, 16);
  if (Number.isNaN(n)) return null;
  return { r: (n >> 16) & 255, g: (n >> 8) & 255, b: n & 255 };
};

const rgbaFromHex = (hex: string, alpha: number) => {
  const rgb = hexToRgb(hex);
  if (!rgb) return null;
  const a = Math.max(0, Math.min(1, alpha));
  return formatRgbaChannels(rgb.r, rgb.g, rgb.b, a);
};

const searchWidget = computed(() => {
  const enabled = store.widgets.find((w) => w.type === "search" && w.enable !== false);
  if (enabled) return enabled as WidgetConfig;
  const any = store.widgets.find((w) => w.type === "search");
  return any as WidgetConfig | undefined;
});
const searchTextColor = computed(() => searchWidget.value?.textColor || TOKEN_COLORS.ink);
const searchBgAlpha = computed(() => {
  const raw = searchWidget.value?.opacity;
  if (typeof raw !== "number") return 0.9;
  return Math.max(0.1, Math.min(1, raw));
});
const searchPlaceholderColor = computed(
  () => rgbaFromHex(searchTextColor.value, 0.55) || TOKEN_COLORS.inkFaint,
);

watch(
  () => store.appConfig.defaultSearchEngine,
  (newVal) => {
    if (newVal) {
      // 当默认搜索引擎改变时，重置会话选择
      sessionEngine.value = null;
      // 如果开启了"记住上次选择"，则同步更新存储的值
      if (store.appConfig.rememberLastEngine) {
        searchEngineStored.value = newVal;
      }
    }
  },
);

// --- 核心修复逻辑开始 ---
// 用于清洗 SVG 代码中的无效颜色类名，强制转为白色
const processIcon = (iconStr: string) => {
  if (!iconStr) return "";
  if (!iconStr.trim().startsWith("<svg")) return iconStr;
  let fixed = iconStr;
  const badColorRegex = /fill-[a-z]+-(50|100|200)/g;
  if (badColorRegex.test(fixed)) {
    fixed = fixed.replace(
      /class="([^"]*)\bfill-[a-z]+-(50|100|200)\b([^"]*)"/g,
      'class="$1 $3" style="fill: var(--color-media);"',
    );
  }
  return fixed;
};
// --- 核心修复逻辑结束 ---

// --- Wallpaper Preload Logic ---
const isPcBgLoaded = ref(false);
const isMobileBgLoaded = ref(false);
const hasVisibleWallpaper = computed(() => {
  if (isMobile.value) {
    return (store.appConfig.enableMobileWallpaper ?? true)
      ? Boolean(store.appConfig.mobileBackground)
      : Boolean(store.appConfig.background);
  }
  return Boolean(store.appConfig.background);
});
const footerOnSurfaceCard = computed(() => isMobile.value && hasVisibleWallpaper.value);

const pcBgUrl = computed(() =>
  store.appConfig.background ? store.getAssetUrl(store.appConfig.background) : "",
);
const mobileBgUrl = computed(() =>
  store.appConfig.mobileBackground ? store.getAssetUrl(store.appConfig.mobileBackground) : "",
);

watch(
  pcBgUrl,
  (url) => {
    if (!url) {
      isPcBgLoaded.value = false;
      return;
    }
    const img = new Image();
    img.src = url;
    if (img.complete) {
      isPcBgLoaded.value = true;
    } else {
      isPcBgLoaded.value = false;
      img.onload = () => {
        isPcBgLoaded.value = true;
      };
      img.onerror = () => {
        isPcBgLoaded.value = true;
      };
    }
  },
  { immediate: true },
);

watch(
  mobileBgUrl,
  (url) => {
    if (!url) {
      isMobileBgLoaded.value = false;
      return;
    }
    const img = new Image();
    img.src = url;
    if (img.complete) {
      isMobileBgLoaded.value = true;
    } else {
      isMobileBgLoaded.value = false;
      img.onload = () => {
        isMobileBgLoaded.value = true;
      };
      img.onerror = () => {
        isMobileBgLoaded.value = true;
      };
    }
  },
  { immediate: true },
);
// ------------------------------

/*
const draggableWidgets = computed({
  get: () =>
    store.widgets.filter(
      (w) =>
        checkVisible(w) &&
        w.type !== "player" &&
        w.type !== "search" &&
        w.type !== "quote" &&
        w.type !== "sidebar",
    ),
  set: (newOrder: WidgetConfig[]) => {
    const hiddenWidgets = store.widgets.filter(
      (w) =>
        !checkVisible(w) ||
        w.type === "player" ||
        w.type === "search" ||
        w.type === "quote" ||
        w.type === "sidebar",
    );
    store.widgets = [...newOrder, ...hiddenWidgets];
    store.markDirty();
  },
});
*/

const layoutData = ref<GridLayoutItem[]>([]);
let skipNextLayoutSave = false;
let isInternalUpdate = false;
const isHandheld = computed(() => deviceKey.value === "mobile" || deviceKey.value === "tablet");
const checkVisible = (obj?: WidgetConfig | NavItem) => {
  if (!obj) return false;
  if ("enable" in obj && !obj.enable) return false;
  if ("hideOnMobile" in obj && obj.hideOnMobile && isMobile.value) return false;
  if (store.isLogged) return true;
  return !!obj.isPublic;
};
const isGridWidget = (widget: WidgetConfig) => gridWidgetTypes.has(widget.type);
const isTabletPortrait = computed(() => deviceKey.value === "tablet" && height.value > width.value);
const desktopWidgetAreaCols = computed(() => {
  const raw = store.appConfig.widgetAreaCols ?? store.appConfig.widgetAreaSize;
  const n = typeof raw === "number" && Number.isFinite(raw) ? raw : 4;
  const clamped = Math.min(16, Math.max(0.5, n));
  if (store.isExpandedMode) return Math.min(16, Math.max(8, clamped));
  return clamped;
});
const isWideLayout = computed(
  () => deviceKey.value === "desktop" && desktopWidgetAreaCols.value > 4,
);
const mainContentMaxWidth = computed(() => {
  if (deviceKey.value !== "desktop") return undefined;
  const base = 1280;
  const maxAllowed = Math.round(width.value * 0.89);
  if (!Number.isFinite(maxAllowed) || maxAllowed <= 0) return `${base}px`;

  if (desktopWidgetAreaCols.value <= 4) {
    return `${Math.min(base, maxAllowed)}px`;
  }

  const baseColWidth = base / 4;
  const required = Math.round(baseColWidth * desktopWidgetAreaCols.value);
  const target = Math.min(required, maxAllowed);
  return `${Math.max(0, target)}px`;
});
const widgetColNum = computed(() => {
  if (deviceKey.value === "mobile") return isPhoneLandscapeMode.value ? 2 : 1;
  if (deviceKey.value === "tablet") return isTabletPortrait.value ? 2 : 4;
  return desktopWidgetAreaCols.value;
});
const lastDeviceKey = ref(deviceKey.value);
const lastWidgetColNum = ref(widgetColNum.value);
const rowHeight = computed(() =>
  deviceKey.value === "mobile" ? 120 : deviceKey.value === "tablet" ? 130 : 140,
);
const gridScale = 2;
const gridMargin = computed<[number, number]>(() => (isMobile.value ? [12, 12] : [24, 24]));
const scaledRowHeight = computed(() =>
  Math.max(1, (rowHeight.value - gridMargin.value[1]) / gridScale),
);
const scaleGridValue = (value: number) => Math.round(value * gridScale);
const unscaleGridValue = (value: number) => Math.round(value) / gridScale;
const scaledLayoutData = computed<GridLayoutItem[]>({
  get: () =>
    layoutData.value.map((item) => ({
      ...item,
      x: scaleGridValue(item.x),
      y: scaleGridValue(item.y),
      w: scaleGridValue(item.w),
      h: scaleGridValue(item.h),
    })),
  set: (next) => {
    const current = new Map(layoutData.value.map((item) => [item.i, item]));
    layoutData.value = next.map((item) => {
      const base = current.get(item.i);
      const x = unscaleGridValue(item.x);
      const y = unscaleGridValue(item.y);
      const w = unscaleGridValue(item.w);
      const h = unscaleGridValue(item.h);
      if (base) {
        return { ...base, x, y, w, h, colSpan: w, rowSpan: h };
      }
      return { ...item, x, y, w, h };
    });
  },
});

const compactVertical = (layout: GridLayoutItem[]) => {
  const step = 1 / gridScale;
  const collides = (a: GridLayoutItem, b: GridLayoutItem) =>
    a.i !== b.i && a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;

  const canPlace = (item: GridLayoutItem, placed: GridLayoutItem[]) =>
    !placed.some((p) => collides(item, p));

  const sorted = [...layout].sort((a, b) => (a.y || 0) - (b.y || 0) || (a.x || 0) - (b.x || 0));
  const placed: GridLayoutItem[] = [];
  const compacted: GridLayoutItem[] = [];

  for (const item of sorted) {
    const originalY = Math.max(0, item.y || 0);
    let next = { ...item, y: originalY };

    // 1. Try to move UP to fill gaps (vertical compaction)
    let found = false;
    // 使用 step 步进检查，确保能填充 0.5 高度的空隙
    for (let y = 0; y < originalY; y += step) {
      const candidate = { ...next, y };
      if (canPlace(candidate, placed)) {
        next = candidate;
        found = true;
        break;
      }
    }

    // 2. If not moved up, check if originalY is valid. If not, push DOWN.
    if (!found) {
      let y = originalY;
      while (true) {
        const candidate = { ...next, y };
        if (canPlace(candidate, placed)) {
          next = candidate;
          break;
        }
        y += step;
        if (y > 10000) break; // Safety break
      }
    }

    placed.push(next);
    compacted.push(next);
  }

  const byId = new Map(compacted.map((it) => [it.i, it] as const));
  return layout.map((it) => byId.get(it.i) || it);
};

watch(
  () => [store.mergedWidgets, widgetColNum.value, deviceKey.value],
  () => {
    const nextDeviceKey = deviceKey.value;
    const nextColNum = widgetColNum.value;
    const shouldRemount =
      nextDeviceKey !== lastDeviceKey.value || nextColNum !== lastWidgetColNum.value;
    lastDeviceKey.value = nextDeviceKey;
    lastWidgetColNum.value = nextColNum;

    if (isInternalUpdate) return;

    // 防止编辑时因服务端推送导致的布局回弹 (Rebound)
    // 处于编辑模式(活跃)时，忽略外部更新，以本地拖拽状态为准
    if (isEditMode.value) return;

    const visibleWidgets = store.mergedWidgets
      .filter(
        (w) =>
          checkVisible(w) &&
          isGridWidget(w) &&
          !(deviceKey.value === "mobile" && w.hideOnMobile),
      )
      .sort((a, b) => {
        // Sort by visual position (Row-major) to ensure correct reflow order
        const ay = a.y ?? 0;
        const by = b.y ?? 0;
        if (ay !== by) return ay - by;
        return (a.x ?? 0) - (b.x ?? 0);
      });

    const colNum = widgetColNum.value;

    const widgetsToLayout = visibleWidgets.map((w) => {
      const newW: WidgetConfig = { ...w };
      const layouts = newW.layouts;
      const key = deviceKey.value as "desktop" | "tablet" | "mobile";
      const spec = layouts ? layouts[key] : undefined;
      if (spec) {
        newW.x = spec.x;
        newW.y = spec.y;
        newW.w = spec.w;
        newW.h = spec.h;
        newW.colSpan = spec.w;
        newW.rowSpan = spec.h;
      } else if (deviceKey.value === "mobile") {
        // If no mobile layout exists, reset position to force auto-layout in reading order
        newW.x = undefined;
        newW.y = undefined;
      }

      // Safety: Ensure widget width does not exceed total columns
      // This is critical when switching from wider to narrower layouts (e.g. desktop -> tablet)
      if ((newW.w || 1) > colNum) newW.w = colNum;

      if (deviceKey.value === "mobile") {
        // IP widget carries two IP rows plus a ping row; 1-row height clips on phones.
        if (newW.type === "ip") {
          newW.h = Math.max(Number(newW.h ?? newW.rowSpan ?? 1), 2);
          newW.rowSpan = newW.h;
        }
      }

      if (deviceKey.value === "mobile" && colNum === 1) {
        if (
          [
            "clockweather",
            "calendar",
            "rss",
            "iframe",
            "todo",
            "memo",
            "bookmarks",
            "hot",
          ].includes(newW.type)
        ) {
          newW.w = colNum;
        }
      }
      return newW;
    });

    // 标记为程序化布局更新，避免触发保存循环
    skipNextLayoutSave = true;
    layoutData.value = compactVertical(generateLayout(widgetsToLayout, colNum));
    
    // 如果 deviceKey 发生变化，强制重新挂载 GridLayout 组件
    // 这可以解决从窄屏切换回宽屏时布局错乱的问题，同时避免 :key 导致的死循环
    if (shouldRemount && !isInternalUpdate && !isEditMode.value) {
      isGridAlive.value = false;
      nextTick(() => {
        isGridAlive.value = true;
      });
    }
  },
  { deep: true, immediate: true },
);

const handleLayoutUpdated = (newLayout: GridLayoutItem[]) => {
  // 如果是程序化更新导致的事件，跳过保存
  if (skipNextLayoutSave) {
    skipNextLayoutSave = false;
    return;
  }

  const key = deviceKey.value as "desktop" | "tablet" | "mobile";

  // 如果布局与当前 store.widgets 相同，跳过保存
  let changed = false;
  for (const l of newLayout) {
    const w = store.widgets.find((sw) => sw.id === l.i);
    const spec = w?.layouts?.[key];
    const curX = spec?.x ?? w?.x;
    const curY = spec?.y ?? w?.y;
    const curW = spec?.w ?? w?.w ?? w?.colSpan ?? 1;
    const curH = spec?.h ?? w?.h ?? w?.rowSpan ?? 1;
    
    // 增强检查：在 desktop 模式下，必须确保顶层属性也一致
    const isDesktop = key === "desktop";
    const specMismatch = !w || curX !== l.x || curY !== l.y || curW !== l.w || curH !== l.h;
    const topLevelMismatch = isDesktop && w && (w.x !== l.x || w.y !== l.y || w.w !== l.w || w.h !== l.h);

    if (specMismatch || topLevelMismatch) {
      changed = true;
      break;
    }
  }
  if (!changed) return;

  isInternalUpdate = true;

  newLayout.forEach((l) => {
    const w = store.widgets.find((sw) => sw.id === l.i);
    if (w) {
      const layouts = w.layouts || {};
      const spec: { x: number; y: number; w: number; h: number } = {
        x: l.x,
        y: l.y,
        w: l.w,
        h: l.h,
      };
      layouts[key] = spec;
      w.layouts = layouts;

      if (key === "desktop") {
        w.x = l.x;
        w.y = l.y;
        w.w = l.w;
        w.h = l.h;
        w.colSpan = l.w;
        w.rowSpan = l.h;
      }
    }
  });
  store.markDirty();
  nextTick(() => {
    isInternalUpdate = false;
  });
};

const displayGroups = computed(() => {
  // ✨ 性能优化：在编辑模式且无搜索时，直接返回 store.groups 引用
  // 这样 VueDraggable 就能直接操作 store 中的数组，确保拖拽状态实时同步
  if (isEditMode.value && !searchText.value) {
    return store.groups;
  }

  return store.groups
    .map((g) => ({
      ...g,
      items: g.items.filter((item) => {
        const isMatch =
          !searchText.value ||
          item.title.toLowerCase().includes(searchText.value.toLowerCase()) ||
          item.url.toLowerCase().includes(searchText.value.toLowerCase());
        const isVisible = checkVisible(item);
        return isMatch && isVisible;
      }),
    }))
    .filter((g) => {
      if (store.isLogged) return true;
      return g.items.length > 0 || !!g.preset;
    });
});

const paginationWheelLockUntil = ref(0);
const getScrollElement = () => {
  if (typeof document === "undefined") return null;
  return (document.scrollingElement ||
    document.documentElement ||
    document.body) as HTMLElement | null;
};
const movePaginationGroup = (step: number) => {
  const groups = displayGroups.value;
  if (groups.length === 0) return;
  const ids = groups.map((g) => g.id);
  let idx = ids.indexOf(activePaginationGroupId.value);
  if (idx < 0) idx = 0;
  const nextId = ids[(idx + step + ids.length) % ids.length];
  if (nextId) activePaginationGroupId.value = nextId;
};

/* ---- 真轮播：分组列表做成横向轨道，当前页与相邻页同时跟手 ---- */
const paginationGroupsRef = ref<{ $el?: HTMLElement } | HTMLElement | null>(null);
const paginationDeckRef = ref<HTMLElement | null>(null);
const deckHeight = ref("");

const paginationTrackEl = (): HTMLElement | null => {
  const raw = paginationGroupsRef.value as { $el?: HTMLElement } | HTMLElement | null;
  if (!raw) return null;
  return (raw as { $el?: HTMLElement }).$el ?? (raw as HTMLElement);
};

let trackWidth = 0;
let trackBaseX = 0;

const paginationIndex = () =>
  Math.max(0, displayGroups.value.findIndex((g) => g.id === activePaginationGroupId.value));

const measureTrack = () => {
  const deck = paginationDeckRef.value;
  trackWidth = deck ? deck.clientWidth : 0;
  const page = document.querySelector<HTMLElement>(
    `.group-container[data-group-index="${paginationIndex()}"]`,
  );
  deckHeight.value = page ? `${Math.round(page.getBoundingClientRect().height)}px` : "";
};

const trackXFor = (index: number) => -index * trackWidth;

const syncTrack = (instant: boolean) => {
  if (!isWebPaginationMode.value) return;
  const el = paginationTrackEl();
  if (!el) return;
  measureTrack();
  trackBaseX = trackXFor(paginationIndex());
  if (instant) trackSet(el, trackBaseX);
  else trackTo(el, trackBaseX);
};

const runTrackTo = (index: number) => {
  if (!isWebPaginationMode.value) return;
  nextTick(() => {
    const el = paginationTrackEl();
    if (!el) return;
    measureTrack();
    trackBaseX = trackXFor(index);
    trackTo(el, trackBaseX);
  });
};

const selectPaginationGroup = (id: string) => {
  const list = displayGroups.value;
  const from = list.findIndex((g) => g.id === activePaginationGroupId.value);
  const to = list.findIndex((g) => g.id === id);
  if (to < 0 || to === from) return;
  activePaginationGroupId.value = id;
};

// 分页模式切换时定位轨道；退出分页清掉位移与高度
watch(isWebPaginationMode, (mode) => {
  nextTick(() => {
    if (mode) {
      syncTrack(true);
    } else {
      deckHeight.value = "";
      const el = paginationTrackEl();
      if (el) el.style.transform = "";
    }
  });
});

/* ---- 分组翻页条：计数、吸顶、左右拖动切页 ---- */
const pagerElRef = ref<HTMLElement | null>(null);
const pagerStuck = ref(false);
const paginationPreviewId = ref("");
let pagerSuppressClickUntil = 0;

const paginationPosition = computed(() => {
  const idx = displayGroups.value.findIndex((g) => g.id === activePaginationGroupId.value);
  return idx < 0 ? 1 : idx + 1;
});

// 页面外壳有 overflow:hidden，sticky 不会相对视口吸附，
// 所以用「占位槽 + 吸顶时切 fixed」来固定标签条
const pagerSlotRef = ref<HTMLElement | null>(null);

const updatePagerStuck = () => {
  if (!isWebPaginationMode.value) {
    pagerStuck.value = false;
    return;
  }
  const slot = pagerSlotRef.value;
  const el = pagerElRef.value;
  if (!slot || !el) {
    pagerStuck.value = false;
    return;
  }
  const rect = slot.getBoundingClientRect();
  const next = rect.top <= 10;
  pagerStuck.value = next;
  if (next) {
    el.style.left = `${Math.round(rect.left)}px`;
    el.style.width = `${Math.round(rect.width)}px`;
  } else {
    el.style.left = "";
    el.style.width = "";
  }
};

type PagerDrag = {
  x: number;
  y: number;
  pointerId: number;
  locked: boolean;
  dx: number;
  lastX: number;
  lastT: number;
  v: number;
};

let pagerDrag: PagerDrag | null = null;

const pagerSwipeThreshold = () => {
  const w = typeof window === "undefined" ? 1024 : window.innerWidth;
  return Math.min(140, Math.max(64, w * 0.18));
};

const onPagerPointerDown = (e: PointerEvent) => {
  if (!isWebPaginationMode.value || isEditMode.value) return;
  if (e.button !== 0) return;
  const target = e.target as HTMLElement | null;
  // 图标卡片本身是 <a>，允许从链接起手拖动；真正的控件（按钮、输入、分页条）不参与手势
  if (target?.closest("button, input, select, textarea, .flatnas-group-pager")) return;
  measureTrack();
  trackBaseX = trackXFor(paginationIndex());
  pagerDrag = {
    x: e.clientX,
    y: e.clientY,
    pointerId: e.pointerId,
    locked: false,
    dx: 0,
    lastX: e.clientX,
    lastT: performance.now(),
    v: 0,
  };
};

const onPagerPointerMove = (e: PointerEvent) => {
  if (!pagerDrag || e.pointerId !== pagerDrag.pointerId) return;
  const dx = e.clientX - pagerDrag.x;
  const dy = e.clientY - pagerDrag.y;
  if (!pagerDrag.locked) {
    if (Math.abs(dx) < 8 && Math.abs(dy) < 8) return;
    if (Math.abs(dx) <= Math.abs(dy)) {
      pagerDrag = null;
      paginationPreviewId.value = "";
      return;
    }
    pagerDrag.locked = true;
  }
  pagerDrag.dx = dx;

  const now = performance.now();
  const dt = now - pagerDrag.lastT;
  if (dt > 0) pagerDrag.v = (e.clientX - pagerDrag.lastX) / dt;
  pagerDrag.lastX = e.clientX;
  pagerDrag.lastT = now;

  const list = displayGroups.value;
  const idx = paginationIndex();
  const nextIdx = dx < 0 ? idx + 1 : idx - 1;
  const atEdge = nextIdx < 0 || nextIdx >= list.length;
  const applied = atEdge ? dx * 0.3 : dx;

  const el = paginationTrackEl();
  if (el) trackSet(el, trackBaseX + applied);

  if (!atEdge) {
    const deck = paginationDeckRef.value;
    const a = document.querySelector<HTMLElement>(`.group-container[data-group-index="${idx}"]`);
    const b = document.querySelector<HTMLElement>(`.group-container[data-group-index="${nextIdx}"]`);
    if (deck && a && b) {
      deckHeight.value = `${Math.round(
        Math.max(a.getBoundingClientRect().height, b.getBoundingClientRect().height),
      )}px`;
    }
  }

  paginationPreviewId.value =
    Math.abs(dx) > 24 && nextIdx >= 0 && nextIdx < list.length
      ? (list[nextIdx]?.id as string) ?? ""
      : "";
};

const onPagerPointerUp = () => {
  if (!pagerDrag) return;
  const { dx, locked, v } = pagerDrag;
  pagerDrag = null;
  paginationPreviewId.value = "";
  if (!locked) return;
  // 拖动过内容区后，抑制紧随其后的图标点击
  pagerSuppressClickUntil = Date.now() + 320;

  const list = displayGroups.value;
  const idx = paginationIndex();
  const nextIdx = dx < 0 ? idx + 1 : idx - 1;
  const inRange = nextIdx >= 0 && nextIdx < list.length;
  const passed = inRange && (Math.abs(dx) >= pagerSwipeThreshold() || Math.abs(v) > 0.4);

  if (passed) {
    // 改状态后由 watcher 触发吸附，避免两段动画打架
    activePaginationGroupId.value = (list[nextIdx] as { id: string }).id;
    return;
  }
  const el = paginationTrackEl();
  if (el) trackTo(el, trackBaseX);
  measureTrack();
};

// 拖动结束后紧跟的 click 会落在卡片链接上，
// 必须在捕获阶段截掉，否则原生 <a> 仍会跳转
const suppressPagerClick = (e: MouseEvent) => {
  if (Date.now() >= pagerSuppressClickUntil) return;
  e.preventDefault();
  e.stopPropagation();
};
const handleWebPaginationWheel = (e: WheelEvent) => {
  if (!isWebPaginationMode.value) return;
  if (isEditMode.value) return;
  if (
    showEditModal.value ||
    showSettingsModal.value ||
    showGroupSettingsModal.value ||
    showLoginModal.value
  )
    return;
  if (e.ctrlKey || e.metaKey || e.shiftKey) return;
  if (!e.deltaY) return;

  const now = Date.now();
  if (now < paginationWheelLockUntil.value) return;

  const scrollEl = getScrollElement();
  if (!scrollEl) return;

  const canScroll = scrollEl.scrollHeight - scrollEl.clientHeight > 2;
  const atTop = scrollEl.scrollTop <= 0;
  const atBottom = scrollEl.scrollTop + scrollEl.clientHeight >= scrollEl.scrollHeight - 1;
  const shouldPaginate = !canScroll || (e.deltaY < 0 ? atTop : atBottom);
  if (!shouldPaginate) return;

  e.preventDefault();
  e.stopPropagation();

  paginationWheelLockUntil.value = now + 320;
  if (store.appConfig.webGroupPaginationDisableFlip) return;
  movePaginationGroup(e.deltaY > 0 ? 1 : -1);
};

// 切组时保持翻页条在视口中的位置，不再把页面拉回顶部
// （图标在组件卡片下面，回到顶部等于让用户重新滑下来）
let pagerAnchorTop: number | null = null;

watch(
  () => activePaginationGroupId.value,
  () => {
    if (!isWebPaginationMode.value) {
      pagerAnchorTop = null;
      return;
    }
    const slot = pagerSlotRef.value;
    pagerAnchorTop = slot ? slot.getBoundingClientRect().top : null;
  },
  { flush: "pre" },
);

watch(
  () => activePaginationGroupId.value,
  async (id, prevId) => {
    const anchor = pagerAnchorTop;
    pagerAnchorTop = null;
    if (!isWebPaginationMode.value) return;

    // 动效只在这里触发一次：不论用户点标签、点箭头、滚动还是从侧栏切组
    const list = displayGroups.value;
    const from = list.findIndex((g) => g.id === prevId);
    const to = list.findIndex((g) => g.id === id);
    if (from >= 0 && to >= 0 && from !== to) {
      runTrackTo(to);
    }

    if (anchor === null) return;
    await nextTick();
    const slot = pagerSlotRef.value;
    if (!slot) return;
    const delta = slot.getBoundingClientRect().top - anchor;
    if (Math.abs(delta) < 1) return;
    getScrollElement()?.scrollBy({ top: delta, behavior: "auto" });
    updatePagerStuck();
  },
  { flush: "post" },
);

const sanitizedFooterHtml = computed(() => {
  return DOMPurify.sanitize(store.appConfig.footerHtml || "");
});

// 仅分页模式挂非 passive wheel 监听，避免普通模式阻塞滚动线程
const syncPaginationWheel = () => {
  const el = mainContainerRef.value;
  if (!el) return;
  el.removeEventListener("wheel", handleWebPaginationWheel);
  if (isWebPaginationMode.value) {
    el.addEventListener("wheel", handleWebPaginationWheel, { passive: false });
  }
};

watch(isWebPaginationMode, () => syncPaginationWheel());

onMounted(() => {
  syncPaginationWheel();
  mainContainerRef.value?.addEventListener("pointerdown", onPagerPointerDown, true);
  window.addEventListener("pointermove", onPagerPointerMove, { passive: true });
  window.addEventListener("pointerup", onPagerPointerUp);
  window.addEventListener("pointercancel", onPagerPointerUp);
  window.addEventListener("scroll", updatePagerStuck, { passive: true });
  mainContainerRef.value?.addEventListener("click", suppressPagerClick, true);
  mainContainerRef.value?.addEventListener("click", suppressPagerClick, true);
  window.addEventListener("resize", updatePagerStuck, { passive: true });
  updatePagerStuck();
});

onUnmounted(() => {
  mainContainerRef.value?.removeEventListener("wheel", handleWebPaginationWheel);
  mainContainerRef.value?.removeEventListener("pointerdown", onPagerPointerDown, true);
  window.removeEventListener("pointermove", onPagerPointerMove);
  window.removeEventListener("pointerup", onPagerPointerUp);
  window.removeEventListener("pointercancel", onPagerPointerUp);
  window.removeEventListener("scroll", updatePagerStuck);
  mainContainerRef.value?.removeEventListener("click", suppressPagerClick, true);
  mainContainerRef.value?.removeEventListener("click", suppressPagerClick, true);
  window.removeEventListener("resize", updatePagerStuck);
});

const cycleWidgetSize = (widget: WidgetConfig) => {
  // 统一为所有组件启用 4x4 尺寸选择器
  activeResizeWidgetId.value = activeResizeWidgetId.value === widget.id ? null : widget.id;
};

let widgetHandlePointerId: number | null = null;
let widgetHandleStartX = 0;
let widgetHandleStartY = 0;
const suppressNextWidgetHandleClick = ref(false);

const onWidgetHandlePointerDown = (e: PointerEvent) => {
  if (!isHandheld.value) return;
  widgetHandlePointerId = e.pointerId;
  widgetHandleStartX = e.clientX;
  widgetHandleStartY = e.clientY;
  suppressNextWidgetHandleClick.value = false;
};

const onWidgetHandlePointerMove = (e: PointerEvent) => {
  if (!isHandheld.value) return;
  if (widgetHandlePointerId === null || e.pointerId !== widgetHandlePointerId) return;
  const dx = e.clientX - widgetHandleStartX;
  const dy = e.clientY - widgetHandleStartY;
  if (dx * dx + dy * dy > 64) suppressNextWidgetHandleClick.value = true;
};

const onWidgetHandlePointerUp = (e: PointerEvent) => {
  if (!isHandheld.value) return;
  if (widgetHandlePointerId === null || e.pointerId !== widgetHandlePointerId) return;
  widgetHandlePointerId = null;
};

const onWidgetHandleClick = (widget: WidgetConfig) => {
  if (isHandheld.value && suppressNextWidgetHandleClick.value) {
    suppressNextWidgetHandleClick.value = false;
    return;
  }
  cycleWidgetSize(widget);
};

const handleSizeSelect = (widget: GridLayoutItem, size: { colSpan: number; rowSpan: number }) => {
  const maxCols = deviceKey.value === "mobile" ? 2 : Math.min(4, widgetColNum.value);
  const maxRows = 4;
  const min = 0.5;
  const normalize = (value: number) => Math.round(value * 2) / 2;
  const nextW = Math.min(Math.max(normalize(size.colSpan), min), maxCols);
  const nextH = Math.min(Math.max(normalize(size.rowSpan), min), maxRows);

  widget.w = nextW;
  widget.h = nextH;
  widget.colSpan = nextW;
  widget.rowSpan = nextH;

  // Manually trigger layout compaction to resolve collisions
  const newLayout = compactVertical(layoutData.value);
  layoutData.value = newLayout;

  // Sync back to store (all widgets, not just the resized one)
  handleLayoutUpdated(newLayout);

  activeResizeWidgetId.value = null;
};

const handleScaledLayoutUpdated = (newLayout: GridLayoutItem[]) => {
  const unscaled = newLayout.map((item) => ({
    ...item,
    x: unscaleGridValue(item.x),
    y: unscaleGridValue(item.y),
    w: unscaleGridValue(item.w),
    h: unscaleGridValue(item.h),
  }));

  // Enforce custom compaction logic (0.5 unit support)
  // This ensures the layout is consistent with what will be loaded after refresh
  const compacted = compactVertical(unscaled);

  // Check if layout actually changed to avoid recursive updates
  const isChanged =
    layoutData.value.length !== compacted.length ||
    layoutData.value.some((item) => {
      const match = compacted.find((c) => c.i === item.i);
      if (!match) return true;
      return (
        match.x !== item.x ||
        match.y !== item.y ||
        match.w !== item.w ||
        match.h !== item.h
      );
    });

  // Update local layout data only when different to avoid redundant writes
  if (isChanged) {
    layoutData.value = compacted;
  }
  // Always sync to store so drag result is persisted (setter may have updated layoutData already, so isChanged can be false)
  handleLayoutUpdated(compacted);
};

const isEmpireCloudWidget = (type: string) => {
  return ["bookmarks", "countdown", "rss", "todo", "calendar", "hot"].includes(type);
};

const devtoolsClickCount = ref(0);
const devtoolsClickTimer = ref<number | null>(null);

const closeResizeSelector = () => {
  activeResizeWidgetId.value = null;
};

onMounted(() => {
  document.addEventListener("click", closeResizeSelector);
});

onUnmounted(() => {
  document.removeEventListener("click", closeResizeSelector);
});

const toggleDevTools = () => {
  const style = document.getElementById("devtools-hider");
  if (style) {
    style.remove();
  } else {
    const newStyle = document.createElement("style");
    newStyle.id = "devtools-hider";
    newStyle.innerHTML = `
      #vue-devtools-anchor,
      .vue-devtools__anchor,
      .vue-devtools__trigger,
      [data-v-inspector-toggle] {
        display: none;
      }
    `;
    document.head.appendChild(newStyle);
  }
};

const handleNetworkClick = async () => {
  checkLatency();

  const now = Date.now();
  if (!devtoolsClickTimer.value) {
    devtoolsClickTimer.value = now;
    devtoolsClickCount.value = 1;
  } else {
    if (now - devtoolsClickTimer.value > 5000) {
      devtoolsClickTimer.value = now;
      devtoolsClickCount.value = 1;
    } else {
      devtoolsClickCount.value++;
    }
  }

  if (devtoolsClickCount.value >= 10) {
    toggleDevTools();
    devtoolsClickCount.value = 0;
    devtoolsClickTimer.value = null;
  }
};

const fetchWithTimeout = (input: RequestInfo | URL, init: RequestInit = {}, timeoutMs = 500) => {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), timeoutMs);
  return fetch(input, { ...init, signal: controller.signal }).finally(() => {
    window.clearTimeout(timer);
  });
};

const checkLatency = async () => {
  try {
    if (isChecking.value) return;
    isChecking.value = true;
    const samples: number[] = [];
    for (let i = 0; i < 2; i++) {
      const start = performance.now();
      try {
        const res = await fetchWithTimeout(
          `/api/rtt?ts=${Date.now()}`,
          { method: "GET", cache: "no-store" },
          500,
        );
        await res.json().catch(() => null);
        samples.push(Math.round(performance.now() - start));
      } catch {
        if (forceMode.value === "latency") {
          forceMode.value = "auto";
        }
      }
      if (i === 0) {
        await new Promise((resolve) => setTimeout(resolve, 60));
      }
    }
    latency.value = samples.length > 0 ? Math.min(...samples) : 0;

    if (latency.value > 0) {
      const cfg = networkConfig.value;
      const result = computeEffectiveNetworkMode(
        window.location.hostname,
        lastKnownClientIp.value,
        lastKnownClientIpSource.value,
        latency.value,
        {
          internalDomains: cfg.internalDomains,
          networkRules: cfg.networkRules,
          forceNetworkMode: cfg.forceNetworkMode,
          latencyThresholdMs: cfg.latencyThresholdMs,
        },
      );
      isLanMode.value = result.isLan;
    }
  } finally {
    isChecking.value = false;
  }
};

watch(forceMode, (val) => {
  if (val === "latency") {
    checkLatency();
  }
  if (store.isLanModeInited) {
    const cfg = networkConfig.value;
    const result = computeEffectiveNetworkMode(
      window.location.hostname,
      lastKnownClientIp.value,
      lastKnownClientIpSource.value,
      latency.value,
      {
        internalDomains: cfg.internalDomains,
        networkRules: cfg.networkRules,
        forceNetworkMode: cfg.forceNetworkMode,
        latencyThresholdMs: cfg.latencyThresholdMs,
      },
    );
    isLanMode.value = result.isLan;
  }
});
watch(latencyThresholdMs, () => {
  if (forceMode.value === "latency") {
    checkLatency();
  } else if (store.isLanModeInited) {
    const cfg = networkConfig.value;
    const result = computeEffectiveNetworkMode(
      window.location.hostname,
      lastKnownClientIp.value,
      lastKnownClientIpSource.value,
      latency.value,
      {
        internalDomains: cfg.internalDomains,
        networkRules: cfg.networkRules,
        forceNetworkMode: cfg.forceNetworkMode,
        latencyThresholdMs: cfg.latencyThresholdMs,
      },
    );
    isLanMode.value = result.isLan;
  }
});

onMounted(() => {
  const cfg = networkConfig.value;
  const initialResult = computeEffectiveNetworkMode(
    window.location.hostname,
    "",
    "",
    0,
    {
      internalDomains: cfg.internalDomains,
      networkRules: cfg.networkRules,
      forceNetworkMode: cfg.forceNetworkMode,
      latencyThresholdMs: cfg.latencyThresholdMs,
    },
  );
  isLanMode.value = initialResult.isLan;
  setTimeout(() => checkLatency(), 2000);
  fetchIp(true);
  ipInterval = window.setInterval(() => fetchIp(), 3600000);
  const ensureSearchFocus = () => {
    nextTick(() => {
      if (searchInputRef.value) {
        searchInputRef.value.focus();
      } else {
        setTimeout(ensureSearchFocus, 200);
      }
    });
  };
  if (!isMobile.value) ensureSearchFocus();
});

let gridPostInitReady = false;
watch(
  () => store.isClientReady,
  (ready) => {
    if (!ready || gridPostInitReady) return;
    gridPostInitReady = true;
    store.cleanInvalidGroups();
    normalizeDivCardWidgets();
  },
  { immediate: true },
);

// --- 图标预加载：首次数据加载完成后，缓存远程图标到本地 ---
const iconPreloader = useIconPreloader();
let iconPreloadDone = false;
watch(
  () => [store.isClientReady, store.items, store.widgets] as const,
  ([ready, items, widgets]) => {
    if (!ready || iconPreloadDone) return;
    const allItems = [
      ...items,
      // 也收集 widgets 中的数据（如 bookmarks 子项）
      ...widgets.flatMap((w) => {
        if (!w.data || !Array.isArray(w.data)) return [];
        return w.data.flatMap((entry: unknown) => {
          if (entry && typeof entry === "object" && Array.isArray((entry as Record<string, unknown>).children)) {
            return ((entry as Record<string, unknown>).children as NavItem[]) || [];
          }
          return [];
        });
      }),
    ];
    if (allItems.length === 0) return;
    iconPreloadDone = true;
    // 异步预加载，不阻塞 UI 渲染
    iconPreloader.preloadIcons(items, widgets).then(() => {
      // 将已缓存的图标路径回写到 items
      const replaced = iconPreloader.applyCachedIcons(items);
      if (replaced > 0) {
        // 响应式更新：强制 Vue 重新渲染
        store.markDirty();
      }
    });
  },
  { immediate: true },
);

const doSearch = () => {
  if (!searchText.value) return;
  const eng = engines.value.find((e) => e.key === effectiveEngine.value);
  const template = eng?.urlTemplate || "https://www.google.com/search?q={q}";
  const url = template.replace("{q}", encodeURIComponent(searchText.value));
  window.open(url, "_blank");
  searchText.value = "";
};

const openAddModal = (groupId: string) => {
  currentEditItem.value = null;
  currentGroupId.value = groupId;
  showEditModal.value = true;
};
const openEditModal = (item: NavItem, groupId?: string) => {
  currentEditItem.value = item;
  if (groupId) {
    currentGroupId.value = groupId;
  }
  showEditModal.value = true;
};
const handleSave = async (payload: { item: NavItem; groupId?: string }) => {
  // Check if it's a div-card widget update
  const widget = store.widgets.find((w) => w.id === payload.item.id && w.type === "div-card");
  if (widget) {
    // Merge all properties from the edited item back into widget.data
    // This ensures icon, url, background, etc. are saved
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    const { id: _id, ...dataProps } = payload.item;
    widget.data = {
      ...widget.data,
      ...dataProps,
    };
    store.markDirty();
  } else {
    if (payload.item.id) {
      // Check for group move
      const targetGroupId = payload.groupId;
      let moved = false;
      
      if (targetGroupId) {
        const currentGroup = store.groups.find(g => g.items.some(i => i.id === payload.item.id));
        if (currentGroup && currentGroup.id !== targetGroupId) {
          // Move item: remove from old group, add to new group
          store.deleteItem(payload.item.id);
          store.addItem(payload.item, targetGroupId);
          moved = true;
        }
      }
      
      if (!moved) {
        store.updateItem(payload.item);
      }
    } else if (payload.groupId) {
      store.addItem({ ...payload.item, id: Date.now().toString() }, payload.groupId);
    }
  }

  const result = await store.saveData(true);
  if (result === "conflict" || result === "unauthorized") {
    throw new Error(`保存失败：${result === "conflict" ? "发生版本冲突" : "未授权或登录已过期"}`);
  }
};
const normalizeGridSpan = (value: number) => Math.round(value * 2) / 2;
const getDivCardDefaultSize = () => {
  const maxCols = widgetColNum.value;
  const w = Math.max(0.5, Math.min(maxCols, normalizeGridSpan(0.5)));
  return { w, h: 1 };
};
const normalizeDivCardWidgets = () => {
  let changed = false;
  const { w: defaultW, h: defaultH } = getDivCardDefaultSize();
  store.widgets.forEach((widget) => {
    if (widget.type !== "div-card") return;
    const nextW = widget.w ?? widget.colSpan ?? defaultW;
    const nextH = widget.h ?? widget.rowSpan ?? defaultH;
    const finalW = nextW > 0 ? nextW : defaultW;
    const finalH = nextH > 0 ? nextH : defaultH;
    if (
      widget.w !== finalW ||
      widget.h !== finalH ||
      widget.colSpan !== finalW ||
      widget.rowSpan !== finalH
    ) {
      widget.w = finalW;
      widget.h = finalH;
      widget.colSpan = finalW;
      widget.rowSpan = finalH;
      changed = true;
    }
  });
  if (changed) store.markDirty();
};
const addDivCardWidget = () => {
  const newId = `div-card-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
  const { w, h } = getDivCardDefaultSize();
  const newWidget: WidgetConfig = {
    id: newId,
    type: "div-card",
    enable: true,
    isPublic: true,
    w,
    h,
    colSpan: w,
    rowSpan: h,
    data: {
      title: "div 卡片",
      iconSize: 180,
    },
  };
  
  store.widgets.push(newWidget);

  // Manually update layoutData because the watcher is disabled in edit mode
  const currentLayout = [...layoutData.value];
  const newLayoutItem = { 
    ...newWidget, 
    i: newWidget.id, 
    x: 0, // Initial X (will be fixed by layout logic)
    y: Infinity, // Put at bottom initially
    w, 
    h 
  };
  
  // Use generateLayout + compactVertical to find the correct position
  const updatedLayout = compactVertical(generateLayout([...currentLayout, newLayoutItem], widgetColNum.value));
  
  layoutData.value = updatedLayout;
  
  // Sync the calculated position back to the widget in store
  handleLayoutUpdated(updatedLayout);
  
  store.markDirty();
};
const handleDivCardClick = (widget: WidgetConfig) => {
  if (isEditMode.value) {
    // Edit mode: Disable click to avoid conflict with drag
    // User can use right-click context menu to edit/add
    return;
  }

  // View mode: Open URL if available
  if (widget.data) {
    const item: NavItem = {
      id: widget.id,
      title: widget.data.title || "div 卡片",
      url: widget.data.url || "",
      ...widget.data,
    };
    handleCardClick(item);
  }
};
const deleteDivCardWidget = (id: string) => {
  store.widgets = store.widgets.filter((w) => w.id !== id);
  layoutData.value = layoutData.value.filter((w) => w.i !== id && w.id !== id);
  if (activeResizeWidgetId.value === id) activeResizeWidgetId.value = null;
  const newLayout = compactVertical(layoutData.value);
  layoutData.value = newLayout;
  handleLayoutUpdated(newLayout);
  store.markDirty();
};

// --- Heartbeat / Polling Mechanism for Layout ---
// Active (Edit Mode): Stop polling to prevent interference.
// Inactive (View Mode): Poll to keep in sync.
const { pause: pausePolling, resume: resumePolling } = useIntervalFn(
  async () => {
    if (
      store.isLogged &&
      !isEditMode.value &&
      !showSettingsModal.value &&
      !showGroupSettingsModal.value &&
      !showEditModal.value &&
      !showLoginModal.value
    ) {
      await store.fetchData();
    }
  },
  30000,
  { immediate: false },
);

const shouldPausePolling = computed(
  () =>
    isEditMode.value ||
    showSettingsModal.value ||
    showGroupSettingsModal.value ||
    showEditModal.value ||
    showLoginModal.value,
);

watch(
  shouldPausePolling,
  (active) => {
    if (active) pausePolling();
    else resumePolling();
  },
  { immediate: true },
);

// const deleteItem = (id: string) => {
//   openDeleteConfirm(id)
// }
let skipNextCardClickId: string | null = null;
const handleCardClick = (item: NavItem) => {
  if (skipNextCardClickId === item.id) {
    skipNextCardClickId = null;
    return;
  }
  if (Date.now() < pagerSuppressClickUntil) return;
  if (isEditMode.value) return;

  // 逻辑优化：
  // 1. 默认使用外网链接 (item.url)
  // 2. 只有在【已登录】且【处于内网环境】且【配置了内网链接】时，才优先使用内网链接
  // 3. 支持强制切换模式
  // 4. 修复：统一使用 effectiveIsLan 判断，确保 UI 显示与跳转行为一致

  let targetUrl = item.url;

  // effectiveIsLan 已经封装了 forceMode (LAN/WAN/Latency/Auto) 的所有判断逻辑
  // 直接使用它可以保证 UI 状态（是否显示内网标识）与实际跳转逻辑的一致性
  if (store.isLogged && effectiveIsLan.value && item.lanUrl) {
    targetUrl = item.lanUrl;
  }

  // 特殊情况：如果解析出的 targetUrl 为空（说明没有外网链接），
  // 但存在内网链接（说明是因为未登录被降级了，或者是压根没配外网链接）
  // 此时如果用户未登录，则拦截并提示登录。
  if (!targetUrl && item.lanUrl && !store.isLogged) {
    showLoginModal.value = true;
    return;
  }

  // 如果确实没有链接可跳，则不做反应
  if (!targetUrl) return;

  // Lucky STUN Port Replacement
  // 当配置了 Lucky STUN 且当前访问域名与卡片链接域名一致时，自动替换端口
  // 逻辑升级 V2：
  // 1. 默认行为：只要域名一致，就认为是“同一台机器”，默认尝试替换端口（为了解决从 STUN 端口访问时，卡片仍是内网端口的问题）。
  // 2. 例外处理：如果用户显式勾选了 skipLuckyStun（禁止替换），则保持原样（用于 Plex 等其他服务）。
  const stunData = store.luckyStunData?.data;
  if (stunData?.stun === "success" && stunData?.port) {
    try {
      const urlObj = new URL(targetUrl);
      if (urlObj.hostname === window.location.hostname) {
        // 只要当前不是内网 IP 访问，就自动替换端口
        // (防止在局域网用 IP 访问时，被错误替换成公网端口导致无法访问)
        if (!isInternalNetwork(window.location.hostname)) {
          urlObj.port = String(stunData.port);
          targetUrl = urlObj.toString();
        }
      }
    } catch {
      // Ignore relative or invalid URLs
    }
  }

  window.open(targetUrl, "_blank");
};

const handleDockerAction = async (item: NavItem, action: string) => {
  if (!store.systemConfig.enableDocker) {
    return;
  }

  let containerId = item.containerId;

  // Resolve ID from name if needed
  if ((!containerId || !containerStatuses.value[containerId]) && item.containerName) {
    const resolvedId = liveContainerNamesMap.value[item.containerName];
    if (resolvedId) {
      containerId = resolvedId;
    }
  }

  if (!containerId) return;

  if (action === "update") {
    isUpdating.value.add(containerId);
  }

  try {
    const headers = store.getHeaders();
    await fetch(`/api/docker/container/${containerId}/${action}`, {
      method: "POST",
      headers,
    });
    // Optimistic update or wait for poll? For now just wait for poll or refresh if needed.
    // Ideally we should refresh status here, but status is on the card?
    // We need to fetch container status to update the card UI if we display it.
    // Let's implement status fetching for cards.
    fetchContainerStatuses();
  } catch (e) {
    console.error(`Failed to ${action} container`, e);
  } finally {
    if (action === "update") {
      isUpdating.value.delete(containerId);
      // Force refresh status after update (single delayed refresh)
      setTimeout(fetchContainerStatuses, 15000);
    }
  }
};

const containerStatuses = ref<
  Record<
    string,
    {
      state: string;
      hasUpdate?: boolean;
      stats?: {
        cpuPercent: number;
        memPercent: number;
        memUsage: number;
        netIO?: { rx: number; tx: number };
        blockIO?: { read: number; write: number };
      };
    }
  >
>({});

// Track updating containers
const isUpdating = ref<Set<string>>(new Set());

const isItemUpdating = (item: NavItem) => {
  if (!item) return false;
  // Check explicit ID
  if (item.containerId && isUpdating.value.has(item.containerId)) return true;

  // Check resolved ID
  if (item.containerName) {
    const id = liveContainerNamesMap.value[item.containerName];
    if (id && isUpdating.value.has(id)) return true;
  }
  return false;
};

const formatBytes = (bytes: number, decimals = 1) => {
  if (!bytes) return "0B";
  const k = 1024;
  const dm = decimals < 0 ? 0 : decimals;
  const sizes = ["B", "KB", "MB", "GB", "TB", "PB", "EB", "ZB", "YB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  const index = Math.min(i, sizes.length - 1);
  return parseFloat((bytes / Math.pow(k, index)).toFixed(dm)) + (sizes[index] || "B");
};

interface ContainerStatus {
  state: string;
  hasUpdate?: boolean;
  stats?: {
    cpuPercent: number;
    memPercent: number;
    memUsage: number;
    netIO?: { rx: number; tx: number };
    blockIO?: { read: number; write: number };
  };
}

interface DockerContainer {
  Id: string;
  Names: string[];
  State: string;
  hasUpdate?: boolean;
  stats?: {
    cpuPercent: number;
    memPercent: number;
    memUsage: number;
    netIO?: { rx: number; tx: number };
    blockIO?: { read: number; write: number };
  };
  [key: string]: unknown;
}

const previousStatsMap = ref<
  Record<
    string,
    {
      time: number;
      netIO?: { rx: number; tx: number };
      blockIO?: { read: number; write: number };
    }
  >
>({});

const liveContainerNamesMap = ref<Record<string, string>>({});

const getContainerStatus = (item: NavItem) => {
  if (!item) return undefined;

  // 1. Try by ID (Fastest)
  if (item.containerId && containerStatuses.value[item.containerId]) {
    return containerStatuses.value[item.containerId];
  }

  // 2. Try by Name (Fallback / No-ID case)
  if (item.containerName) {
    const id = liveContainerNamesMap.value[item.containerName];
    if (id && containerStatuses.value[id]) {
      return containerStatuses.value[id];
    }
  }

  return undefined;
};

const fetchContainerStatuses = async () => {
  if (typeof document !== "undefined" && document.visibilityState === "hidden") {
    return;
  }

  const dockerSystemEnabled = Boolean(store.systemConfig.enableDocker);

  const hasAnyContainerItems = store.groups.some((g) =>
    g.items.some((item) => !!item.containerId || !!item.containerName),
  );
  if (!hasAnyContainerItems) {
    if (Object.keys(containerStatuses.value).length) containerStatuses.value = {};
    if (Object.keys(previousStatsMap.value).length) previousStatsMap.value = {};
    return;
  }

  const statusMap: Record<string, ContainerStatus> = {};
  const now = Date.now();

  // 0. Ensure every docker-bound item has at least a placeholder status
  store.groups.forEach((g) => {
    g.items.forEach((item) => {
      if (!item.containerId && !item.containerName) return;

      // If we only have name, we can't key by ID yet, but we will fix this in step 2
      if (item.containerId) {
        const existing = containerStatuses.value[item.containerId];
        statusMap[item.containerId] = {
          state: existing?.state || "unknown",
          stats: existing?.stats,
        };
      }
    });
  });

  // 1. Generate Mock Data for known mock containers (ALWAYS do this for testing)
  store.groups.forEach((g) => {
    g.items.forEach((item) => {
      if (item.containerId && item.containerId.startsWith("mock-")) {
        const existing = containerStatuses.value[item.containerId];
        // Simulate fluctuating stats
        const cpuPercent = Math.min(
          100,
          Math.max(0, (existing?.stats?.cpuPercent || 30) + (Math.random() - 0.5) * 20),
        );
        const memPercent = Math.min(
          100,
          Math.max(0, (existing?.stats?.memPercent || 40) + (Math.random() - 0.5) * 10),
        );
        const memUsage = (memPercent / 100) * 1024 * 1024 * 1024; // Mock 1GB limit

        // Mock IO
        const rx = Math.random() * 1024 * 1024; // 0-1MB
        const tx = Math.random() * 512 * 1024; // 0-512KB
        const read = Math.random() * 2 * 1024 * 1024; // 0-2MB
        const write = Math.random() * 1024 * 1024; // 0-1MB

        statusMap[item.containerId] = {
          state: existing?.state || "running",
          hasUpdate: existing?.hasUpdate !== undefined ? existing.hasUpdate : Math.random() > 0.7, // Demo: 30% chance of update
          stats: {
            cpuPercent,
            memPercent,
            memUsage,
            netIO: { rx, tx },
            blockIO: { read, write },
          },
        };
      }
    });
  });

  const dockerWidget = store.widgets.find((w) => w.type === "docker" || w.id === "docker");
  const dockerMockEnabled = Boolean(dockerWidget?.data && dockerWidget.data.useMock);

  if (!dockerSystemEnabled && !dockerMockEnabled) {
    if (Object.keys(containerStatuses.value).length) containerStatuses.value = {};
    if (Object.keys(previousStatsMap.value).length) previousStatsMap.value = {};
    if (Object.keys(liveContainerNamesMap.value).length) liveContainerNamesMap.value = {};
    return;
  }

  if (dockerMockEnabled) {
    store.groups.forEach((g) => {
      g.items.forEach((item) => {
        if (!item.containerId || item.containerId.startsWith("mock-")) return;
        const existing = containerStatuses.value[item.containerId];
        const cpuPercent = Math.min(
          100,
          Math.max(0, (existing?.stats?.cpuPercent || 30) + (Math.random() - 0.5) * 20),
        );
        const memPercent = Math.min(
          100,
          Math.max(0, (existing?.stats?.memPercent || 40) + (Math.random() - 0.5) * 10),
        );
        const memUsage = (memPercent / 100) * 1024 * 1024 * 1024;
        const rx = Math.random() * 1024 * 1024;
        const tx = Math.random() * 512 * 1024;
        const read = Math.random() * 2 * 1024 * 1024;
        const write = Math.random() * 1024 * 1024;
        statusMap[item.containerId] = {
          state: existing?.state || "running",
          hasUpdate: existing?.hasUpdate !== undefined ? existing.hasUpdate : Math.random() > 0.7,
          stats: {
            cpuPercent,
            memPercent,
            memUsage,
            netIO: { rx, tx },
            blockIO: { read, write },
          },
        };
      });
    });
  }

  // 2. Try to fetch real data
  // Only fetch if there are container items to update
  const hasRealDockerItems = store.groups.some((g) =>
    g.items.some(
      (item) => (item.containerId && !item.containerId.startsWith("mock-")) || item.containerName,
    ),
  );

  if (hasRealDockerItems && !dockerMockEnabled) {
    try {
      const headers = store.getHeaders();
      const controller = new AbortController();
      const timeoutId = setTimeout(() => controller.abort(), 20000);

      const res = await fetch("/api/docker/containers", { headers, signal: controller.signal });
      clearTimeout(timeoutId);
      const data = await res.json();
      if (data.success) {
        const liveContainers = (data.data || []) as DockerContainer[];

        // Build Name -> ID map for fallback lookups
        const newNameMap: Record<string, string> = {};
        liveContainers.forEach((c) => {
          if (c.Names && c.Names.length) {
            c.Names.forEach((n) => {
              const cleanName = n.replace(/^\//, "");
              newNameMap[cleanName] = c.Id;
            });
          }
        });
        liveContainerNamesMap.value = newNameMap;

        let needsSave = false;
        store.groups.forEach((g) => {
          g.items.forEach((item) => {
            // Case 1: Has ID. Check if valid, or fix if invalid.
            if (item.containerId && !item.containerId.startsWith("mock-")) {
              const foundById = liveContainers.find((c) => c.Id === item.containerId);
              if (!foundById) {
                // Try to find by name (handle ID change after container recreation)
                let foundByName: DockerContainer | undefined;

                // 1. Try strict match by containerName (if set)
                if (item.containerName) {
                  foundByName = liveContainers.find((c) =>
                    (c.Names || []).some((n) => n.replace(/^\//, "") === item.containerName),
                  );
                }

                // 2. Fallback to match by item.title (legacy support or if name matches title)
                if (!foundByName && item.title) {
                  foundByName = liveContainers.find((c) =>
                    (c.Names || []).some((n) => n.replace(/^\//, "") === item.title),
                  );
                }

                if (foundByName) {
                  console.log(
                    `[Docker Fix] Container ID changed. Updating ${item.containerId} -> ${foundByName.Id} (Name: ${foundByName.Names?.[0]})`,
                  );
                  item.containerId = foundByName.Id;

                  // Ensure containerName is synced to the real container name
                  // This ensures future updates work even if user renames the card title
                  const realName = (foundByName.Names?.[0] || "").replace(/^\//, "");
                  if (realName && item.containerName !== realName) {
                    item.containerName = realName;
                  }

                  needsSave = true;
                }
              }
            }
            // Case 2: No ID (or mock ID), but has Name. Try to bind.
            else if (
              (!item.containerId || item.containerId.startsWith("mock-")) &&
              item.containerName
            ) {
              const foundByName = liveContainers.find((c) =>
                (c.Names || []).some((n) => n.replace(/^\//, "") === item.containerName),
              );

              if (foundByName) {
                console.log(
                  `[Docker Bind] Found container by name. Binding ${item.containerName} -> ${foundByName.Id}`,
                );
                item.containerId = foundByName.Id;
                needsSave = true;
              }
            }
          });
        });

        if (needsSave) {
          store.markDirty();
        }

        liveContainers.forEach((c) => {
          let stats = c.stats;

          if (stats && stats.netIO && stats.blockIO) {
            const prev = previousStatsMap.value[c.Id];
            const currentNetRx = stats.netIO.rx || 0;
            const currentNetTx = stats.netIO.tx || 0;
            const currentBlockRead = stats.blockIO.read || 0;
            const currentBlockWrite = stats.blockIO.write || 0;

            let rxRate = 0;
            let txRate = 0;
            let readRate = 0;
            let writeRate = 0;

            if (prev) {
              const dt = (now - prev.time) / 1000;
              if (dt > 0) {
                rxRate = Math.max(0, (currentNetRx - (prev.netIO?.rx || 0)) / dt);
                txRate = Math.max(0, (currentNetTx - (prev.netIO?.tx || 0)) / dt);
                readRate = Math.max(0, (currentBlockRead - (prev.blockIO?.read || 0)) / dt);
                writeRate = Math.max(0, (currentBlockWrite - (prev.blockIO?.write || 0)) / dt);
              }
            }

            previousStatsMap.value[c.Id] = {
              time: now,
              netIO: { rx: currentNetRx, tx: currentNetTx },
              blockIO: { read: currentBlockRead, write: currentBlockWrite },
            };

            stats = {
              ...stats,
              netIO: { rx: rxRate, tx: txRate },
              blockIO: { read: readRate, write: writeRate },
            };
          }

          statusMap[c.Id] = {
            state: c.State,
            hasUpdate: c.hasUpdate,
            stats: stats,
          };
        });
      }
    } catch {
      // ignore
    } finally {
      // ignore
    }
  }

  // 3. Update State
  containerStatuses.value = { ...containerStatuses.value, ...statusMap };
  // Next poll is driven by dashboard pulse (store), no self-scheduling here.
};

const isMounted = ref(false);

const handleContainerVisibilityChange = () => {
  if (!isMounted.value) return;
  if (document.visibilityState === "hidden") return;
  fetchContainerStatuses();
};

onMounted(() => {
  isMounted.value = true;
  store.registerDashboardPulse(fetchContainerStatuses);
  fetchContainerStatuses();
  document.addEventListener("visibilitychange", handleContainerVisibilityChange);
});

onUnmounted(() => {
  isMounted.value = false;
  store.unregisterDashboardPulse(fetchContainerStatuses);
  document.removeEventListener("visibilitychange", handleContainerVisibilityChange);
});

// 监听 store.groups 变化，一旦出现容器组件，立即拉一次状态（之后由脉冲每 15s 驱动）
watch(
  () => store.groups,
  () => {
    const hasAny = store.groups.some((g) =>
      g.items.some((item) => !!item.containerId || !!item.containerName),
    );
    if (hasAny && isMounted.value && document.visibilityState !== "hidden") {
      fetchContainerStatuses();
    }
  },
  { deep: true },
);

const handleAuthAction = async () => {
  if (store.isLogged) {
    const wasEditing = isEditMode.value;
    isEditMode.value = false;
    if (wasEditing) {
      try {
        await store.saveData(true);
      } finally {
        store.layoutEditInProgress = false;
      }
    }
    store.logout();
  } else {
    showLoginModal.value = true;
  }
};
const openSettings = () => {
  if (!store.isLogged) {
    showLoginModal.value = true;
  } else {
    showSettingsModal.value = true;
  }
};
const openEditOrLogin = () => {
  if (!store.isLogged) {
    showLoginModal.value = true;
  } else {
    toggleEditMode();
  }
};

// const updateGroupName = (id: string, e: Event) => {
//   const val = (e.target as HTMLElement).innerText
//   store.updateGroupTitle(id, val)
// }

const onGroupItemsChange = (groupId: string, newItems: NavItem[]) => {
  const group = store.groups.find((g) => g.id === groupId);
  if (group) {
    group.items = newItems;
  }
};

const openBackupUrl = (url: string | { url: string }) => {
  const target = typeof url === "string" ? url : url.url;
  if (!target) return;
  window.open(target, "_blank");
};

// --- Context Menu Logic ---
const showContextMenu = ref(false);
const contextMenuPosition = ref({ x: 0, y: 0 });
const contextMenuItem = ref<NavItem | null>(null);
const contextMenuGroupId = ref<string | undefined>(undefined);
let ignoreNextNativeContextMenu = false;

const openContextMenuAt = (x: number, y: number, item: NavItem, groupId?: string) => {
  if (!store.isLogged) return;
  contextMenuItem.value = item;
  contextMenuGroupId.value = groupId;

  // Prevent menu from going off-screen (basic logic)
  const menuWidth = 150;
  const menuHeight = 100;
  let finalX = x;
  let finalY = y;

  if (finalX + menuWidth > window.innerWidth) finalX -= menuWidth;
  if (finalY + menuHeight > window.innerHeight) finalY -= menuHeight;

  contextMenuPosition.value = { x: finalX, y: finalY };
  showContextMenu.value = true;
};

const openContextMenu = (e: MouseEvent, item: NavItem, groupId?: string) => {
  if (!store.isLogged) return;
  e.preventDefault();
  openContextMenuAt(e.clientX, e.clientY, item, groupId);
};

const hasTouch = computed(() => {
  if (typeof navigator === "undefined") return false;
  const n = navigator as Navigator & { msMaxTouchPoints?: number };
  const maxPoints = Math.max(0, n.maxTouchPoints || 0, n.msMaxTouchPoints || 0);
  if (maxPoints > 0) return true;
  return typeof window !== "undefined" && "ontouchstart" in window;
});
const enableLongPressContextMenu = computed(() => hasTouch.value);
let cardLongPressTimer: number | null = null;
let cardLongPressStartX = 0;
let cardLongPressStartY = 0;
let cardLongPressItem: NavItem | null = null;
let cardLongPressGroupId: string | undefined;
let cardLongPressSource: "touch" | "pointer" | null = null;

const clearCardLongPress = () => {
  if (cardLongPressTimer) window.clearTimeout(cardLongPressTimer);
  cardLongPressTimer = null;
  cardLongPressItem = null;
  cardLongPressGroupId = undefined;
  cardLongPressSource = null;
};

const onCardTouchStart = (e: TouchEvent, item: NavItem, groupId?: string) => {
  if (!store.isLogged) return;
  if (!enableLongPressContextMenu.value) return;
  if (showContextMenu.value) return;
  if (cardLongPressSource === "pointer") return;

  const t = e.touches && e.touches[0];
  if (!t) return;

  clearCardLongPress();
  cardLongPressSource = "touch";
  cardLongPressStartX = t.clientX;
  cardLongPressStartY = t.clientY;
  cardLongPressItem = item;
  cardLongPressGroupId = groupId;
  cardLongPressTimer = window.setTimeout(() => {
    if (!cardLongPressItem) return;
    skipNextCardClickId = cardLongPressItem.id;
    openContextMenuAt(
      cardLongPressStartX,
      cardLongPressStartY,
      cardLongPressItem,
      cardLongPressGroupId,
    );
    clearCardLongPress();
  }, 520);
};

const onCardTouchMove = (e: TouchEvent) => {
  if (!cardLongPressTimer) return;
  if (cardLongPressSource !== "touch") return;
  const t = e.touches && e.touches[0];
  if (!t) return;
  const dx = t.clientX - cardLongPressStartX;
  const dy = t.clientY - cardLongPressStartY;
  if (dx * dx + dy * dy > 256) clearCardLongPress();
};

const onCardTouchEnd = () => {
  clearCardLongPress();
};

const onCardPointerDown = (e: PointerEvent, item: NavItem, groupId?: string) => {
  if (!store.isLogged) return;
  if (!enableLongPressContextMenu.value) return;
  if (showContextMenu.value) return;
  if (e.pointerType !== "touch") return;

  clearCardLongPress();
  cardLongPressSource = "pointer";
  cardLongPressStartX = e.clientX;
  cardLongPressStartY = e.clientY;
  cardLongPressItem = item;
  cardLongPressGroupId = groupId;
  cardLongPressTimer = window.setTimeout(() => {
    if (!cardLongPressItem) return;
    skipNextCardClickId = cardLongPressItem.id;
    openContextMenuAt(
      cardLongPressStartX,
      cardLongPressStartY,
      cardLongPressItem,
      cardLongPressGroupId,
    );
    clearCardLongPress();
  }, 520);
};

const onCardPointerMove = (e: PointerEvent) => {
  if (!cardLongPressTimer) return;
  if (cardLongPressSource !== "pointer") return;
  if (e.pointerType !== "touch") return;
  const dx = e.clientX - cardLongPressStartX;
  const dy = e.clientY - cardLongPressStartY;
  if (dx * dx + dy * dy > 256) clearCardLongPress();
};

const onCardPointerUp = () => {
  clearCardLongPress();
};

const handleDivCardContextMenu = (e: MouseEvent, widget: WidgetConfig) => {
  if (!store.isLogged) return;
  e.preventDefault();

  const proxyItem: NavItem = {
    id: widget.id,
    title: widget.data?.title || "div 卡片",
    url: widget.data?.url || "", // Ensure it has a URL field so it's treated as a link item
    ...widget.data,
  };

  contextMenuItem.value = proxyItem;
  contextMenuGroupId.value = undefined;
  openContextMenu(e, proxyItem, undefined);
};

const handleDivCardContextMenuPointerDown = (e: MouseEvent, widget: WidgetConfig) => {
  if (!store.isLogged) return;
  ignoreNextNativeContextMenu = true;
  handleDivCardContextMenu(e, widget);
};

const handleContextMenu = (e: MouseEvent, item: NavItem, groupId?: string) => {
  if (!store.isLogged) return;
  if (ignoreNextNativeContextMenu && e.type === "contextmenu") {
    ignoreNextNativeContextMenu = false;
    e.preventDefault();
    return;
  }
  openContextMenu(e, item, groupId);
};

const handleContextMenuPointerDown = (e: MouseEvent, item: NavItem, groupId?: string) => {
  if (!store.isLogged) return;
  ignoreNextNativeContextMenu = true;
  openContextMenu(e, item, groupId);
};

const closeContextMenu = () => {
  showContextMenu.value = false;
};

const onDocPointerDownCapture = (e: PointerEvent) => {
  if (!showContextMenu.value) return;
  if (e.button !== 0) return;
  const target = e.target as HTMLElement | null;
  if (target?.closest?.("[data-grid-context-menu]")) return;
  closeContextMenu();
};

const handleMenuLanOpen = () => {
  const item = contextMenuItem.value;
  closeContextMenu();

  if (!item || !item.lanUrl) return;

  // 内网访问依然需要登录权限
  if (!store.isLogged) {
    showLoginModal.value = true;
    return;
  }

  window.open(item.lanUrl, "_blank");
};

const handleMenuWanOpen = () => {
  const item = contextMenuItem.value;
  closeContextMenu();
  if (!item || !item.url) return;
  window.open(item.url, "_blank");
};

const handleMenuOpen = (url: string | { url: string }) => {
  closeContextMenu();
  const target = typeof url === "string" ? url : url.url;
  if (!target) return;
  window.open(target, "_blank");
};

const handleMenuEdit = () => {
  if (contextMenuItem.value) {
    openEditModal(contextMenuItem.value, contextMenuGroupId.value);
  }
  closeContextMenu();
};

const handleMenuDelete = () => {
  const item = contextMenuItem.value;
  closeContextMenu();
  if (item) {
    openDeleteConfirm(item.id);
  }
};

// --- Delete Confirmation Logic ---
const showDeleteConfirm = ref(false);
const deleteType = ref<"item" | "group">("item");
const itemToDelete = ref<string | null>(null);
const groupToDelete = ref<string | null>(null);

const openDeleteConfirm = (id: string) => {
  deleteType.value = "item";
  itemToDelete.value = id;
  showDeleteConfirm.value = true;
};

const openGroupDeleteConfirm = (id: string) => {
  deleteType.value = "group";
  groupToDelete.value = id;
  showDeleteConfirm.value = true;
};

const confirmDelete = async () => {
  if (deleteType.value === "item" && itemToDelete.value) {
    const isDivCard = store.widgets.some((w) => w.id === itemToDelete.value && w.type === "div-card");
    if (isDivCard) {
      deleteDivCardWidget(itemToDelete.value);
    } else {
      store.deleteItem(itemToDelete.value);
    }
  } else if (deleteType.value === "group" && groupToDelete.value) {
    store.deleteGroup(groupToDelete.value, true);
  }
  showDeleteConfirm.value = false;
  itemToDelete.value = null;
  groupToDelete.value = null;
  try {
    const result = await store.saveData(true);
    if (result === "conflict" || result === "unauthorized") {
      alert(`删除已执行，但保存失败：${result === "conflict" ? "发生版本冲突" : "未授权或登录已过期"}`);
    }
  } catch {
    alert("删除已执行，但保存失败，请重试");
  }
};

onMounted(() => {
  document.addEventListener("pointerdown", onDocPointerDownCapture, true);
  document.addEventListener("scroll", closeContextMenu, true);
});

onUnmounted(() => {
  document.removeEventListener("pointerdown", onDocPointerDownCapture, true);
  document.removeEventListener("scroll", closeContextMenu, true);
  if (ipInterval) {
    clearInterval(ipInterval);
    ipInterval = null;
  }
});

// --- Group Settings ---
const activeGroupId = ref<string | null>(null);

const toggleGroupSettings = (id: string) => {
  activeGroupId.value = id;
  showGroupSettingsModal.value = true;
};

const checkMove = () => {
  return true;
};

const onGroupDragEnd = (evt: { oldIndex?: number; newIndex?: number }) => {
  const oldIndex = evt.oldIndex as number;
  const newIndex = evt.newIndex as number;
  if (oldIndex !== newIndex) {
    store.reorderGroups(oldIndex, newIndex);
    store.markDirty();
  }
};

const getLayoutConfig = (group: NavGroup) => {
  const showBg = group.showCardBackground ?? store.appConfig.showCardBackground;
  const layout = group.cardLayout || store.appConfig.cardLayout;
  const isHorizontal = layout === "horizontal";
  const isNoBg = showBg === false;

  const baseGap = group.gridGap || store.appConfig.gridGap;
  const gap = isNoBg ? Math.max(4, Math.round(baseGap * 0.6)) : baseGap;

  const baseSize = group.cardSize || store.appConfig.cardSize || 120;
  const ratio = baseSize / 120;

  const modeScale = isNoBg ? 0.6 : 1.0;
  const finalScale = ratio * modeScale;

  // Icon Size Logic
  const customIconSize = group.iconSize || store.appConfig.iconSize;
  let v_icon, h_icon;

  if (customIconSize) {
    // If explicit icon size is set, use it as base
    // Optimization: In vertical mode without card background, use the custom size directly
    if (isNoBg && !isHorizontal) {
      v_icon = customIconSize;
    } else {
      v_icon = customIconSize * modeScale;
    }
    h_icon = customIconSize * (40 / 48) * modeScale;
  } else {
    // Legacy behavior: scale with card size
    v_icon = 48 * finalScale;
    h_icon = 40 * finalScale;
  }

  let v_w = 120 * finalScale;
  let v_h = 128 * finalScale;

  // Optimization: Ensure container fits the icon in vertical no-bg mode
  if (isNoBg && !isHorizontal) {
    if (v_icon > v_w) v_w = v_icon + 8;
    const minH = v_icon + 32; // Icon + Text space
    if (minH > v_h) v_h = minH;
  }

  const h_w = 220 * finalScale;
  const h_h = 80 * finalScale;

  return {
    minWidth: isHorizontal ? h_w : v_w,
    height: isHorizontal ? h_h : v_h,
    iconSize: isHorizontal ? h_icon : v_icon,
    gap,
  };
};

// Close settings when clicking outside
// Note: In a real app we might use onClickOutside from @vueuse/core on the menu ref,
// but here we can just rely on the fact that clicking elsewhere (if not stopped) handles it?
// Actually, a global click listener or backdrop is safer.
// For now, let's use a simple window click listener or just rely on the toggle.
// Better: Use a transparent fixed inset div when menu is open to catch clicks.

const hitokoto = ref({ hitokoto: "加载中...", from: "" });
const fetchHitokoto = async () => {
  try {
    const res = await fetch("https://v1.hitokoto.cn/?c=i&c=d&c=k");
    hitokoto.value = await res.json();
  } catch {
    hitokoto.value = { hitokoto: "生活原本沉闷，但跑起来就有风。", from: "网络" };
  }
};

// --- IP 组件 ---
let ipInterval: number | null = null;
const ipInfo = ref({
  wanIp: "",
  lanIp: "",
  location: "",
  clientIp: "",
  clientIpSource: "",
  baiduLatency: "--",
});

const hasWanIp = computed(() => {
  const v = String(ipInfo.value.wanIp || "").trim();
  return !!v && v !== "Error" && v !== "获取失败";
});

const hasLanIp = computed(() => {
  const v = String(ipInfo.value.lanIp || "").trim();
  return !!v;
});

const displayIp = computed(() => {
  if (hasWanIp.value) return ipInfo.value.wanIp;
  if (hasLanIp.value) return ipInfo.value.lanIp;
  return "加载中...";
});


const copiedToast = ref("");
let copiedToastTimer: number | null = null;
const copyToClipboard = async (text: string) => {
  const value = String(text || "").trim();
  if (!value) return;
  if (value === "加载中..." || value === "检测中..." || value === "Error")
    return;
  try {
    await navigator.clipboard.writeText(value);
    copiedToast.value = "已复制";
  } catch {
    try {
      const el = document.createElement("textarea");
      el.value = value;
      el.style.position = "fixed";
      el.style.left = "-9999px";
      el.style.top = "0";
      document.body.appendChild(el);
      el.select();
      document.execCommand("copy");
      document.body.removeChild(el);
      copiedToast.value = "已复制";
    } catch {
      copiedToast.value = "复制失败";
    }
  }

  if (copiedToastTimer) window.clearTimeout(copiedToastTimer);
  copiedToastTimer = window.setTimeout(() => {
    copiedToast.value = "";
    copiedToastTimer = null;
  }, 1200);
};

const formattedLocation = computed(() => {
  const loc = ipInfo.value.location;
  if (!loc) return "";
  const parts = loc.split(" ").filter((p) => p.trim());
  if (parts.length === 0) return "";

  let isp = "";
  let area = "";

  if (parts.length >= 2) {
    const lastPart = parts[parts.length - 1];
    const isIsp = /[a-zA-Z]/.test(lastPart) || /电信|联通|移动|铁通|网通|教育|科技|信息|网络|数据|通信|广播|电视|有线|公司/.test(lastPart);
    if (isIsp) {
      isp = lastPart;
      area = parts.slice(0, parts.length - 1).join(" ");
    } else {
      area = parts.join(" ");
    }
  } else {
    area = parts[0];
  }

  area = area.replace(/^.+?省/, "");
  area = area.replace(/^.+?市(?=.+)/, "");

  if (isp) {
    isp = isp.replace(/ADSL|宽带|光纤/gi, "");
  }

  const shortArea = area.trim();
  if (shortArea) {
    const chineseMatch = shortArea.match(/[\u4e00-\u9fa5]+[市区县]/);
    if (chineseMatch) {
      return chineseMatch[0];
    }
    const englishMatch = shortArea.match(/([A-Z][a-z]+(?:\s+[a-z]+)*?)(?:\s+(?:network|province|state|region|node|china))/i);
    if (englishMatch) {
      return englishMatch[1].trim();
    }
  }

  return shortArea || loc;
});

const fetchIp = async (force = false) => {
  const CACHE_KEY = `flatnas_ip_cache:${networkScope}`;
  const CACHE_DURATION = 60 * 60 * 1000; // 1 hour in ms
  const initialIsLanMode = isLanMode.value;
  store.ipFetchStatus = "loading";
  store.isLanModeInited = false;

  if (!force) {
    try {
      const cached = localStorage.getItem(CACHE_KEY);
      if (cached) {
        const { timestamp, data } = JSON.parse(cached);
        if (Date.now() - timestamp < CACHE_DURATION) {
          ipInfo.value = data;
          lastKnownClientIp.value = data?.clientIp || "";
          lastKnownClientIpSource.value = data?.clientIpSource || "";
          const cfg = networkConfig.value;
          const result = computeEffectiveNetworkMode(
            window.location.hostname,
            lastKnownClientIp.value,
            lastKnownClientIpSource.value,
            latency.value,
            {
              internalDomains: cfg.internalDomains,
              networkRules: cfg.networkRules,
              forceNetworkMode: cfg.forceNetworkMode,
              latencyThresholdMs: cfg.latencyThresholdMs,
            },
          );
          isLanMode.value = result.isLan;
          store.ipFetchStatus = "success";
          store.isLanModeInited = true;
          return;
        }
      }
    } catch (e) {
      console.warn("Failed to read IP cache", e);
    }
  }

  ipInfo.value = {
    wanIp: "",
    lanIp: "",
    location: "",
    clientIp: "",
    clientIpSource: "",
    baiduLatency: "...",
  };

  // 检测 223.5.5.5 延迟 (通过后端 /api/ping)
  fetch("/api/ping?target=223.5.5.5")
    .then((res) => res.json())
    .then((data) => {
      if (data.success) {
        ipInfo.value.baiduLatency = data.latency;
      } else {
        ipInfo.value.baiduLatency = "Timeout";
      }
      updateCache();
    })
    .catch(() => {
      ipInfo.value.baiduLatency = "Error";
      updateCache();
    });

  try {
    const refreshParam = force ? "&refresh=1" : "";
    const res = await fetchWithTimeout(
      `/api/ip?ts=${Date.now()}${refreshParam}`,
      { method: "GET" },
      30000,
    );
    const data = await res.json();

    if (data.success) {
      ipInfo.value.wanIp = data.ip || "";
      ipInfo.value.lanIp = data.clientIp || "";
      ipInfo.value.location = data.location || "未知位置";
      ipInfo.value.clientIp = data.clientIp || "";
      ipInfo.value.clientIpSource = data.clientIpSource || "";
      lastKnownClientIp.value = ipInfo.value.clientIp;
      lastKnownClientIpSource.value = ipInfo.value.clientIpSource;

      const cfg = networkConfig.value;
      const result = computeEffectiveNetworkMode(
        window.location.hostname,
        lastKnownClientIp.value,
        lastKnownClientIpSource.value,
        latency.value,
        {
          internalDomains: cfg.internalDomains,
          networkRules: cfg.networkRules,
          forceNetworkMode: cfg.forceNetworkMode,
          latencyThresholdMs: cfg.latencyThresholdMs,
        },
      );
      isLanMode.value = result.isLan;
      store.ipFetchStatus = "success";
    } else {
      ipInfo.value.wanIp = data.ip || "";
      ipInfo.value.lanIp = data.clientIp || "";
      ipInfo.value.location = "未知位置";
      ipInfo.value.clientIp = data.clientIp || "";
      ipInfo.value.clientIpSource = data.clientIpSource || "";
      isLanMode.value = initialIsLanMode;
      store.ipFetchStatus = "error";
    }
    store.isLanModeInited = true;
    updateCache();
  } catch (e) {
    console.error("IP Fetch Error", e);
    ipInfo.value.wanIp = "";
    isLanMode.value = initialIsLanMode;
    store.ipFetchStatus = "error";
    store.isLanModeInited = true;
    updateCache();
  }
};

const updateCache = () => {
  if (ipInfo.value.baiduLatency !== "...") {
    localStorage.setItem(
      `flatnas_ip_cache:${networkScope}`,
      JSON.stringify({
        timestamp: Date.now(),
        data: ipInfo.value,
      }),
    );
  }
};

// --- IP 组件结束 ---

// Visitor Stats
const onlineDuration = ref("00:00:00");
const totalVisitors = ref(0);
const todayVisitors = ref(0);
let onlineTimer: ReturnType<typeof setInterval> | null = null;
let onlineStartTime = 0;
let onlineElapsedMs = 0;

const updateOnlineDuration = () => {
  const elapsed = onlineElapsedMs + (onlineStartTime ? Date.now() - onlineStartTime : 0);
  const diff = Math.floor(elapsed / 1000);
  const h = Math.floor(diff / 3600);
  const m = Math.floor((diff % 3600) / 60);
  const s = diff % 60;
  onlineDuration.value = `${h.toString().padStart(2, "0")}:${m.toString().padStart(2, "0")}:${s.toString().padStart(2, "0")}`;
};

const startOnlineTimer = () => {
  if (onlineTimer) clearInterval(onlineTimer);
  onlineStartTime = Date.now();
  updateOnlineDuration();
  onlineTimer = setInterval(() => {
    updateOnlineDuration();
  }, 5000);
};

const stopOnlineTimer = () => {
  if (onlineStartTime) {
    onlineElapsedMs += Date.now() - onlineStartTime;
    onlineStartTime = 0;
  }
  if (onlineTimer) clearInterval(onlineTimer);
  onlineTimer = null;
};

const handleFooterVisibilityChange = () => {
  if (!store.appConfig.showFooterStats) return;
  if (document.visibilityState === "hidden") stopOnlineTimer();
  else startOnlineTimer();
};

const recordVisit = async () => {
  try {
    const res = await fetch("/api/visitor/track", { method: "POST" });
    const data = await res.json();
    if (data.success) {
      totalVisitors.value = data.totalVisitors;
      todayVisitors.value = data.todayVisitors;
    }
  } catch (e) {
    console.error("Failed to record visit", e);
  }
};

watch(
  () => store.appConfig.showFooterStats,
  (val) => {
    if (val) {
      onlineElapsedMs = 0;
      startOnlineTimer();
      document.addEventListener("visibilitychange", handleFooterVisibilityChange);
      recordVisit();
    } else {
      stopOnlineTimer();
      document.removeEventListener("visibilitychange", handleFooterVisibilityChange);
    }
  },
  { immediate: true },
);

onMounted(() => {
  fetchHitokoto();
  updateHour();
  if (daylightTimer) clearInterval(daylightTimer);
  daylightTimer = setInterval(updateHour, 60 * 1000);
});

onUnmounted(() => {
  if (daylightTimer) clearInterval(daylightTimer);
  if (weatherTimer) clearInterval(weatherTimer);
  stopRain();
});

// Keep the centered desktop search clear of the header title/controls and right-side actions.
const headerRowRef = ref<HTMLElement | null>(null);
const headerLeftGroupRef = ref<HTMLElement | null>(null);
const headerRightGroupRef = ref<HTMLElement | null>(null);
const headerSearchMaxWidth = ref<number | undefined>(undefined);
let headerResizeObserver: ResizeObserver | null = null;

const updateHeaderSearchMaxWidth = () => {
  if (!isHeaderRowLayout.value || isMobile.value) {
    headerSearchMaxWidth.value = undefined;
    return;
  }
  const header = headerRowRef.value;
  const left = headerLeftGroupRef.value;
  const right = headerRightGroupRef.value;
  if (!header || !left || !right) return;
  const hr = header.getBoundingClientRect();
  const lr = left.getBoundingClientRect();
  const rr = right.getBoundingClientRect();
  const center = hr.left + hr.width / 2;
  const clearance = 16;
  const availableHalf = Math.min(center - lr.right - clearance, rr.left - center - clearance);
  const target = isWideLayout.value ? 512 : 256;
  if (!Number.isFinite(availableHalf) || availableHalf <= 0) return;
  headerSearchMaxWidth.value = Math.max(160, Math.min(target, Math.floor(availableHalf * 2)));
};

const bindHeaderLayoutObserver = () => {
  if (typeof ResizeObserver !== "undefined") {
    headerResizeObserver?.disconnect();
    headerResizeObserver = new ResizeObserver(() => updateHeaderSearchMaxWidth());
    for (const el of [headerRowRef.value, headerLeftGroupRef.value, headerRightGroupRef.value]) {
      if (el) headerResizeObserver.observe(el);
    }
  }
  updateHeaderSearchMaxWidth();
};

watch(
  [
    width,
    isHeaderRowLayout,
    isWideLayout,
    sidebarCollapsed,
    isSidebarEnabled,
    () => store.isLogged,
    () => store.appConfig.titleAlign,
  ],
  async () => {
    await nextTick();
    bindHeaderLayoutObserver();
  },
);

onMounted(async () => {
  await nextTick();
  bindHeaderLayoutObserver();
});

onUnmounted(() => {
  headerResizeObserver?.disconnect();
  headerResizeObserver = null;
});
</script>

<template>
  <div class="flatnas-handshake-signal hidden"></div>
  <div
    class="min-h-dvh relative overflow-hidden flex flex-col pt-[env(safe-area-inset-top)]"
    :class="{ 'empire-theme': store.appConfig.empireMode }"
  >
    <!-- Wallpaper Auto-Update Error Toast -->
    <Transition :css="false" @enter="enterFade" @leave="leaveFade">
      <div
        v-if="apiUpdateError"
        class="fixed top-4 left-1/2 -translate-x-1/2 z-[100] bg-red-500/90 text-media px-4 py-2 rounded-xl shadow-lg flex items-center gap-3 text-sm font-medium max-w-[90vw]"
      >
        <svg class="w-5 h-5 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z" />
        </svg>
        <span class="truncate">{{ apiUpdateError }}</span>
        <button
          @click="resetError"
          class="shrink-0 ml-2 w-5 h-5 flex items-center justify-center rounded-lg hover:bg-surface/20 transition-colors"
        >
          ×
        </button>
      </div>
    </Transition>

    <!-- ✨ Global Background Layer -->
    <div class="fixed inset-0 z-0 pointer-events-none select-none">
      <!-- Default Background (Gradient Clouds) -->
      <div
        v-if="!store.appConfig.empireMode && store.appConfig.solidBackgroundColor"
        class="absolute inset-0 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-500"
        :style="{ backgroundColor: store.appConfig.solidBackgroundColor }"
      ></div>
      <div
        v-else-if="!store.appConfig.empireMode"
        class="flatnas-default-bg absolute inset-0 transition-opacity duration-500"
      ></div>

      <!-- Empire Mode Background -->
      <div
        v-if="store.appConfig.empireMode"
        class="absolute inset-0 z-20"
        style="background: radial-gradient(circle at 50% 50%, var(--color-ref-2a2a2a), var(--color-overlay))"
      >
        <div
          class="absolute inset-0 opacity-30"
          :style="{ backgroundImage: `url('${store.getAssetUrl(empireBackgroundUrl)}')` }"
        ></div>
      </div>

      <!-- Desktop Image Layer -->
      <div
        class="absolute inset-[-1.25rem] bg-cover bg-center bg-no-repeat"
        :class="(store.appConfig.enableMobileWallpaper ?? true) ? (isMobile ? 'hidden' : 'block') : 'block'"
        v-if="store.appConfig.background"
        :style="{
          backgroundImage: `url('${store.getAssetUrl(store.appConfig.background)}')`,
          filter: `blur(${store.appConfig.backgroundBlur ?? 0}px)`,
          opacity: isPcBgLoaded ? 1 : 0,
          transition: 'opacity 0.5s ease-in-out, filter 0.3s ease-in-out',
        }"
      ></div>

      <!-- Mobile Image Layer -->
      <div
        class="absolute inset-[-1.25rem] bg-cover bg-center bg-no-repeat" :class="isMobile ? 'block' : 'hidden'"
        v-if="(store.appConfig.enableMobileWallpaper ?? true) && store.appConfig.mobileBackground"
        :style="{
          backgroundImage: `url('${store.getAssetUrl(store.appConfig.mobileBackground)}')`,
          filter: `blur(${store.appConfig.mobileBackgroundBlur ?? 0}px)`,
          opacity: isMobileBgLoaded ? 1 : 0,
          transition: 'opacity 0.5s ease-in-out, filter 0.3s ease-in-out',
        }"
      ></div>

      <!-- 纹理平移图层 -->
      <div
        v-if="showRainEffect"
        class="absolute inset-[-1.25rem] bg-cover bg-center bg-no-repeat pointer-events-none"
        :style="{ backgroundImage: `url('${store.getAssetUrl('/rain-texture.png')}')`, opacity: 0.15 }"
      ></div>

      <!-- 深度雾层 -->
      <div
        v-if="showFogEffect"
        class="absolute inset-0 bg-gradient-to-b from-overlay-30 to-overlay-60 pointer-events-none"
      ></div>

      <canvas
        ref="rainCanvasRef"
        class="absolute inset-0 pointer-events-none transition-opacity"
        :class="showRainEffect ? 'opacity-70' : 'opacity-0'"
      ></canvas>

      <!-- Desktop Mask Layer -->
      <div
        class="absolute inset-0 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300"
        :class="(store.appConfig.enableMobileWallpaper ?? true) ? (isMobile ? 'hidden' : 'block') : 'block'"
        :style="{
          backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${effectiveBackgroundMask} * 100%), transparent)`,
        }"
      ></div>

      <!-- Mobile Mask Layer -->
      <div
        class="absolute inset-0 transition-colors duration-300" :class="isMobile ? 'block' : 'hidden'"
        v-if="store.appConfig.enableMobileWallpaper ?? true"
        :style="{
          backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${effectiveMobileBackgroundMask} * 100%), transparent)`,
        }"
      ></div>
    </div>

    <AppSidebar
      v-if="isSidebarEnabled"
      v-model:collapsed="sidebarCollapsed"
      class="fixed left-0 top-0 z-40 pt-[env(safe-area-inset-top)] pl-[env(safe-area-inset-left)]"
      :class="isMobile && sidebarCollapsed ? 'h-auto' : 'h-full'"
      :onOpenSettings="openSettings"
      :onOpenEdit="openEditOrLogin"
    />

    <div
      class="flex-1 w-full p-3 md:p-8 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] pb-[calc(2rem+env(safe-area-inset-bottom))] md:pb-[calc(2.5rem+env(safe-area-inset-bottom))] relative z-10"
      ref="mainContainerRef"
      :style="{
        backgroundColor:
          store.appConfig.background || store.appConfig.solidBackgroundColor
            ? 'transparent'
            : 'var(--color-surface-muted)',
        '--group-title-color': store.appConfig.groupTitleColor || 'var(--color-media)',
        '--card-bg-color': store.appConfig.cardBgColor || 'transparent',
        '--card-border-color': store.appConfig.cardBorderColor || 'transparent',
        '--card-border-hover-color':
          store.appConfig.cardBorderColor && store.appConfig.cardBorderColor !== 'transparent'
            ? store.appConfig.cardBorderColor
            : store.appConfig.background || store.appConfig.solidBackgroundColor
              ? 'var(--color-media-35)'
              : 'var(--color-ref-0f172a-12)',
        paddingLeft:
          isSidebarEnabled && !isMobile ? (sidebarCollapsed ? '100px' : '288px') : undefined,
      }"
    >
      <div class="mx-auto transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300" :style="{ maxWidth: mainContentMaxWidth }">
        <div
          ref="headerRowRef"
          class="flex flex-col xl:flex-row xl:justify-between items-center gap-3 md:gap-4 xl:gap-6 relative flatnas-header-container"
          :class="isWebPaginationMode ? 'mb-4' : 'mb-4'"
        >
          <div
            ref="headerLeftGroupRef"
            class="flex flex-col sm:flex-row flex-wrap items-center justify-center gap-2 sm:gap-4 max-w-full min-w-0 flex-shrink-0 relative z-[60] transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-500 pointer-events-none"
            :style="{ order: isHeaderRowLayout && store.appConfig.titleAlign === 'right' ? 2 : 0 }"
          >
            <h1
              class="font-bold transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300 whitespace-nowrap pointer-events-none"
              :style="{
                fontSize: store.appConfig.titleSize + 'px',
                color: store.appConfig.titleColor,
                textShadow: store.appConfig.background ? '0 2px 8px var(--color-overlay-50)' : 'none',
              }"
            >
              {{ store.appConfig.customTitle }}
            </h1>
            <div
              class="flex-wrap justify-center items-center bg-surface border border-line shadow-sm rounded-xl p-1 gap-1 min-h-11 max-w-full min-w-0 pointer-events-auto"
              :class="store.appConfig.hideHeaderOnMobile ? 'hidden xl:flex' : 'flex'"
            >
              <button
                v-if="isSidebarEnabled"
                type="button"
                @click="sidebarCollapsed = !sidebarCollapsed"
                :aria-label="sidebarCollapsed ? '展开侧边栏' : '收起侧边栏'"
                :title="sidebarCollapsed ? '展开侧边栏' : '收起侧边栏'"
                class="xl:hidden w-11 h-11 sm:w-8 sm:h-8 rounded-lg bg-surface-raised text-ink-muted hover:bg-line flex items-center justify-center transition-colors"
              >
                <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true" class="w-4 h-4">
                  <path d="M3.75 6.75h16.5M3.75 12h16.5m-16.5 5.25h16.5" />
                </svg>
              </button>
              <button aria-label="打开设置"
                @click="openSettings"
                class="xl:hidden w-11 h-11 sm:w-8 sm:h-8 rounded-lg bg-surface-raised text-ink-muted hover:bg-line flex items-center justify-center transition-colors"
              >
                <svg
                  xmlns="http://www.w3.org/2000/svg"
                  viewBox="0 0 24 24"
                  fill="currentColor"
                  class="w-4 h-4"
                >
                  <path
                    fill-rule="evenodd"
                    d="M11.078 2.25c-.917 0-1.699.663-1.85 1.567l-.091.549a.798.798 0 01-.517.608 7.45 7.45 0 00-.478.198.798.798 0 01-.796-.064l-.453-.324a1.875 1.875 0 00-2.416.2l-.043.044a1.875 1.875 0 00-.204 2.416l.325.454a.798.798 0 01.064.796 7.448 7.448 0 00-.198.478.798.798 0 01-.608.517l-.55.092a1.875 1.875 0 00-1.566 1.849v.044c0 .917.663 1.699 1.567 1.85l.549.091c.281.047.508.25.608.517.06.162.127.321.198.478a.798.798 0 01-.064.796l-.324.453a1.875 1.875 0 00.2 2.416l.044.043a1.875 1.875 0 002.416.204l.454-.325a.798.798 0 01.796-.064c.157.071.316.137.478.198.267.1.47.327.517.608l.092.55c.15.903.932 1.566 1.849 1.566h.044c.917 0 1.699-.663 1.85-1.567l.091-.549a.798.798 0 01.517-.608 7.52 7.52 0 00.478-.198.798.798 0 01.796.064l.453.324a1.875 1.875 0 002.416-.2l.043-.044a1.875 1.875 0 00.204-2.416l-.325-.454a.798.798 0 01-.064-.796c.071-.157.137-.316.198-.478.1-.267.327-.47.608-.517l.55-.092a1.875 1.875 0 001.566-1.849v-.044c0-.917-.663-1.699-1.567-1.85l-.549-.091a.798.798 0 01-.608-.517 7.507 7.507 0 00-.198-.478.798.798 0 01.064-.796l.324-.453a1.875 1.875 0 00-.2-2.416l-.044-.043a1.875 1.875 0 00-2.416-.204l-.454.325a.798.798 0 01-.796.064 7.462 7.462 0 00-.478-.198.798.798 0 01-.517-.608l-.092-.55a1.875 1.875 0 00-1.849-1.566h-.044zM12 15.75a3.75 3.75 0 100-7.5 3.75 3.75 0 000 7.5z"
                    clip-rule="evenodd"
                  />
                </svg>
              </button>
              <button
                v-if="store.isLogged"
                @click="toggleEditMode"
                class="xl:hidden px-2 sm:px-3 h-11 sm:h-8 rounded-lg text-xs font-semibold transition-colors"
                :class="
                  isEditMode
                    ? 'bg-red-500 text-media'
                    : 'bg-surface-raised text-ink-muted hover:bg-line'
                "
              >
                {{ isEditMode ? "完成" : "编辑" }}
              </button>
              <button
                @click="toggleForceMode"
                class="px-2 sm:px-3 h-11 sm:h-8 rounded-lg text-xs font-semibold transition-colors"
                :class="{
                  'bg-surface-raised text-ink-muted hover:bg-line': forceMode === 'auto',
                  'bg-green-100 text-green-600 hover:bg-green-200': forceMode === 'lan',
                  'bg-blue-100 text-blue-600 hover:bg-blue-200': forceMode === 'wan',
                  'bg-yellow-100 text-yellow-700 hover:bg-yellow-200': forceMode === 'latency',
                }"
              >
                {{
                  forceMode === "auto"
                    ? "自动"
                    : forceMode === "lan"
                      ? "强制内网"
                      : forceMode === "wan"
                        ? "强制外网"
                        : "延迟判定"
                }}
              </button>
              <div v-pressable
                class="flex items-center gap-1.5 px-2 sm:px-3 h-11 sm:h-8 rounded-lg text-xs font-medium cursor-pointer hover:bg-surface-raised transition-colors select-none"
                @click="handleNetworkClick"
              >
                <template v-if="isChecking"
                  ><div
                    class="w-2 h-2 border-2 border-line-strong border-t-blue-500 rounded-full animate-spin"
                  ></div
                ></template>
                <template v-else
                  ><div
                    class="w-1.5 h-1.5 rounded-full"
                    :class="effectiveIsLan ? 'bg-green-500' : 'bg-blue-500'"
                  ></div>
                  <span :class="effectiveIsLan ? 'text-green-700' : 'text-blue-700'">{{
                    effectiveIsLan ? "内网" : "外网"
                  }}</span
                  ><span class="text-ink-muted border-l pl-1.5 sm:pl-2 ml-1">{{ latency }}ms</span></template
                >
              </div>
              <button
                @click="handleAuthAction"
                class="px-2 sm:px-3 h-11 sm:h-8 rounded-lg text-xs font-semibold transition-colors"
                :class="[
                  store.isLogged
                    ? 'bg-red-500 text-media hover:bg-red-600'
                    : 'bg-surface-raised text-ink-muted hover:bg-blue-500 hover:text-media',
                ]"
              >
                {{ store.isLogged ? "退出" : "登录" }}
              </button>
            </div>
          </div>

          <div
            v-if="checkVisible(store.widgets.find((w) => w.id === 'w5'))"
            class="w-full xl:absolute xl:left-1/2 xl:-translate-x-1/2 z-50 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300"
            :class="isWideLayout ? 'xl:w-[32rem]' : 'xl:w-64'"
            :style="{ maxWidth: headerSearchMaxWidth !== undefined ? `${headerSearchMaxWidth}px` : undefined }"
          >
            <form
              class="mx-auto shadow-lg hover:shadow-xl transition-shadow rounded-full bg-surface/90 border border-media-40 flex items-center p-0.5 sm:p-1 flatnas-search-form"
              :style="{
                width: '100%',
                height: isMobile ? '48px' : '44px',
                backgroundColor: `color-mix(in srgb, var(--color-media) calc(${searchBgAlpha} * 100%), transparent)`,
                '--flatnas-search-text-color': searchTextColor,
                '--flatnas-search-placeholder-color': searchPlaceholderColor,
              }"
              @submit.prevent="doSearch"
              action="."
            >
              <input
                ref="searchInputRef"
                id="main-search-input"
                name="q"
                v-model="searchText"
                @keyup.enter="doSearch"
                @mousedown.stop
                type="search"
                role="searchbox"
                aria-label="搜索框"
                autocomplete="off"
                enterkeyhint="search"
                inputmode="search"
                class="h-full pl-6 pr-4 rounded-full bg-transparent border-0 outline-none flatnas-search-input"
                :style="{ width: 'calc(100% - 33.75%)' }"
                :placeholder="
                  (engines.find((e) => e.key === effectiveEngine)?.label || '搜索') + ' 搜索...'
                "
              />
              <div class="flex items-center justify-end" :style="{ width: '33.75%' }">
                <select
                  v-model="effectiveEngine"
                  aria-label="搜索引擎"
                  class="h-11 sm:h-[2.125rem] px-3 py-0 bg-transparent rounded-full border border-line focus:border-blue-400 outline-none flatnas-search-select"
                  :style="{ width: 'calc(100%)', fontSize: isMobile ? '16px' : '15px' }"
                  @click.stop
                >
                  <option v-for="e in engines" :key="e.key" :value="e.key">{{ e.label }}</option>
                </select>
              </div>
            </form>
          </div>

          <div
            ref="headerRightGroupRef"
            class="flex gap-1 xl:gap-3 flex-shrink-0 z-10 items-center transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-500 flatnas-handshake-signal absolute left-0 top-0 w-full xl:w-auto xl:static opacity-80 hover:opacity-100 xl:opacity-100 pointer-events-none xl:pointer-events-auto"
            :style="{ order: isHeaderRowLayout && store.appConfig.titleAlign === 'right' ? 0 : 2 }"
          >
            <MiniPlayer
              v-if="checkVisible(store.widgets.find((w) => w.type === 'player'))"
              key="mini-player-static"
              class="mr-auto xl:mr-0 pointer-events-auto"
            />
            <button aria-label="打开设置"
              @click="openSettings"
              class="hidden xl:flex pointer-events-auto rounded-xl text-media items-center justify-center transition-colors w-11 h-11 bg-transparent xl:bg-surface/20 xl:hover:bg-surface/40 border-0 xl:border xl:border-media-20 shadow-none xl:shadow-sm"
            >
              <svg
                xmlns="http://www.w3.org/2000/svg"
                viewBox="0 0 24 24"
                fill="currentColor"
                class="w-6 h-6"
              >
                <path
                  fill-rule="evenodd"
                  d="M11.078 2.25c-.917 0-1.699.663-1.85 1.567l-.091.549a.798.798 0 01-.517.608 7.45 7.45 0 00-.478.198.798.798 0 01-.796-.064l-.453-.324a1.875 1.875 0 00-2.416.2l-.043.044a1.875 1.875 0 00-.204 2.416l.325.454a.798.798 0 01.064.796 7.448 7.448 0 00-.198.478.798.798 0 01-.608.517l-.55.092a1.875 1.875 0 00-1.566 1.849v.044c0 .917.663 1.699 1.567 1.85l.549.091c.281.047.508.25.608.517.06.162.127.321.198.478a.798.798 0 01-.064.796l-.324.453a1.875 1.875 0 00.2 2.416l.044.043a1.875 1.875 0 002.416.204l.454-.325a.798.798 0 01.796-.064c.157.071.316.137.478.198.267.1.47.327.517.608l.092.55c.15.903.932 1.566 1.849 1.566h.044c.917 0 1.699-.663 1.85-1.567l.091-.549a.798.798 0 01.517-.608 7.52 7.52 0 00.478-.198.798.798 0 01.796.064l.453.324a1.875 1.875 0 002.416-.2l.043-.044a1.875 1.875 0 00.204-2.416l-.325-.454a.798.798 0 01-.064-.796c.071-.157.137-.316.198-.478.1-.267.327-.47.608-.517l.55-.092a1.875 1.875 0 001.566-1.849v-.044c0-.917-.663-1.699-1.567-1.85l-.549-.091a.798.798 0 01-.608-.517 7.507 7.507 0 00-.198-.478.798.798 0 01.064-.796l.324-.453a1.875 1.875 0 00-.2-2.416l-.044-.043a1.875 1.875 0 00-2.416-.204l-.454.325a.798.798 0 01-.796.064 7.462 7.462 0 00-.478-.198.798.798 0 01-.517-.608l-.092-.55a1.875 1.875 0 00-1.849-1.566h-.044zM12 15.75a3.75 3.75 0 100-7.5 3.75 3.75 0 000 7.5z"
                  clip-rule="evenodd"
                />
              </svg>
            </button>
            <button
              v-if="store.isLogged"
              @click="toggleEditMode"
              class="hidden xl:block pointer-events-auto rounded-lg text-sm font-medium transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
              :class="
                isEditMode
                  ? 'bg-red-500 text-media px-4 py-2 shadow-sm'
                  : 'bg-transparent text-media-70 hover:text-media xl:bg-surface xl:text-ink-secondary xl:hover:bg-surface-muted px-2 py-1 xl:px-4 xl:py-2 xl:shadow-sm shadow-none'
              "
            >
              {{ isEditMode ? "完成" : "编辑" }}
            </button>
            <button
              v-if="store.isLogged && isEditMode"
              @click="store.saveData(true)"
              :disabled="store.isSaving"
              class="hidden xl:flex pointer-events-auto rounded-lg text-sm font-medium transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] items-center gap-1.5 px-4 py-2"
              :class="
                store.hasUnsavedChanges
                  ? 'bg-amber-500 text-media shadow-sm hover:bg-amber-600'
                  : 'bg-surface/20 text-media-70 hover:bg-surface/30'
              "
              title="保存配置到服务端"
            >
              <span v-if="store.isSaving" class="w-3 h-3 border-2 border-media border-t-transparent rounded-full animate-spin" />
              {{ store.isSaving ? "保存中…" : "保存" }}
            </button>
            <button
              v-if="store.isLogged && isEditMode"
              @click="addDivCardWidget"
              class="hidden xl:flex pointer-events-auto rounded-lg text-sm font-medium transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] bg-blue-500 text-media px-4 py-2 shadow-sm hover:bg-blue-600"
            >
              新建卡片
            </button>
          </div>
        </div>


        <div
          v-if="layoutData.length > 0"
          class="group-container transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
          :style="{ marginBottom: (store.appConfig.groupGap ?? 30) + 'px' }"
        >
          <GridLayout
            v-if="isGridAlive"
            v-model:layout="scaledLayoutData"
            :col-num="widgetColNum * gridScale"
            :row-height="scaledRowHeight"
            :is-draggable="isEditMode && !activeResizeWidgetId"
            :is-resizable="false"
            :vertical-compact="true"
            :use-css-transforms="true"
            :margin="gridMargin"
            @layout-updated="handleScaledLayoutUpdated"
            :class="[
              'text-media select-none transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300',
              activeResizeWidgetId ? 'smooth-size' : '',
            ]"
          >
          <GridItem
            v-for="widget in layoutData"
            :key="widget.i"
            :x="scaleGridValue(widget.x)"
            :y="scaleGridValue(widget.y)"
            :w="scaleGridValue(widget.w)"
            :h="scaleGridValue(widget.h)"
            :i="widget.i"
            :drag-allow-from="isHandheld && isEditMode ? '.widget-drag-handle' : undefined"
            :drag-ignore-from="
              isEditMode
                ? isHandheld
                  ? 'a'
                  : undefined
                : undefined
            "
            class="transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300 relative"
            :class="[
              isEditMode
                ? 'ring-2 ring-blue-400/50 rounded-2xl cursor-move hover:ring-blue-500'
                : '',
              widget.hideOnMobile ? 'hidden md:block' : '',
              activeResizeWidgetId === widget.id ? '!z-[1000]' : '',
              store.appConfig.empireMode && isEmpireCloudWidget(widget.type)
                ? 'empire-cloud-widget'
                : '',
            ]"
          >
            <button
              v-if="isEditMode && widget.type === 'div-card'"
              @click.stop="deleteDivCardWidget(widget.id)"
              class="absolute -top-2 -right-2 w-6 h-6 bg-red-500 text-media rounded-lg flex items-center justify-center shadow-lg z-50 hover:bg-red-600 hover:scale-110 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
            >
              ✕
            </button>
            <button aria-label="调整组件尺寸"
              v-if="isEditMode"
              @click.stop="onWidgetHandleClick(widget)"
              @pointerdown="onWidgetHandlePointerDown"
              @pointermove="onWidgetHandlePointerMove"
              @pointerup="onWidgetHandlePointerUp"
              @pointercancel="onWidgetHandlePointerUp"
              class="widget-drag-handle absolute bottom-2 right-2 w-8 h-8 bg-blue-500 text-media rounded-lg flex items-center justify-center shadow-lg z-50 hover:bg-blue-600 hover:scale-110 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] touch-none"
            >
              <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  stroke-width="2"
                  d="M4 8V4m0 0h4M4 4l5 5m11-1V4m0 0h-4m4 0l-5 5M4 16v4m0 0h4m-4 0l5-5m11 5l-5-5m5 5v-4m0 4h-4"
                ></path>
              </svg>
            </button>

            <SizeSelector
              v-if="isEditMode && activeResizeWidgetId === widget.id"
              :current-col="widget.w || widget.colSpan || 1"
              :current-row="widget.h || widget.rowSpan || (widget.type === 'bookmarks' ? 2 : 1)"
              @select="(size: { colSpan: number; rowSpan: number }) => handleSizeSelect(widget, size)"
            />
            <ClockWidget v-if="widget.type === 'clock'" :widget="widget" />
            <SimpleWeatherWidget v-else-if="widget.type === 'weather'" :widget="widget" />
            <CalendarWidget v-else-if="widget.type === 'calendar'" :widget="widget" />
            <MemoWidget v-else-if="widget.type === 'memo'" :widget="widget" />
            <TodoWidget v-else-if="widget.type === 'todo'" :widget="widget" />
            <MusicWidget v-else-if="widget.type === 'music'" :widget="widget" />
            <CalculatorWidget v-else-if="widget.type === 'calculator'" />
            <div
              v-else-if="widget.type === 'div-card'"
              v-pressable
              @click.stop="handleDivCardClick(widget)"
              @mousedown.right.prevent.stop="handleDivCardContextMenuPointerDown($event, widget)"
              @contextmenu.prevent.stop="handleDivCardContextMenu($event, widget)"
              class="div-card-click-target w-full h-full p-3 rounded-2xl border text-media flex flex-col justify-center items-center text-center relative overflow-hidden group transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300"
              :class="[
                widget.data?.backgroundImage
                  ? 'border-media-20 bg-surface/10'
                  : 'border-transparent bg-transparent',
                store.appConfig.mouseHoverEffect === 'lift'
                  ? 'hover:-translate-y-1 hover:shadow-lg'
                  : store.appConfig.mouseHoverEffect === 'glow'
                    ? 'hover:shadow-[0_0_15px_var(--color-ref-a855f7-50)]'
                    : ''
              ]"
            >
              <!-- ✨ 背景图层 (高斯模糊 + 遮罩) -->
              <div
                v-if="widget.data?.backgroundImage"
                class="absolute inset-0 z-0 pointer-events-none overflow-hidden rounded-[inherit]"
              >
                <div
                  class="absolute inset-0 bg-cover bg-center transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300"
                  :style="{
                    backgroundImage: `url('${store.getAssetUrl(widget.data.backgroundImage)}')`,
                    filter: `blur(${widget.data.backgroundBlur ?? 6}px)`,
                    transform: 'scale(1.1)',
                  }"
                ></div>
                <div
                  class="absolute inset-0"
                  :style="{
                    backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${widget.data.backgroundMask ?? 0.3} * 100%), transparent)`,
                  }"
                ></div>
              </div>

              <!-- Icon -->
              <div
                v-if="widget.data?.icon"
                class="relative flex items-center justify-center flex-shrink-0 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300 z-10 mb-2"
                :style="{
                  width: ((store.appConfig.iconSize || 48) * ((widget.data.iconSize || 100) / 100)) + 'px',
                  height: ((store.appConfig.iconSize || 48) * ((widget.data.iconSize || 100) / 100)) + 'px',
                }"
              >
                <IconShape
                  :shape="store.appConfig.iconShape || 'circle'"
                  :size="((store.appConfig.iconSize || 48) * ((widget.data.iconSize || 100) / 100))"
                  :imgScale="100"
                  :bgClass="
                    widget.data.color &&
                    !widget.data.color.includes('sky') &&
                    widget.data.color !== TOKEN_COLORS.black &&
                    widget.data.color !== 'bg-overlay'
                      ? widget.data.color
                      : 'bg-surface'
                  "
                  :icon="processIcon(widget.data.icon)"
                  class="w-full h-full"
                  :class="widget.data.backgroundImage ? 'drop-shadow-lg' : ''"
                />
              </div>

              <div
                class="text-sm font-semibold tracking-wide relative z-10 truncate w-full px-2"
                :style="{
                  color: widget.data?.titleColor || 'var(--color-media)',
                  textShadow: widget.data?.backgroundImage ? '0 2px 4px var(--color-overlay-80)' : 'none',
                }"
              >
                {{ widget.data?.title || "div 卡片" }}
              </div>

              <div
                v-if="!widget.data?.url && !widget.data?.lanUrl && !widget.data?.icon"
                class="text-xs opacity-70 mt-1 relative z-10"
              >
                请在编辑模式下右键添加项目
              </div>
            </div>
            <div
              v-else-if="widget.type === 'ip'"
              class="w-full h-full p-3 rounded-2xl border border-media-10 flex flex-col items-center transition-colors text-center text-media"
              :style="{
                backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${Math.min(0.85, Math.max(0.15, widget.opacity ?? 0.35))} * 100%), transparent)`,
                color: 'var(--color-media)',
              }"
            >
              <div
                v-if="ipInfo.location && ipInfo.location !== '未知位置'"
                class="text-[1.1875rem] font-medium sm:font-bold w-full truncate flex-1 flex items-center justify-center -mt-px"
                :title="ipInfo.location"
              >
                {{ formattedLocation }}
              </div>
              <div v-if="hasWanIp" class="flex items-center justify-center gap-2 w-full flex-1">
                <span class="text-[0.75rem] opacity-70 uppercase">外网</span>
                <button
                  class="max-w-full font-mono font-medium sm:font-bold leading-tight text-center select-text break-all hover:opacity-90 transition-opacity text-xl"
                  type="button"
                  title="点击复制外网 IP"
                  @click.stop="copyToClipboard(ipInfo.wanIp)"
                >
                  {{ ipInfo.wanIp }}
                </button>
              </div>
              <div v-if="hasLanIp" class="flex items-center justify-center gap-2 w-full flex-1">
                <span class="text-xs opacity-50 uppercase">内网</span>
                <button
                  class="max-w-full font-mono font-medium leading-tight text-center select-text break-all opacity-70 hover:opacity-90 transition-opacity text-sm"
                  type="button"
                  title="点击复制内网 IP"
                  @click.stop="copyToClipboard(ipInfo.lanIp)"
                >
                  {{ ipInfo.lanIp }}
                </button>
              </div>
              <div v-if="!hasWanIp && !hasLanIp" class="flex items-center justify-center gap-2 w-full flex-1">
                <span class="text-2xl font-mono">{{ displayIp }}</span>
              </div>

              <div class="flex items-center justify-center gap-2 w-full flex-1">
                <span class="text-[0.75rem] opacity-70 uppercase">PING测试</span>
                <div
                  class="text-base font-mono font-medium text-media-90 bg-surface/20 border border-media-20 px-2 py-0.5 rounded"
                >
                  {{ ipInfo.baiduLatency }}
                </div>
                <button
                  @click="fetchIp(true)"
                  class="text-[0.75rem] text-media-80 bg-surface/20 px-2.5 py-0.5 rounded hover:bg-surface/30 transition-colors"
                >
                  刷新
                </button>
              </div>

              <div v-if="copiedToast" class="text-xs opacity-80 -mt-1">
                {{ copiedToast }}
              </div>
            </div>
            <CountdownWidget v-else-if="widget.type === 'countdown'" :widget="widget" />
            <CountUpWidget v-else-if="widget.type === 'countup'" :widget="widget" />
            <IframeWidget
              v-else-if="widget.type === 'iframe'"
              :widget="widget"
              :is-lan-mode="effectiveIsLan"
              :is-edit-mode="isEditMode"
            />
            <BookmarkWidget v-else-if="widget.type === 'bookmarks'" :widget="widget" />
            <HotWidget v-else-if="widget.type === 'hot'" :widget="widget" :is-edit-mode="isEditMode" />
            <ClockWeatherWidget v-else-if="widget.type === 'clockweather'" :widget="widget" />
            <AmapWeatherWidget v-else-if="widget.type === 'amap-weather'" :widget="widget" />
            <RssWidget v-else-if="widget.type === 'rss'" :widget="widget" />
            <DockerWidget
              v-else-if="widget.type === 'docker'"
              :widget="widget"
              variant="caps"
            />
            <SystemStatusWidget v-else-if="widget.type === 'system-status'" :widget="widget" />
            <CustomCssWidget v-else-if="widget.type === 'custom-css'" :widget="widget" />
            <FileTransferWidget v-else-if="widget.type === 'file-transfer'" :widget="widget" />
            <GalleryWidget v-else-if="widget.type === 'gallery'" :widget="widget" />
            <BooksWidget v-else-if="widget.type === 'books'" :widget="widget" />
          </GridItem>
        </GridLayout>
        </div>

        <!-- 分组翻页条：在组件卡片网格与分组图标之间，滚过时吸顶 -->
        <div
          v-if="isWebPaginationMode && displayGroups.length > 0"
          ref="pagerSlotRef"
          class="flatnas-group-pager-slot"
        >
          <div ref="pagerElRef" class="flatnas-group-pager" :class="{ 'is-stuck': pagerStuck }">
          <VueDraggable
            v-model="store.groups"
            class="flex min-w-0 flex-1 items-center gap-1 overflow-x-auto scrollbar-hide py-0.5"
            :group="{ name: 'pagination-groups', pull: false, put: false }"
            :sort="isEditMode && !searchText"
            :disabled="!isEditMode || !!searchText"
            @end="() => store.markDirty()"
          >
            <button
              v-for="group in displayGroups"
              :key="group.id"
              type="button"
              class="shrink-0 h-9 px-3 rounded-lg text-sm font-medium transition-colors border border-transparent text-media-75 hover:bg-surface/12 hover:text-media-90 active:bg-surface/20 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-media-35"
              :class="[
                activePaginationGroupId === group.id ? 'bg-surface/20 border-media-35 text-media' : '',
                paginationPreviewId === group.id
                  ? 'border-dashed border-media-40 bg-surface/10 text-media-90'
                  : '',
              ]"
              @click="selectPaginationGroup(group.id)"
            >
              {{ group.title }}
            </button>
          </VueDraggable>

          <span class="shrink-0 px-1 font-mono text-xs font-semibold text-media-55">
            {{ paginationPosition }} / {{ displayGroups.length }}
          </span>
          <button
            type="button"
            class="flatnas-pager-arrow"
            aria-label="上一组"
            @click="movePaginationGroup(-1)"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M15 18l-6-6 6-6" />
            </svg>
          </button>
          <button
            type="button"
            class="flatnas-pager-arrow"
            aria-label="下一组"
            @click="movePaginationGroup(1)"
          >
            <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M9 18l6-6-6-6" />
            </svg>
          </button>
          </div>
        </div>

        <Transition :css="false" @enter="enterFade" @leave="leaveFade">
          <div v-if="store.isLogged && isEditMode" class="flex justify-center mb-4 gap-4">
            <button
              data-testid="add-group-btn"
              @click="store.addGroup"
              class="bg-surface/10 hover:bg-surface/20 text-media border border-media-20 px-6 py-2 rounded-lg font-bold transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] flex items-center gap-2 shadow-lg"
            >
              新建分组
            </button>
          </div>
        </Transition>

        <div
          ref="paginationDeckRef"
          :class="isWebPaginationMode ? 'overflow-hidden' : ''"
          :style="isWebPaginationMode && deckHeight ? { height: deckHeight } : undefined"
        >
        <VueDraggable
          :model-value="store.groups"
          handle=".group-handle"
          :move="checkMove"
          :animation="300"
          :forceFallback="true"
          :disabled="!isEditMode || isWebPaginationMode"
          @end="onGroupDragEnd"
          ref="paginationGroupsRef"
          :class="
            isWebPaginationMode
              ? 'flex flex-row items-start pb-6'
              : 'pb-20 flex flex-col transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]'
          "
          :style="isWebPaginationMode ? undefined : { gap: (store.appConfig.groupGap ?? 30) + 'px' }"
        >
          <div
            v-for="(group, gi) in displayGroups"
            :key="group.id"
            :class="
              isWebPaginationMode ? 'group-container shrink-0 min-w-0 w-full' : 'group-container'
            "
            :id="'group-' + group.id"
            :data-group-index="gi"
          >
            <div
              class="flex items-center gap-3 mb-2 group-header relative transition-opacity duration-200"
              :class="{ 'opacity-0 hover:opacity-100': group.autoHideTitle }"
            >
              <div
                v-if="isEditMode"
                class="group-handle cursor-move text-media-50 hover:text-media p-1 select-none text-xl"
              >
                ⋮⋮
              </div>
              <h2
                class="text-xl font-bold shadow-text px-2 rounded transition-colors outline-none"
                :style="{
                  color:
                    group.titleColor ||
                    store.appConfig.groupTitleColor ||
                    'var(--group-title-color)',
                }"
              >
                {{ group.title }}
              </h2>

              <div class="flex items-center gap-2">
                <button
                  v-if="store.isLogged"
                  @click="openAddModal(group.id)"
                  class="w-7 h-7 rounded-lg bg-surface/10 hover:bg-surface/30 text-media flex items-center justify-center transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] shadow-sm border border-media-10"
                  title="添加卡片"
                >
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    class="h-4 w-4"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      stroke-width="2"
                      d="M12 4v16m8-8H4"
                    />
                  </svg>
                </button>

                <button
                  v-if="store.isLogged"
                  @click.stop="toggleGroupSettings(group.id)"
                  class="w-7 h-7 rounded-lg bg-surface/10 hover:bg-surface/30 text-media flex items-center justify-center transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] shadow-sm border border-media-10"
                  title="分组设置"
                >
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    class="h-4 w-4"
                    fill="none"
                    viewBox="0 0 24 24"
                    stroke="currentColor"
                  >
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      stroke-width="2"
                      d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"
                    />
                    <path
                      stroke-linecap="round"
                      stroke-linejoin="round"
                      stroke-width="2"
                      d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"
                    />
                  </svg>
                </button>

                <button
                  v-if="store.isLogged && isEditMode"
                  @click="openGroupDeleteConfirm(group.id)"
                  class="w-7 h-7 rounded-lg bg-surface/10 hover:bg-red-500 hover:text-media text-media-50 flex items-center justify-center transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] shadow-sm border border-media-10"
                  title="删除分组"
                >
                  <svg
                    xmlns="http://www.w3.org/2000/svg"
                    class="h-3.5 w-3.5"
                    viewBox="0 0 20 20"
                    fill="currentColor"
                  >
                    <path
                      fill-rule="evenodd"
                      d="M9 2a1 1 0 00-.894.553L7.382 4H4a1 1 0 000 2v10a2 2 0 002 2h8a2 2 0 002-2V6a1 1 0 100-2h-3.382l-.724-1.447A1 1 0 0011 2H9zM7 8a1 1 0 012 0v6a1 1 0 11-2 0V8zm5-1a1 1 0 00-1 1v6a1 1 0 102 0V8a1 1 0 00-1-1z"
                      clip-rule="evenodd"
                    />
                  </svg>
                </button>
              </div>

              <span
                v-if="group.preset"
                class="text-xs bg-yellow-100 text-yellow-700 px-2 py-0.5 rounded border border-yellow-200"
              >
                预设
              </span>
            </div>

            <VueDraggable
              :model-value="group.items"
              @update:model-value="(newItems: NavItem[]) => onGroupItemsChange(group.id, newItems)"
              @end="() => store.markDirty()"
              group="apps"
              :animation="200"
              :forceFallback="true"
              :disabled="!isEditMode || !!searchText"
              class="grid transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300 min-h-[6.25rem] rounded-xl"
              :class="
                isEditMode ? 'bg-surface/5 border-2 border-dashed border-media-20 p-2 md:p-4' : ''
              "
              :style="{
                gap: getLayoutConfig(group).gap + 'px',
                gridTemplateColumns: `repeat(auto-fill, minmax(${getLayoutConfig(group).minWidth}px, 1fr))`,
              }"
              ghostClass="ghost"
            >
              <div
                v-for="item in group.items"
                :key="item.id"
                v-pressable
                @click="handleCardClick(item)"
                @mousedown.right.prevent.stop="handleContextMenuPointerDown($event, item, group.id)"
                @contextmenu.prevent.stop="handleContextMenu($event, item, group.id)"
                @pointerdown="(e) => onCardPointerDown(e, item, group.id)"
                @pointermove="onCardPointerMove"
                @pointerup="onCardPointerUp"
                @pointercancel="onCardPointerUp"
                @touchstart="(e) => onCardTouchStart(e, item, group.id)"
                @touchmove="onCardTouchMove"
                @touchend="onCardTouchEnd"
                @touchcancel="onCardTouchEnd"
                class="card-item flex items-center justify-center cursor-pointer transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] select-none relative group hover:z-[999]"
                :class="[
                  item.containerId && isUpdating.has(item.containerId)
                    ? 'opacity-50 pointer-events-none !cursor-not-allowed animate-pulse ring-2 ring-yellow-400'
                    : '',
                  isEditMode ? 'animate-pulse cursor-move ring-2 ring-blue-400' : '',
                  (group.cardLayout || store.appConfig.cardLayout) === 'horizontal'
                    ? 'flex-row px-4 py-3 gap-3 justify-start'
                    : 'flex-col justify-center',
                  (group.iconShape || store.appConfig.iconShape) === 'circle'
                    ? 'rounded-2xl'
                    : (group.iconShape || store.appConfig.iconShape) === 'rounded'
                      ? 'rounded-2xl'
                      : (group.iconShape || store.appConfig.iconShape) === 'leaf'
                        ? 'rounded-tl-3xl rounded-br-3xl rounded-tr-md rounded-bl-md'
                        : 'rounded-lg',
                  (group.showCardBackground ?? store.appConfig.showCardBackground) === false
                    ? ''
                    : 'border',
                  store.appConfig.mouseHoverEffect === 'lift'
                    ? 'hover:-translate-y-1 hover:shadow-lg'
                    : store.appConfig.mouseHoverEffect === 'glow'
                      ? 'hover:shadow-[0_0_15px_var(--color-ref-a855f7-50)]'
                      : store.appConfig.mouseHoverEffect === 'none'
                        ? ''
                        : 'hover:scale-105 active:scale-95',
                ]"
                :style="{
                  height: getLayoutConfig(group).height + 'px',
                  backgroundColor:
                    (group.showCardBackground ?? store.appConfig.showCardBackground) === false
                      ? 'transparent'
                      : group.cardBgColor || store.appConfig.cardBgColor || 'var(--card-bg-color)',
                  borderColor:
                    (group.showCardBackground ?? store.appConfig.showCardBackground) === false
                      ? 'transparent'
                      : 'var(--card-border-color)',
                }"
              >
                <!-- ✨ 背景图层 (高斯模糊 + 遮罩) -->
                <div
                  v-if="item.backgroundImage || group.backgroundImage"
                  class="absolute inset-0 z-0 pointer-events-none overflow-hidden rounded-[inherit]"
                >
                  <div
                    class="absolute inset-0 bg-cover bg-center transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300"
                    :style="{
                      backgroundImage: `url('${store.getAssetUrl(item.backgroundImage || group.backgroundImage)}')`,
                      filter: `blur(${item.backgroundImage ? (item.backgroundBlur ?? 6) : (group.backgroundBlur ?? 6)}px)`,
                      transform: 'scale(1.1)',
                    }"
                  ></div>
                  <div
                    class="absolute inset-0"
                    :style="{
                      backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${item.backgroundImage ? (item.backgroundMask ?? 0.3) : (group.backgroundMask ?? 0.3)} * 100%), transparent)`,
                    }"
                  ></div>
                </div>

                <!-- Docker Stats Background Bars -->
                <div
                  v-if="getContainerStatus(item)"
                  class="absolute inset-0 z-0 pointer-events-none overflow-hidden rounded-[inherit]"
                >
                  <!-- Update Dot (Top Left) -->
                  <div
                    v-if="
                      getContainerStatus(item)?.hasUpdate &&
                      (!item.containerId || !isUpdating.has(item.containerId))
                    "
                    class="absolute top-1.5 left-1.5 w-2.5 h-2.5 rounded-full bg-red-500 z-50 shadow-[0_0_4px_var(--color-ref-ef4444-80)] border border-media-40 animate-pulse"
                    title="Container Image Update Available"
                  ></div>

                  <!-- Updating Indicator -->
                  <div
                    v-if="item.containerId && isUpdating.has(item.containerId)"
                    class="absolute inset-0 z-[60] flex items-center justify-center bg-overlay-10"
                  >
                    <div
                      class="animate-spin w-8 h-8 border-4 border-yellow-400 border-t-transparent rounded-full"
                    ></div>
                  </div>

                  <!-- CPU Bar (Top, Right to Left) -->
                  <div class="absolute top-0 right-0 w-full h-1/2 bg-transparent opacity-20">
                    <div
                      class="absolute top-0 right-0 h-full bg-blue-500 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-1000 ease-out"
                      :style="{
                        width:
                          Math.min(
                            100,
                            Math.max(0, getContainerStatus(item)?.stats?.cpuPercent || 0),
                          ) + '%',
                      }"
                    ></div>
                  </div>
                  <!-- CPU Label -->
                  <div class="absolute top-1 right-4 opacity-40 select-none z-10">
                    <svg
                      class="w-8 h-8"
                      viewBox="0 0 1024 1024"
                      version="1.1"
                      xmlns="http://www.w3.org/2000/svg"
                      p-id="8931"
                    >
                      <path
                        d="M719.768116 237.449275H304.231884a59.362319 59.362319 0 0 0-59.362319 59.362319v415.536232a59.362319 59.362319 0 0 0 59.362319 59.362319h415.536232a59.362319 59.362319 0 0 0 59.362319-59.362319V296.811594a59.362319 59.362319 0 0 0-59.362319-59.362319z m0 474.898551H304.231884V296.811594h415.536232v415.536232z m267.130435-237.449275a29.681159 29.681159 0 0 0 0-59.362319h-103.884058v-89.043478h103.884058a29.681159 29.681159 0 0 0 0-59.362319h-103.884058v-50.265044A78.313739 78.313739 0 0 0 801.391304 133.565217H764.289855V29.681159a29.681159 29.681159 0 0 0-59.362319 0v103.884058h-89.043478V29.681159a29.681159 29.681159 0 0 0-59.362319 0v103.884058h-89.043478V29.681159a29.681159 29.681159 0 0 0-59.362319 0v103.884058h-37.101449C173.516058 133.565217 126.144928 167.698551 126.144928 216.865391V267.130435H37.101449a29.681159 29.681159 0 0 0 0 59.362319h89.043479v89.043478H37.101449a29.681159 29.681159 0 0 0 0 59.362319h89.043479v89.043478H37.101449a29.681159 29.681159 0 0 0 0 59.362319h89.043479v89.043478H37.101449a29.681159 29.681159 0 0 0 0 59.362319h89.043479v23.937855A100.826899 100.826899 0 0 0 222.608696 890.434783H259.710145v103.884058a29.681159 29.681159 0 0 0 59.362319 0v-103.884058h89.043478v103.884058a29.681159 29.681159 0 0 0 59.362319 0v-103.884058h89.043478v103.884058a29.681159 29.681159 0 0 0 59.362319 0v-103.884058h37.101449c49.092638 0 81.623188-45.694145 81.623189-94.786783V771.710145h103.884058a29.681159 29.681159 0 0 0 0-59.362319h-103.884058v-89.043478h103.884058a29.681159 29.681159 0 0 0 0-59.362319h-103.884058v-89.043478h103.884058zM823.652174 801.391304a29.681159 29.681159 0 0 1-29.68116 29.68116H215.188406a29.681159 29.681159 0 0 1-29.68116-29.68116V222.608696a29.681159 29.681159 0 0 1 29.68116-29.68116h578.782608a29.681159 29.681159 0 0 1 29.68116 29.68116v578.782608z"
                        fill="var(--color-ref-465975)"
                        p-id="8932"
                      ></path>
                    </svg>
                  </div>

                  <!-- Memory Bar (Bottom, Left to Right) -->
                  <div class="absolute bottom-0 left-0 w-full h-1/2 bg-transparent opacity-20">
                    <div
                      class="absolute top-0 left-0 h-full bg-green-500 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-1000 ease-out"
                      :style="{
                        width:
                          Math.min(
                            100,
                            Math.max(0, getContainerStatus(item)?.stats?.memPercent || 0),
                          ) + '%',
                      }"
                    ></div>
                  </div>
                  <!-- MEM Label -->
                  <div
                    class="absolute bottom-1 left-1/2 -translate-x-1/2 opacity-40 select-none z-10"
                  >
                    <svg
                      class="w-8 h-8"
                      viewBox="0 0 1024 1024"
                      version="1.1"
                      xmlns="http://www.w3.org/2000/svg"
                      p-id="4800"
                    >
                      <path
                        d="M85.333333 213.333333a42.666667 42.666667 0 0 0-42.666666 42.666667v384a42.666667 42.666667 0 0 0 42.666666 42.666667v85.333333a42.666667 42.666667 0 0 0 42.666667 42.666667h316.330667l42.666666-42.666667h50.005334l42.666666 42.666667H896a42.666667 42.666667 0 0 0 42.666667-42.666667v-85.333333a42.666667 42.666667 0 0 0 42.666666-42.666667V256a42.666667 42.666667 0 0 0-42.666666-42.666667H85.333333z m768 469.333334v42.666666h-238.336l-42.666666-42.666666H853.333333z m-401.664 0l-42.666666 42.666666H170.666667v-42.666666h281.002666zM128 597.333333V298.666667h768v298.666666H128z m85.333333-213.333333h85.333334v128H213.333333V384z m256 0H384v128h85.333333V384z m85.333334 0h85.333333v128h-85.333333V384z m256 0h-85.333334v128h85.333334V384z"
                        fill="var(--color-ref-465975)"
                        p-id="4801"
                      ></path>
                    </svg>
                  </div>
                </div>

                <div
                  v-if="isEditMode && item.isPublic"
                  class="absolute bottom-1 right-1 text-xs bg-green-100 text-green-700 px-1.5 py-0.5 rounded border border-green-200 z-20"
                >
                  公开
                </div>

                <div
                  class="relative flex items-center justify-center flex-shrink-0 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300 relative z-10"
                  v-if="(group.iconShape || store.appConfig.iconShape) !== 'hidden'"
                  :style="{
                    width: getLayoutConfig(group).iconSize + 'px',
                    height: getLayoutConfig(group).iconSize + 'px',
                  }"
                >
                  <div
                    class="absolute inset-0 overflow-hidden flex items-center justify-center rounded-[inherit]"
                  >
                    <IconShape
                      :shape="group.iconShape || store.appConfig.iconShape"
                      :size="getLayoutConfig(group).iconSize"
                      :imgScale="item.iconSize"
                      :bgClass="
                        item.color &&
                        !item.color.includes('sky') &&
                        item.color !== TOKEN_COLORS.black &&
                        item.color !== 'bg-overlay'
                          ? item.color
                          : 'bg-surface'
                      "
                      :icon="processIcon(item.icon || '')"
                      class="transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300 relative z-10 w-full h-full"
                      :class="item.backgroundImage || group.backgroundImage ? 'drop-shadow-lg' : ''"
                    />
                  </div>

                  <!-- Container Status Indicator -->
                  <div
                    v-if="getContainerStatus(item)"
                    class="absolute -bottom-1 -right-1 w-3 h-3 rounded-full border-2 border-media z-20"
                    :class="
                      getContainerStatus(item)?.state === 'running' ? 'bg-green-500' : 'bg-ink-faint'
                    "
                    :title="getContainerStatus(item)?.state"
                  ></div>

                  <!-- Backup Url Badges -->
                  <!-- 外网备用地址 (左上角, 蓝色) -->
                  <div
                    v-if="item.backupUrls && item.backupUrls.length > 0"
                    class="absolute -top-1 -left-4 z-20 flex flex-col gap-0.5 pointer-events-auto"
                  >
                    <div v-pressable
                      v-for="(url, idx) in item.backupUrls"
                      :key="'wan-' + idx"
                      @click.stop="openBackupUrl(url)"
                      class="group flex h-11 w-11 shrink-0 cursor-pointer items-center justify-center"
                      :style="{
                        margin: `-${(44 - Math.max(16, getLayoutConfig(group).iconSize * 0.22)) / 2}px`,
                      }"
                      :title="
                        typeof url === 'string' ? '外网: ' + url : url.name || '外网: ' + url.url
                      "
                    >
                      <span
                        class="flex items-center justify-center rounded-full bg-blue-600 text-media font-sans font-bold transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] shadow-sm border border-media-50 group-hover:scale-110 group-hover:bg-blue-500"
                        :style="{
                          width: Math.max(16, getLayoutConfig(group).iconSize * 0.22) + 'px',
                          height: Math.max(16, getLayoutConfig(group).iconSize * 0.22) + 'px',
                          fontSize: Math.max(10, getLayoutConfig(group).iconSize * 0.14) + 'px',
                          lineHeight: 1,
                        }"
                      >{{ idx + 1 }}</span>
                    </div>
                  </div>

                  <!-- 内网备用地址 (右上角, 绿色) -->
                  <div
                    v-if="item.backupLanUrls && item.backupLanUrls.length > 0"
                    class="absolute -top-1 -right-4 z-20 flex flex-col gap-0.5 pointer-events-auto"
                  >
                    <div v-pressable
                      v-for="(url, idx) in item.backupLanUrls"
                      :key="'lan-' + idx"
                      @click.stop="openBackupUrl(url)"
                      class="group flex h-11 w-11 shrink-0 cursor-pointer items-center justify-center"
                      :style="{
                        margin: `-${(44 - Math.max(16, getLayoutConfig(group).iconSize * 0.22)) / 2}px`,
                      }"
                      :title="
                        typeof url === 'string' ? '内网: ' + url : url.name || '内网: ' + url.url
                      "
                    >
                      <span
                        class="flex items-center justify-center rounded-full bg-green-600 text-media font-sans font-bold transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] shadow-sm border border-media-50 group-hover:scale-110 group-hover:bg-green-500"
                        :style="{
                          width: Math.max(16, getLayoutConfig(group).iconSize * 0.22) + 'px',
                          height: Math.max(16, getLayoutConfig(group).iconSize * 0.22) + 'px',
                          fontSize: Math.max(10, getLayoutConfig(group).iconSize * 0.14) + 'px',
                          lineHeight: 1,
                        }"
                      >{{ idx + 1 }}</span>
                    </div>
                  </div>
                </div>

                <!-- Horizontal Mode: 3-Line Custom Text -->
                <div
                  v-if="(group.cardLayout || store.appConfig.cardLayout) === 'horizontal'"
                  class="flex-1 flex flex-col h-full justify-center gap-0.5 overflow-hidden relative z-10"
                >
                  <!-- Line 1 (Top) -->
                  <div
                    :class="[
                      !item.description1 && !item.description2 && !item.description3
                        ? 'text-left'
                        : 'text-xs',
                      'truncate font-medium leading-tight flex justify-between items-center',
                    ]"
                    :style="{
                      color:
                        item.titleColor ||
                        (item.backgroundImage || group.backgroundImage
                          ? 'var(--color-media)'
                          : group.cardTitleColor || store.appConfig.cardTitleColor || 'var(--color-preview-900)'),
                      fontSize: group.cardTitleSize ? group.cardTitleSize + 'px' : undefined,
                      textShadow:
                        item.backgroundImage || group.backgroundImage
                          ? '0 1px 2px var(--color-overlay-80)'
                          : 'none',
                      opacity:
                        item.description1 || (!item.description2 && !item.description3) ? 1 : 0.5,
                    }"
                  >
                    <span class="truncate flex-1">{{ item.description1 || item.title }}</span>
                  </div>

                  <!-- Docker Stats Info -->
                  <div
                    v-if="getContainerStatus(item)"
                    class="flex flex-col gap-0.5 text-xs mt-0.5 w-full opacity-90 leading-none font-mono"
                    :style="{
                      color:
                        item.titleColor ||
                        (item.backgroundImage || group.backgroundImage
                          ? 'var(--color-media)'
                          : group.cardTitleColor || store.appConfig.cardTitleColor || 'var(--color-preview-700)'),
                      textShadow:
                        item.backgroundImage || group.backgroundImage
                          ? '0 1px 2px var(--color-overlay-80)'
                          : 'none',
                    }"
                  >
                    <div class="flex justify-between items-center" title="Network I/O (RX/TX)">
                      <span class="font-bold opacity-70">NET</span>
                      <span class="font-mono truncate ml-1">
                        <template v-if="getContainerStatus(item)?.stats">
                          ↓{{ formatBytes(getContainerStatus(item)?.stats?.netIO?.rx || 0, 0) }}/s
                        </template>
                        <template v-else>--</template>
                      </span>
                    </div>
                    <div class="flex justify-between items-center" title="Block I/O (Read/Write)">
                      <span class="font-bold opacity-70">IO</span>
                      <span class="font-mono truncate ml-1">
                        <template v-if="getContainerStatus(item)?.stats">
                          R{{
                            formatBytes(getContainerStatus(item)?.stats?.blockIO?.read || 0, 0)
                          }}/s
                        </template>
                        <template v-else>--</template>
                      </span>
                    </div>
                  </div>

                  <!-- Line 2 (Middle) -->
                  <div
                    class="text-xs truncate leading-tight opacity-80"
                    :style="{
                      color:
                        item.backgroundImage || group.backgroundImage
                          ? 'var(--color-preview-200)'
                          : group.cardTitleColor || store.appConfig.cardTitleColor || 'var(--color-preview-600)',
                      textShadow:
                        item.backgroundImage || group.backgroundImage
                          ? '0 1px 2px var(--color-overlay-80)'
                          : 'none',
                    }"
                  >
                    {{ item.description2 || "" }}
                  </div>

                  <!-- Line 3 (Bottom) -->
                  <div
                    class="text-xs truncate leading-tight opacity-70"
                    :style="{
                      color:
                        item.backgroundImage || group.backgroundImage
                          ? 'var(--color-preview-300)'
                          : group.cardTitleColor || store.appConfig.cardTitleColor || 'var(--color-preview-500)',
                      textShadow:
                        item.backgroundImage || group.backgroundImage
                          ? '0 1px 2px var(--color-overlay-80)'
                          : 'none',
                    }"
                  >
                    {{ item.description3 || "" }}
                  </div>
                </div>

                <!-- Vertical Mode: Standard Title -->
                <span
                  v-else
                  class="font-medium truncate relative z-10"
                  :class="'text-center px-2 w-full'"
                  :style="{
                    color:
                      item.titleColor ||
                      (item.backgroundImage || group.backgroundImage
                        ? 'var(--color-media)'
                        : group.cardTitleColor || store.appConfig.cardTitleColor || 'var(--color-preview-900)'),
                    fontSize: group.cardTitleSize ? group.cardTitleSize + 'px' : undefined,
                    textShadow:
                      item.backgroundImage || group.backgroundImage
                        ? '0 2px 4px var(--color-overlay-80)'
                        : 'none',
                  }"
                >
                  {{ item.title }}
                </span>
              </div>
            </VueDraggable>
          </div>
        </VueDraggable>
        </div>
      </div>
    </div>

    <!-- Footer -->
    <footer
      class="w-full z-10 relative shrink-0 px-4 md:px-8 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] flex items-center pb-[env(safe-area-inset-bottom)]"
      :class="[
        !store.appConfig.footerHeight ? 'pt-6' : '',
        isMobile
          ? 'pb-[calc(6rem+env(safe-area-inset-bottom))]'
          : !store.appConfig.footerHeight
            ? 'pb-[calc(1.5rem+env(safe-area-inset-bottom))]'
            : '',
      ]"
      :style="{
        height: store.appConfig.footerHeight ? store.appConfig.footerHeight + 'px' : 'auto',
        marginBottom: (store.appConfig.footerMarginBottom || 0) + 'px',
      }"
    >
      <div
        class="mx-auto flex justify-between items-center w-full"
        :class="[
          { 'flex-col gap-4': isMobile },
          footerOnSurfaceCard
            ? 'rounded-2xl border border-line bg-surface/85 px-4 py-4 shadow-sm'
            : '',
        ]"
        :style="{
          maxWidth: (store.appConfig.footerWidth || 1280) + 'px',
          fontSize: (store.appConfig.footerFontSize || 12) + 'px',
        }"
      >
        <!-- Left: Visitor Stats -->
        <div
          class="flex-1 min-w-0 flex flex-wrap items-center justify-start gap-4"
          :class="{ '!justify-center order-last': isMobile }"
        >

          <div
            v-if="store.appConfig.showFooterStats"
            class="flex flex-wrap gap-4 select-none"
            :class="store.appConfig.background && !footerOnSurfaceCard ? 'text-media shadow-text' : 'text-ink-secondary'"
          >
            <div class="flex flex-col gap-1">
              <span>{{ $t('footer.visitorStats') }}</span>
              <span class="font-mono">{{ totalVisitors }}</span>
            </div>
            <div class="w-px bg-current opacity-30"></div>
            <div class="flex flex-col gap-1">
              <span>{{ $t('footer.todayVisitors') }}</span>
              <span class="font-mono">{{ todayVisitors }}</span>
            </div>
            <div class="w-px bg-current opacity-30"></div>
            <div class="flex flex-col gap-1">
              <span>{{ $t('footer.onlineDuration') }}</span>
              <span class="font-mono">{{ onlineDuration }}</span>
            </div>
          </div>
        </div>

        <!-- Center: Custom HTML -->
        <div class="flex-1 min-w-0 flex flex-wrap justify-center px-4">
          <div
            v-if="store.appConfig.footerHtml"
            v-html="sanitizedFooterHtml"
            class="text-center"
            :class="store.appConfig.background && !footerOnSurfaceCard ? 'text-media shadow-text' : 'text-ink-secondary'"
          ></div>
        </div>

        <!-- Right: Quote -->
        <div class="flex-1 min-w-0 flex flex-wrap justify-end" :class="{ '!justify-center order-first': isMobile }">
          <div v-pressable
            v-if="checkVisible(store.widgets.find((w) => w.id === 'w7'))"
            class="text-right max-w-md cursor-pointer hover:opacity-80 transition-opacity select-none"
            :class="{ '!text-center': isMobile }"
            @click="fetchHitokoto"
            title="点击刷新"
          >
            <p
              class="font-serif italic mb-1 opacity-70"
              :class="store.appConfig.background && !footerOnSurfaceCard ? 'text-media shadow-text' : 'text-ink-secondary'"
              style="font-size: 1.25em"
            >
              “ {{ hitokoto.hitokoto }} ”
            </p>
            <p
              class="opacity-70"
              :class="store.appConfig.background && !footerOnSurfaceCard ? 'text-media-80 shadow-text' : 'text-ink-muted'"
            >
              —— {{ hitokoto.from }}
            </p>
          </div>
        </div>
      </div>
    </footer>

    <!-- Group Settings Overlay -->
    <GroupSettingsModal
      v-if="showGroupSettingsModal"
      v-model:show="showGroupSettingsModal"
      :groupId="activeGroupId"
    />

    <EditModal
      v-if="showEditModal"
      v-model:show="showEditModal"
      :data="currentEditItem"
      :groupId="currentGroupId"
      :onSave="handleSave"
    />
    <SettingsModal v-if="showSettingsModal" v-model:show="showSettingsModal" />
    <LoginModal v-if="showLoginModal" v-model:show="showLoginModal" />

    <!-- Context Menu -->
    <OverlayMotion
      :show="showContextMenu"
      :z-index="50"
      variant="context-menu"
      panel-class="fixed bg-surface rounded-lg shadow-xl border border-line py-1 min-w-[10rem] overflow-hidden"
      :panel-style="{ top: contextMenuPosition.y + 'px', left: contextMenuPosition.x + 'px' }"
      @close="closeContextMenu"
    >
    <div
      ref="contextMenuRef"
      data-grid-context-menu
      role="menu"
    >
      <div v-pressable
        v-if="contextMenuItem?.lanUrl"
        @click="handleMenuLanOpen"
        class="px-4 py-2 hover:bg-green-50 text-green-700 cursor-pointer flex items-center gap-3 text-sm transition-colors border-b border-line truncate"
        role="menuitem"
        :aria-label="'内网访问 ' + (contextMenuItem.title || '')"
      >
        <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
        </svg>
        <span class="text-[0.875rem] truncate">内网访问</span>
      </div>
      <!-- Backup LAN URLs -->
      <template v-if="contextMenuItem?.backupLanUrls && contextMenuItem.backupLanUrls.length > 0">
        <div v-pressable
          v-for="(url, index) in contextMenuItem.backupLanUrls"
          :key="'backup-lan-' + index"
          @click="handleMenuOpen(url)"
          class="px-4 py-2 hover:bg-green-50 text-green-600 cursor-pointer flex items-center gap-3 text-sm transition-colors border-b border-line truncate"
          role="menuitem"
        >
          <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 12a9 9 0 01-9 9m9-9a9 9 0 00-9-9m9 9H3m9 9a9 9 0 01-9-9m9 9c1.657 0 3-4.03 3-9s-1.343-9-3-9m0 18c-1.657 0-3-4.03-3-9s1.343-9 3-9m-9 9a9 9 0 019-9" />
          </svg>
          <span class="text-[0.875rem] truncate">{{ typeof url === "string" ? "备用内网 " + (index + 1) : url.name || "备用内网 " + (index + 1) }}</span>
        </div>
      </template>

      <div v-pressable
        v-if="contextMenuItem?.url"
        @click="handleMenuWanOpen"
        class="px-4 py-2 hover:bg-blue-50 text-blue-700 cursor-pointer flex items-center gap-3 text-sm transition-colors border-b border-line truncate"
        role="menuitem"
        :aria-label="'外网访问 ' + (contextMenuItem.title || '')"
      >
        <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13.828 10.172a4 4 0 00-5.656 0l-4 4a4 4 0 105.656 5.656l1.102-1.101m-.758-4.899a4 4 0 005.656 0l4-4a4 4 0 00-5.656-5.656l-1.1 1.1" />
        </svg>
        <span class="text-[0.875rem] truncate">外网访问</span>
      </div>
      <!-- Backup WAN URLs -->
      <template v-if="contextMenuItem?.backupUrls && contextMenuItem.backupUrls.length > 0">
        <div v-pressable
          v-for="(url, index) in contextMenuItem.backupUrls"
          :key="'backup-wan-' + index"
          @click="handleMenuOpen(url)"
          class="px-4 py-2 hover:bg-blue-50 text-blue-600 cursor-pointer flex items-center gap-3 text-sm transition-colors border-b border-line truncate"
          role="menuitem"
        >
          <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M13.828 10.172a4 4 0 00-5.656 0l-4 4a4 4 0 105.656 5.656l1.102-1.101m-.758-4.899a4 4 0 005.656 0l4-4a4 4 0 00-5.656-5.656l-1.1 1.1" />
          </svg>
          <span class="text-[0.875rem] truncate">{{ typeof url === "string" ? "备用外网 " + (index + 1) : url.name || "备用外网 " + (index + 1) }}</span>
        </div>
      </template>

      <!-- Docker Actions -->
      <template v-if="contextMenuItem?.containerId || contextMenuItem?.containerName">
        <div v-pressable
          v-if="getContainerStatus(contextMenuItem)?.hasUpdate && !isItemUpdating(contextMenuItem)"
          @click="
            handleDockerAction(contextMenuItem, 'update');
            closeContextMenu();
          "
          class="px-4 py-2 hover:bg-yellow-50 text-yellow-600 cursor-pointer flex items-center gap-3 text-sm transition-colors border-b border-line truncate"
          role="menuitem"
        >
          <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
          </svg>
          <span class="text-[0.875rem] truncate">升级镜像</span>
        </div>

        <div v-pressable
          v-if="getContainerStatus(contextMenuItem)?.state === 'running'"
          @click="
            handleDockerAction(contextMenuItem, 'stop');
            closeContextMenu();
          "
          class="px-4 py-2 hover:bg-red-50 text-red-600 cursor-pointer flex items-center gap-3 text-sm transition-colors border-b border-line truncate"
          role="menuitem"
        >
          <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 10a1 1 0 011-1h4a1 1 0 011 1v4a1 1 0 01-1 1h-4a1 1 0 01-1-1v-4z" />
          </svg>
          <span class="text-[0.875rem] truncate">停止容器</span>
        </div>
        <div v-pressable
          v-else
          @click="
            handleDockerAction(contextMenuItem, 'start');
            closeContextMenu();
          "
          class="px-4 py-2 hover:bg-green-50 text-green-600 cursor-pointer flex items-center gap-3 text-sm transition-colors border-b border-line truncate"
          role="menuitem"
        >
          <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M14.752 11.168l-3.197-2.132A1 1 0 0010 9.87v4.263a1 1 0 001.555.832l3.197-2.132a1 1 0 000-1.664z" />
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 12a9 9 0 11-18 0 9 9 0 0118 0z" />
          </svg>
          <span class="text-[0.875rem] truncate">启动容器</span>
        </div>

        <div v-pressable
          @click="
            handleDockerAction(contextMenuItem, 'restart');
            closeContextMenu();
          "
          class="px-4 py-2 hover:bg-blue-50 text-blue-600 cursor-pointer flex items-center gap-3 text-sm transition-colors border-b border-line truncate"
          role="menuitem"
        >
          <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15" />
          </svg>
          <span class="text-[0.875rem] truncate">重启容器</span>
        </div>
      </template>

      <div v-pressable
        @click="handleMenuEdit"
        class="px-4 py-2 hover:bg-blue-50 text-ink-secondary cursor-pointer flex items-center gap-3 text-sm transition-colors"
        role="menuitem"
        aria-label="编辑卡片"
      >
        <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" />
        </svg>
        <span class="text-[0.875rem] truncate">编辑卡片</span>
      </div>
      <div v-pressable
        @click="handleMenuDelete"
        class="px-4 py-2 hover:bg-red-50 text-red-600 cursor-pointer flex items-center gap-3 text-sm transition-colors border-t border-line"
        role="menuitem"
        aria-label="删除卡片"
      >
        <svg xmlns="http://www.w3.org/2000/svg" class="w-4 h-4 shrink-0" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16" />
        </svg>
        <span class="text-[0.875rem] truncate">删除卡片</span>
      </div>
    </div>
    </OverlayMotion>

    <!-- Delete Confirm Modal -->
    <OverlayMotion
      :show="showDeleteConfirm"
      :z-index="60"
      close-on-overlay
      overlay-class="bg-overlay-50 p-4 pt-[calc(1rem+env(safe-area-inset-top))] pb-[calc(1rem+env(safe-area-inset-bottom))]"
      panel-class="max-w-sm"
      @close="showDeleteConfirm = false"
    >
      <div class="bg-surface rounded-xl shadow-2xl p-6 w-full border border-line">
        <h3 class="text-lg font-bold text-ink mb-2 flex items-center gap-2">
          删除确认
        </h3>
        <p class="text-ink-secondary mb-6">
          确定要删除这个{{ deleteType === "group" ? "分组" : "卡片" }}吗？此操作无法撤销。
        </p>
        <div class="flex justify-end gap-3">
          <button
            @click="showDeleteConfirm = false"
            class="px-4 py-2 min-h-[2.75rem] rounded-lg text-ink-secondary hover:bg-surface-raised font-medium transition-colors"
          >
            取消
          </button>
          <button
            @click="confirmDelete"
            class="px-4 py-2 min-h-[2.75rem] rounded-lg bg-red-500 text-media hover:bg-red-600 font-medium shadow-sm transition-colors flex items-center gap-1"
          >
            删除
          </button>
        </div>
      </div>
    </OverlayMotion>
  </div>
</template>

<style scoped>
/* 分组翻页条：位于组件卡片与分组图标之间，滚过时切 fixed 吸顶 */
.flatnas-group-pager-slot {
  min-height: 48px;
}

.flatnas-group-pager {
  position: relative;
  z-index: 40;
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 2px 0 12px;
  padding: 3px;
  border: 1px solid transparent;
  border-radius: 14px;
  transition: background 240ms ease-out, border-color 240ms ease-out, box-shadow 240ms ease-out;
}

.flatnas-group-pager.is-stuck {
  position: fixed;
  top: 10px;
  z-index: 40;
  background: var(--color-ref-0c111b-46);
  border-color: var(--color-ref-ffffff-14);
  box-shadow: 0 20px 44px -24px var(--color-ref-020610-70), 0 2px 8px var(--color-ref-020610-22);
  }

.flatnas-pager-arrow {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  flex: none;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--color-media-70);
  cursor: pointer;
  transition: background 220ms ease-out, color 220ms ease-out;
}

.flatnas-pager-arrow:hover {
  background: var(--color-ref-ffffff-12);
  color: var(--color-ref-ffffff-95);
}

.flatnas-pager-arrow:focus-visible {
  outline: 2px solid var(--color-media-60);
  outline-offset: 2px;
}

@media (max-width: 640px) {
  .flatnas-group-pager {
    top: 6px;
  }
  .flatnas-pager-arrow {
    display: none;
  }
}

.ghost {
  opacity: 0.4;
  background: var(--color-media-50);
  border: 2px dashed var(--color-preview-400);
}
.shadow-text {
  text-shadow: 0 2px 4px var(--color-overlay-60);
}
.flatnas-search-input,
.flatnas-search-select {
  color: var(--flatnas-search-text-color, var(--color-preview-900));
}
.flatnas-search-input::placeholder {
  color: var(--flatnas-search-placeholder-color, var(--color-ref-6b7280));
}
.card-item {
  border-color: var(--card-border-color);
  transition:
    border-color 200ms ease,
    box-shadow 200ms ease,
    transform 200ms ease;
}
.card-item:hover {
  border-color: var(--card-border-hover-color);
}
[contenteditable]:focus {
  background-color: var(--color-media-20);
}
.fade-enter-active,
.fade-leave-active {
  transition:
    opacity 0.2s ease,
    transform 0.2s ease;
}
.fade-enter-from,
.fade-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

.weather-texture-layer {
  background-image: url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='240' height='240' viewBox='0 0 240 240'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.9' numOctaves='2' seed='2'/%3E%3C/filter%3E%3Crect width='240' height='240' filter='url(%23n)' opacity='0.25'/%3E%3C/svg%3E");
  background-size: 240px 240px;
  mix-blend-mode: screen;

}

.weather-fog-layer {
  background-image:
    radial-gradient(circle at 20% 30%, var(--color-ref-c8dcff-35), transparent 55%),
    radial-gradient(circle at 70% 60%, var(--color-ref-b4d2ff-40), transparent 60%),
    linear-gradient(180deg, var(--color-media-20), var(--color-ref-788caa-35));
  filter: blur(12px);

}





:deep(path[class*="fill-sky-100"]),
:deep(path[class*="fill-blue-100"]),
:deep(path[class*="fill-blue-50"]),
:deep(path[class*="fill-preview-100"]),
:deep(path[class*="fill-purple-100"]),
:deep(path[class*="fill-green-100"]),
:deep(path[class*="fill-red-100"]),
:deep(path[class*="fill-yellow-100"]),
:deep(path[class*="fill-orange-100"]) {
  fill: var(--color-media) !important;
}

.empire-theme {
  --group-title-color: var(--color-ref-ffd700) !important;
  --card-title-color: var(--color-ref-ffd700) !important;
  color: var(--color-ref-ffd700) !important;
}

.empire-theme :deep(.text-ink),
.empire-theme :deep(.text-ink),
.empire-theme :deep(.text-ink-secondary),
.empire-theme :deep(.text-ink-secondary),
.empire-theme :deep(.text-ink-muted),
.empire-theme :deep(.text-ink-muted) {
  color: var(--color-ref-ffd700) !important;
}


.empire-theme :deep(.bg-surface-muted) {
  background-color: var(--color-overlay-20) !important;
}

.empire-theme :deep(svg) {
  color: var(--color-ref-ffd700) !important;
  fill: currentColor;
}

.empire-theme :deep(.border-line),
.empire-theme :deep(.border-line) {
  border-color: var(--color-ref-ffd700-20) !important;
}

/* Force background override for ALL widget root elements */
.empire-theme .vgl-item > * {
  background-color: var(--color-overlay) !important;
  background-image:
    url("data:image/svg+xml,%3Csvg width='60' height='60' viewBox='0 0 60 60' xmlns='http://www.w3.org/2000/svg'%3E%3Cg fill='none' fill-rule='evenodd'%3E%3Cg fill='%23d4af37' fill-opacity='0.1'%3E%3Cpath d='M36 34v-4h-2v4h-4v2h4v4h2v-4h4v-2h-4zm0-30V0h-2v4h-4v2h4v4h2V6h4V4h-4zM6 34v-4H4v4H0v2h4v4h2v-4h4v-2H6zM6 4V0H4v4H0v2h4v4h2v-4h4v-2H6zM6 4V0H4v4H0v2h4v4h2V6h4V4H6z'/%3E%3C/g%3E%3C/g%3E%3C/svg%3E"),
    radial-gradient(circle at 50% 50%, var(--color-ref-2a2a2a), var(--color-overlay)) !important;
  border: 1px solid var(--color-ref-ffd700-60) !important;
  box-shadow:
    inset 0 0 20px var(--color-overlay-80),
    0 0 10px var(--color-ref-ffd700-20) !important;
}

/* Hide original backgrounds of inner elements */
.empire-theme .vgl-item > * > [class*="bg-"],
.empire-theme .vgl-item > * > [class*="bg-gradient-"],
.empire-theme :deep(.bg-surface),
.empire-theme :deep(.bg-surface\/80),
.empire-theme :deep(.bg-yellow-100\/90),
.empire-theme :deep(.bg-gradient-to-br) {
  background: transparent !important;
  box-shadow: none !important;
  border: none !important;
}

/* Ensure doesn't make things white */

/* Specific fix for Calendar, Todo, Bookmarks which use specific classes */
.empire-theme .vgl-item :deep(.bg-surface\/90),
.empire-theme .vgl-item :deep(.bg-surface\/50),
.empire-theme .vgl-item :deep(.hover\:bg-surface:hover) {
  background-color: transparent !important;
}

/* Fix for Memo Widget */
.empire-theme :deep(.bg-yellow-100\/90) {
  background-color: transparent !important;
  border-color: transparent !important;
}

/* Ensure text visibility on the dark background */
.empire-theme :deep(.text-ink),
.empire-theme :deep(.text-ink),
.empire-theme :deep(.text-ink-secondary),
.empire-theme :deep(.text-ink-secondary),
.empire-theme :deep(.text-ink-muted),
.empire-theme :deep(.text-ink-muted),
.empire-theme :deep(.text-ink-faint) {
  color: var(--color-ref-ffd700) !important;
}

/* Fix for Todo Widget input area */
.empire-theme :deep(.bg-surface-muted),
.empire-theme :deep(.focus\:bg-surface:focus),
.empire-theme :deep(input),
.empire-theme :deep(textarea) {
  background-color: var(--color-media-5) !important;
  color: var(--color-ref-ffd700) !important;
  border-color: var(--color-ref-ffd700-30) !important;
}

/* Fix for buttons and active states */
.empire-theme :deep(.bg-blue-50),
.empire-theme :deep(.bg-blue-100),
.empire-theme :deep(.bg-red-50),
.empire-theme :deep(.bg-red-100),
.empire-theme :deep(.bg-orange-50),
.empire-theme :deep(.bg-green-100),
.empire-theme :deep(.hover\:bg-surface-raised:hover),
.empire-theme :deep(.hover\:bg-line:hover) {
  background-color: var(--color-ref-ffd700-10) !important;
  color: var(--color-ref-ffd700) !important;
  border-color: var(--color-ref-ffd700-20) !important;
}

/* Fix for specific text colors (Blue/Red/Green usually used for links/status) */
.empire-theme :deep(.text-blue-600),
.empire-theme :deep(.text-blue-500),
.empire-theme :deep(.text-blue-400),
.empire-theme :deep(.text-red-600),
.empire-theme :deep(.text-red-500),
.empire-theme :deep(.text-green-600),
.empire-theme :deep(.text-orange-600) {
  color: var(--color-ref-ffd700) !important;
  text-shadow: 0 0 5px var(--color-ref-ffd700-30);
}

/* Calendar Today Highlight */
.empire-theme :deep(.text-red-600.font-bold) {
  color: var(--color-ref-ff4500) !important;
  text-shadow: 0 0 10px var(--color-ref-ff4500-50);
}

/* Docker Status Bars */
.empire-theme :deep(.bg-line) {
  background-color: var(--color-media-10) !important;
}
/* Weather Animations */

</style>
