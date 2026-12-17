<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed, watch, defineAsyncComponent } from "vue";
import { useStorage } from "@vueuse/core";
import { useI18n } from "vue-i18n";
import { useMainStore } from "../stores/main";
import { useI18nStore, type SupportedLocale } from "@/stores/i18n";
import type { WidgetConfig, NavGroup, NavItem } from "@/types";
import type { MusicMetaCandidate } from "@/utils/musicMeta";
import { musicDisplayName } from "@/utils/musicMeta";
import { storageApi, type StorageMountView } from "@/utils/storageApi";
import OverlayMotion from "@/components/base/OverlayMotion.vue";
import { DEFAULT_NETWORK_RULES, NETWORK_PRESET_RULES } from "@/utils/network";
import { createDefaultWidgetList } from "@/utils/widgetUtils";
import { toApiUrl } from "@/utils/runtimeUrls";
import { getThemePreference, setThemePreference, type ThemePreference } from "@/utils/theme";
import { TOKEN_COLORS } from "@/utils/designTokens";
import daoliyuLogo from "@/assets/daoliyu.svg";

const IconUploader = defineAsyncComponent(() => import("./IconUploader.vue"));
const WallpaperLibrary = defineAsyncComponent(() => import("./WallpaperLibrary.vue"));
const PasswordConfirmModal = defineAsyncComponent(() => import("./PasswordConfirmModal.vue"));
const DockerWidget = defineAsyncComponent(() => import("./DockerWidget.vue"));
const ProxyToggle = defineAsyncComponent(() => import("./ProxyToggle.vue"));
const SystemStatusWidget = defineAsyncComponent(() => import("./SystemStatusWidget.vue"));
const RssSettings = defineAsyncComponent(() => import("./RssSettings.vue"));
const SearchSettings = defineAsyncComponent(() => import("./SearchSettings.vue"));
const GallerySettings = defineAsyncComponent(() => import("./GallerySettings.vue"));
const BooksSettings = defineAsyncComponent(() => import("./BooksSettings.vue"));
const FileTransferSettings = defineAsyncComponent(() => import("./FileTransferSettings.vue"));
const StorageSettings = defineAsyncComponent(() => import("./settings/StorageSettings.vue"));
const MusicMountsSettings = defineAsyncComponent(() => import("./settings/MusicMountsSettings.vue"));
const ScriptManager = defineAsyncComponent(() => import("./ScriptManager.vue"));
const McpSettingsPanel = defineAsyncComponent(() => import("./settings/McpSettingsPanel.vue"));

const { t } = useI18n();
const props = defineProps<{ show: boolean }>();
const emit = defineEmits(["update:show"]);
const store = useMainStore();
const i18nStore = useI18nStore();

const themePreference = ref<ThemePreference>(getThemePreference());
const handleThemeChange = () => {
  setThemePreference(themePreference.value);
};

const LOCALE_LABELS: Record<SupportedLocale, string> = {
  "zh-CN": "简体中文",
  "en-US": "English",
  "ja-JP": "日本語",
  "de-DE": "Deutsch",
  "zh-TW": "繁體中文",
  "fr-FR": "Français",
  "es-ES": "Español",
};

const LOCALE_FLAGS: Record<SupportedLocale, string> = {
  "zh-CN": "🇨🇳",
  "en-US": "🇺🇸",
  "ja-JP": "🇯🇵",
  "de-DE": "🇩🇪",
  "zh-TW": "🇹🇼",
  "fr-FR": "🇫🇷",
  "es-ES": "🇪🇸",
};

// 自动保存所有设置修改（RSS 订阅源/分类必须一起监听，否则新增源不会落库）
watch(
  [
    () => store.widgets,
    () => store.appConfig,
    () => store.rssFeeds,
    () => store.rssCategories,
  ],
  () => {
    if (props.show) {
      store.saveData();
    }
  },
  { deep: true }
);

// 关闭设置面板时立即冲刷一次，避免 RSS 等改动仍停留在内存里
watch(
  () => props.show,
  (visible, wasVisible) => {
    if (wasVisible && !visible) {
      store.saveData(true);
    }
  },
);

onMounted(() => {
  store.lockServerSync();
});
onUnmounted(() => {
  store.unlockServerSync();
});

const DEFAULT_LATENCY_THRESHOLD_MS = 200;
const latencyThresholdDraft = ref("");
const latencyThresholdTouched = ref(false);
const latencyThresholdAppliedToast = ref("");
let latencyThresholdToastTimer: number | null = null;
const latencyThresholdValidation = computed(() => {
  const raw = latencyThresholdDraft.value.trim();
  if (!raw) return { ok: false, value: null as number | null, error: t('settings.validation.latencyInput') };
  if (!/^\d+$/.test(raw)) return { ok: false, value: null as number | null, error: t('settings.validation.positiveInteger') };
  const n = Number.parseInt(raw, 10);
  if (!Number.isFinite(n)) return { ok: false, value: null as number | null, error: t('settings.validation.invalidValue') };
  if (n < 20 || n > 30000) return { ok: false, value: n, error: t('settings.validation.latencyRange') };
  return { ok: true, value: n, error: "" };
});
const whitelistLatencyEnabled = computed(() => {
  return store.appConfig.whitelistLatencyMode === true;
});
const toggleWhitelistLatency = () => {
  store.appConfig.whitelistLatencyMode = !store.appConfig.whitelistLatencyMode;
  store.markDirty();
};
const syncLatencyThresholdDraft = () => {
  const v = store.appConfig.latencyThresholdMs ?? DEFAULT_LATENCY_THRESHOLD_MS;
  latencyThresholdDraft.value = String(v);
  latencyThresholdTouched.value = false;
};
watch(
  () => store.forceNetworkMode,
  (mode) => {
    if (mode === "latency") syncLatencyThresholdDraft();
  },
  { immediate: true },
);
watch(
  () => store.appConfig.latencyThresholdMs,
  () => {
    if (!latencyThresholdTouched.value) syncLatencyThresholdDraft();
  },
);
const onLatencyThresholdInput = (e: Event) => {
  latencyThresholdTouched.value = true;
  const raw = (e.target as HTMLInputElement).value ?? "";
  const digits = raw.replace(/[^\d]/g, "");
  latencyThresholdDraft.value = digits;
};
const applyLatencyThreshold = async () => {
  const v = latencyThresholdValidation.value;
  if (!v.ok || typeof v.value !== "number") return;
  store.appConfig.latencyThresholdMs = v.value;
  latencyThresholdTouched.value = false;
  store.markDirty();
  latencyThresholdAppliedToast.value = `${t('settings.messages.saved')}：${v.value} ms`;
  if (latencyThresholdToastTimer) window.clearTimeout(latencyThresholdToastTimer);
  latencyThresholdToastTimer = window.setTimeout(() => {
    latencyThresholdAppliedToast.value = "";
    latencyThresholdToastTimer = null;
  }, 1200);
};
const onLatencyThresholdBlur = async () => {
  if (!latencyThresholdTouched.value) return;
  const v = latencyThresholdValidation.value;
  if (!v.ok || typeof v.value !== "number") {
    syncLatencyThresholdDraft();
    return;
  }
  await applyLatencyThreshold();
};
const resetLatencyThreshold = async () => {
  store.appConfig.latencyThresholdMs = DEFAULT_LATENCY_THRESHOLD_MS;
  syncLatencyThresholdDraft();
  store.markDirty();
  latencyThresholdAppliedToast.value = `${t('settings.messages.reset')}：${DEFAULT_LATENCY_THRESHOLD_MS} ms`;
  if (latencyThresholdToastTimer) window.clearTimeout(latencyThresholdToastTimer);
  latencyThresholdToastTimer = window.setTimeout(() => {
    latencyThresholdAppliedToast.value = "";
    latencyThresholdToastTimer = null;
  }, 1200);
};

const mergeLegacyInternalDomainsToRules = () => {
  const legacy = String(store.appConfig.internalDomains || "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
  const existing = String(store.appConfig.networkRules || "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

  if (legacy.length === 0) return;

  const mapped = legacy.map((line) => {
    if (line.includes(":")) return line;
    if (/^\d{1,3}(\.\d{1,3}){0,3}\.?$/.test(line)) return `ip:${line}`;
    return `domain_suffix:${line}`;
  });

  const merged = Array.from(new Set([...existing, ...mapped]));
  store.appConfig.networkRules = merged.join("\n");
};

const applyDefaultNetworkRules = async () => {
  mergeLegacyInternalDomainsToRules();
  const existing = String(store.appConfig.networkRules || "").trim();
  store.appConfig.networkRules = existing
    ? `${existing}\n${DEFAULT_NETWORK_RULES}`
    : DEFAULT_NETWORK_RULES;
  store.markDirty();
};

const resetNetworkRules = async () => {
  store.appConfig.networkRules = DEFAULT_NETWORK_RULES;
  store.markDirty();
};

const toggleWhitelistLatencyMode = async () => {
  store.forceNetworkMode = store.forceNetworkMode === "latency" ? "auto" : "latency";
};

const ensureNetworkPresets = () => {
  if (!store.appConfig.networkPresets) {
    store.appConfig.networkPresets = {
      tailscale: false,
      zerotier: false,
      frp: false,
      cloudflareTunnel: false,
      ngrok: false,
    };
  }
};

const presetMeta: Record<string, { label: string; desc: string }> = {
  tailscale: { label: "Tailscale", desc: "自动识别 .ts.net 与 100.64.x.x" },
  zerotier: { label: "ZeroTier", desc: "自动识别 .zerotier.net" },
  frp: { label: "FRP", desc: "启用后可叠加你的自定义 FRP 域名规则" },
  cloudflareTunnel: { label: "Cloudflare Tunnel", desc: "识别 trycloudflare 域名" },
  ngrok: { label: "ngrok", desc: "识别 ngrok 域名" },
};

const presetKeys = Object.keys(NETWORK_PRESET_RULES);

const toggleNetworkPreset = async (key: string) => {
  ensureNetworkPresets();
  const current = !!store.appConfig.networkPresets?.[key as keyof NonNullable<typeof store.appConfig.networkPresets>];
  store.appConfig.networkPresets![key as keyof NonNullable<typeof store.appConfig.networkPresets>] = !current;
  store.markDirty();
};

const showWallpaperLibrary = ref(false);
const currentHour = ref(new Date().getHours());
let daylightTimer: number | null = null;
const updateHour = () => {
  currentHour.value = new Date().getHours();
};
const isNightTime = computed(() => currentHour.value >= 18 || currentHour.value < 6);
const isNightDaylightMode = computed(
  () => store.appConfig.daylightModeEnabled && isNightTime.value,
);
const daylightMaskPercent = computed({
  get: () => Math.round((store.appConfig.daylightMask ?? 0.5) * 100),
  set: (val: number) => {
    const v = Number.isFinite(val) ? val : 50;
    const clamped = Math.min(100, Math.max(0, v));
    store.appConfig.daylightMask = clamped / 100;
    store.markDirty();
  },
});
const musicVolume = useStorage<number>("flat-nas-music-volume", 0.7);
const musicVolumePercent = computed({
  get: () => Math.round((musicVolume.value ?? 0.7) * 100),
  set: (val: number) => {
    const v = Number.isFinite(val) ? val : 70;
    musicVolume.value = Math.min(1, Math.max(0, v / 100));
  },
});
const cardBorderHoverPreview = computed(() =>
  store.appConfig.cardBorderColor && store.appConfig.cardBorderColor !== "transparent"
    ? store.appConfig.cardBorderColor
    : store.appConfig.background || store.appConfig.solidBackgroundColor
      ? TOKEN_COLORS.borderHoverOnMedia
      : TOKEN_COLORS.borderHoverOnLight,
);
const styleVariableRows = computed(() => [
  {
    name: "--group-title-color",
    desc: "分组标题文字颜色",
    value: store.appConfig.groupTitleColor || TOKEN_COLORS.white,
  },
  {
    name: "--card-bg-color",
    desc: "卡片背景颜色",
    value: store.appConfig.cardBgColor || "transparent",
  },
  {
    name: "--card-border-color",
    desc: "卡片边框颜色",
    value: store.appConfig.cardBorderColor || "transparent",
  },
  {
    name: "--card-border-hover-color",
    desc: "卡片边框悬停颜色",
    value: cardBorderHoverPreview.value,
  },
  {
    name: "--card-title-color",
    desc: "卡片标题文字颜色",
    value: store.appConfig.cardTitleColor || TOKEN_COLORS.ink,
  },
]);
const styleVariableStatus = {
  contrast: "待校验",
  visual: "未配置",
};
const solidBackgroundColorProxy = computed({
  get: () => store.appConfig.solidBackgroundColor || TOKEN_COLORS.surfaceRaised,
  set: (val: string) => {
    store.appConfig.solidBackgroundColor = val;
    store.markDirty();
  },
});

const setSolidColorAsWallpaper = () => {
  const color = store.appConfig.solidBackgroundColor || TOKEN_COLORS.surfaceRaised;
  if (!color) return;

  const canvas = document.createElement("canvas");
  canvas.width = 1;
  canvas.height = 1;
  const ctx = canvas.getContext("2d");
  if (ctx) {
    ctx.fillStyle = color;
    ctx.fillRect(0, 0, 1, 1);
    const dataUrl = canvas.toDataURL("image/png");
    store.appConfig.background = dataUrl;
    store.appConfig.solidBackgroundColor = "";
    store.markDirty();
  }
};

const handleWallpaperSelect = (payload: { url: string; type: string } | string) => {
  const url = typeof payload === "string" ? payload : payload.url;
  const type = typeof payload === "string" ? "pc" : payload.type;

  if (type === "mobile") {
    store.appConfig.mobileBackground = url;
  } else {
    store.appConfig.background = url;
  }
  store.markDirty();
};

const activeTab = ref("style");
const handleNavWheel = (e: WheelEvent) => {
  if (window.innerWidth < 768) {
    const container = e.currentTarget as HTMLElement;
    container.scrollLeft += e.deltaY;
  }
};

const dockerWidget = computed(() => store.widgets.find((w) => w.type === "docker"));
const systemStatusWidget = computed(() => store.widgets.find((w) => w.type === "system-status"));
const musicWidget = computed(() => store.widgets.find((w) => w.type === "music"));
const multiOpenWidgetTypes = ["iframe", "countdown", "countup", "amap-weather"];
const dedicatedWidgetTypes = ["docker"];
const isSingleOpenWidget = (type: string) =>
  !multiOpenWidgetTypes.includes(type) && !dedicatedWidgetTypes.includes(type);
const isDockerComponentCreated = computed(() => !!dockerWidget.value);
const isDockerComponentEnabled = computed(() => !!dockerWidget.value && dockerWidget.value.enable);
const sortedWidgets = computed(() => {
  const list = [...store.widgets];
  const playerIndex = list.findIndex((w) => w.type === "player");
  if (playerIndex > -1) {
    const [player] = list.splice(playerIndex, 1);
    if (player) {
      list.unshift(player);
    }
  }
  return list;
});
const singleOpenWidgets = computed(() =>
  sortedWidgets.value.filter((w) => isSingleOpenWidget(w.type)),
);
const shouldShowSingleWidgetDiagnostic = computed(() => singleOpenWidgets.value.length <= 2);
const singleWidgetDiagnosticTypes = computed(() =>
  singleOpenWidgets.value.map((w) => w.type).join("、") || "无",
);

// Debug Active Tab
watch(activeTab, (val) => {
  console.log("Active Tab Changed:", val);
});

const iconSrc = ref("/ICON.PNG");

// Ensure Docker Widget Exists
onMounted(async () => {
  if (import.meta.env.MODE === "test") return;

  // 移除强制恢复逻辑，避免覆盖用户配置
  // const hasDocker = store.widgets.some((w) => w.type === "docker");
  // if (!hasDocker) { ... }
  updateHour();
  if (daylightTimer) window.clearInterval(daylightTimer);
  daylightTimer = window.setInterval(updateHour, 60 * 1000);
});

onUnmounted(() => {
  if (daylightTimer) window.clearInterval(daylightTimer);
  daylightTimer = null;
});

const testWeatherResult = ref<{ success: boolean; message: string } | null>(null);
const isTestingWeather = ref(false);

const tempInputs = ref<Record<string, string>>({});

const updateTempInput = (key: string, value: string) => {
  tempInputs.value[key] = value;
};

const confirmTempInput = (w: WidgetConfig, field: string, key: string) => {
  if (tempInputs.value[key] !== undefined) {
    if (!w.data) w.data = {};
    w.data[field] = tempInputs.value[key];
    store.markDirty();
    // Clear temp input so it falls back to the saved value
    delete tempInputs.value[key];
  }
};

const testMusicAuthResult = ref<{ success: boolean; message: string } | null>(null);
const isTestingMusicAuth = ref(false);

const selectedMusicSize = ref({ cols: 1, rows: 1 });

watch(
  () => [musicWidget.value?.colSpan, musicWidget.value?.rowSpan],
  ([cols, rows]) => {
    if (cols && rows) {
      selectedMusicSize.value = { cols: Number(cols), rows: Number(rows) };
    }
  },
  { immediate: true },
);

const openPlayerDetail = () => {
  widgetDetail.value = "player";
  void fetchMusicFiles();
};

const scrollToMusicSettings = () => {
  activeTab.value = "lucky-stun";
  setTimeout(() => {
    const el = document.getElementById("music-settings");
    if (el) {
      el.scrollIntoView({ behavior: "smooth", block: "start" });
    }
  }, 100);
};

const setMusicSize = (cols: number, rows: number) => {
  const index = store.widgets.findIndex((w) => w.type === "music");
  if (index !== -1) {
    const oldWidget = store.widgets[index];
    if (!oldWidget) return;

    const newLayouts = oldWidget.layouts ? JSON.parse(JSON.stringify(oldWidget.layouts)) : {};

    // Update desktop layout if it exists to ensure GridPanel picks up the change
    if (newLayouts.desktop) {
      newLayouts.desktop.w = cols;
      newLayouts.desktop.h = rows;
    }

    store.widgets[index] = {
      ...oldWidget,
      id: oldWidget.id || "",
      type: oldWidget.type || "music",
      enable: oldWidget.enable ?? true,
      colSpan: cols,
      rowSpan: rows,
      w: cols,
      h: rows,
      layouts: newLayouts,
    };
    store.widgets = [...store.widgets]; // Force reactivity for GridPanel watcher
    store.markDirty();
  }
};

const getApiBase = (url?: string) => {
  let base = url || "/api";
  base = base.replace(/\/$/, "");
  if (!/\/api(\/v\d+)?$/.test(base)) base += "/api";
  return base;
};

const testMusicAuth = async () => {
  if (!musicWidget.value) return;

  const username = musicWidget.value.data.username;
  const password = musicWidget.value.data.password;

  if (!username || !password) {
    testMusicAuthResult.value = { success: false, message: t('settings.validation.enterUsernamePassword') };
    return;
  }

  isTestingMusicAuth.value = true;
  testMusicAuthResult.value = null;

  try {
    const apiBase = getApiBase(musicWidget.value.data.apiUrl);
    const res = await fetch(`${apiBase}/auth/login`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email: username, password }),
    });

    if (res.ok) {
      const data = await res.json();
      if (data.token) {
        musicWidget.value.data.token = data.token;

        // Fetch User Profile
        try {
          const profileRes = await fetch(`${apiBase}/auth/profile`, {
            headers: { Authorization: `Bearer ${data.token}` },
          });
          if (profileRes.ok) {
            const profile = await profileRes.json();
            musicWidget.value.data.userProfile = profile;
          }
        } catch (e) {
          console.error("Failed to fetch profile", e);
        }

        store.markDirty();
        testMusicAuthResult.value = { success: true, message: t('settings.messages.musicAuth.success') };
      } else {
        testMusicAuthResult.value = { success: false, message: t('settings.messages.musicAuth.noToken') };
      }
    } else {
      const errText = await res.text();
      testMusicAuthResult.value = {
        success: false,
        message: `${t('settings.messages.loginFailed')} (${res.status}): ${errText}`,
      };
    }
  } catch (e: unknown) {
    console.error("Auth test error:", e);
    testMusicAuthResult.value = { success: false, message: `${t('settings.messages.requestError')}: ${(e as Error).message}` };
  } finally {
    isTestingMusicAuth.value = false;
  }
};

const isUpdatingProfile = ref(false);
const showRenameModal = ref(false);
const newDisplayName = ref("");

const openRenameModal = () => {
  if (!musicWidget.value || !musicWidget.value.data?.token) return;
  newDisplayName.value =
    musicWidget.value.data.userProfile?.displayName || musicWidget.value.data.username || "";
  showRenameModal.value = true;
};

const updateDisplayName = async () => {
  if (!musicWidget.value || !musicWidget.value.data?.token) return;
  const nextName = newDisplayName.value.trim();
  if (!nextName) return;

  isUpdatingProfile.value = true;
  try {
    const apiBase = getApiBase(musicWidget.value.data.apiUrl);
    const res = await fetch(`${apiBase}/auth/myprofile`, {
      method: "PATCH",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${musicWidget.value.data.token}`,
      },
      body: JSON.stringify({ displayName: nextName }),
    });

    if (res.ok) {
      const updated = await res.json();
      // Update local profile
      if (!musicWidget.value.data.userProfile) musicWidget.value.data.userProfile = updated;
      musicWidget.value.data.userProfile.displayName = updated.displayName || nextName;
      store.markDirty();
      // alert("昵称修改成功");
      showRenameModal.value = false;
    } else {
      alert(`${t('settings.messages.nicknameFailed')}: ` + (await res.text()));
    }
  } catch (e: unknown) {
    alert(`${t('settings.messages.requestError')}: ` + (e as Error).message);
  } finally {
    isUpdatingProfile.value = false;
  }
};

const getMusicAvatarUrl = (path?: string) => {
  if (!path) return "";
  if (path.startsWith("http")) return path;
  const apiBase = getApiBase(musicWidget.value?.data?.apiUrl);
  // If it's a relative path like /static/..., prepend API base
  const url = path.startsWith("/") ? `${apiBase}${path}` : `${apiBase}/${path}`;
  return store.getAssetUrl(url);
};

const testWeatherConnection = async (sourceOverride?: string) => {
  isTestingWeather.value = true;
  testWeatherResult.value = null;

  const source = sourceOverride || store.appConfig.weatherSource || "uapi";
  // Use "Shanghai" as a safe default for testing connectivity
  const city = "Shanghai";
  
  let url = "";
  if (source === "qweather") {
    const projectId = store.appConfig.qweatherProjectId || "";
    const keyId = store.appConfig.qweatherKeyId || "";
    const privateKey = store.appConfig.qweatherPrivateKey || "";
    url = `/api/weather?city=${encodeURIComponent(city)}&source=qweather&projectId=${encodeURIComponent(projectId)}&keyId=${encodeURIComponent(keyId)}&privateKey=${encodeURIComponent(privateKey)}`;
  } else if (source === "amap") {
    const key = store.appConfig.amapKey || "";
    url = `/api/weather?city=${encodeURIComponent(city)}&source=amap&key=${encodeURIComponent(key)}`;
  } else {
    // Default / UAPI (OpenMeteo)
    url = `/api/weather?city=${encodeURIComponent(city)}&source=uapi`;
  }

  try {
    const res = await fetch(url);
    const j = await res.json();
    if (res.ok && j.success && j.data) {
      testWeatherResult.value = {
        success: true,
        message: `${t('settings.messages.weatherSuccess')} ${j.data.city} ${t('settings.messages.weather')}: ${j.data.text} ${j.data.temp}°C`,
      };
    } else {
      testWeatherResult.value = {
        success: false,
        message: `${t('settings.messages.weatherFailed')}: ${j.error || t('settings.messages.weatherUnknown')}`,
      };
    }
  } catch (e) {
    testWeatherResult.value = {
      success: false,
      message: `${t('settings.messages.weatherError')}: ${(e as Error).message || String(e)}`,
    };
  } finally {
    isTestingWeather.value = false;
  }
};

const passwordInput = ref("");
const newPasswordInput = ref("");
const hasAdminAccess = computed(
  () => store.isLogged && (store.systemConfig.authMode === "single" || store.username === "admin"),
);
const canManageUsers = computed(() => hasAdminAccess.value && store.systemConfig.authMode === "multi");
const isDockerSystemEnabled = computed(() => Boolean(store.systemConfig.enableDocker));
const isUpdatingDockerSystem = ref(false);

const toggleDockerSystemEnabled = async (checked: boolean) => {
  if (isUpdatingDockerSystem.value) return;
  const current = Boolean(store.systemConfig.enableDocker);
  if (current === checked) return;

  isUpdatingDockerSystem.value = true;
  try {
    const success = await store.updateSystemConfig({ enableDocker: checked });
    if (!success) {
      alert(t('settings.messages.dockerSwitchFailed'));
    }
  } finally {
    isUpdatingDockerSystem.value = false;
  }
};

const toggleDockerMock = (checked: boolean) => {
  const w = dockerWidget.value;
  if (w) {
    if (!w.data) w.data = {};
    w.data.useMock = checked;
    store.markDirty();
  }
};

// Delete Confirmation Logic
const showDeleteWidgetConfirm = ref(false);
const widgetToDeleteId = ref("");
const editingOpacityId = ref<string | null>(null);
const widgetDetail = ref<string | null>(null);
const detailWidget = computed(() => store.widgets.find((w) => w.type === widgetDetail.value) || null);
const detailOpacity = computed(() =>
  detailWidget.value?.opacity ?? (detailWidget.value?.type === "search" ? 0.9 : 1),
);
const detailTextColor = computed(
  () => detailWidget.value?.textColor || (detailWidget.value?.type === "search" ? TOKEN_COLORS.ink : TOKEN_COLORS.inkSecondary),
);

const setDetailOpacity = (event: Event) => {
  const target = event.target as HTMLInputElement;
  if (!detailWidget.value) return;
  detailWidget.value.opacity = Number.parseFloat(target.value);
  store.markDirty();
};

const setDetailTextColor = (event: Event) => {
  const target = event.target as HTMLInputElement;
  if (!detailWidget.value) return;
  detailWidget.value.textColor = target.value;
  store.markDirty();
};

const resetDetailAppearance = () => {
  if (!detailWidget.value) return;
  detailWidget.value.opacity = undefined;
  detailWidget.value.textColor = undefined;
  store.markDirty();
};

const confirmRemoveWidget = () => {
  const index = store.widgets.findIndex((w) => w.id === widgetToDeleteId.value);
  if (index > -1) {
    store.widgets.splice(index, 1);
    store.markDirty();
  }
  showDeleteWidgetConfirm.value = false;
  widgetToDeleteId.value = "";
};
const fileInput = ref<HTMLInputElement | null>(null);
const uploadStatus = ref("");
const isMusicListLoading = ref(false);
const musicFiles = ref<string[]>([]);
const musicManagerStatus = ref("");
const musicUploadMounts = ref<StorageMountView[]>([]);
const musicUploadMountId = ref("");

const loadMusicUploadMounts = async () => {
  try {
    const m = await storageApi.mounts("music");
    const writable = (m.mounts ?? []).filter((x) => x.writeable);
    musicUploadMounts.value = writable;
    if (!writable.some((x) => x.id === musicUploadMountId.value)) {
      musicUploadMountId.value = writable.find((x) => x.isDefault)?.id || writable[0]?.id || "";
    }
  } catch {
    // best effort; upload falls back to the backend default mount
  }
};
const fetchMusicFiles = async () => {
  void loadMusicUploadMounts();
  isMusicListLoading.value = true;
  musicManagerStatus.value = "";
  try {
    const token = localStorage.getItem("flat-nas-token") || "";
    const headers: Record<string, string> = {};
    if (token) headers.Authorization = `Bearer ${token}`;
    const res = await fetch("/api/music-list", { headers });
    if (!res.ok) throw new Error(String(res.status));
    const list = (await res.json()) as unknown;
    musicFiles.value = Array.isArray(list)
      ? list.map((x) => {
          if (x && typeof x === "object") {
            const e = x as { path?: unknown; mountId?: string; builtin?: boolean };
            const p = String(e.path || "");
            return e.builtin || !e.mountId ? p : `${e.mountId}:${p}`;
          }
          return String(x);
        }).filter(Boolean)
      : [];
  } catch {
    musicFiles.value = [];
    musicManagerStatus.value = t('settings.messages.fetchFailed');
  } finally {
    isMusicListLoading.value = false;
  }
};


const deleteMusicFile = async (filePath: string) => {
  if (!filePath) return;
  // Removed native confirm as per user request for cleaner UI
  try {
    const token = localStorage.getItem("flat-nas-token");
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (token) headers["Authorization"] = `Bearer ${token}`;

    const colon = filePath.indexOf(":");
    const mountId = colon > 8 ? filePath.slice(0, colon) : "";
    const relPath = mountId ? filePath.slice(colon + 1) : filePath;
    const res = await fetch("/api/music", {
      method: "DELETE",
      headers,
      body: JSON.stringify(mountId ? { path: relPath, mountId } : { path: filePath }),
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || String(res.status));
    }
    await fetchMusicFiles();
  } catch (e: unknown) {
    console.error(e);
    const msg = e instanceof Error ? e.message : String(e);
    alert(`${t('settings.messages.deleteFailed')}: ${msg}`);
  }
};

const metaBusyFile = ref("");
const metaPickerFile = ref("");
const metaCandidates = ref<MusicMetaCandidate[]>([]);
const metaSelectedMbid = ref("");
const metaPickerLoading = ref(false);
const metaPickerError = ref("");
function musicTokenHeaders(): Record<string, string> {
  const token = localStorage.getItem("flat-nas-token");
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (token) headers["Authorization"] = `Bearer ${token}`;
  return headers;
}
const searchMusicMeta = async (filePath: string) => {
  metaBusyFile.value = filePath;
  metaPickerFile.value = filePath;
  metaCandidates.value = [];
  metaSelectedMbid.value = "";
  metaPickerLoading.value = true;
  metaPickerError.value = "";
  try {
    const res = await fetch("/api/music/meta/search", {
      method: "POST",
      headers: musicTokenHeaders(),
      body: JSON.stringify({ path: filePath }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok || !data.success) throw new Error(data.error || String(res.status));
    metaCandidates.value = data.candidates || [];
    if (metaCandidates.value.length) metaSelectedMbid.value = metaCandidates.value[0].mbid;
  } catch (e: unknown) {
    metaPickerError.value = e instanceof Error ? e.message : String(e);
  } finally {
    metaPickerLoading.value = false;
    metaBusyFile.value = "";
  }
};
const applyMusicMeta = async () => {
  if (!metaPickerFile.value || !metaSelectedMbid.value) return;
  metaBusyFile.value = metaPickerFile.value;
  try {
    const res = await fetch("/api/music/meta/apply", {
      method: "POST",
      headers: musicTokenHeaders(),
      body: JSON.stringify({ path: metaPickerFile.value, mbid: metaSelectedMbid.value }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok || !data.success) throw new Error(data.error || String(res.status));
    metaPickerFile.value = "";
    alert("歌曲信息已补全");
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    alert(`补全失败：${msg}`);
  } finally {
    metaBusyFile.value = "";
  }
};
const fetchMusicLyricsFile = async (filePath: string) => {
  metaBusyFile.value = filePath;
  try {
    const res = await fetch("/api/music/lyrics/fetch", {
      method: "POST",
      headers: musicTokenHeaders(),
      body: JSON.stringify({ path: filePath }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok || !data.success) throw new Error(data.error || String(res.status));
    if (data.found) alert(`歌词已保存为同名 .lrc 文件${data.file ? `（${data.file}）` : ""}`);
    else alert("未找到匹配歌词，可手动放入同名 .lrc 文件");
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    alert(`补全歌词失败：${msg}`);
  } finally {
    metaBusyFile.value = "";
  }
};

const metaBatchRunning = ref(false);
const metaBatchStatus = ref<{
  running: boolean;
  cancelled: boolean;
  done: number;
  total: number;
  succeeded: number;
  failed: number;
  skipped: number;
  current: string;
  errors: string[];
} | null>(null);
const metaBatchProgress = computed(() =>
  metaBatchStatus.value?.total ? Math.round((metaBatchStatus.value.done / metaBatchStatus.value.total) * 100) : 0,
);
const metaBatchStatusText = computed(() => {
  const s = metaBatchStatus.value;
  if (!s) return "";
  if (s.running) return `补全中 ${s.done}/${s.total} · 成功 ${s.succeeded} · 失败 ${s.failed} · 跳过 ${s.skipped}`;
  if (s.cancelled) return `补全已取消 ${s.done}/${s.total} · 成功 ${s.succeeded} · 失败 ${s.failed} · 跳过 ${s.skipped}`;
  return `补全完成：成功 ${s.succeeded} · 失败 ${s.failed} · 跳过 ${s.skipped}`;
});
let metaBatchTimer: number | undefined;
const fetchMetaBatchStatus = async () => {
  try {
    const res = await fetch("/api/music/meta/batch/status", { headers: musicTokenHeaders() });
    if (!res.ok) return;
    const data = await res.json();
    metaBatchStatus.value = data;
    metaBatchRunning.value = !!data.running;
    if (!data.running && metaBatchTimer !== undefined) {
      window.clearInterval(metaBatchTimer);
      metaBatchTimer = undefined;
      if (data.total > 0) {
        alert(
          data.cancelled
            ? `补全已取消：成功 ${data.succeeded}，失败 ${data.failed}，跳过 ${data.skipped}`
            : `一键补全完成：成功 ${data.succeeded}，失败 ${data.failed}，跳过 ${data.skipped}`,
        );
        await fetchMusicFiles();
      }
    }
  } catch {
    // keep polling; next tick retries
  }
};
const startMetaBatch = async () => {
  if (metaBatchRunning.value) return;
  metaBatchStatus.value = null;
  try {
    const res = await fetch("/api/music/meta/batch", {
      method: "POST",
      headers: musicTokenHeaders(),
      body: JSON.stringify({}),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok || !data.success) throw new Error(data.error || String(res.status));
    metaBatchRunning.value = true;
    await fetchMetaBatchStatus();
    if (metaBatchRunning.value && metaBatchTimer === undefined) {
      metaBatchTimer = window.setInterval(fetchMetaBatchStatus, 2000);
    }
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    alert(`一键补全失败：${msg}`);
  }
};
const cancelMetaBatch = async () => {
  try {
    await fetch("/api/music/meta/batch/cancel", {
      method: "POST",
      headers: musicTokenHeaders(),
      body: JSON.stringify({}),
    });
    await fetchMetaBatchStatus();
  } catch {
    // status polling will surface the cancelled state
  }
};
onUnmounted(() => {
  if (metaBatchTimer !== undefined) window.clearInterval(metaBatchTimer);
});

const uploadMusic = async (event: Event) => {
  const files = (event.target as HTMLInputElement).files;
  if (!files || files.length === 0) return;

  const formData = new FormData();
  for (let i = 0; i < files.length; i++) {
    const file = files[i];
    if (file) {
      formData.append("files", file);
    }
  }
  if (musicUploadMountId.value) formData.append("mountId", musicUploadMountId.value);

  uploadStatus.value = `${t('settings.messages.uploading')} ${files.length} ${t('settings.messages.files')}`;
  try {
    const token = localStorage.getItem("flat-nas-token");
    const headers: Record<string, string> = {};
    if (token) headers["Authorization"] = `Bearer ${token}`;

    const res = await fetch("/api/music/upload", {
      method: "POST",
      headers,
      body: formData,
    });
    const data = await res.json();
    if (data.success) {
      uploadStatus.value = `${t('settings.messages.uploadSuccess')} ${data.count} ${t('settings.messages.files')}`;
      await fetchMusicFiles();
      setTimeout(() => {
        uploadStatus.value = "";
      }, 3000);
    } else {
      uploadStatus.value = `${t('settings.messages.uploadFailed')}: ${data.error || t('settings.messages.weatherUnknown')}`;
    }
  } catch (e) {
    console.error(e);
    uploadStatus.value = t('settings.messages.uploadError');
  }
};

const formatDockerConnectionError = (error: string, socketPath?: string) => {
  const lower = error.toLowerCase();
  if (lower.includes("docker is disabled")) {
    return "Docker 服务已关闭。\n请先打开“Docker 服务”总开关，再进行连接测试。";
  }
  if (lower.includes("docker not available")) {
    return `Docker 未启用或未配置连接地址。\n容器部署请挂载 /var/run/docker.sock 并设置 dockerHost=unix:///var/run/docker.sock\nSocket: ${socketPath || "-"}`;
  }
  if (lower.includes("docker.sock") || lower.includes("unix:///var/run/docker.sock")) {
    return `无法连接 Docker Socket，请确认宿主机 Docker 已启动，并在容器中挂载 /var/run/docker.sock\nSocket: ${socketPath || "-"}`;
  }
  return `连接失败: ${error}\nSocket: ${socketPath || "-"}`;
};

const checkDockerConnection = async () => {
  if (!isDockerSystemEnabled.value) {
    alert("Docker 服务当前已关闭。\n开启总开关后才会尝试连接 Docker Engine。");
    return;
  }
  try {
    const headers = store.getHeaders();
    const res = await fetch("/api/docker/info", { headers });
    const data = await res.json();
    if (data.success && data.state === "ready") {
      alert(
        `连接成功!\n\nSocket: ${data.socketPath}\n版本: ${data.version.Version}\n系统: ${data.info.OSType} / ${data.info.Architecture}\n容器: ${data.info.Containers}\n名称: ${data.info.Name}`,
      );
    } else if (data.state === "disabled") {
      alert("Docker 服务已关闭。\n请先打开“Docker 服务”总开关。");
    } else {
      alert(formatDockerConnectionError(data.error || "Docker 不可用", data.socketPath));
    }
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    alert("网络错误: " + msg);
  }
};

const isExportingDockerLogs = ref(false);
const exportDockerLogs = async () => {
  if (isExportingDockerLogs.value) return;
  if (!isDockerSystemEnabled.value) {
    alert("Docker 服务当前已关闭，已停止日志导出请求。");
    return;
  }
  try {
    isExportingDockerLogs.value = true;
    const headers = store.getHeaders();
    const res = await fetch("/api/docker/export-logs", { headers });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || String(res.status));
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const ts = new Date().toISOString().replace(/[:.]/g, "-");
    const link = document.createElement("a");
    link.href = url;
    link.download = `docker-logs-${ts}.json`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : String(e);
    alert(`${t('settings.messages.exportFailed')}: ${msg}`);
  } finally {
    isExportingDockerLogs.value = false;
  }
};

// Password Confirm Logic
const showPasswordConfirm = ref(false);
const showMultiUserWarning = ref(false);
const pendingAction = ref<(() => void | Promise<void>) | null>(null);
const confirmTitle = ref("");

const requestAuth = (action: () => void | Promise<void>, title: string) => {
  pendingAction.value = action;
  confirmTitle.value = title;
  showPasswordConfirm.value = true;
};

const onAuthSuccess = async () => {
  const action = pendingAction.value;
  pendingAction.value = null;
  if (!action) return;
  await action();
};

const close = () => emit("update:show", false);

const showPassword = ref(false);

const handleLogin = async () => {
  try {
    const success = await store.login("admin", passwordInput.value);
    if (success) {
      alert(t('settings.messages.loginSuccess'));
      passwordInput.value = "";
    }
  } catch (e: unknown) {
    const msg = e instanceof Error ? e.message : t('settings.validation.enterPassword');
    alert(msg);
  }
};
const handleChangePassword = () => {
  if (!newPasswordInput.value || newPasswordInput.value.length < 4) return alert(t('settings.validation.passwordMin'));
  requestAuth(async () => {
    store.changePassword(newPasswordInput.value);
    store.markDirty();
    await store.saveData(true);
    alert(t('settings.messages.passwordChanged'));
    newPasswordInput.value = "";
  }, t('settings.messages.confirmPassword'));
};

const onMobileDockerDisplayChange = (e: Event) => {
  const checked = (e.target as HTMLInputElement | null)?.checked ?? false;
  const w = dockerWidget.value;
  if (w) {
    w.hideOnMobile = !checked;
    store.markDirty();
  }
};

const handleUltrawideChange = (e: Event) => {
  const checked = (e.target as HTMLInputElement).checked;
  if (checked) {
    alert(t('settings.messages.ultrawideTip'));
  }
};

// Admin User Management
const userList = ref<string[]>([]);
const newUser = ref("");
const newPwd = ref("");
const licenseKey = ref("");

const loadUsers = async () => {
  if (!canManageUsers.value) {
    userList.value = [];
    return;
  }
  const users = await store.fetchUsers();
  if (Array.isArray(users)) {
    userList.value = users;
  }
};

const handleAddUser = async () => {
  if (!newUser.value || !newPwd.value) return alert(t('settings.validation.enterUsernamePassword'));
  try {
    await store.addUser(newUser.value, newPwd.value);
    alert(t('settings.messages.addSuccess'));
    newUser.value = "";
    newPwd.value = "";
    loadUsers();
  } catch (e: unknown) {
    alert((e as Error).message || t('settings.messages.addSuccess'));
  }
};

const handleDeleteUser = async (u: string) => {
  if (!confirm(`${t('settings.messages.confirmDeleteUser')} ${u}？`)) return;
  try {
    await store.deleteUser(u);
    alert(t('settings.messages.deleteSuccess'));
    loadUsers();
  } catch {
    alert(t('settings.messages.deleteFailed'));
  }
};

const handleUploadLicense = async () => {
  if (!licenseKey.value) return alert(t('settings.validation.enterKey'));
  try {
    await store.uploadLicense(licenseKey.value);
    alert(t('settings.messages.licenseSuccess'));
    licenseKey.value = "";
  } catch (e: unknown) {
    alert((e as Error).message || t('settings.messages.licenseFailed'));
  }
};

// Watch for tab change to load users
watch(
  activeTab,
  (val) => {
    if (val === "account" && canManageUsers.value) {
      loadUsers();
    }
  },
  { immediate: true },
);

const toggleAuthMode = async () => {
  const currentMode = store.systemConfig.authMode;
  const newMode = currentMode === "single" ? "multi" : "single";

  if (newMode === "single") {
    if (!confirm(t('settings.messages.confirmSwitchSingle'))) return;
    requestAuth(() => performAuthModeSwitch(newMode), t('settings.messages.confirmSwitchAuth'));
  } else {
    // Show custom warning for multi-user mode switch
    showMultiUserWarning.value = true;
  }
};

const performAuthModeSwitch = async (newMode: string) => {
  const success = await store.updateSystemConfig({ authMode: newMode });
  if (success) {
    close();
    store.logout();
  } else {
    alert(t('settings.messages.switchFailed'));
  }
};

onMounted(() => {
  store.checkUpdate();
});

// 单用户模式：配置版本管理
const versionLabel = ref("");
const versions = ref<{ id: string; label: string; createdAt: number; size: number }[]>([]);
const loadingVersions = ref(false);
const isImporting = ref(false);
/** 上传阶段 | 导入完成后后台补图标 */
const importOverlayMode = ref<"upload" | "icons">("upload");
const importProgress = ref(0);
const importTotal = ref(0);

const findNavItemByIdInStore = (id: string): NavItem | null => {
  for (const g of store.groups) {
    const found = g.items.find((it) => it.id === id);
    if (found) return found;
  }
  return null;
};


const fetchVersions = async () => {
  try {
    loadingVersions.value = true;
    const token = localStorage.getItem("flat-nas-token");
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (token) headers["Authorization"] = `Bearer ${token}`;
    const r = await fetch("/api/config-versions", { headers });
    if (!r.ok) return;
    const j = await r.json();
    versions.value = j.versions || [];
  } finally {
    loadingVersions.value = false;
  }
};

const saveVersion = async () => {
  try {
    const token = localStorage.getItem("flat-nas-token");
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (token) headers["Authorization"] = `Bearer ${token}`;
    const r = await fetch("/api/config-versions", {
      method: "POST",
      headers,
      body: JSON.stringify({ label: versionLabel.value.trim() }),
    });
    if (!r.ok) {
      const d = await r.json().catch(() => ({}));
      alert(`${t('settings.messages.saveFailed')}: ${d.error || r.status}`);
      return;
    }
    versionLabel.value = "";
    await fetchVersions();
  } catch (e) {
    console.error("[SettingsModal][SaveVersion]", e);
  }
};

const restoreVersion = async (id: string) => {
  try {
    if (!confirm(t('settings.messages.confirmRestoreVersion'))) return;
    const token = localStorage.getItem("flat-nas-token");
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (token) headers["Authorization"] = `Bearer ${token}`;
    const r = await fetch("/api/config-versions/restore", {
      method: "POST",
      headers,
      body: JSON.stringify({ id }),
    });
    if (!r.ok) {
      const d = await r.json().catch(() => ({}));
      alert(`${t('settings.messages.restoreFailed')}: ${d.error || r.status}`);
      return;
    }
    window.location.reload();
  } catch (e) {
    console.error("[SettingsModal][RestoreVersion]", e);
  }
};

const deleteVersion = async (id: string) => {
  try {
    const token = localStorage.getItem("flat-nas-token");
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (token) headers["Authorization"] = `Bearer ${token}`;
    const r = await fetch(`/api/config-versions/${encodeURIComponent(id)}`, {
      method: "DELETE",
      headers,
    });
    if (!r.ok) {
      const d = await r.json().catch(() => ({}));
      alert(`${t('settings.messages.deleteFailed')}: ${d.error || r.status}`);
      return;
    }
    await fetchVersions();
  } catch (e) {
    console.error("[SettingsModal][DeleteVersion]", e);
  }
};

onMounted(() => {
  if (hasAdminAccess.value && store.systemConfig.authMode === "single") {
    fetchVersions();
  } else if (store.isLogged) {
    // 非单用户模式下，也允许查看自己的版本
    fetchVersions();
  }
});

const getWebhookUrl = () => {
  return toApiUrl("/api/webhook/lucky/stun");
};


const copyWebhookUrl = () => {
  navigator.clipboard.writeText(getWebhookUrl()).then(() => {
    alert(t('settings.messages.copiedWebhook'));
  });
};

const formatTime = (ts?: number) => {
  if (!ts) return "-";
  return new Date(ts).toLocaleString();
};

onMounted(() => {
  store.fetchLuckyStunData();
});

const isUnknownWidget = (type: string) => {
  const knownTypes = [
    "clock",
    "weather",
    "clockweather",
    "calendar",
    "memo",
    "search",
    "quote",
    "bookmarks",
    "todo",
    "calculator",
    "ip",
    "player",
    "hot",
    "rss",
    "gallery",
    "books",
    "sidebar",
    "iframe",
    "countdown",
    "countup",
    "amap-weather",
    "docker",
    "system-status",
    "status-monitor",
    "file-transfer",
    "music",
  ];

  return !knownTypes.includes(type);
};

const restoreMissingWidgets = () => {
  const defaultWidgets = createDefaultWidgetList(store.isLogged);

  let addedCount = 0;
  defaultWidgets.forEach((def) => {
    const exists = store.widgets.some((w) => w.type === def.type);
    if (!exists) {
      store.widgets.push(def);
      addedCount++;
    }
  });

  if (addedCount > 0) {
    store.markDirty();
    alert(`${t('settings.messages.componentsRestored')} ${addedCount} ${t('settings.messages.missingComponents')}`);
} else {
  alert(t('settings.messages.noMissingComponents'));
  }
};

const addCustomCssWidget = () => {
  const newId = "custom-css-" + Date.now();
  store.widgets.push({
    id: newId,
    type: "custom-css",
    enable: true,
    data: {
      title: t('settings.messages.customComponentTitle'),
      html: t('settings.messages.customComponentHtml'),
      css: `.my-custom-component {\n  padding: 10px;\n  background: linear-gradient(to right, ${TOKEN_COLORS.customCssExampleFrom}, ${TOKEN_COLORS.customCssExampleTo});\n  border-radius: 8px;\n  text-align: center;\n  height: 100%;\n  display: flex;\n  flex-direction: column;\n  justify-content: center;\n}\n.my-custom-component h3 {\n  margin: 0 0 5px 0;\n  color: ;\n}${TOKEN_COLORS.customCssExampleText}`,
    },
    colSpan: 1,
    rowSpan: 1,
    isPublic: true,
  });
  store.markDirty();
};

const addAmapWeatherWidget = () => {
  const newId = "amap-weather-" + Date.now();
  store.widgets.push({
    id: newId,
    type: "amap-weather",
    enable: true,
    data: { city: "110101", apiKey: "" },
    colSpan: 1,
    rowSpan: 1,
    isPublic: true,
  });
  store.markDirty();
  alert(t('settings.messages.weatherAdded'));
};

const addMusicWidget = () => {
  const newId = "music-" + Date.now();
  store.widgets.push({
    id: newId,
    type: "music",
    enable: true,
    data: { title: t('settings.messages.musicTitle'), apiUrl: "", username: "", password: "" },
    colSpan: 1,
    rowSpan: 1,
    isPublic: true,
  });
  store.markDirty();
};

const enableDockerWidget = () => {
  const def: WidgetConfig = {
    id: "docker",
    type: "docker",
    enable: true,
    isPublic: true,
    colSpan: 1,
    rowSpan: 1,
    data: { useMock: false },
  };
  const exists = store.widgets.find((w) => w.type === "docker");
  if (!exists) {
    store.widgets.push(def);
    store.markDirty();
  } else {
    exists.enable = true;
    store.markDirty();
  }
};

const toggleSystemStatusMock = (checked: boolean) => {
  const w = systemStatusWidget.value;
  if (w) {
    if (!w.data) w.data = {};
    w.data.useMock = checked;
    store.markDirty();
  }
};

const enableSystemStatusWidget = () => {
  const def: WidgetConfig = {
    id: "system-status",
    type: "system-status",
    enable: true,
    isPublic: true,
    colSpan: 1,
    rowSpan: 1,
    data: { useMock: false },
  };
  const exists = store.widgets.find((w) => w.type === "system-status");
  if (!exists) {
    store.widgets.push(def);
    store.markDirty();
  } else {
    exists.enable = true;
    store.markDirty();
  }
};

const onMobileSystemStatusDisplayChange = (e: Event) => {
  const checked = (e.target as HTMLInputElement | null)?.checked ?? false;
  const w = systemStatusWidget.value;
  if (w) {
    w.hideOnMobile = !checked;
    store.markDirty();
  }
};

const handleExport = async () => {
  try {
    // 强制立即保存，确保后端数据也是最新的
    store.markDirty();

    const backupData = {
      items: store.items,
      widgets: store.widgets,
      appConfig: store.appConfig,
      groups: store.groups,
      rssFeeds: store.rssFeeds,
      rssCategories: store.rssCategories,
    };
    const jsonString = JSON.stringify(backupData, null, 2);
    const blob = new Blob([jsonString], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `flat-nas-backup-${new Date().toISOString().substring(0, 10).replace(/-/g, "")}.json`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    URL.revokeObjectURL(url);
  } catch (e) {
    alert(t('settings.messages.exportFailed'));
    console.error("[SettingsModal][Export] failed", e);
  }
};

const triggerImport = () => {
  fileInput.value?.click();
};

const AUTO_ICON_CHECK_TIMEOUT_MS = 1500;
const autoIconCache = new Map<string, Promise<string>>();

const checkImage = (url: string, timeoutMs = AUTO_ICON_CHECK_TIMEOUT_MS): Promise<boolean> => {
  return new Promise((resolve) => {
    const img = new Image();
    let settled = false;
    const finalize = (ok: boolean) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timer);
      img.onload = null;
      img.onerror = null;
      // Stop any pending image work once we already know the result.
      img.src = "";
      resolve(ok);
    };
    const timer = window.setTimeout(() => finalize(false), timeoutMs);
    img.onload = () => finalize(true);
    img.onerror = () => finalize(false);
    img.src = url;
  });
};

const getAutoIcon = async (url: string) => {
  if (!url) return "";
  try {
    const urlObj = new URL(url);
    const hostname = urlObj.hostname.toLowerCase();
    const cacheKey = hostname || url;
    let task = autoIconCache.get(cacheKey);

    if (!task) {
      task = (async () => {
        const candidates = [
          `https://www.favicon.vip/get.php?url=${encodeURIComponent(url)}`,
          `https://icon.bqb.cool?url=${encodeURIComponent(url)}`,
          `https://icons.duckduckgo.com/ip3/${hostname}.ico`,
          `${urlObj.origin}/favicon.ico`,
        ];
        for (const src of candidates) {
          if (await checkImage(src)) return src;
        }
        return "";
      })();
      autoIconCache.set(cacheKey, task);
    }

    return await task;
  } catch {
    // ignore
  }
  return "";
};

const handleFileChange = (event: Event) => {
  const file = (event.target as HTMLInputElement).files?.[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = async (e: ProgressEvent<FileReader>) => {
    let sunPanelItemsNeedingIcons: NavItem[] = [];
    try {
      const content = e.target?.result as string;
      let data = JSON.parse(content);

      // SunPanel format support
      if (Array.isArray(data.icons)) {
        const newGroups: NavGroup[] = data.icons.map(
          (
            g: {
              title?: string;
              children?: {
                title?: string;
                url?: string;
                lanUrl?: string;
                description?: string;
                openMethod?: number;
                icon?: { src?: string };
              }[];
            },
            gIdx: number,
          ) => ({
            id: Date.now().toString() + "_" + gIdx,
            title: g.title || "New Group",
            items: (g.children || []).map(
              (
                c: {
                  title?: string;
                  url?: string;
                  lanUrl?: string;
                  description?: string;
                  openMethod?: number;
                  icon?: { src?: string };
                },
                cIdx: number,
              ) => {
                let icon = c.icon?.src || "";
                // Only keep absolute URLs (http/https), discard relative paths (server-local)
                if (!icon.startsWith("http")) {
                  icon = "";
                }

                return {
                  id: Date.now().toString() + "_" + gIdx + "_" + cIdx,
                  title: c.title || "New Item",
                  url: c.url || "",
                  lanUrl: c.lanUrl || "",
                  icon: icon,
                  description1: c.description || "",
                  // SunPanel: 2 usually means new tab
                  openInNewTab: c.openMethod === 2,
                  isPublic: true,
                };
              },
            ),
          }),
        );

        // SunPanel：先快速导入；图标在「导入成功」后于后台抓取并单独保存（见下方 POST 之后逻辑）
        const allItems = newGroups.flatMap((g) => g.items);
        sunPanelItemsNeedingIcons = allItems.filter((it) => !it.icon && !!(it.url || it.lanUrl));

        // Preserve existing config, append new groups
        const existingGroups = store.groups;
        const finalGroups = [...existingGroups, ...newGroups];

        data = {
          groups: finalGroups,
          items: finalGroups.flatMap((g) => g.items),
          widgets: store.widgets,
          appConfig: store.appConfig,
        };
      } else if ((!data.groups || data.groups.length === 0) && data.items) {
        const items = data.items.map((item: NavItem) => ({
          ...item,
          isPublic: item.isPublic ?? true,
        }));
        data.groups = [{ id: Date.now().toString(), title: "默认分组", items: items }];
      }
      if ("password" in data) {
        delete data.password;
      }

      isImporting.value = true;
      importOverlayMode.value = "upload";
      importProgress.value = 0;
      importTotal.value = 0;

      const token = localStorage.getItem("flat-nas-token");
      const headers: Record<string, string> = { "Content-Type": "application/json" };
      if (token) headers["Authorization"] = `Bearer ${token}`;

      const r = await fetch("/api/data/import", {
        method: "POST",
        headers,
        body: JSON.stringify(data),
      });
      if (!r.ok) throw new Error("import_post_failed:" + r.status);

      await store.fetchData();

      if (sunPanelItemsNeedingIcons.length > 0) {
        importOverlayMode.value = "icons";
        importTotal.value = sunPanelItemsNeedingIcons.length;
        importProgress.value = 0;

        const batchSize = 10;
        for (let i = 0; i < sunPanelItemsNeedingIcons.length; i += batchSize) {
          const batch = sunPanelItemsNeedingIcons.slice(i, i + batchSize);
          await Promise.all(
            batch.map(async (refItem) => {
              try {
                const live = findNavItemByIdInStore(refItem.id);
                if (!live || live.icon) return;
                const targetUrl = live.url || live.lanUrl;
                if (targetUrl) {
                  const icon = await getAutoIcon(targetUrl);
                  if (icon) live.icon = icon;
                }
              } finally {
                importProgress.value++;
              }
            }),
          );
        }

        const saveResult = await store.saveData(true, true);
        if (saveResult !== "saved" && saveResult !== "no_change") {
          console.warn("[SettingsModal][Import] post-icon saveData:", saveResult);
          if (saveResult === "conflict") {
            alert(t('settings.messages.configConflict'));
            return;
          }
        }
      }

      alert(t('settings.messages.importSuccess'));
    } catch (err) {
      alert(t('settings.messages.importFailed'));
      console.error("[SettingsModal][Import] failed", err);
    } finally {
      if (fileInput.value) fileInput.value.value = "";
      isImporting.value = false;
      importOverlayMode.value = "upload";
      importProgress.value = 0;
      importTotal.value = 0;
    }
  };
  reader.readAsText(file);
};

const saveDefaultBtnText = ref("设为默认模板");

const handleReset = async () => {
  requestAuth(async () => {
    // 密码验证通过后直接执行
    try {
      const token = localStorage.getItem("flat-nas-token");
      const headers: Record<string, string> = { "Content-Type": "application/json" };
      if (token) headers["Authorization"] = `Bearer ${token}`;

      const r = await fetch("/api/reset", {
        method: "POST",
        headers,
      });
      if (!r.ok) {
        const data = await r.json().catch(() => ({}));
        throw new Error(data.error || "reset_failed");
      }
      // 移除成功弹窗，直接刷新
      window.location.reload();
    } catch (e: unknown) {
      const err = e as Error;
      alert("恢复失败: " + (err.message || "未知错误"));
      console.error("[SettingsModal][Reset] failed", e);
    }
  }, "请输入密码以确认恢复初始化");
};

const handleSaveAsDefault = async () => {
  requestAuth(async () => {
    // 密码验证通过后直接执行
    try {
      const token = localStorage.getItem("flat-nas-token");
      const headers: Record<string, string> = { "Content-Type": "application/json" };
      if (token) headers["Authorization"] = `Bearer ${token}`;

      const r = await fetch("/api/default/save", {
        method: "POST",
        headers,
      });
      if (!r.ok) {
        const data = await r.json().catch(() => ({}));
        throw new Error(data.error || "save_default_failed");
      }

      // 移除成功弹窗，使用按钮文字反馈
      saveDefaultBtnText.value = "保存成功！";
      setTimeout(() => {
        saveDefaultBtnText.value = "设为默认模板";
      }, 2000);
    } catch (e: unknown) {
      const err = e as Error;
      alert("保存失败: " + (err.message || "未知错误"));
      console.error("[SettingsModal][SaveDefault] failed", e);
    }
  }, "请输入密码以确认保存默认模板");
};

const normalizeFileTransferWidgets = () => {
  const list = store.widgets;
  const all = list.filter((w) => w.type === "file-transfer");
  if (all.length === 0) return;

  const keep = all.find((w) => w.id === "file-transfer") || all[0]!;
  let changed = false;

  for (let i = list.length - 1; i >= 0; i--) {
    const w = list[i];
    if (w && w.type === "file-transfer" && w.id !== keep.id) {
      list.splice(i, 1);
      changed = true;
    }
  }

  if (
    keep.id !== "file-transfer" &&
    !list.some((w) => w.id === "file-transfer" && w.type !== "file-transfer")
  ) {
    keep.id = "file-transfer";
    changed = true;
  }

  if (changed) store.markDirty();
};

// 修复：移除 computed 中的副作用，改用 onMounted 初始化
onMounted(() => {
  store.widgets.forEach((w: WidgetConfig) => {
    if (w.type === "iframe" && !w.data) {
      w.data = { url: "" };
    }
  });
  normalizeFileTransferWidgets();
});

const addIframeWidget = () => {
  const newId = "w-" + Date.now();
  store.widgets.push({
    id: newId,
    type: "iframe",
    enable: true,
    data: { url: "" },
    colSpan: 2,
    rowSpan: 2,
    isPublic: true,
  });
  store.markDirty();
};

const addCountdownWidget = () => {
  const newId = "w-cd-" + Date.now();
  store.widgets.push({
    id: newId,
    type: "countdown",
    enable: true,
    data: {
      targetDate: "",
      title: "重要时刻",
      style: "card",
    },
    colSpan: 1,
    rowSpan: 1,
    isPublic: true,
  });
  store.markDirty();
};

const addCountUpWidget = () => {
  const newId = "w-cup-" + Date.now();
  store.widgets.push({
    id: newId,
    type: "countup",
    enable: true,
    data: {
      startTime: new Date().toISOString().slice(0, 16),
      title: "正计时",
      style: "card",
      isRunning: false,
      totalPauseDuration: 0,
      pauseStartTime: null,
    },
    colSpan: 1,
    rowSpan: 1,
    isPublic: true,
  });
  store.markDirty();
};

const removeWidget = (id: string) => {
  widgetToDeleteId.value = id;
  showDeleteWidgetConfirm.value = true;
};

const deleteWidget = (id: string) => {
  removeWidget(id);
};

// Wallpaper Library Logic
// Wallpaper logic moved to WallpaperLibrary.vue
// Keeping minimal code if needed, or remove completely if unused.
// Since we removed the UI that uses these functions, we can remove the functions too.
// However, to be safe and clean, I will remove the unused refs and functions.

/* Removed: wallpapers, loadingWallpapers, fetchWallpapers, deleteWallpaper, uploadWallpaperInput, triggerWallpaperUpload, handleWallpaperUpload */
/* Removed: mobileWallpapers, loadingMobileWallpapers, fetchMobileWallpapers, deleteMobileWallpaper, uploadMobileWallpaperInput, triggerMobileWallpaperUpload, handleMobileWallpaperUpload */

onMounted(() => {
  // Removed wallpaper fetches
});

// Dragging Logic
const modalPosition = ref({ x: 0, y: 0 });
const isDragging = ref(false);
const dragStart = { x: 0, y: 0 };
const initialModalPosition = { x: 0, y: 0 };

const onMouseDown = (e: MouseEvent) => {
  // Prevent dragging if clicking on interactive elements
  if ((e.target as HTMLElement).closest("button, input, textarea, a, .no-drag")) return;

  isDragging.value = true;
  dragStart.x = e.clientX;
  dragStart.y = e.clientY;
  initialModalPosition.x = modalPosition.value.x;
  initialModalPosition.y = modalPosition.value.y;

  window.addEventListener("mousemove", onMouseMove);
  window.addEventListener("mouseup", onMouseUp);
};

const onMouseMove = (e: MouseEvent) => {
  if (!isDragging.value) return;
  const dx = e.clientX - dragStart.x;
  const dy = e.clientY - dragStart.y;
  modalPosition.value.x = initialModalPosition.x + dx;
  modalPosition.value.y = initialModalPosition.y + dy;
};

const onMouseUp = () => {
  isDragging.value = false;
  window.removeEventListener("mousemove", onMouseMove);
  window.removeEventListener("mouseup", onMouseUp);
};

// Nav Dragging Logic
const navRef = ref<HTMLElement | null>(null);
const isNavDragging = ref(false);
const navStartX = ref(0);
const navScrollLeft = ref(0);

const onNavMouseDown = (e: MouseEvent) => {
  if (!navRef.value) return;
  isNavDragging.value = true;
  navStartX.value = e.pageX - navRef.value.offsetLeft;
  navScrollLeft.value = navRef.value.scrollLeft;
};

const onNavMouseMove = (e: MouseEvent) => {
  if (!isNavDragging.value || !navRef.value) return;
  e.preventDefault();
  const x = e.pageX - navRef.value.offsetLeft;
  const walk = (x - navStartX.value) * 2;
  navRef.value.scrollLeft = navScrollLeft.value - walk;
};

const onNavMouseUp = () => {
  isNavDragging.value = false;
};

watch(
  () => props.show,
  (val) => {
    if (val && activeTab.value === "account" && store.isLogged) {
      if (canManageUsers.value) {
        loadUsers();
      }
      if (store.systemConfig.authMode === "single" || !canManageUsers.value) {
        fetchVersions();
      }
    }
  },
);

watch(activeTab, (val) => {
  if (val === "account" && store.isLogged && (store.systemConfig.authMode === "single" || !canManageUsers.value)) {
    fetchVersions();
  }
});
</script>

<template>
  <OverlayMotion
    :show="show"
    :z-index="50"
    overlay-class="bg-overlay-30 p-3"
    panel-class="w-full max-w-3xl"
    @close="close"
  >
    <div
      v-if="isImporting"
      class="fixed inset-0 z-[60] bg-overlay-50 flex items-center justify-center"
    >
      <div class="bg-surface rounded-xl p-6 shadow-2xl max-w-sm w-full mx-4 text-center space-y-4">
        <div
          class="animate-spin rounded-full h-12 w-12 border-4 border-blue-500 border-t-transparent mx-auto"
        ></div>
        <div>
          <h3 class="text-lg font-bold text-ink">
            {{ importOverlayMode === "upload" ? $t('settings.messages.importingConfig') : $t('settings.messages.fetchingIcons') }}
          </h3>
          <p class="text-sm text-ink-muted mt-1">
            <template v-if="importOverlayMode === 'upload'">
              {{ $t('settings.messages.savingToServer') }}
            </template>
            <template v-else>
              {{ $t('settings.messages.configSavedFetchingIcons') }}
            </template>
          </p>
        </div>
        <div v-if="importOverlayMode === 'icons' && importTotal > 0" class="space-y-1">
          <div class="w-full bg-line rounded-full h-2.5 overflow-hidden">
            <div
              class="bg-blue-600 h-2.5 rounded-full transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] duration-300 ease-out"
              :style="{ width: `${(importProgress / importTotal) * 100}%` }"
            ></div>
          </div>
          <p class="text-xs text-ink-muted">{{ $t('settings.messages.iconProgress') }} {{ importProgress }} / {{ importTotal }}</p>
        </div>
      </div>
    </div>

    <div
      class="rounded-2xl shadow-2xl w-full max-w-3xl overflow-hidden flex flex-col md:flex-row h-[calc(100dvh-1.5rem)] md:h-[min(480px,90dvh)] relative"
      :class="isNightDaylightMode ? 'night-settings bg-slate-900/60 text-slate-100 border border-media-10' : 'bg-surface'"
      :style="{ transform: `translate(${modalPosition.x}px, ${modalPosition.y}px)` }"
      @wheel.stop
    >
      <button aria-label="关闭"
        @click="close"
        class="absolute top-3 right-3 bg-red-100 hover:bg-red-200 text-red-500 hover:text-red-900 z-10 w-11 h-11 rounded-xl flex items-center justify-center shadow-sm transition-colors"
      >
        <svg
          xmlns="http://www.w3.org/2000/svg"
          class="h-4 w-4"
          fill="none"
          viewBox="0 0 24 24"
          stroke="currentColor"
          stroke-width="2.5"
        >
          <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
        </svg>
      </button>

      <div
        class="w-full md:w-1/4 bg-transparent border-b md:border-b-0 md:border-r border-line p-3 flex flex-col md:flex-col shrink-0 cursor-move glass-panel"
        @mousedown="onMouseDown"
      >
        <h2 class="text-xl font-bold text-ink mb-3 md:mb-4 px-2">{{ $t('settings.title') }}</h2>
        <nav
          ref="navRef"
          class="flex flex-row md:flex-col gap-1 md:gap-0 md:space-y-0.5 overflow-x-auto md:overflow-visible pb-1 md:pb-0 no-drag cursor-grab active:cursor-grabbing overscroll-x-contain scroll-px-2"
          @mousedown="onNavMouseDown"
          @mousemove="onNavMouseMove"
          @mouseup="onNavMouseUp"
          @mouseleave="onNavMouseUp"
          @wheel.stop.passive="handleNavWheel"
        >
          <button
            @click="activeTab = 'style'"
            :class="
              activeTab === 'style'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted'
"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            {{ $t('settings.tabs.style') }}
          </button>
          <button
            @click="activeTab = 'widgets'"
            :class="
              activeTab === 'widgets'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted'
"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            {{ $t('settings.tabs.widgets') }}
          </button>
          <button
            @click="activeTab = 'storage'"
            :class="
              activeTab === 'storage'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted'
            "
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            存储中心
          </button>

          <button
            @click="activeTab = 'universal-window'"
            :class="
              activeTab === 'universal-window'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted'
"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            {{ $t('settings.tabs.universalWindow') }}
          </button>
          <button
            @click="activeTab = 'account'"
            :class="
              activeTab === 'account'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted'
"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            {{ $t('settings.tabs.account') }}
          </button>
          <button
            v-if="store.isLogged"
            @click="activeTab = 'mcp'"
            :class="
              activeTab === 'mcp'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted'
"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            {{ $t('settings.tabs.mcp') }}
          </button>
          <button
            @click="activeTab = 'network'"
            :class="[
              'px-3 py-2.5 min-h-11 text-sm transition-colors text-left flex items-center gap-1.5',
              activeTab === 'network'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted',
            ]"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 rounded-lg text-xs md:text-sm"
          >
            {{ $t('settings.tabs.network') }}
          </button>
          <button
            @click="activeTab = 'lucky-stun'"
            :class="
              activeTab === 'lucky-stun'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted'
"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            {{ $t('settings.tabs.luckyStun') }}
          </button>
          <button
            @click="activeTab = 'about'"
            :class="
              activeTab === 'about'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-red-500 hover:bg-red-50 font-medium'
"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            {{ $t('settings.tabs.about') }}
          </button>
          <button
            @click="activeTab = 'language'"
            :class="
              activeTab === 'language'
                ? 'selected-outline text-ink'
                : 'border border-transparent text-ink-secondary hover:bg-surface-muted'
"
            class="whitespace-nowrap md:whitespace-normal w-auto md:w-full shrink-0 text-left px-2.5 py-2 text-xs md:px-3 md:py-2.5 min-h-11 rounded-lg md:text-sm transition-colors"
          >
            {{ $t('settings.tabs.language') }}
          </button>
        </nav>
        <div v-if="iconSrc" class="mt-auto px-3 pb-3 hidden md:flex justify-center">
          <img decoding="async" loading="lazy" :src="iconSrc" class="w-1/4 h-auto rounded-lg shadow-sm" alt="Custom Icon" />
        </div>
      </div>

      <div class="flex-1 flex flex-col bg-transparent overflow-hidden glass-panel">
        <div class="flex-1 p-3 overflow-y-auto overscroll-contain" @wheel.stop>
          <div v-if="activeTab === 'style'" class="space-y-4">
            <div class="border-t border-line pt-4">
              <h3 class="text-base font-bold mb-4 text-ink">{{ $t('settings.sections.basicInfo') }}</h3>
              <div class="space-y-2">
                <div>
                  <label class="text-sm font-medium text-ink-secondary mb-1 block">{{ $t('settings.sections.siteTitle') }}</label>
                  <input aria-label="站点标题"
                    v-model="store.appConfig.customTitle"
                    type="text"
                    class="w-full px-2 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm"
                  />
                </div>
                <div>
                  <label class="text-sm font-medium text-ink-secondary mb-1 block">{{ $t('settings.sections.themeMode') }}</label>
                  <select aria-label="主题模式"
                    v-model="themePreference"
                    @change="handleThemeChange"
                    class="w-full px-2 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm bg-surface text-ink"
                  >
                    <option value="system">{{ $t('settings.sections.themeSystem') }}</option>
                    <option value="light">{{ $t('settings.sections.themeLight') }}</option>
                    <option value="dark">{{ $t('settings.sections.themeDark') }}</option>
                  </select>
                </div>
                <div>
                  <label class="text-sm font-medium text-ink-secondary mb-1 block">{{ $t('settings.sections.backgroundImage') }}</label>
                  <div class="border border-line rounded-xl p-2 bg-surface/60">
                    <IconUploader
                      v-model="store.appConfig.background"
                      @update:modelValue="store.markDirty()"
                      :crop="false"
                      :previewStyle="{
                        filter: `blur(${store.appConfig.backgroundBlur ?? 0}px)`,
                        transform: 'scale(1.1)',
                      }"
                      :overlayStyle="{
                        backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${store.appConfig.backgroundMask ?? 0} * 100%), transparent)`,
                      }"
                    />
                    <div class="mt-2 flex justify-between items-center">
                      <button
                        v-if="store.appConfig.background"
                        @click="
                          store.appConfig.background = '';
                          store.markDirty();
                        "
                        class="text-xs text-red-500 hover:text-red-600 px-2 py-1 rounded bg-red-50 hover:bg-red-100 transition-colors"
                      >
                        清除背景
                      </button>
                      <button
                        @click="showWallpaperLibrary = true"
                        class="text-xs text-blue-600 hover:text-blue-700 font-bold flex items-center gap-1 ml-auto px-2 py-1 rounded bg-blue-50 hover:bg-blue-100 transition-colors"
                      >
                        {{ $t('settings.sections.manageWallpaperLibrary') }}
                      </button>
                    </div>
                  </div>
                </div>
                <div class="space-y-2">
                  <div class="flex items-center justify-between rounded-xl border border-line bg-surface/70 px-3 py-2">
                    <div class="flex flex-col">
                      <span class="text-sm font-medium text-ink-secondary">{{ $t('settings.sections.dayMode') }}</span>
                      <span class="text-xs text-ink-muted"
                        >{{ $t('settings.sections.dayModeDesc') }}
                        {{ daylightMaskPercent }}%</span
                      >
                    </div>
                    <div class="flex items-center gap-2">
                      <div
                        class="flex items-center gap-1 px-2 py-1 rounded-lg border border-line bg-surface/80 text-ink-secondary"
                      >
                        <input aria-label="日光模式遮罩百分比"
                          v-model.number="daylightMaskPercent"
                          type="number"
                          min="0"
                          max="100"
                          step="1"
                          class="w-12 text-xs bg-transparent outline-none"
                        />
                        <span class="text-xs">%</span>
                      </div>
                      <label class="relative inline-flex items-center cursor-pointer">
                        <input aria-label="日光模式"
                          type="checkbox"
                          class="sr-only peer"
                          :checked="store.appConfig.daylightModeEnabled"
                          @change="
                            (e) => {
                              store.appConfig.daylightModeEnabled = (
                                e.target as HTMLInputElement
                              ).checked;
                              store.markDirty();
                            }
                          "
                        />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-yellow-400"
                        ></div>
                      </label>
                    </div>
                  </div>
                  <div class="flex items-center justify-between rounded-xl border border-line bg-surface/70 px-3 py-2">
                    <div class="flex flex-col">
                      <span class="text-sm font-medium text-ink-secondary">{{ $t('settings.sections.weatherEffect') }}</span>
                      <span class="text-xs text-ink-muted">{{ $t('settings.sections.weatherEffectDesc') }}</span>
                    </div>
                    <label class="relative inline-flex items-center cursor-pointer">
                      <input aria-label="天气特效"
                        type="checkbox"
                        class="sr-only peer"
                        :checked="store.appConfig.weatherEffectEnabled"
                        @change="
                          (e) => {
                            store.appConfig.weatherEffectEnabled = (
                              e.target as HTMLInputElement
                            ).checked;
                            store.markDirty();
                          }
                        "
                      />
                      <div
                        class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-500"
                      ></div>
                    </label>
                  </div>
                </div>
                <div>
                  <label class="text-sm font-medium text-ink-secondary mb-1 block">{{ $t('settings.sections.solidColor') }}</label>
                  <div class="flex flex-wrap items-center gap-2">
                    <input aria-label="纯色背景颜色"
                      type="color"
                      v-model="solidBackgroundColorProxy"
                      class="w-10 h-10 shrink-0 rounded cursor-pointer border-0 p-0"
                    />
                    <input aria-label="纯色背景色值"
                      v-model="store.appConfig.solidBackgroundColor"
                      @change="store.markDirty()"
                      type="text"
                      :placeholder="TOKEN_COLORS.surfaceRaised"
                      class="flex-1 min-w-[7rem] px-2 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm"
                    />
                    <button
                      @click="
                        store.appConfig.solidBackgroundColor = '';
                        store.markDirty();
                      "
                      class="shrink-0 whitespace-nowrap px-3 h-8 rounded-lg bg-red-50 hover:bg-red-100 flex items-center justify-center text-red-500 transition-colors text-xs font-medium"
                      :title="$t('settings.extraSections.clearSolidBg')"
                    >
                      {{ $t('settings.extraSections.resetBtn') }}
                    </button>
                    <button
                      @click="setSolidColorAsWallpaper"
                      class="shrink-0 whitespace-nowrap px-3 h-8 rounded-lg bg-blue-50 hover:bg-blue-100 flex items-center justify-center text-blue-600 transition-colors text-xs font-medium"
                      :title="$t('settings.sections.setAsWallpaper')"
                    >
                      {{ $t('settings.sections.setAsWallpaper') }}
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <WallpaperLibrary v-model:show="showWallpaperLibrary" @select="handleWallpaperSelect" />

            <div class="border-t border-line pt-4">
              <h3 class="text-base font-bold mb-4 text-ink">{{ $t('settings.sections.layout') }}</h3>
              <div class="mb-2">
                <h4 class="text-sm font-medium text-ink-secondary mb-2">{{ $t('settings.sections.topBarLayout') }}</h4>
                <div class="flex gap-2">
                  <button
                    @click="store.appConfig.titleAlign = 'left'"
                    class="flex-1 p-2 border-2 rounded-xl flex items-center justify-center gap-2 transition-colors"
                    :class="
                      store.appConfig.titleAlign === 'left'
                        ? 'selected-outline text-ink'
                        : 'border-line text-ink-muted bg-surface hover:bg-surface-muted'
"
                  >
                    <span class="text-sm">{{ $t('settings.sections.standardLayout') }}</span>
                  </button>
                  <button
                    @click="store.appConfig.titleAlign = 'right'"
                    class="flex-1 p-2 border-2 rounded-xl flex items-center justify-center gap-2 transition-colors"
                    :class="
                      store.appConfig.titleAlign === 'right'
                        ? 'selected-outline text-ink'
                        : 'border-line text-ink-muted bg-surface hover:bg-surface-muted'
"
                  >
                    <span class="text-sm">{{ $t('settings.sections.invertedLayout') }}</span>
                  </button>
                  <button
                    @click="
                      store.appConfig.hideHeaderOnMobile = !store.appConfig.hideHeaderOnMobile
                    "
                    class="flex flex-1 p-2 border-2 rounded-xl items-center justify-center gap-2 transition-colors"
                    :class="
                      store.appConfig.hideHeaderOnMobile
                        ? 'selected-outline text-ink'
                        : 'border-line text-ink-muted bg-surface hover:bg-surface-muted'
"
                  >
                    <span class="text-sm">{{ $t('settings.sections.hideHeaderOnMobile') }}</span>
                  </button>
                </div>
              </div>
              <div class="grid grid-cols-2 gap-4 mb-2">
                <div>
                  <h3 class="text-sm font-medium text-ink-secondary mb-1">{{ $t('settings.sections.titleSizeLabel') }}</h3>
                  <input aria-label="标题字号"
                    type="range"
                    v-model.number="store.appConfig.titleSize"
                    min="20"
                    max="80"
                    class="w-full h-2 bg-line rounded-lg appearance-none cursor-pointer accent-blue-400"
                  />
                </div>
                <div>
                  <h3 class="text-sm font-medium text-ink-secondary mb-1">{{ $t('settings.sections.titleColorLabel') }}</h3>
                  <div class="flex items-center gap-2">
                    <input aria-label="标题颜色"
                      type="color"
                      v-model="store.appConfig.titleColor"
                      class="w-10 h-10 rounded cursor-pointer border-0 p-0"
                    />
                    <button
                      @click="store.appConfig.titleColor = TOKEN_COLORS.white"
                      class="px-3 h-8 rounded-lg bg-red-50 hover:bg-red-100 flex items-center justify-center text-red-500 transition-colors text-xs font-medium"
                      :title="$t('settings.extraSections.resetColor')"
                    >
                      {{ $t('settings.extraSections.resetBtn') }}
                    </button>
                  </div>
                </div>
              </div>
              <div class="mb-2">
                <h4 class="text-sm font-medium text-ink-secondary mb-2">{{ $t('settings.sections.webLayout') }}</h4>
                <div
                  class="flex items-center justify-between border border-line rounded-xl p-3"
                >
                  <span class="text-sm font-bold text-ink">{{ $t('settings.sections.displayMode') }}</span>
                  <div class="flex items-center gap-2">
                    <div
                      class="relative h-9 w-[11.25rem] rounded-full bg-surface-raised/90 p-1 flex items-center select-none shadow-inner focus-within:ring-2 focus-within:ring-green-300/60 focus-within:ring-offset-2 focus-within:ring-offset-white/60"
                    >
                      <div
                        class="absolute top-1 bottom-1 left-1 w-[calc(50%-4px)] rounded-full bg-green-500 shadow-sm shadow-green-500/25 transition-transform duration-200"
                        :class="
                          store.appConfig.webGroupPagination
                            ? 'translate-x-[calc(100%+4px)]'
                            : 'translate-x-0'
"
                      ></div>
                      <button
                        type="button"
                        class="relative z-10 w-1/2 h-full text-xs font-bold rounded-lg transition-colors focus-visible:outline-none"
                        :class="
                          store.appConfig.webGroupPagination
                            ? 'text-ink-secondary hover:text-ink'
                            : 'text-media'
"
                        @click="store.appConfig.webGroupPagination = false"
                      >
                        {{ $t('settings.sections.singleColumn') }}
                      </button>
                      <button
                        type="button"
                        class="relative z-10 w-1/2 h-full text-xs font-bold rounded-lg transition-colors focus-visible:outline-none"
                        :class="
                          store.appConfig.webGroupPagination
                            ? 'text-media'
                            : 'text-ink-secondary hover:text-ink'
"
                        @click="store.appConfig.webGroupPagination = true"
                      >
                        {{ $t('settings.sections.pageByGroup') }}
                      </button>
                    </div>
                    <button
                      type="button"
                      class="h-9 px-3 rounded-xl text-xs font-bold border transition-colors focus-visible:outline-none"
                      :disabled="!store.appConfig.webGroupPagination"
                      :class="
                        !store.appConfig.webGroupPagination
                          ? 'bg-surface-muted text-ink-faint border-line cursor-not-allowed'
                          : store.appConfig.webGroupPaginationDisableFlip
                            ? 'bg-red-500 text-media border-red-500 hover:bg-red-600'
                            : 'bg-surface text-ink-secondary border-line hover:bg-surface-muted'
"
                      @click="
                        store.appConfig.webGroupPaginationDisableFlip =
                          !store.appConfig.webGroupPaginationDisableFlip
                      "
                    >
                      {{ $t('settings.sections.disablePagination') }}
                    </button>
                  </div>
                </div>
              </div>

              <div class="grid grid-cols-2 gap-4 mt-4">
                <div>
                  <h3 class="text-sm font-medium text-ink-secondary mb-1">{{ $t('settings.sections.widgetAreaSize') }}</h3>
                  <div class="flex items-center gap-2">
                    <input aria-label="组件区列数"
                      type="number"
                      v-model.number="store.appConfig.widgetAreaCols"
                      min="0.5"
                      step="0.5"
                      max="16"
                      class="w-20 px-2 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm bg-surface"
                    />
                    <span class="text-xs text-ink-muted select-none">×</span>
                    <input aria-label="组件区行数"
                      type="number"
                      v-model.number="store.appConfig.widgetAreaRows"
                      min="0.5"
                      step="0.5"
                      max="16"
                      class="w-20 px-2 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm bg-surface"
                    />
                    <span class="ml-auto text-xs text-ink-muted w-14 text-right"
                      >{{ store.appConfig.widgetAreaCols ?? 4 }}×{{
                        store.appConfig.widgetAreaRows ?? 4
                      }}</span
                    >
                  </div>
                </div>
                <div>
                  <h3 class="text-sm font-medium text-ink-secondary mb-1">{{ $t('settings.sections.groupVerticalGap') }}</h3>
                  <div class="flex items-center gap-2">
                    <input aria-label="分组间距"
                      type="range"
                      v-model.number="store.appConfig.groupGap"
                      min="0"
                      max="100"
                      step="5"
                      class="min-w-0 flex-1 h-2 bg-line rounded-lg appearance-none cursor-pointer accent-blue-400"
                    />
                    <span class="shrink-0 w-6 text-right text-xs text-ink-muted">{{
                      store.appConfig.groupGap ?? 30
                    }}</span>
                  </div>
                </div>
                <div>
                  <h3 class="text-sm font-medium text-ink-secondary mb-1">{{ $t('settings.sections.mouseHoverEffect') }}</h3>
                  <select aria-label="鼠标悬停效果"
                    v-model="store.appConfig.mouseHoverEffect"
                    class="w-full px-3 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm bg-surface"
                  >
                    <option value="scale">{{ $t('settings.sections.hoverScale') }}</option>
                    <option value="lift">{{ $t('settings.sections.hoverLift') }}</option>
                    <option value="glow">{{ $t('settings.sections.hoverGlow') }}</option>
                    <option value="none">{{ $t('settings.sections.hoverNone') }}</option>
                  </select>
                </div>
              </div>
            </div>

            <div class="border-t border-line pt-4">
              <h3 class="text-base font-bold mb-4 text-ink">{{ $t('settings.sections.footerSettings') }}</h3>
              <div class="space-y-2">
                <div class="flex items-center justify-between">
                  <label class="text-sm font-medium text-ink-secondary">{{ $t('settings.sections.showVisitorStats') }}</label>
                  <label class="relative inline-flex items-center cursor-pointer">
                    <input aria-label="显示页脚统计"
                      type="checkbox"
                      v-model="store.appConfig.showFooterStats"
                      class="sr-only peer"
                    />
                    <div
                      class="relative w-11 h-6 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-5 after:w-5 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-600"
                    ></div>
                  </label>
                </div>
                <div class="grid grid-cols-2 gap-4">
                  <div>
                    <label class="text-sm font-medium text-ink-secondary mb-1 block"
                      >{{ $t('settings.sections.footerHeight') }}</label
                    >
                    <div class="text-xs text-ink-muted mb-1">{{ $t('settings.sections.footerHeightDesc') }}</div>
                    <input aria-label="页脚高度"
                      type="number"
                      v-model="store.appConfig.footerHeight"
                      class="w-full px-3 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm"
                      placeholder="0"
                    />
                  </div>
                  <div>
                    <label class="text-sm font-medium text-ink-secondary mb-1 block"
                      >{{ $t('settings.sections.footerContentWidth') }}</label
                    >
                    <div class="text-xs text-ink-muted mb-1">{{ $t('settings.sections.footerContentWidthDesc') }}</div>
                    <input aria-label="页脚内容宽度"
                      type="number"
                      v-model="store.appConfig.footerWidth"
                      class="w-full px-3 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm"
                      placeholder="1280"
                    />
                  </div>
                </div>
                <div class="grid grid-cols-2 gap-4">
                  <div>
                    <label class="text-sm font-medium text-ink-secondary mb-1 block"
                      >{{ $t('settings.sections.footerMarginBottom') }}</label
                    >
                    <div class="text-xs text-ink-muted mb-1">{{ $t('settings.sections.footerMarginBottomDesc') }}</div>
                    <input aria-label="页脚底部间距"
                      type="number"
                      v-model="store.appConfig.footerMarginBottom"
                      class="w-full px-3 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm"
                      placeholder="0"
                    />
                  </div>
                  <div>
                    <label class="text-sm font-medium text-ink-secondary mb-1 block"
                      >{{ $t('settings.sections.footerFontSize') }}</label
                    >
                    <div class="text-xs text-ink-muted mb-1">{{ $t('settings.sections.footerFontSizeDesc') }}</div>
                    <input aria-label="页脚字号"
                      type="number"
                      v-model="store.appConfig.footerFontSize"
                      class="w-full px-3 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm"
                      placeholder="12"
                    />
                  </div>
                </div>
                <div>
                  <label class="text-sm font-medium text-ink-secondary mb-1 block"
                    >{{ $t('settings.sections.customFooterHtml') }}</label
                  >
                  <textarea
                    v-model="store.appConfig.footerHtml"
                    rows="3"
                    :placeholder="$t('settings.sections.customFooterHtmlPlaceholder')"
                    class="w-full px-3 py-2 border border-line rounded-xl focus:border-ink outline-none text-sm font-mono"
                  ></textarea>
                </div>
              </div>
            </div>
          </div>

          <div v-if="activeTab === 'widgets'" class="space-y-4">
            <div class="flex items-center justify-between mb-4 mr-8">
              <h3 class="text-base font-bold text-ink border-b border-line pb-1">
                {{ $t('settings.sections.desktopWidgets') }}
              </h3>
              <div class="flex items-center gap-3 text-xs mr-[0.625rem]">
                <button
                  @click="restoreMissingWidgets"
                  class="text-ink-secondary hover:text-ink underline mr-2"
                >
                  恢复默认组件
                </button>
                <button
                  @click="addCustomCssWidget"
                  class="text-ink-secondary hover:text-ink underline mr-2"
                >
                  + 自定义组件
                </button>
              </div>
            </div>

            <div
              v-if="shouldShowSingleWidgetDiagnostic"
              class="rounded-xl border border-amber-200 bg-amber-50/80 p-4 text-sm text-amber-900"
            >
              <div class="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
                <div class="space-y-1">
                  <div class="font-bold">{{ $t('settings.sections.singleWidgetDiagnostic') }}</div>
                  <p class="text-xs leading-relaxed text-amber-800">
                    {{ $t('settings.sections.singleWidgetDiagnosticDesc', { count: singleOpenWidgets.length, total: store.widgets.length, types: singleWidgetDiagnosticTypes }) }}
                  </p>
                </div>
                <button
                  type="button"
                  @click="restoreMissingWidgets"
                  class="shrink-0 rounded-lg bg-amber-600 px-3 py-2 text-xs font-bold text-media transition-colors hover:bg-amber-700"
                >
                  恢复默认组件
                </button>
              </div>
            </div>

            <!-- Normal Widgets Grid -->
            <div v-if="!widgetDetail" class="grid grid-cols-2 md:grid-cols-4 gap-3 md:gap-4">
              <template v-for="w in singleOpenWidgets" :key="w.id">
                <div
                  class="border border-line rounded-xl bg-surface/60 hover:shadow-md transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] relative flex flex-col items-stretch gap-2 p-3"
                >
                  <button
                    v-if="isUnknownWidget(w.type)"
                    @click="deleteWidget(w.id)"
                    class="absolute top-1 right-1 w-5 h-5 flex items-center justify-center bg-surface-raised hover:bg-line text-ink-secondary rounded-lg text-xs transition-colors z-20"
                    :title="$t('settings.sections.deleteWidget')"
                  >
                    ✕
                  </button>
                    <div v-pressable
                      class="flex flex-col items-center gap-1.5 scale-100 cursor-pointer hover:bg-surface-muted rounded-lg transition-colors w-full py-1"
                      @click="
                        w.type === 'player'
                          ? openPlayerDetail()
                            : w.type === 'rss' || w.type === 'search' || w.type === 'gallery' || w.type === 'books' || w.type === 'file-transfer' || w.type === 'docker' || w.type === 'system-status'
                              ? (widgetDetail = w.type)
                              : w.type === 'music'
                                ? scrollToMusicSettings()
                                : (editingOpacityId = w.id)
                      "
                      :title="
                        w.type === 'rss' || w.type === 'search' || w.type === 'gallery' || w.type === 'books' || w.type === 'player' || w.type === 'file-transfer' || w.type === 'docker' || w.type === 'system-status'
                          ? '打开高级设置'
                          : w.type === 'music'
                            ? $t('settings.sections.clickToSettings')
                            : $t('settings.sections.clickToStyle')
                      "
                    >
                      <template v-if="editingOpacityId === w.id">
                        <div class="w-full px-2" @click.stop>
                          <label class="text-xs text-ink-muted block mb-1"
                            >{{ $t('settings.sections.opacity') }}
                            {{
                              Math.round((w.opacity ?? (w.type === "search" ? 0.9 : 1)) * 100)
                            }}%</label
                          >
                          <input aria-label="opacity %"
                            type="range"
                            min="0.1"
                            max="1"
                            step="0.1"
                            :value="w.opacity ?? (w.type === 'search' ? 0.9 : 1)"
                            @input="
                              (e) => {
                                w.opacity = parseFloat((e.target as HTMLInputElement).value);
                                store.markDirty();
                              }
                            "
                            class="w-full h-1 bg-line rounded-lg appearance-none cursor-pointer accent-blue-400"
                          />
                          <div class="flex items-center justify-between mt-2 gap-2">
                            <label class="text-xs text-ink-muted">{{ $t('settings.sections.textColor') }}</label>
                            <div class="flex items-center gap-2">
                              <input aria-label="文字颜色"
                                type="color"
                                :value="
                                  w.textColor || (w.type === 'search' ? TOKEN_COLORS.ink : TOKEN_COLORS.inkSecondary)
                                "
                                @input="
                                  (e) => {
                                    w.textColor = (e.target as HTMLInputElement).value;
                                    store.markDirty();
                                  }
                                "
                                @change="store.markDirty()"
                                class="w-5 h-5 p-0 border-0 rounded-full cursor-pointer overflow-hidden shadow-sm"
                                :title="$t('settings.extraSections.selectColor')"
                              />
                              <button
                                v-if="w.textColor"
                                @click.stop="
                                  w.textColor = undefined;
                                  store.markDirty();
                                "
                                class="text-xs text-red-400 hover:text-red-600"
                                :title="$t('settings.extraSections.resetColor')"
                              >
                                ✕
                              </button>
                            </div>
                          </div>
                          <button
                            @click.stop="editingOpacityId = null"
                            class="mt-2 text-xs text-ink-secondary hover:text-ink w-full text-center border-t border-line pt-1"
                          >
                            {{ $t('settings.sections.done') }}
                          </button>
                        </div>
                      </template>
                      <template v-else>
                        <div
                          class="w-9 h-9 rounded-full bg-surface-muted flex items-center justify-center text-xs font-medium text-ink-secondary shadow-sm"
                        >
                          <img decoding="async" loading="lazy" alt=""
                            v-if="w.type === 'music'"
                            :src="daoliyuLogo"
                            class="w-6 h-6 object-contain"
                          />
                          <template v-else>
                            {{ $t(`settings.widgetAbbr.${w.type}`, w.type) }}
                          </template>
                        </div>
                        <span
                          class="font-bold text-ink-secondary text-xs leading-snug text-center truncate w-full px-1"
                        >
                          {{
                            w.type === "custom-css"
                              ? (w.data?.title || $t('settings.widgetTypes.custom-css'))
                              : $t(`settings.widgetTypes.${w.type}`, `未知组件 (${w.type})`)
                          }}
                        </span>
                      </template>
                    </div>
                    <div class="grid grid-cols-3 gap-1.5 w-full mt-1">
                      <div class="flex flex-col items-center gap-0.5">
                        <span class="text-xs text-ink-muted scale-90">公开</span>
                        <label class="relative inline-flex items-center cursor-pointer" title="公开"
                          ><input aria-label="公开显示" type="checkbox" v-model="w.isPublic" class="sr-only peer" @change="store.saveData()" />
                          <div
                            class="relative w-7 h-4 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-3 after:w-3 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-500"
                          ></div
                        ></label>
                      </div>
                      <div class="flex flex-col items-center gap-0.5">
                        <span class="text-xs text-ink-muted scale-90">启用</span>
                        <label class="relative inline-flex items-center cursor-pointer" title="启用"
                          ><input aria-label="启用" type="checkbox" v-model="w.enable" class="sr-only peer" @change="store.saveData()" />
                          <div
                            class="relative w-7 h-4 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-3 after:w-3 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-green-500"
                          ></div
                        ></label>
                      </div>
                      <div class="flex flex-col items-center gap-0.5">
                        <span class="text-xs text-ink-muted scale-90">手机</span>
                        <label class="relative inline-flex items-center cursor-pointer" title="手机"
                          ><input aria-label="在手机端隐藏"
                            type="checkbox"
                            :checked="!w.hideOnMobile"
                            class="sr-only peer"
                            @change="
                              (e) => {
                                w.hideOnMobile = !(e.target as HTMLInputElement).checked;
                                store.markDirty();
                              }
                            " />
                          <div
                            class="relative w-7 h-4 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-3 after:w-3 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-orange-500"
                          ></div
                        ></label>
                      </div>
                    </div>
                </div>
              </template>
            </div>

            <div v-else class="space-y-5">
              <div class="flex flex-wrap items-start gap-3">
                <button
                  class="rounded-lg border border-line px-3 py-1.5 text-xs font-medium text-ink-secondary transition-colors hover:bg-surface-muted"
                  @click="widgetDetail = null"
                >
                  ← 组件
                </button>
                <div class="min-w-0">
                  <h3 class="text-lg font-bold text-ink">
                    {{
                      widgetDetail === 'gallery'
                        ? '图库'
                        : widgetDetail === 'books'
                          ? '书库'
                          : widgetDetail === 'rss'
                            ? 'RSS 阅读器'
                            : widgetDetail === 'player'
                              ? '随机音乐'
                              : widgetDetail === 'docker' || widgetDetail === 'system-status'
                                ? 'Docker 管理'
                                : widgetDetail === 'file-transfer'
                                  ? '文件传输助手'
                                : '搜索框'
                    }}
                  </h3>
                  <p class="mt-1 text-xs text-ink-muted">
                    {{
                      widgetDetail === 'gallery'
                        ? '数据源、标签、上传与播放方式都在这里，改动即时保存。'
                        : widgetDetail === 'books'
                          ? '本地目录或 S3 桶、扫描与阅读方式都在这里，图书文件留在你原来的位置。'
                          : widgetDetail === 'rss'
                            ? '订阅源、分类与阅读方式都在这里，改动即时保存。'
                            : widgetDetail === 'player'
                              ? '音量、自动播放、上传与文件管理都在这里，改动即时保存。'
                              : widgetDetail === 'docker' || widgetDetail === 'system-status'
                                ? '服务连接、组件显示与升级策略都在这里，改动即时保存。'
                                : widgetDetail === 'file-transfer'
                                  ? '本地目录或 S3 数据源、上传目标与文件列表都在这里，多个来源会聚合显示。'
                                : '搜索引擎的顺序、默认项与记忆行为都在这里。'
                    }}
                  </p>
                </div>
              </div>

              <div class="flex flex-wrap items-center gap-x-6 gap-y-3 rounded-xl bg-surface-muted px-4 py-3">
                <label class="flex items-center gap-2 text-xs font-medium text-ink-secondary">
                  透明度
                  <input aria-label="透明度 %"
                    type="range"
                    min="0.1"
                    max="1"
                    step="0.05"
                    :value="detailOpacity"
                    class="h-1 w-32 cursor-pointer accent-blue-500"
                    @input="setDetailOpacity"
                  />
                  <span class="w-9 tabular-nums text-ink">{{ Math.round(detailOpacity * 100) }}%</span>
                </label>
                <label class="flex items-center gap-2 text-xs font-medium text-ink-secondary">
                  字体颜色
                  <input aria-label="字体颜色"
                    type="color"
                    :value="detailTextColor"
                    class="h-6 w-6 cursor-pointer rounded border-0 p-0"
                    @input="setDetailTextColor"
                  />
                  <span class="tabular-nums text-ink-muted">{{ detailTextColor.toUpperCase() }}</span>
                </label>
                <button
                  class="ml-auto text-xs text-ink-muted underline underline-offset-2 hover:text-ink"
                  @click="resetDetailAppearance"
                >
                  重置外观
                </button>
              </div>

              <RssSettings v-if="widgetDetail === 'rss'" embedded />
              <SearchSettings v-else-if="widgetDetail === 'search'" embedded />
              <GallerySettings v-else-if="widgetDetail === 'gallery'" embedded />
              <BooksSettings v-else-if="widgetDetail === 'books'" embedded />
              <div v-else-if="widgetDetail === 'file-transfer'" class="space-y-4">
                <MusicMountsSettings component="transfer" title="文件传输数据源" hint="挂载本地目录或 S3 后，文件传输助手的上传与列表会使用这些数据源，多个来源会聚合显示；连接在存储中心统一维护。" empty-text="还没有文件传输数据源。先到存储中心建一条连接，再在这里添加。" target-label="默认上传目标" />
                <FileTransferSettings embedded />
              </div>
              <div v-else-if="widgetDetail === 'player'" class="space-y-4">
                <MusicMountsSettings />
                <div class="flex flex-wrap items-center gap-x-6 gap-y-3 rounded-xl bg-surface-muted px-4 py-3">
                  <label class="flex items-center gap-2 text-xs font-medium text-ink-secondary">
                    {{ $t('settings.sections.musicVolume') }}
                    <input aria-label="music volume %"
                      v-model.number="musicVolumePercent"
                      type="range"
                      min="0"
                      max="100"
                      step="1"
                      class="h-1 w-32 cursor-pointer accent-blue-500"
                    />
                    <span class="w-9 tabular-nums text-ink">{{ musicVolumePercent }}%</span>
                  </label>
                  <label class="flex items-center gap-2 text-xs font-medium text-ink-secondary" :title="$t('settings.sections.autoPlayTitle')">
                    {{ $t('settings.sections.autoPlay') }}
                    <span class="relative inline-flex items-center cursor-pointer">
                      <input aria-label="自动播放" type="checkbox" v-model="store.appConfig.autoPlayMusic" @change="store.markDirty()" class="sr-only peer" />
                      <div class="relative w-7 h-4 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-3 after:w-3 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-600"></div>
                    </span>
                  </label>
                  <label v-if="musicUploadMounts.length" class="flex items-center gap-2 text-xs font-medium text-ink-secondary">
                    上传到
                    <select aria-label="上传到" v-model="musicUploadMountId" class="rounded-lg border border-line bg-surface px-2 py-1.5 text-xs text-ink-secondary">
                      <option v-for="m in musicUploadMounts" :key="m.id" :value="m.id">{{ m.name }}{{ m.isDefault ? "（默认）" : "" }}</option>
                    </select>
                  </label>
                  <label class="px-3 py-1.5 text-ink-secondary text-xs rounded-lg cursor-pointer transition-colors flex items-center gap-1 whitespace-nowrap glass-chip selectable-outline">
                    <span>{{ $t('settings.sections.uploadMusic') }}</span>
                    <input aria-label="上传音乐文件" type="file" accept="audio/*" class="hidden" multiple @change="uploadMusic" />
                  </label>
                  <span
                    v-if="uploadStatus"
                    class="text-xs"
                    :class="(uploadStatus.includes(t('settings.messages.uploadFailed')) || uploadStatus.includes('失败')) ? 'text-red-500' : 'text-green-500'"
                    >{{ uploadStatus }}</span
                  >
                </div>
                <div class="space-y-2">
                  <div class="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      @click="fetchMusicFiles"
                      class="px-3 py-1.5 bg-surface-raised text-ink-secondary text-xs rounded-lg cursor-pointer hover:bg-line transition-colors flex items-center gap-1 whitespace-nowrap"
                      :disabled="isMusicListLoading"
                    >
                      {{ isMusicListLoading ? $t('settings.sections.refreshing') : $t('settings.sections.refreshList') }}
                    </button>
                    <button
                      type="button"
                      class="px-3 py-1.5 bg-blue-600 text-media text-xs rounded-lg cursor-pointer hover:bg-blue-700 transition-colors disabled:opacity-40"
                      :disabled="metaBatchRunning || metaBusyFile !== ''"
                      @click="startMetaBatch"
                    >
                      {{ $t('settings.sections.completeAll') }}
                    </button>
                    <button
                      v-if="metaBatchRunning"
                      type="button"
                      class="px-3 py-1.5 border border-red-200 text-red-600 text-xs rounded-lg cursor-pointer hover:bg-red-50 transition-colors"
                      @click="cancelMetaBatch"
                    >
                      取消补全
                    </button>
                    <span v-if="musicManagerStatus" class="text-xs text-red-500">{{ musicManagerStatus }}</span>
                    <span v-else class="text-xs text-ink-muted">{{ $t('settings.sections.totalFiles', { count: musicFiles.length }) }}</span>
                  </div>
                  <div v-if="metaBatchStatus" class="space-y-1 pt-1">
                    <div class="flex items-center gap-2 text-xs text-ink-muted">
                      <span class="flex-1 truncate">{{ metaBatchStatusText }}</span>
                      <button v-if="!metaBatchRunning" type="button" class="text-ink-muted hover:text-ink-secondary" @click="metaBatchStatus = null">✕</button>
                    </div>
                    <div class="h-1.5 overflow-hidden rounded-full bg-line">
                      <div class="h-full bg-blue-500 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]" :style="{ width: `${metaBatchProgress}%` }" />
                    </div>
                  </div>
                  <div class="border border-line rounded-xl bg-surface-muted p-3 max-h-56 overflow-auto">
                    <div v-if="isMusicListLoading" class="text-xs text-ink-muted">{{ $t('settings.extraSections.loadingVersions') }}</div>
                    <div v-else-if="musicFiles.length === 0" class="text-xs text-ink-muted">
                      {{ $t('settings.sections.noMusicFiles') }}
                    </div>
                    <div v-else class="space-y-1">
                      <div v-for="f in musicFiles" :key="f" class="flex items-center gap-2 text-xs">
                        <span class="flex-1 truncate text-ink-secondary" :title="f">{{ musicDisplayName(f) }}</span>
                        <button
                          type="button"
                          class="px-2 py-1 rounded-md bg-blue-50 text-blue-600 hover:bg-blue-100 transition-colors disabled:opacity-40"
                          :disabled="metaBusyFile === f"
                          @click="searchMusicMeta(f)"
                        >
                          {{ $t('settings.sections.completeInfo') }}
                        </button>
                        <button
                          type="button"
                          class="px-2 py-1 rounded-md bg-emerald-50 text-emerald-600 hover:bg-emerald-100 transition-colors disabled:opacity-40"
                          :disabled="metaBusyFile === f"
                          @click="fetchMusicLyricsFile(f)"
                        >
                          {{ $t('settings.sections.completeLyrics') }}
                        </button>
                        <button
                          type="button"
                          class="px-2 py-1 rounded-md bg-red-50 text-red-600 hover:bg-red-100 transition-colors"
                          @click="deleteMusicFile(f)"
                        >
                          {{ $t('settings.sections.delete') }}
                        </button>
                      </div>
                    </div>
                  </div>
                  <div
                    v-if="metaPickerFile"
                    class="mt-2 rounded-xl border border-action/20 bg-action-soft p-3"
                  >
                    <div class="flex items-center gap-2 text-xs font-semibold text-ink-secondary">
                      <span class="flex-1 truncate" :title="metaPickerFile">补全歌曲信息：{{ musicDisplayName(metaPickerFile) }}</span>
                      <button type="button" class="rounded-md px-2 py-1 text-ink-muted hover:bg-overlay-5" @click="metaPickerFile = ''">✕</button>
                    </div>
                    <div v-if="metaPickerLoading" class="mt-2 text-xs text-ink-muted">正在搜索 MusicBrainz…</div>
                    <div v-else-if="metaPickerError" class="mt-2 text-xs text-red-500">{{ metaPickerError }}</div>
                    <div v-else-if="!metaCandidates.length" class="mt-2 text-xs text-ink-muted">
                      未找到候选，可尝试将文件重命名为「歌手 - 歌名」后重试
                    </div>
                    <div v-else class="mt-2 space-y-1">
                      <button
                        v-for="cand in metaCandidates"
                        :key="cand.mbid"
                        type="button"
                        class="flex w-full items-center gap-2 rounded-lg border px-2.5 py-2 text-left text-xs transition-colors"
                        :class="metaSelectedMbid === cand.mbid ? 'border-blue-400 bg-surface' : 'border-transparent hover:bg-surface/70'"
                        @click="metaSelectedMbid = cand.mbid"
                      >
                        <span class="min-w-0 flex-1">
                          <span class="block truncate font-semibold text-ink"
                            >{{ cand.title }} <span class="font-normal text-ink-muted">· {{ cand.artist }}</span></span
                          >
                          <span class="block truncate text-ink-muted"
                            >{{ [cand.album, cand.date].filter(Boolean).join(' · ') || '未知专辑' }}
                            <span v-if="cand.durationSec">· {{ Math.floor(cand.durationSec / 60) }}:{{ String(cand.durationSec % 60).padStart(2, '0') }}</span></span
                          >
                        </span>
                        <span class="shrink-0 tabular-nums text-ink-muted">{{ cand.score }}%</span>
                      </button>
                      <div class="flex items-center gap-2 pt-1">
                        <button
                          type="button"
                          class="rounded-md bg-blue-600 px-3 py-1.5 text-xs font-semibold text-media hover:bg-blue-700 disabled:opacity-40"
                          :disabled="!metaSelectedMbid || metaBusyFile === metaPickerFile"
                          @click="applyMusicMeta"
                        >
                          应用补全
                        </button>
                        <button
                          type="button"
                          class="rounded-md px-3 py-1.5 text-xs font-semibold text-ink-muted hover:bg-overlay-5"
                          @click="metaPickerFile = ''"
                        >
                          取消
                        </button>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div v-if="activeTab === 'storage'">
            <StorageSettings @goto-component="(c: string) => { activeTab = 'widgets'; widgetDetail = c === 'music' ? 'player' : c === 'transfer' ? 'file-transfer' : c; }" />
          </div>
          <div v-if="activeTab === 'widgets' && (widgetDetail === 'docker' || widgetDetail === 'system-status')" class="docker-settings">
            <header class="ds-head">
              <div>
                <h3>Docker 管理</h3>
                <p>系统连接、组件显示与升级策略 · 内测中</p>
              </div>
              <div class="ds-head-actions">
                <button
                  type="button"
                  class="ds-text-btn"
                  :disabled="isExportingDockerLogs || !isDockerSystemEnabled"
                  @click="exportDockerLogs"
                >
                  {{ isExportingDockerLogs ? "导出中" : "导出日志" }}
                </button>
                <button
                  type="button"
                  class="ds-primary-btn"
                  :disabled="!isDockerSystemEnabled || isUpdatingDockerSystem"
                  @click="checkDockerConnection"
                >
                  测试连接
                </button>
              </div>
            </header>

            <div
              class="ds-connection"
              :class="isDockerSystemEnabled ? 'is-on' : 'is-off'"
            >
              <span class="ds-dot" aria-hidden="true"></span>
              <div>
                <strong>
                  {{
                    isDockerSystemEnabled
                      ? $t('settings.sections.dockerEnabledDesc')
                      : $t('settings.sections.dockerDisabledDesc')
                  }}
                </strong>
                <p>
                  “Docker 服务”是系统级总开关，“显示 Docker 组件”只影响首页卡片显示，“模拟数据”只影响组件展示数据来源。
                </p>
                <p v-if="!hasAdminAccess">{{ $t('settings.sections.dockerNote2') }}</p>
              </div>
            </div>

            <section class="ds-group">
              <h3>{{ $t('settings.sections.dockerService') }}</h3>
              <div class="ds-row">
                <div class="ds-copy">
                  <strong>系统级总开关</strong>
                  <p>
                    {{
                      $t('settings.sections.dockerServiceDesc', {
                        windowsSocket: 'npipe:////./pipe/docker_engine',
                        linuxSocket: 'unix:///var/run/docker.sock',
                      })
                    }}
                  </p>
                </div>
                <label class="ds-switch">
                  <input
                    type="checkbox"
                    :checked="isDockerSystemEnabled"
                    :disabled="isUpdatingDockerSystem || !hasAdminAccess"
                    :aria-label="$t('settings.extraSections.dockerServiceAriaLabel')"
                    @change="(e) => toggleDockerSystemEnabled((e.target as HTMLInputElement).checked)"
                  />
                  <span class="ds-switch-track" aria-hidden="true"></span>
                  <span class="ds-switch-label">
                    {{
                      isUpdatingDockerSystem
                        ? $t('settings.sections.switching')
                        : isDockerSystemEnabled
                          ? $t('settings.sections.enabled')
                          : $t('settings.sections.disabled')
                    }}
                  </span>
                </label>
              </div>
            </section>

            <section class="ds-group">
              <h3>{{ $t('settings.sections.hostStatusWidget') }}</h3>
              <div class="ds-row">
                <div class="ds-copy">
                  <strong>宿主机状态组件</strong>
                  <p>在首页显示本机 CPU、内存与网络概览。与 Docker 服务独立配置。</p>
                </div>
                <label class="ds-switch">
                  <input
                    type="checkbox"
                    :checked="systemStatusWidget?.enable"
                    :aria-label="$t('settings.sections.enabled')"
                    @change="
                      (e) => {
                        if ((e.target as HTMLInputElement).checked) enableSystemStatusWidget();
                        else if (systemStatusWidget) {
                          systemStatusWidget.enable = false;
                          store.markDirty();
                        }
                      }
                    "
                  />
                  <span class="ds-switch-track" aria-hidden="true"></span>
                  <span class="ds-switch-label">{{ $t('settings.sections.enabled') }}</span>
                </label>
              </div>

              <div v-if="systemStatusWidget && systemStatusWidget.enable" class="ds-subgrid">
                <div class="ds-inline">
                  <span>{{ $t('settings.sections.publicAccessLabel') }}</span>
                  <label class="ds-switch">
                    <input aria-label="公开显示" v-model="systemStatusWidget.isPublic" type="checkbox" />
                    <span class="ds-switch-track" aria-hidden="true"></span>
                  </label>
                </div>
                <div class="ds-inline">
                  <span>{{ $t('settings.sections.mobileDisplay') }}</span>
                  <label class="ds-switch">
                    <input aria-label="在手机端显示系统状态"
                      type="checkbox"
                      :checked="!systemStatusWidget.hideOnMobile"
                      @change="onMobileSystemStatusDisplayChange"
                    />
                    <span class="ds-switch-track" aria-hidden="true"></span>
                  </label>
                </div>
                <div class="ds-inline">
                  <span>{{ $t('settings.sections.useMockData') }}</span>
                  <label class="ds-switch">
                    <input aria-label="系统状态使用演示数据"
                      type="checkbox"
                      :checked="!!systemStatusWidget.data?.useMock"
                      @change="(e) => toggleSystemStatusMock((e.target as HTMLInputElement).checked)"
                    />
                    <span class="ds-switch-track" aria-hidden="true"></span>
                  </label>
                </div>
              </div>

              <div v-if="systemStatusWidget && systemStatusWidget.enable" class="ds-mini-preview">
                <SystemStatusWidget :widget="systemStatusWidget" />
              </div>
            </section>

            <section class="ds-group">
              <h3>{{ $t('settings.sections.containerManagement') }}</h3>

              <template v-if="!isDockerComponentCreated">
                <div class="ds-row">
                  <div class="ds-copy">
                    <strong>{{ $t('settings.sections.containerManagement') }}</strong>
                    <p>在首页添加一个可操作的容器管理组件。</p>
                  </div>
                  <button type="button" class="ds-primary-btn" @click="enableDockerWidget">
                    启用容器管理
                  </button>
                </div>
              </template>

              <template v-else>
                <div class="ds-subgrid">
                  <div class="ds-inline">
                    <span>{{ $t('settings.sections.containerManagementWidget') }}</span>
                    <label class="ds-switch">
                      <input
                        v-model="dockerWidget.enable"
                        type="checkbox"
                        :aria-label="$t('settings.sections.containerManagementWidget')"
                      />
                      <span class="ds-switch-track" aria-hidden="true"></span>
                    </label>
                  </div>
                  <div class="ds-inline">
                    <span>{{ $t('settings.sections.publicAccessLabel') }}</span>
                    <label class="ds-switch">
                      <input aria-label="公开显示" v-model="dockerWidget.isPublic" type="checkbox" />
                      <span class="ds-switch-track" aria-hidden="true"></span>
                    </label>
                  </div>
                  <div class="ds-inline">
                    <span>{{ $t('settings.sections.mobileDisplay') }}</span>
                    <label class="ds-switch">
                      <input aria-label="在手机端显示 Docker 组件"
                        type="checkbox"
                        :checked="!dockerWidget.hideOnMobile"
                        @change="onMobileDockerDisplayChange"
                      />
                      <span class="ds-switch-track" aria-hidden="true"></span>
                    </label>
                  </div>
                  <div class="ds-inline">
                    <span>{{ $t('settings.sections.mockData') }}</span>
                    <label class="ds-switch">
                      <input aria-label="Docker 使用演示数据"
                        type="checkbox"
                        :checked="!!dockerWidget.data?.useMock"
                        @change="(e) => toggleDockerMock((e.target as HTMLInputElement).checked)"
                      />
                      <span class="ds-switch-track" aria-hidden="true"></span>
                    </label>
                  </div>
                </div>

                <div class="ds-subgrid ds-subgrid--fields">
                  <div class="ds-inline">
                    <span>{{ $t('settings.sections.autoUpdate') }}</span>
                    <label class="ds-switch">
                      <input aria-label="Docker 自动更新"
                        type="checkbox"
                        :checked="!!dockerWidget.data?.autoUpdate"
                        @change="
                          (e) => {
                            if (!dockerWidget.data) dockerWidget.data = {};
                            dockerWidget.data.autoUpdate = (e.target as HTMLInputElement).checked;
                            store.markDirty();
                          }
                        "
                      />
                      <span class="ds-switch-track" aria-hidden="true"></span>
                    </label>
                  </div>

                  <label class="ds-field">
                    <span>{{ $t('settings.extraSections.keepVersions') }}</span>
                    <div class="ds-input-line">
                      <input aria-label="保留版本数量"
                        class="ds-input ds-input--number"
                        type="number"
                        min="1"
                        max="20"
                        :disabled="!dockerWidget?.data?.autoUpdate"
                        :value="dockerWidget?.data?.autoUpdateKeepImages ?? 2"
                        @change="
                          (e) => {
                            if (!dockerWidget.data) dockerWidget.data = {};
                            dockerWidget.data.autoUpdateKeepImages = Math.max(
                              1,
                              Math.min(20, Number((e.target as HTMLInputElement).value || 2)),
                            );
                            store.markDirty();
                          }
                        "
                      />
                      <span>{{ $t('settings.extraSections.unitCount') }}</span>
                    </div>
                  </label>

                  <label class="ds-field">
                    <span>{{ $t('settings.extraSections.diskThreshold') }}</span>
                    <div class="ds-input-line">
                      <input aria-label="disk threshold GB"
                        class="ds-input ds-input--number"
                        type="number"
                        min="0"
                        step="0.5"
                        :disabled="!dockerWidget?.data?.autoUpdate"
                        :value="dockerWidget?.data?.autoUpdateMinFreeGB ?? 5"
                        @change="
                          (e) => {
                            if (!dockerWidget.data) dockerWidget.data = {};
                            dockerWidget.data.autoUpdateMinFreeGB = Math.max(
                              0,
                              Number((e.target as HTMLInputElement).value || 5),
                            );
                            store.markDirty();
                          }
                        "
                      />
                      <span>GB</span>
                    </div>
                  </label>

                  <label class="ds-field">
                    <span>{{ $t('settings.extraSections.intranetHost') }}</span>
                    <input aria-label="内网主机"
                      class="ds-input"
                      type="text"
                      :value="dockerWidget?.data?.lanHost"
                      :placeholder="$t('settings.extraSections.placeholderIntranetHost')"
                      @change="
                        (e) => {
                          if (!dockerWidget.data) dockerWidget.data = {};
                          dockerWidget.data.lanHost = (e.target as HTMLInputElement).value;
                          store.markDirty();
                        }
                      "
                    />
                  </label>
                </div>
              </template>
            </section>

            <section class="ds-preview">
              <div class="ds-preview-head">
                <h3>实时预览</h3>
                <span>随上方设置同步</span>
              </div>
              <div v-if="isDockerSystemEnabled" class="ds-preview-area">
                <DockerWidget :widget="dockerWidget" :compact="true" />
              </div>
              <div v-else class="ds-preview-empty">
                <p>{{ $t('settings.extraSections.dockerServiceClosed') }}</p>
                <p>{{ $t('settings.extraSections.dockerServiceClosedDesc') }}</p>
              </div>
            </section>
          </div>

          <div v-if="activeTab === 'universal-window'" class="flatnas-handshake-signal space-y-4">
            <!-- Universal Window Widget Section -->
            <div class="flex items-center justify-between mb-4 border-b border-line pb-4">
              <div class="flex items-center gap-2">
                <h3 class="text-base font-bold text-ink border-b border-line pb-1">
                  {{ $t('settings.extraSections.universalWindow') }}
                </h3>
                <span class="text-xs text-ink-muted px-2 py-1 rounded-full glass-chip selected-outline">{{ $t('settings.extraSections.multiOpen') }}</span>
                <button
                  @click="addIframeWidget"
                  class="px-3 py-1.5 text-xs font-medium text-ink rounded-lg transition-colors flex items-center gap-1 ml-2 glass-chip selectable-outline"
                >
                  <span class="text-base leading-none">+</span> {{ $t('settings.extraSections.addWindow') }}
                </button>
              </div>
            </div>

            <template v-for="w in store.widgets" :key="'iframe-' + w.id">
              <div
                v-if="w.type === 'iframe'"
                class="flatnas-handshake-signal flex flex-col gap-3 p-4 border border-line rounded-xl hover:shadow-md transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] glass-card"
              >
                <div class="flex flex-wrap items-center justify-between gap-3">
                  <div class="flex items-center gap-4">
                    <div
                      class="w-10 h-10 rounded-full bg-surface flex items-center justify-center text-sm font-medium text-ink-secondary shadow-sm"
                    >
                      {{ $t('settings.widgetAbbr.iframe') }}
                    </div>
                    <div class="flex flex-col">
                      <span class="font-bold text-ink-secondary">{{ $t('settings.extraSections.universalWindow') }}</span>
                      <span class="text-xs text-ink-muted font-mono">ID: {{ w.id }}</span>
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-x-6 gap-y-2">
                    <button
                      @click="removeWidget(w.id)"
                      class="text-red-400 hover:text-red-600 text-xs underline px-2"
                      :title="$t('settings.extraSections.deleteWindow')"
                    >
                      {{ $t('settings.extraSections.modalDelete') }}
                    </button>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.publicAccess') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="公开显示"
                          type="checkbox"
                          v-model="w.isPublic"
                          class="sr-only peer"
                          @change="store.markDirty()" />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-500"
                        ></div
                      ></label>
                    </div>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.mobileAccess') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="在手机端隐藏"
                          type="checkbox"
                          :checked="!w.hideOnMobile"
                          class="sr-only peer"
                          @change="
                            (e) => {
                              w.hideOnMobile = !(e.target as HTMLInputElement).checked;
                              store.markDirty();
                            }
                          " />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-orange-500"
                        ></div
                      ></label>
                    </div>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.enabled') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="启用"
                          type="checkbox"
                          v-model="w.enable"
                          class="sr-only peer"
                          @change="store.markDirty()" />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-green-500"
                        ></div
                      ></label>
                    </div>
                  </div>
                </div>
                <div class="w-full bg-surface/60 p-3 rounded-lg border border-line space-y-3">
                  <div>
                    <div class="flex justify-between items-center mb-1">
                      <label class="block text-xs font-bold text-ink-secondary"
                        >{{ $t('settings.extraSections.publicNetworkUrl') }}</label
                      >
                      <ProxyToggle v-model="w.data.useProxy" @update:model-value="store.markDirty()" />
                    </div>
                    <div class="flex gap-2">
                      <input aria-label="示例地址"
                        :value="tempInputs[`${w.id}-url`] ?? w.data.url"
                        @input="
                          (e: Event) =>
                            updateTempInput(`${w.id}-url`, (e.target as HTMLInputElement).value)
                        "
                        type="url"
                        :placeholder="$t('settings.extraSections.placeholderExampleUrl')"
                        class="min-w-0 flex-1 px-3 py-2 border border-line rounded-lg text-xs focus:border-ink outline-none"
                        @keydown.enter="confirmTempInput(w, 'url', `${w.id}-url`)"
                      />
                      <button
                        @click="confirmTempInput(w, 'url', `${w.id}-url`)"
                        class="shrink-0 px-3 py-2 bg-yellow-500 text-media rounded-lg text-xs font-bold hover:bg-yellow-600 transition-colors whitespace-nowrap"
                      >
                        {{ $t('settings.extraSections.modalConfirm') }}
                      </button>
                    </div>
                  </div>
                  <div>
                    <label
                      class="block text-xs font-bold text-ink-secondary mb-1 flex items-center gap-1"
                    >
                      <span>{{ $t('settings.extraSections.lanUrlLabel') }}</span>
                      <span class="text-xs font-normal text-ink-muted px-1.5 rounded glass-chip selected-outline"
                        >{{ $t('settings.extraSections.lanPriority') }}</span
                      >
                    </label>
                    <div class="flex gap-2">
                      <input aria-label="内网地址"
                        :value="tempInputs[`${w.id}-lanUrl`] ?? w.data.lanUrl"
                        @input="
                          (e: Event) =>
                            updateTempInput(`${w.id}-lanUrl`, (e.target as HTMLInputElement).value)
                        "
                        type="url"
                        :placeholder="$t('settings.extraSections.placeholderLanUrl')"
                        class="min-w-0 flex-1 px-3 py-2 border border-line rounded-lg text-xs focus:border-ink outline-none"
                        @keydown.enter="confirmTempInput(w, 'lanUrl', `${w.id}-lanUrl`)"
                      />
                      <button
                        @click="confirmTempInput(w, 'lanUrl', `${w.id}-lanUrl`)"
                        class="shrink-0 px-3 py-2 bg-yellow-500 text-media rounded-lg text-xs font-bold hover:bg-yellow-600 transition-colors whitespace-nowrap"
                      >
                        确定
                      </button>
                    </div>
                  </div>
                  <p class="text-xs text-ink-muted mt-1">
                    点击<a
                      href="/navo-helper.zip"
                      download="navo-helper.zip"
                      target="_blank"
                      class="text-blue-500 underline mx-1"
                      >{{ $t('settings.extraSections.downloadBrowserPlugin') }}</a
                    >{{ $t('settings.extraSections.removeRestriction') }}
                  </p>
                  <p class="text-xs text-ink-muted mt-1">
                    {{ $t('settings.extraSections.networkSwitchHint') }}
                  </p>
                </div>
              </div>
            </template>

            <!-- Amap Weather Widget Section -->
            <div class="flex items-center justify-between mb-4 border-b border-line pb-4 mt-8">
              <div class="flex items-center gap-2">
                <h3 class="text-base font-bold text-ink border-b border-line pb-1">
                  {{ $t('settings.extraSections.amapWeatherFull') }}
                </h3>
                <span class="text-xs text-ink-muted px-2 py-1 rounded-full glass-chip selected-outline">{{ $t('settings.extraSections.multiOpen') }}</span>
                <button
                  @click="addAmapWeatherWidget"
                  class="px-3 py-1.5 text-xs font-medium text-ink rounded-lg transition-colors flex items-center gap-1 ml-2 glass-chip selectable-outline"
                >
                  <span class="text-base leading-none">+</span> {{ $t('settings.extraSections.addWeatherWidget') }}
                </button>
              </div>
            </div>

            <template v-for="w in store.widgets" :key="'amap-' + w.id">
              <div
                v-if="w.type === 'amap-weather'"
                class="flatnas-handshake-signal flex flex-col gap-3 p-4 border border-line rounded-xl bg-surface-muted hover:bg-surface hover:shadow-md transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
              >
                <div class="flex flex-wrap items-center justify-between gap-3">
                  <div class="flex items-center gap-4">
                    <div
                      class="w-10 h-10 rounded-full bg-surface flex items-center justify-center text-sm font-medium text-ink-secondary shadow-sm"
                    >
                      {{ $t('settings.widgetAbbr.amap-weather') }}
                    </div>
                    <div class="flex flex-col">
                      <span class="font-bold text-ink-secondary">{{ $t('settings.extraSections.amapWeatherFull') }}</span>
                      <span class="text-xs text-ink-muted font-mono">ID: {{ w.id }}</span>
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-x-6 gap-y-2">
                    <button
                      @click="removeWidget(w.id)"
                      class="text-ink-muted hover:text-ink text-xs underline px-2"
                      :title="$t('settings.extraSections.deleteComponent')"
                    >
                      删除
                    </button>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.publicAccess') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="公开显示"
                          type="checkbox"
                          v-model="w.isPublic"
                          class="sr-only peer"
                          @change="store.markDirty()" />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-500"
                        ></div
                      ></label>
                    </div>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.mobileAccess') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="在手机端隐藏"
                          type="checkbox"
                          :checked="!w.hideOnMobile"
                          class="sr-only peer"
                          @change="
                            (e) => {
                              w.hideOnMobile = !(e.target as HTMLInputElement).checked;
                              store.markDirty();
                            }
                          " />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-orange-500"
                        ></div
                      ></label>
                    </div>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.enabled') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="启用"
                          type="checkbox"
                          v-model="w.enable"
                          class="sr-only peer"
                          @change="store.markDirty()" />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-green-500"
                        ></div
                      ></label>
                    </div>
                  </div>
                </div>
              </div>
            </template>

            <!-- Countdown Widget Section -->
            <div class="flex items-center justify-between mb-4 border-b border-line pb-4 mt-8">
              <div class="flex items-center gap-2">
                <h3 class="text-base font-bold text-ink border-b border-line pb-1">
                  {{ $t('settings.extraSections.countdownSection') }}
                </h3>
                <span class="text-xs text-ink-muted px-2 py-1 rounded-full glass-chip selected-outline">{{ $t('settings.extraSections.multiOpen') }}</span>
                <button
                  @click="addCountdownWidget"
                  class="px-3 py-1.5 text-xs font-medium text-ink rounded-lg transition-colors flex items-center gap-1 ml-2 glass-chip selectable-outline"
                >
                  <span class="text-base leading-none">+</span> {{ $t('settings.extraSections.addCountdown') }}
                </button>
              </div>
            </div>

            <template v-for="w in store.widgets" :key="'cd-' + w.id">
              <div
                v-if="w.type === 'countdown'"
                class="flatnas-handshake-signal flex flex-col gap-3 p-4 border border-line rounded-xl bg-surface-muted hover:bg-surface hover:shadow-md transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
              >
                <div class="flex flex-wrap items-center justify-between gap-3">
                  <div class="flex items-center gap-4">
                    <div
                      class="w-10 h-10 rounded-full bg-surface flex items-center justify-center text-sm font-medium text-ink-secondary shadow-sm">
                      {{ $t('settings.widgetAbbr.countdown') }}
                    </div>
                    <div class="flex flex-col">
                      <span class="font-bold text-ink-secondary">{{ $t('settings.extraSections.countdownSection') }}</span>
                      <span class="text-xs text-ink-muted font-mono">ID: {{ w.id }}</span>
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-x-6 gap-y-2">
                    <button
                      @click="removeWidget(w.id)"
                      class="text-ink-muted hover:text-ink text-xs underline px-2"
                      :title="$t('settings.extraSections.deleteComponent')"
                    >
                      删除
                    </button>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.publicAccess') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="公开显示"
                          type="checkbox"
                          v-model="w.isPublic"
                          class="sr-only peer"
                          @change="store.markDirty()" />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-500"
                        ></div
                      ></label>
                    </div>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.mobileAccess') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="在手机端隐藏"
                          type="checkbox"
                          :checked="!w.hideOnMobile"
                          class="sr-only peer"
                          @change="
                            (e) => {
                              w.hideOnMobile = !(e.target as HTMLInputElement).checked;
                              store.markDirty();
                            }
                          " />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-orange-500"
                        ></div
                      ></label>
                    </div>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.enabled') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="启用"
                          type="checkbox"
                          v-model="w.enable"
                          class="sr-only peer"
                          @change="store.markDirty()" />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-green-500"
                        ></div
                      ></label>
                    </div>
                  </div>
                </div>
                <div class="w-full bg-surface/60 p-3 rounded-lg border border-line space-y-3">
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">标题</label>
                    <input aria-label="标题"
                      v-model="w.data.title"
                      type="text"
                      :placeholder="$t('settings.extraSections.placeholderCountdownTitle')"
                      class="w-full px-3 py-2 border border-line rounded-lg text-xs focus:border-ink outline-none"
                    />
                  </div>
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">目标时间</label>
                    <input aria-label="目标时间"
                      v-model="w.data.targetDate"
                      type="datetime-local"
                      class="w-full px-3 py-2 border border-line rounded-lg text-xs focus:border-ink outline-none"
                    />
                  </div>
                </div>
              </div>
            </template>

            <!-- CountUp Widget Section -->
            <div class="flex items-center justify-between mb-4 border-b border-line pb-4 mt-8">
              <div class="flex items-center gap-2">
                <h3 class="text-base font-bold text-ink border-b border-line pb-1">
                  {{ $t('settings.extraSections.countupSection') }}
                </h3>
                <span class="text-xs text-ink-muted px-2 py-1 rounded-full glass-chip selected-outline">{{ $t('settings.extraSections.multiOpen') }}</span>
                <button
                  @click="addCountUpWidget"
                  class="px-3 py-1.5 text-xs font-medium text-ink rounded-lg transition-colors flex items-center gap-1 ml-2 glass-chip selectable-outline"
                >
                  <span class="text-base leading-none">+</span> {{ $t('settings.extraSections.addCountup') }}
                </button>
              </div>
            </div>

            <template v-for="w in store.widgets" :key="'cup-' + w.id">
              <div
                v-if="w.type === 'countup'"
                class="flatnas-handshake-signal flex flex-col gap-3 p-4 border border-line rounded-xl bg-surface-muted hover:bg-surface hover:shadow-md transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
              >
                <div class="flex flex-wrap items-center justify-between gap-3">
                  <div class="flex items-center gap-4">
                    <div
                      class="w-10 h-10 rounded-full bg-surface flex items-center justify-center text-sm font-medium text-ink-secondary shadow-sm"
                    >
                      正
                    </div>
                    <div class="flex flex-col">
                      <span class="font-bold text-ink-secondary">{{ $t('settings.extraSections.countupSection') }}</span>
                      <span class="text-xs text-ink-muted font-mono">ID: {{ w.id }}</span>
                    </div>
                  </div>
                  <div class="flex flex-wrap items-center gap-x-6 gap-y-2">
                    <button
                      @click="removeWidget(w.id)"
                      class="text-ink-muted hover:text-ink text-xs underline px-2"
                      :title="$t('settings.extraSections.deleteComponent')"
                    >
                      删除
                    </button>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.publicAccess') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="公开显示"
                          type="checkbox"
                          v-model="w.isPublic"
                          class="sr-only peer"
                          @change="store.markDirty()" />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-500"
                        ></div
                      ></label>
                    </div>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.mobileAccess') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="在手机端隐藏"
                          type="checkbox"
                          :checked="!w.hideOnMobile"
                          class="sr-only peer"
                          @change="
                            (e) => {
                              w.hideOnMobile = !(e.target as HTMLInputElement).checked;
                              store.markDirty();
                            }
                          " />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-orange-500"
                        ></div
                      ></label>
                    </div>
                    <div class="flex flex-col items-end gap-1">
                      <span class="text-xs text-ink-muted font-medium">{{ $t('settings.sections.enabled') }}</span
                      ><label class="relative inline-flex items-center cursor-pointer"
                        ><input aria-label="启用"
                          type="checkbox"
                          v-model="w.enable"
                          class="sr-only peer"
                          @change="store.markDirty()" />
                        <div
                          class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-green-500"
                        ></div
                      ></label>
                    </div>
                  </div>
                </div>
                <div class="w-full bg-surface/60 p-3 rounded-lg border border-line space-y-3">
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">标题</label>
                    <input aria-label="标题"
                      v-model="w.data.title"
                      type="text"
                      :placeholder="$t('settings.extraSections.placeholderCountupTitle')"
                      class="w-full px-3 py-2 border border-line rounded-lg text-xs focus:border-ink outline-none"
                    />
                  </div>
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">开始时间</label>
                    <input aria-label="开始时间"
                      v-model="w.data.startTime"
                      type="datetime-local"
                      step="1"
                      class="w-full px-3 py-2 border border-line rounded-lg text-xs focus:border-ink outline-none"
                    />
                  </div>
                </div>
              </div>
            </template>
          </div>

          <div v-if="activeTab === 'mcp'" class="p-4 space-y-4">
            <McpSettingsPanel :has-admin-access="hasAdminAccess" />
          </div>

          <div v-if="activeTab === 'network'" class="p-4 space-y-4">
            <div class="flex items-center gap-3 mb-4">
              <h3 class="text-base font-bold text-ink border-b border-line pb-1">
                {{ $t('settings.extraSections.networkDetectionSettings') }}
              </h3>
            </div>

            <div class="border-t border-line pt-4 space-y-3">
              <div class="flex items-start gap-2">
                <span
                  class="text-xs text-ink-muted font-medium border border-line rounded px-1.5 py-0.5 mt-0.5"
                  >注</span
                >
                <p class="text-xs text-ink-secondary leading-relaxed">
                  {{ $t('settings.extraSections.domainWhitelistHint') }}
                </p>
              </div>

              <div class="space-y-2">
                <label class="block text-sm font-medium text-ink-secondary">{{ $t('settings.extraSections.domainWhitelist') }}</label>
                <textarea
                  v-model="store.appConfig.internalDomains"
                  @change="store.markDirty()"
                  rows="5"
                  class="w-full px-3 py-2 border border-line rounded-lg text-xs focus:border-ink outline-none font-mono"
                  :placeholder="$t('settings.extraSections.placeholderDomainWhitelist')"
                ></textarea>
              </div>
            </div>

            <div class="border-t border-line pt-4">
              <h4 class="text-sm font-medium text-ink-secondary mb-3">{{ $t('settings.extraSections.whitelistLatencyMode') }}</h4>
              <div class="flex items-center gap-3 mb-3">
                <button
                  type="button"
                  @click="toggleWhitelistLatency"
                  class="px-3 py-1.5 rounded-lg text-xs font-bold transition-colors border whitespace-nowrap"
                  :class="
                    whitelistLatencyEnabled
                      ? 'bg-blue-50 text-blue-600 border-blue-200 hover:bg-blue-100'
                      : 'bg-surface text-ink-secondary border-line hover:bg-surface-muted'
"
                >
                  {{ whitelistLatencyEnabled ? $t('settings.extraSections.whitelistLatencyEnabled') : $t('settings.extraSections.enableWhitelistLatency') }}
                </button>
                <span class="text-xs text-ink-muted">
                  {{ whitelistLatencyEnabled ? $t('settings.extraSections.whitelistLatencyDesc') : $t('settings.extraSections.whitelistLatencyDisabledDesc') }}
                </span>
              </div>
              <div v-if="whitelistLatencyEnabled" class="flex flex-wrap items-center gap-2">
                <input aria-label="20–30000"
                  :value="latencyThresholdDraft"
                  inputmode="numeric"
                  @input="onLatencyThresholdInput"
                  @blur="onLatencyThresholdBlur"
                  @keydown.enter.prevent="applyLatencyThreshold"
                  placeholder="20–30000"
                  class="w-32 px-3 py-2 border rounded-lg text-xs outline-none font-mono focus:border-ink"
                  :class="
                    latencyThresholdTouched && !latencyThresholdValidation.ok
                      ? 'border-red-300'
                      : 'border-line'
"
                />
                <span class="text-xs text-ink-muted">ms</span>
                <button
                  type="button"
                  @click="applyLatencyThreshold"
                  :disabled="!latencyThresholdValidation.ok"
                  class="px-3 py-2 rounded-lg text-xs font-bold transition-colors whitespace-nowrap"
                  :class="
                    latencyThresholdValidation.ok
                      ? 'bg-blue-600 text-media hover:bg-blue-500'
                      : 'bg-line text-ink-muted cursor-not-allowed'
"
                >
                  {{ $t('settings.extraSections.confirmApplyDefaults') }}
                </button>
                <button
                  type="button"
                  @click="resetLatencyThreshold"
                  class="px-3 py-2 bg-surface text-ink-secondary border border-line rounded-lg text-xs font-bold hover:bg-surface-muted transition-colors whitespace-nowrap"
                >
                  {{ $t('settings.extraSections.resetToDefault') }}
                </button>
                <div class="text-xs text-ink-muted">
                  {{ $t('settings.extraSections.defaultLatency', { ms: DEFAULT_LATENCY_THRESHOLD_MS }) }}
                </div>
              </div>
              <p
                v-if="latencyThresholdTouched && !latencyThresholdValidation.ok"
                class="mt-2 text-xs text-red-600"
              >
                {{ latencyThresholdValidation.error }}
              </p>
              <p v-else-if="latencyThresholdAppliedToast" class="mt-2 text-xs text-green-600">
                {{ latencyThresholdAppliedToast }}
              </p>
              <p v-else class="mt-2 text-xs text-ink-muted">
                {{ $t('settings.extraSections.latencyThresholdDesc', { ms: DEFAULT_LATENCY_THRESHOLD_MS }) }}
              </p>
            </div>
          </div>

          <div v-if="activeTab === 'lucky-stun'" class="p-4 space-y-4">
            <div class="flex items-center gap-2 mb-4">
              <h3 class="text-base font-bold text-ink border-b border-line pb-1">
                {{ $t('settings.tabs.luckyStun') }}
              </h3>
            </div>



            <!-- Music Widget Settings -->
            <div id="music-settings" class="border-t border-line pt-4 mb-6">
              <div class="flex items-center justify-between mb-4">
                <h3 class="text-base font-bold text-ink">{{ $t('settings.extraSections.musicSettings') }}</h3>
                <label class="relative inline-flex items-center cursor-pointer">
                  <input aria-label="启用音乐组件"
                    type="checkbox"
                    :checked="!!musicWidget"
                    @change="
                      (e) => {
                        if ((e.target as HTMLInputElement).checked) addMusicWidget();
                        else if (musicWidget) {
                          removeWidget(musicWidget.id);
                        }
                      }
                    "
                    class="sr-only peer"
                  />
                  <div
                    class="relative w-9 h-5 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-4 after:w-4 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-600"
                  ></div>
                </label>
              </div>

 <div v-if="musicWidget && musicWidget.data" class="space-y-3" v-fade-in>
                <div>
                  <label class="block text-xs font-bold text-ink-secondary mb-1">{{ $t('settings.extraSections.apiAddress') }}</label>
                  <input aria-label="API 地址"
                    v-model="musicWidget.data.apiUrl"
                    @change="store.markDirty()"
                    class="w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none"
                    :placeholder="$t('settings.extraSections.placeholderMusicApiUrl')"
                  />
                </div>

                <div class="grid grid-cols-2 gap-3">
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">{{ $t('settings.sections.username') }}</label>
                    <input aria-label="用户名"
                      v-model="musicWidget.data.username"
                      @change="store.markDirty()"
                      type="text"
                      class="w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none"
                      :placeholder="$t('settings.extraSections.placeholderUsername')"
                      autocomplete="off"
                    />
                  </div>
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">{{ $t('settings.sections.password') }}</label>
                    <input aria-label="密码"
                      v-model="musicWidget.data.password"
                      @change="store.markDirty()"
                      type="password"
                      class="w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none"
                      :placeholder="$t('settings.extraSections.placeholderPassword')"
                      autocomplete="new-password"
                    />
                  </div>
                </div>

                <div class="flex items-center gap-2 mt-2">
                  <button
                    @click="testMusicAuth"
                    class="px-3 py-1.5 bg-preview-900 hover:bg-preview-800 text-media text-xs rounded transition-colors flex items-center gap-1"
                    :disabled="isTestingMusicAuth"
                  >
                    <span v-if="isTestingMusicAuth" class="animate-spin text-xs">●</span>
                    {{ isTestingMusicAuth ? $t('settings.extraSections.loggingIn') : $t('settings.extraSections.loginAndTest') }}
                  </button>
                  <span
                    v-if="testMusicAuthResult"
                    class="text-xs"
                    :class="testMusicAuthResult.success ? 'text-ink-secondary' : 'text-ink-muted'"
                  >
                    {{ testMusicAuthResult.message }}
                  </span>
                  <span class="text-[0.9375rem] text-ink-muted"
                    >{{ $t('settings.extraSections.musicSettingsTip') }}</span
                  >
                </div>

                <div
                  v-if="musicWidget.data.token"
                  class="bg-surface border border-line rounded-lg p-3"
                >
                  <div class="flex items-center gap-3">
                    <img decoding="async" loading="lazy"
                      v-if="musicWidget.data.userProfile?.avatar"
                      :src="getMusicAvatarUrl(musicWidget.data.userProfile.avatar)"
                      class="w-10 h-10 rounded-full object-cover border border-line bg-surface"
                      alt="Avatar"
                    />
                    <div
                      v-else
                      class="w-10 h-10 rounded-full bg-surface-raised flex items-center justify-center text-ink-secondary font-bold text-sm"
                    >
                      {{
                        (
                          musicWidget.data.userProfile?.displayName ||
                          musicWidget.data.username ||
                          "U"
                        )
                          .charAt(0)
                          .toUpperCase()
                      }}
                    </div>

                    <div class="flex-1 min-w-0">
                      <div class="flex items-center gap-2">
                        <span class="text-sm font-bold text-ink truncate">
                          {{
                            musicWidget.data.userProfile?.displayName || musicWidget.data.username
                          }}
                        </span>
                        <button
                          @click="openRenameModal"
                          class="text-xs text-ink-muted hover:text-ink shrink-0"
                          :disabled="isUpdatingProfile"
                        >
                          {{ $t('settings.extraSections.editProfile') }}
                        </button>
                      </div>
                      <div class="text-xs text-ink-muted truncate">
                        {{
                          musicWidget.data.userProfile?.id
                            ? `ID: ${musicWidget.data.userProfile.id}`
                            : $t('settings.extraSections.notFetchedProfile')
                        }}
                      </div>
                    </div>

                    <button
                      @click="
                        () => {
                          if (musicWidget && musicWidget.data) {
                            musicWidget.data.token = '';
                            musicWidget.data.userProfile = null;
                            store.markDirty();
                            testMusicAuthResult = null;
                          }
                        }
                      "
                      class="px-3 py-1.5 bg-surface-raised border border-line text-ink-secondary rounded-lg text-xs font-bold hover:bg-line transition-colors"
                    >
                      {{ $t('settings.extraSections.logoutMusic') }}
                    </button>
                  </div>
                </div>

                <div>
                  <label class="block text-xs font-bold text-ink-secondary mb-2">{{ $t('settings.extraSections.componentSize') }}</label>
                  <div class="flex items-center gap-4">
                    <div class="flex gap-3">
                      <label class="flex items-center gap-2 cursor-pointer">
                        <input aria-label="迷你"
                          type="radio"
                          name="music-size"
                          :checked="selectedMusicSize.cols === 1 && selectedMusicSize.rows === 1"
                          @change="selectedMusicSize = { cols: 1, rows: 1 }"
                          class="text-ink accent-blue-400"
                        />
                        <span class="text-sm">{{ $t('settings.extraSections.mini') }}</span>
                      </label>
                      <label class="flex items-center gap-2 cursor-pointer">
                        <input aria-label="标准"
                          type="radio"
                          name="music-size"
                          :checked="selectedMusicSize.cols === 2 && selectedMusicSize.rows === 3"
                          @change="selectedMusicSize = { cols: 2, rows: 3 }"
                          class="text-ink accent-blue-400"
                        />
                        <span class="text-sm">{{ $t('settings.extraSections.standard') }}</span>
                      </label>
                    </div>
                    <button
                      v-if="
                        musicWidget.colSpan !== selectedMusicSize.cols ||
                        musicWidget.rowSpan !== selectedMusicSize.rows
                      "
                      @click="setMusicSize(selectedMusicSize.cols, selectedMusicSize.rows)"
 class="px-3 py-1 bg-preview-900 text-media text-xs rounded hover:bg-preview-800 transition-colors" v-fade-in
                    >
                      确定
                    </button>
                  </div>
                </div>
              </div>
            </div>

            <!-- Custom CSS Section -->
            <div class="border-t border-line pt-4 mb-6">
              <h3 class="text-base font-bold mb-4 text-ink">{{ $t('settings.extraSections.customCss') }}</h3>
              <div>
                <ScriptManager
                  v-if="store.appConfig.customCssList"
                  v-model="store.appConfig.customCssList"
                  type="css"
                  placeholder="/* 输入自定义 CSS 代码 */
.card-item {
  border-radius: 20px;
}"
                  @change="store.updateCustomScripts()"
                />
                <div class="text-xs text-ink-muted mt-2">
                  {{ $t('settings.extraSections.customCssTip') }}
                </div>
                <div class="mt-3 rounded-xl border border-line bg-surface/70">
                  <div class="px-3 py-2 text-xs font-bold text-ink-secondary">{{ $t('settings.extraSections.styleVariableTable') }}</div>
                  <div
                    class="grid grid-cols-[minmax(0,1fr)_minmax(0,2fr)_minmax(0,1fr)] gap-y-2 gap-x-3 px-3 pb-3 text-xs"
                  >
                    <div class="text-xs font-semibold text-ink-muted">{{ $t('settings.extraSections.styleVarName') }}</div>
                    <div class="text-xs font-semibold text-ink-muted">{{ $t('settings.extraSections.styleVarDesc') }}</div>
                    <div class="text-xs font-semibold text-ink-muted">{{ $t('settings.extraSections.styleVarValue') }}</div>
                    <template v-for="row in styleVariableRows" :key="row.name">
                      <div class="font-mono text-xs text-ink-secondary">{{ row.name }}</div>
                      <div class="text-ink-muted">{{ row.desc }}</div>
                      <div class="font-mono text-xs text-ink-secondary">{{ row.value }}</div>
                    </template>
                  </div>
                  <div
                    class="flex items-center justify-between px-3 py-2 border-t border-line text-xs text-ink-muted"
                  >
                    <span>{{ $t('settings.extraSections.styleVarContrast') }}{{ styleVariableStatus.contrast }}</span>
                    <span>{{ $t('settings.extraSections.styleVarVisual') }}{{ styleVariableStatus.visual }}</span>
                  </div>
                </div>
              </div>
            </div>

            <!-- Custom JS Section -->
            <div class="border-t border-line pt-4 mb-6">
              <h3 class="text-base font-bold mb-4 text-ink">{{ $t('settings.extraSections.customJs') }}</h3>

              <div
                v-if="!store.appConfig.customJsDisclaimerAgreed"
                class="p-4 bg-surface rounded-lg border border-line shadow-sm"
              >
                <h4 class="font-bold text-ink-secondary mb-2 flex items-center gap-2">{{ $t('settings.extraSections.jsDisclaimerTitle') }}</h4>
                <div class="text-sm text-ink-secondary mb-3 leading-relaxed">
                  {{ $t('settings.extraSections.jsDisclaimerDesc1') }}
                  <ul class="list-disc list-inside ml-2 mt-1 space-y-1 text-xs">
                    <li>{{ $t('settings.extraSections.jsDisclaimerXss') }}</li>
                    <li>{{ $t('settings.extraSections.jsDisclaimerCrash') }}</li>
                    <li>{{ $t('settings.extraSections.jsDisclaimerLeak') }}</li>
                  </ul>
                </div>
                <p class="text-sm text-ink-secondary mb-4 font-bold">
                  {{ $t('settings.extraSections.jsDisclaimerDesc2') }}
                </p>
                <label class="flex items-center gap-2 cursor-pointer select-none">
                  <input aria-label="同意 JS 免责声明"
                    type="checkbox"
                    v-model="store.appConfig.customJsDisclaimerAgreed"
                    class="w-4 h-4 text-ink rounded border-line-strong accent-blue-400"
                  />
                  <span class="text-sm font-medium text-ink-secondary"
                    >{{ $t('settings.extraSections.jsDisclaimerAgree') }}</span
                  >
                </label>
              </div>

              <div v-else>
                <ScriptManager
                  v-if="store.appConfig.customJsList"
                  v-model="store.appConfig.customJsList"
                  type="js"
                  placeholder="// 输入自定义 JS 代码
console.log('Hello from Custom JS!');
document.querySelector('.card-item').addEventListener('click', () => {
  alert('Clicked!');
});"
                  @change="store.updateCustomScripts()"
                />
                <div class="text-xs text-ink-muted mt-2 flex justify-between items-center">
                  <span>{{ $t('settings.extraSections.customJsTip') }}</span>
                  <button
                    @click="store.appConfig.customJsDisclaimerAgreed = false"
                    class="text-xs text-ink-muted hover:text-ink-secondary underline"
                  >
                    撤销免责声明并禁用
                  </button>
                </div>
              </div>
            </div>

            <!-- Weather Service Settings -->
            <div class="border-t border-line pt-4 mb-6">
              <div class="flex items-center justify-between mb-4">
                <h3 class="text-base font-bold text-ink">{{ $t('settings.extraSections.weatherServiceSettings') }}</h3>
              </div>
              <div class="space-y-3">
                <div>
                  <label class="block text-xs font-bold text-ink-secondary mb-2">{{ $t('settings.extraSections.weatherSourceSelect') }}</label>
                  <div class="flex flex-wrap items-center gap-x-4 gap-y-2 mb-3">
                    <label class="flex items-center gap-2 whitespace-nowrap cursor-pointer">
                      <input aria-label="Open-Meteo"
                        type="radio"
                        v-model="store.appConfig.weatherSource"
                        value="uapi"
                        class="text-ink accent-blue-400"
                      />
                      <span class="text-sm">{{ $t('settings.extraSections.openMeteo') }}</span>
                    </label>
                    <label class="flex items-center gap-2 cursor-pointer">
                      <input aria-label="高德数据源"
                        type="radio"
                        v-model="store.appConfig.weatherSource"
                        value="amap"
                        class="text-ink accent-blue-400"
                      />
                      <span class="text-sm">{{ $t('settings.extraSections.amapSource') }}</span>
                    </label>
                    <label class="flex items-center gap-2 cursor-pointer">
                      <input aria-label="和风天气数据源"
                        type="radio"
                        v-model="store.appConfig.weatherSource"
                        value="qweather"
                        class="text-ink accent-blue-400"
                      />
                      <span class="text-sm">{{ $t('settings.extraSections.qweatherSource') }}</span>
                    </label>
                  </div>

                  <!-- OpenMeteo Settings -->
 <div v-if="(!store.appConfig.weatherSource || store.appConfig.weatherSource === 'uapi')" class=" mt-2 mb-4 p-3 bg-blue-50 rounded-lg border border-blue-100" v-fade-in>
                    <p class="text-xs text-blue-700 mb-2">
                      {{ $t('settings.extraSections.openMeteoDesc') }}
                    </p>
                    <div class="flex items-center gap-2">
                      <button
                        @click="testWeatherConnection('uapi')"
                        class="px-3 py-1.5 bg-blue-600 hover:bg-blue-700 text-media text-xs rounded transition-colors flex items-center gap-1"
                        :disabled="isTestingWeather"
                      >
                        <span v-if="isTestingWeather" class="animate-spin text-xs">●</span>
                        {{ isTestingWeather ? $t('settings.extraSections.weatherTesting') : $t('settings.extraSections.weatherTestBtn') }}
                      </button>
                      <span
                        v-if="testWeatherResult"
                        class="text-xs"
                        :class="testWeatherResult.success ? 'text-green-600' : 'text-red-500'"
                      >
                        {{ testWeatherResult.message }}
                      </span>
                    </div>
                  </div>
                </div>

 <div v-if="store.appConfig.weatherSource === 'amap'" v-fade-in>
                  <label class="block text-xs font-bold text-ink-secondary mb-1">{{ $t('settings.extraSections.amapApiKey') }}</label>
                  <input aria-label="高德 API Key"
                    v-model="store.appConfig.amapKey"
                    class="w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none"
                    :placeholder="$t('settings.extraSections.placeholderAmapKey')"
                  />
                  <div class="flex items-center justify-between mt-2">
                    <p class="text-xs text-ink-muted">
                      {{ $t('settings.extraSections.applyForAmapKey') }}
                    </p>
                    <button
                      @click="addAmapWeatherWidget"
                      class="px-3 py-1 text-xs font-medium bg-blue-50 text-blue-600 rounded-lg hover:bg-blue-100 transition-colors flex items-center gap-1"
                    >
                      <span>+</span> {{ $t('settings.extraSections.addWeatherComponentToDesktop') }}
                    </button>
                  </div>
                </div>

                <div
                  v-if="store.appConfig.weatherSource === 'qweather'"
 class=" space-y-2" v-fade-in
                >
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">Project ID</label>
                    <input aria-label="Project ID"
                      v-model="store.appConfig.qweatherProjectId"
                      class="w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none"
                      placeholder="请输入 Project ID"
                    />
                  </div>
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">Key ID</label>
                    <input aria-label="Key ID"
                      v-model="store.appConfig.qweatherKeyId"
                      class="w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none"
                      placeholder="请输入 Key ID"
                    />
                  </div>
                  <div>
                    <label class="block text-xs font-bold text-ink-secondary mb-1">Private Key</label>
                    <textarea
                      v-model="store.appConfig.qweatherPrivateKey"
                      class="w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none min-h-[5rem]"
                      placeholder="请输入 Private Key (需包含 -----BEGIN PRIVATE KEY----- 头尾)"
                    ></textarea>
                  </div>
                  <p class="text-xs text-ink-muted mt-1">
                    请前往
                    <a
                      href="https://console.qweather.com/"
                      target="_blank"
                      class="text-ink-secondary underline hover:text-ink"
                      >和风天气控制台</a
                    >
                    获取 JWT 凭证。
                  </p>
                  <div class="flex items-center gap-2 mt-2">
                    <button
                      @click="testWeatherConnection('qweather')"
                      class="px-3 py-1.5 bg-preview-900 hover:bg-preview-800 text-media text-xs rounded transition-colors flex items-center gap-1"
                      :disabled="isTestingWeather"
                    >
                      <span v-if="isTestingWeather" class="animate-spin text-xs">●</span>
                      {{ isTestingWeather ? "测试中..." : "测试连接" }}
                    </button>
                    <span
                      v-if="testWeatherResult"
                      class="text-xs"
                      :class="testWeatherResult.success ? 'text-ink-secondary' : 'text-ink-muted'"
                    >
                      {{ testWeatherResult.message }}
                    </span>
                  </div>
                </div>

                <div>
                  <label class="block text-xs font-bold text-ink-secondary mb-1">自定义天气源 URL</label>
                  <input aria-label="自定义天气源 URL"
                    v-model="store.appConfig.weatherApiUrl"
                    class="w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none"
                    placeholder="默认使用内置源，输入 URL 以自定义"
                  />
                  <p class="text-xs text-ink-muted mt-1">
                    若填写，将直接请求该地址获取天气数据。返回格式需包含：
                    <code>{ data: { temp, text, city, humidity, today: { min, max } } }</code>
                  </p>
                </div>
              </div>
            </div>

            <!-- Webhook Settings -->
            <div class="border-t border-line pt-4">
              <div class="flex items-center justify-between mb-4">
                <h3 class="text-base font-bold text-ink">{{ $t('settings.extraSections.webhookSettings') }}</h3>
              </div>

              <div class="mb-6">
                <h4 class="font-bold text-ink mb-2">{{ $t('settings.extraSections.webhookAddress') }}</h4>
                <div class="flex items-center gap-2 bg-surface/60 p-2 rounded border border-line">
                  <code class="text-xs text-ink-secondary flex-1 break-all">{{ getWebhookUrl() }}</code>
                  <button
                    @click="copyWebhookUrl"
                    class="text-xs bg-blue-100 text-blue-600 px-2 py-1 rounded hover:bg-blue-200 font-bold transition-colors"
                  >
                    复制
                  </button>
                </div>
                <p class="text-xs text-ink-muted mt-2">
                  请在 STUN 穿透配置中，将全局 Webhook 的地址设置为上述地址，并使用以下配置：
                </p>

                <div class="mt-3 space-y-3 bg-surface/60 p-3 rounded-lg border border-line">
                  <div>
                    <div class="flex items-center gap-2 mb-1">
                      <span class="text-xs font-bold text-ink-secondary">{{ $t('settings.extraSections.webhookHeader') }}</span>
                    </div>
                    <code
                      class="block text-xs text-ink-secondary font-mono bg-surface-muted p-1.5 rounded border border-line"
                      >Content-Type: application/json</code
                    >
                  </div>
                  <div>
                    <div class="flex items-center gap-2 mb-1">
                      <span class="text-xs font-bold text-ink-secondary">{{ $t('settings.extraSections.webhookBody') }}</span>
                    </div>
                    <pre
                      class="text-xs text-ink-secondary font-mono bg-surface-muted p-1.5 rounded border border-line whitespace-pre"
                    >
{
  "stun": "success",
  "ip": "#{ip}",
  "port": "#{port}"
}</pre
                    >
                  </div>
                </div>
              </div>

              <div class="space-y-3">
                <h4 class="font-bold text-ink">{{ $t('settings.extraSections.latestStatus') }}</h4>
                <div
                  v-if="store.luckyStunData && store.luckyStunData.data"
                  class="grid grid-cols-2 gap-3"
                >
                  <div class="bg-surface/60 p-3 rounded-lg border border-line">
                    <div class="text-xs text-ink-muted mb-1">{{ $t('settings.extraSections.statusLabel') }}</div>
                    <div
                      class="font-bold"
                      :class="
                        store.luckyStunData.data.stun === 'success'
                          ? 'text-ink'
                          : 'text-ink-muted'
"
                    >
                      {{ store.luckyStunData.data.stun || "未知" }}
                    </div>
                  </div>
                  <div class="bg-surface/60 p-3 rounded-lg border border-line">
                    <div class="text-xs text-ink-muted mb-1">{{ $t('settings.extraSections.pubIp') }}</div>
                    <div class="font-bold text-ink font-mono break-all">
                      {{ store.luckyStunData.data.ip || "-" }}
                    </div>
                  </div>
                  <div class="bg-surface/60 p-3 rounded-lg border border-line">
                    <div class="text-xs text-ink-muted mb-1">{{ $t('settings.extraSections.port') }}</div>
                    <div class="font-bold text-ink">
                      {{ store.luckyStunData.data.port || "-" }}
                    </div>
                  </div>
                  <div class="bg-surface/60 p-3 rounded-lg border border-line">
                    <div class="text-xs text-ink-muted mb-1">{{ $t('settings.extraSections.updateTime') }}</div>
                    <div class="text-xs text-ink">
                      {{ formatTime(store.luckyStunData.ts) }}
                    </div>
                  </div>
                </div>
                <div
                  v-else
                  class="text-center py-8 text-ink-muted text-sm bg-surface rounded-xl border border-dashed border-line"
                >
                  {{ $t('settings.extraSections.noWebhookData') }}
                </div>
              </div>

              <div class="flex justify-end mt-4">
                <button
                  @click="store.fetchLuckyStunData"
                  class="text-sm text-ink-muted hover:text-ink hover:underline flex items-center gap-1 font-bold transition-colors"
                >
                  {{ $t('settings.extraSections.refreshData') }}
                </button>
              </div>
            </div>

          </div>

          <div v-if="activeTab === 'account'" class="min-h-full flex flex-col justify-center">
            <div v-if="!store.isLogged" class="text-center">
              <h3 class="text-xl font-bold mb-6 text-ink">{{ $t('settings.extraSections.loginAsAdmin') }}</h3>
              <input aria-label="登录密码"
                v-model="passwordInput"
                type="password"
                :placeholder="$t('settings.extraSections.placeholderPasswordLogin')"
                class="w-full max-w-xs px-4 py-3 border border-line rounded-xl mb-4 mx-auto text-center focus:border-ink outline-none"
                @keyup.enter="handleLogin"
              />
              <button
                @click="handleLogin"
                class="bg-preview-900 text-media px-10 py-3 rounded-xl font-bold hover:bg-preview-800 transition-colors"
              >
                登 录
              </button>
            </div>
            <div v-else class="max-w-sm mx-auto w-full">
              <div class="bg-surface-muted p-5 rounded-xl border border-line mb-6">
                <h4 class="text-sm font-bold text-ink mb-3">{{ $t('settings.extraSections.backupRestoreSection') }}</h4>
                <div class="grid grid-cols-2 gap-3">
                  <button
                    @click="handleExport"
                    class="col-span-2 bg-surface text-ink-secondary border border-line px-4 py-2 rounded-lg text-sm font-bold hover:bg-surface-muted transition-colors"
                  >
                    导出配置
                  </button>
                  <button
                    @click="triggerImport"
                    class="col-span-2 bg-preview-900 text-media px-4 py-2 rounded-lg text-sm font-bold hover:bg-preview-800 transition-colors"
                  >
                    导入配置
                  </button>
                  <button
                    v-if="hasAdminAccess"
                    @click="handleSaveAsDefault"
                    class="bg-preview-800 text-media px-4 py-2 rounded-lg text-sm font-bold hover:bg-preview-900 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
                  >
                    {{ saveDefaultBtnText }}
                  </button>
                  <button
                    @click="handleReset"
                    class="bg-surface text-ink-secondary border border-line px-4 py-2 rounded-lg text-sm font-bold hover:bg-red-50 hover:text-red-600 hover:border-red-200 transition-colors"
                  >
                    恢复初始化
                  </button>
                  <input aria-label="导入数据备份"
                    ref="fileInput"
                    type="file"
                    accept=".navbak,.json"
                    class="hidden"
                    @change="handleFileChange"
                  />
                </div>
              </div>
              <div
                v-if="hasAdminAccess"
                class="bg-surface-muted p-5 rounded-xl border border-line mb-6"
              >
                <h4 class="text-sm font-bold text-ink mb-3">{{ $t('settings.extraSections.systemMode') }}</h4>
                <div class="flex items-center justify-between">
                  <span class="text-sm text-ink-secondary"
                    >当前模式：{{
                      store.systemConfig.authMode === "single" ? $t('settings.extraSections.singleUserMode') : $t('settings.extraSections.multiUserMode')
                    }}</span
                  >
                  <button
                    v-if="hasAdminAccess"
                    @click="toggleAuthMode"
                    class="px-4 py-2 rounded-lg text-sm font-bold text-media transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] bg-preview-900 hover:bg-preview-800"
                  >
                    {{ $t('settings.extraSections.switchToMode', { mode: store.systemConfig.authMode === 'single' ? $t('settings.extraSections.multiUserMode') : $t('settings.extraSections.singleUserMode') }) }}
                  </button>
                  <span
                    v-else
                    class="px-4 py-2 rounded-lg text-sm font-bold text-ink-muted bg-surface-raised"
                  >
                    仅管理员可切换
                  </span>
                </div>
                <p class="text-xs text-ink-muted mt-2">
                  {{
                    store.systemConfig.authMode === "single"
                      ? $t('settings.extraSections.singleModeHint')
                      : $t('settings.extraSections.multiModeHint')
                  }}
                </p>
                <p class="text-xs text-ink-muted mt-1">
                  {{ $t('settings.extraSections.defaultPasswords') }}
                </p>
              </div>
              <div class="bg-surface-muted p-5 rounded-xl border border-line mb-6">
                <h4 class="text-sm font-bold text-ink mb-3">{{ $t('settings.extraSections.configVersionsSection') }}</h4>
                <div class="flex gap-2 items-center mb-2">
                  <input aria-label="版本标签"
                    v-model="versionLabel"
                    :placeholder="$t('settings.extraSections.placeholderVersionLabel')"
                    class="min-w-0 flex-1 px-3 py-2 rounded-lg border border-line-strong text-sm focus:border-ink outline-none"
                  />
                  <button
                    @click="saveVersion"
                    class="shrink-0 whitespace-nowrap px-4 py-2 rounded-lg text-sm font-bold text-media transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] bg-preview-900 hover:bg-preview-800"
                  >
                    保存为版本
                  </button>
                </div>
                <div class="text-xs text-ink-muted mb-2">
                  {{
                    store.systemConfig.authMode === "single"
                      ? $t('settings.extraSections.saveLocation')
                      : $t('settings.extraSections.saveLocationUser')
                  }}
                </div>
                <div class="max-h-40 overflow-y-auto space-y-1">
                  <div v-if="loadingVersions" class="text-xs text-ink-muted">{{ $t('settings.extraSections.loadingVersions') }}</div>
                  <div v-else-if="versions.length === 0" class="text-xs text-ink-muted text-center py-4">
                    {{ $t('settings.extraSections.noVersionsSaved') }}
                  </div>
                  <div
                    v-for="v in versions"
                    :key="v.id"
                    class="flex items-center justify-between bg-surface px-3 py-2 rounded-lg border border-line"
                  >
                    <div class="flex-1">
                      <div class="text-sm font-medium text-ink truncate">
                        {{ v.label || $t('settings.extraSections.unnamedVersion') }}
                      </div>
                      <div class="text-xs text-ink-muted">
                        {{ new Date(v.createdAt).toLocaleString() }} ·
                        {{ Math.round(v.size / 1024) }}KB
                      </div>
                    </div>
                    <div class="flex gap-2">
                      <button
                        @click="restoreVersion(v.id)"
                        class="text-xs px-2 py-1 rounded bg-line text-ink-secondary hover:bg-line-strong transition-colors"
                      >
                        恢复
                      </button>
                      <button
                        @click="deleteVersion(v.id)"
                        class="text-xs px-2 py-1 rounded bg-line text-ink-secondary hover:bg-line-strong transition-colors"
                      >
                        删除
                      </button>
                    </div>
                  </div>
                </div>
              </div>
              <div class="bg-surface-muted p-5 rounded-xl border border-line mb-6">
                <h4 class="text-sm font-medium text-ink-secondary mb-1">{{ $t('settings.extraSections.changePasswordSection') }}</h4>
                <p class="text-xs text-ink-muted mb-2">{{ $t('settings.extraSections.modifyPasswordHint') }}</p>
                <div class="flex gap-2">
                  <div class="relative flex-1">
                    <input aria-label="新密码"
                      v-model="newPasswordInput"
                      :type="showPassword ? 'text' : 'password'"
                      :placeholder="$t('settings.extraSections.placeholderNewPassword')"
                      class="w-full px-3 py-2 rounded-lg border border-line-strong pr-10 focus:border-ink outline-none"
                    />
                    <button
                      @click="showPassword = !showPassword"
                      class="absolute right-2 top-1/2 -translate-y-1/2 text-ink-muted hover:text-ink-secondary focus:outline-none"
                      type="button"
                      tabindex="-1"
                      :title="showPassword ? $t('settings.extraSections.hidePassword') : $t('settings.extraSections.showPassword')"
                    >
                      <svg
                        v-if="showPassword"
                        xmlns="http://www.w3.org/2000/svg"
                        fill="none"
                        viewBox="0 0 24 24"
                        stroke-width="1.5"
                        stroke="currentColor"
                        class="w-5 h-5"
                      >
                        <path
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          d="M3.98 8.223A10.477 10.477 0 001.934 12C3.226 16.338 7.244 19.5 12 19.5c.993 0 1.953-.138 2.863-.395M6.228 6.228A10.45 10.45 0 0112 4.5c4.756 0 8.773 3.162 10.065 7.498a10.523 10.523 0 01-4.293 5.774M6.228 6.228L3 3m3.228 3.228l3.65 3.65m7.894 7.894L21 21m-3.228-3.228l-3.65-3.65m0 0a3 3 0 10-4.243-4.243m4.242 4.242L9.88 9.88"
                        />
                      </svg>
                      <svg
                        v-else
                        xmlns="http://www.w3.org/2000/svg"
                        fill="none"
                        viewBox="0 0 24 24"
                        stroke-width="1.5"
                        stroke="currentColor"
                        class="w-5 h-5"
                      >
                        <path
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          d="M2.036 12.322a1.012 1.012 0 010-.639C3.423 7.51 7.36 4.5 12 4.5c4.638 0 8.573 3.007 9.963 7.178.07.207.07.431 0 .639C20.577 16.49 16.64 19.5 12 19.5c-4.638 0-8.573-3.007-9.963-7.178z"
                        />
                        <path
                          stroke-linecap="round"
                          stroke-linejoin="round"
                          d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"
                        />
                      </svg>
                    </button>
                  </div>
                  <button
                    @click="handleChangePassword"
                    class="bg-preview-900 text-media px-4 py-2 rounded-lg text-sm hover:bg-preview-800 transition-colors"
                  >
                    修改
                  </button>
                </div>
              </div>
              <!-- Admin User Management UI -->
              <div
                v-if="canManageUsers"
                class="bg-surface-muted p-5 rounded-xl border border-line mb-6"
              >
                <h4 class="text-sm font-bold text-ink mb-3">用户管理 (Admin)</h4>

                <!-- Add User -->
                <div class="flex flex-col gap-2 mb-4">
                  <div class="flex gap-2">
                    <input aria-label="用户名"
                      v-model="newUser"
                      placeholder="用户名"
                      class="flex-1 px-3 py-2 rounded-lg border border-line-strong text-sm focus:border-ink outline-none"
                    />
                    <input aria-label="密码"
                      v-model="newPwd"
                      type="password"
                      placeholder="密码"
                      class="flex-1 px-3 py-2 rounded-lg border border-line-strong text-sm focus:border-ink outline-none"
                    />
                  </div>
                  <button
                    @click="handleAddUser"
                    class="bg-preview-900 text-media px-4 py-2 rounded-lg text-sm font-bold hover:bg-preview-800 transition-colors"
                  >
                    添加用户
                  </button>
                </div>

                <!-- User List -->
                <div class="space-y-2 max-h-40 overflow-y-auto">
                  <div
                    v-for="u in userList"
                    :key="u"
                    class="flex justify-between items-center bg-surface px-3 py-2 rounded-lg border border-line"
                  >
                    <span class="text-sm text-ink-secondary font-medium">
                      {{ u }}
                      <span v-if="u === 'admin'" class="text-xs text-ink-muted">{{ $t('settings.extraSections.admin') }}</span>
                    </span>
                    <button
                      v-if="u !== 'admin'"
                      @click="handleDeleteUser(u)"
                      class="text-ink-muted hover:text-ink-secondary text-xs font-bold px-2"
                    >
                      删除
                    </button>
                  </div>
                </div>

                <!-- License Management -->
                <div class="mt-4 pt-4 border-t border-line">
                  <h4 class="text-xs font-bold text-ink mb-2">授权密钥 (License Key)</h4>
                  <div class="flex gap-2">
                    <input aria-label="授权密钥"
                      v-model="licenseKey"
                      :placeholder="$t('settings.extraSections.placeholderLicenseKey')"
                      class="flex-1 px-3 py-2 rounded-lg border border-line-strong text-sm focus:border-ink outline-none"
                    />
                    <button
                      @click="handleUploadLicense"
                      class="bg-preview-900 text-media px-3 py-2 rounded-lg text-sm font-bold hover:bg-preview-800 whitespace-nowrap transition-colors"
                    >
                      导入
                    </button>
                  </div>
                  <p class="text-xs text-ink-muted mt-1">
                    导入有效密钥可解除5个用户的注册限制。
                  </p>
                </div>
              </div>

              <button
                @click="store.logout"
                class="w-full text-ink-secondary py-3 rounded-xl font-bold border border-line transition-colors glass-chip selectable-outline"
              >
                退出登录
              </button>
            </div>
          </div>
          <div v-if="activeTab === 'about'" class="min-h-full flex flex-col p-8 -mt-4">
            <div class="bg-surface/60 border border-line rounded-xl p-6">
              <h4 class="text-sm font-bold text-ink mb-2">关于 Navo</h4>
              <p class="text-sm leading-relaxed text-ink-secondary">Navo 是个人导航与 NAS 仪表盘，聚合书签、搜索、图库、音乐、书库与文件传输等组件。</p>
              <p class="mt-4 text-sm text-ink-secondary">
                GitHub：
                <a href="https://github.com/guchengod/navo" target="_blank" rel="noopener noreferrer" class="break-all text-blue-600 underline hover:text-blue-800">https://github.com/guchengod/navo</a>
              </p>
            </div>
          </div>

          <div v-if="activeTab === 'language'" class="space-y-4">
            <div class="border-t border-line pt-4">
              <h3 class="text-base font-bold mb-4 text-ink">{{ $t('settings.language.title') }}</h3>
              <div class="space-y-3">
                <div v-pressable
                  v-for="locale in i18nStore.availableLocales"
                  :key="locale"
                  @click="i18nStore.setLocale(locale, true)"
                  :class="[
                    'flex items-center justify-between p-3 rounded-lg cursor-pointer transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] border',
                    i18nStore.currentLocale === locale
                      ? 'bg-preview-900 text-media border-ink'
                      : 'bg-surface border-line hover:border-preview-400'
                  ]"
                >
                  <div class="flex items-center gap-3">
                    <span class="text-lg">{{ LOCALE_FLAGS[locale] }}</span>
                    <span class="font-medium">{{ LOCALE_LABELS[locale] }}</span>
                  </div>
                  <svg
                    v-if="i18nStore.currentLocale === locale"
                    xmlns="http://www.w3.org/2000/svg"
                    viewBox="0 0 24 24"
                    fill="currentColor"
                    class="w-5 h-5"
                  >
                    <path
                      fill-rule="evenodd"
                      d="M2.25 12c0-5.385 4.365-9.75 9.75-9.75s9.75 4.365 9.75 9.75-4.365 9.75-9.75 9.75S2.25 17.385 2.25 12zm13.36-1.814a.75.75 0 10-1.22-.872l-3.236 4.53L9.53 12.22a.75.75 0 00-1.06 1.06l2.25 2.25a.75.75 0 001.14-.094l3.75-5.25z"
                      clip-rule="evenodd"
                    />
                  </svg>
                </div>
              </div>
              <p class="mt-4 text-xs text-ink-muted">
                 {{ $t('settings.language.tip') }}
               </p>
            </div>
          </div>
        </div>
      </div>
    </div>
  </OverlayMotion>
  <PasswordConfirmModal
    v-model:show="showPasswordConfirm"
    :title="confirmTitle"
    :on-success="onAuthSuccess"
  />

  <!-- Multi-User Warning Modal -->
  <OverlayMotion
    :show="showMultiUserWarning"
    :z-index="80"
    overlay-class="bg-overlay-40 p-4 pt-[calc(1rem+env(safe-area-inset-top))] pb-[calc(1rem+env(safe-area-inset-bottom))]"
    panel-class="max-w-sm"
  >
    <div class="bg-surface rounded-xl shadow-xl p-6 w-full border border-line">
      <div class="flex items-center gap-3 mb-4">
        <div class="w-10 h-10 rounded-full bg-surface-raised flex items-center justify-center text-2xl">
          !
        </div>
        <h3 class="text-base font-bold text-ink">{{ $t('settings.extraSections.switchModeWarning') }}</h3>
      </div>

      <p class="text-sm text-ink-secondary mb-6 leading-relaxed">
        请先导出配置！<br />
        切换到多用户模式会导致当前单用户配置丢失（数据隔离），是否确认继续？
      </p>

      <div class="flex gap-3">
        <button
          @click="showMultiUserWarning = false"
          class="flex-1 px-4 py-2.5 min-h-[2.75rem] bg-surface-raised text-ink-secondary rounded-lg text-sm font-bold hover:bg-line transition-colors"
        >
          取消
        </button>
        <button
          @click="
            showMultiUserWarning = false;
            requestAuth(() => performAuthModeSwitch('multi'), t('settings.messages.confirmSwitchAuth'));
          "
          class="flex-1 px-4 py-2.5 min-h-[2.75rem] bg-preview-900 text-media rounded-lg text-sm font-bold hover:bg-preview-800 transition-colors shadow-md"
        >
          确认切换
        </button>
      </div>
    </div>
  </OverlayMotion>

  <!-- Delete Confirmation Modal -->
  <OverlayMotion
    :show="showDeleteWidgetConfirm"
    :z-index="70"
    overlay-class="bg-overlay-20 p-4 pt-[calc(1rem+env(safe-area-inset-top))] pb-[calc(1rem+env(safe-area-inset-bottom))]"
    panel-class="max-w-sm"
  >
    <div class="bg-surface rounded-xl shadow-xl p-6 w-full border border-line">
      <h3 class="text-base font-bold text-ink mb-2">{{ $t('settings.extraSections.confirmDeleteTitle') }}</h3>
      <p class="text-sm text-ink-muted mb-6">{{ $t('settings.extraSections.confirmDeleteWindowDesc') }}</p>
      <div class="flex gap-3">
        <button
          @click="showDeleteWidgetConfirm = false"
          class="flex-1 px-4 py-2 min-h-[2.75rem] bg-surface-raised text-ink-secondary rounded-lg text-sm font-bold hover:bg-line transition-colors"
        >
          取消
        </button>
        <button
          @click="confirmRemoveWidget"
          class="flex-1 px-4 py-2 min-h-[2.75rem] bg-preview-900 text-media rounded-lg text-sm font-bold hover:bg-preview-800 transition-colors"
        >
          删除
        </button>
      </div>
    </div>
  </OverlayMotion>

  <OverlayMotion
    :show="showRenameModal"
    :z-index="90"
    overlay-class="bg-overlay-40 p-4 pt-[calc(1rem+env(safe-area-inset-top))] pb-[calc(1rem+env(safe-area-inset-bottom))]"
    panel-class="max-w-sm"
  >
    <div class="bg-surface rounded-xl shadow-xl w-full p-4 border border-line">
      <div class="text-base font-bold text-ink">修改昵称</div>
      <div class="text-xs text-ink-muted mt-1">将同步更新到道理鱼音乐账户资料</div>

      <input aria-label="请输入新的昵称"
        v-model="newDisplayName"
        type="text"
        class="mt-3 w-full px-3 py-2 border border-line rounded-lg text-sm focus:border-ink outline-none"
        placeholder="请输入新的昵称"
        @keyup.enter="updateDisplayName"
      />

      <div class="mt-4 flex justify-end gap-2">
        <button
          @click="showRenameModal = false"
          class="px-4 py-2 min-h-[2.75rem] text-ink-secondary hover:bg-surface-raised rounded-lg text-sm transition-colors"
        >
          取消
        </button>
        <button
          @click="updateDisplayName"
          :disabled="isUpdatingProfile"
          class="px-4 py-2 min-h-[2.75rem] bg-preview-900 text-media rounded-lg text-sm font-bold hover:bg-preview-800 disabled:opacity-50 transition-colors"
        >
          {{ isUpdatingProfile ? "保存中..." : "保存" }}
        </button>
      </div>
    </div>
  </OverlayMotion>

</template>

<style scoped>
.night-settings {
  color: var(--color-ref-f8fafc);
}
.night-settings :deep(.bg-surface\/90),
.night-settings :deep(.bg-surface\/80),
.night-settings :deep(.bg-surface\/70),
.night-settings :deep(.bg-surface\/60),
.night-settings :deep(.bg-surface),
.night-settings :deep(.bg-surface-muted),
.night-settings :deep(.bg-surface-raised),
.night-settings :deep(.bg-surface\/90):hover,
.night-settings :deep(.bg-surface\/80):hover,
.night-settings :deep(.bg-surface\/70):hover,
.night-settings :deep(.bg-surface\/60):hover,
.night-settings :deep(.bg-surface):hover,
.night-settings :deep(.bg-surface-muted):hover,
.night-settings :deep(.bg-surface-raised):hover {
  background-color: var(--color-ref-0f172a-55);
  }
/* 夜间模式：侧栏等使用 hover:bg-surface-muted 的按钮悬停时用深色背景，避免与浅色文字同色 */
.night-settings :deep(.hover\:bg-surface-muted):hover,
.night-settings :deep(.hover\:bg-surface-raised):hover {
  background-color: var(--color-ref-0f172a-55);
  }
.night-settings :deep(.text-ink),
.night-settings :deep(.text-ink),
.night-settings :deep(.text-ink-secondary),
.night-settings :deep(.text-ink-secondary),
.night-settings :deep(.text-ink-muted),
.night-settings :deep(.text-ink-muted) {
  color: var(--color-ref-f8fafc);
  text-shadow: 0 0 2px var(--color-media-60);
}
.night-settings :deep(.border-line),
.night-settings :deep(.border-line),
.night-settings :deep(.border-line-strong),
.night-settings :deep(.border-preview-400) {
  border-color: var(--color-ref-ffffff-12);
}
.night-settings :deep(input::placeholder),
.night-settings :deep(textarea::placeholder) {
  color: var(--color-ref-f8fafc-60);
}
.glass-panel,
.glass-card,
.glass-chip {
  background-color: var(--color-media-10);
  border: 1px solid var(--color-media-20);
}
.glass-chip:hover {
  background-color: var(--color-ref-ffffff-12);
}
.night-settings :deep(.glass-panel),
.night-settings :deep(.glass-card),
.night-settings :deep(.glass-chip) {
  color: var(--color-ref-f8fafc);
  text-shadow: 0 1px 2px var(--color-overlay-55);
}
.selected-outline {
  border: 2px solid var(--color-ref-ffffff-95);
  box-shadow: 0 0 0 1px var(--color-ref-000000-12);
  font-weight: 700;
}
.selectable-outline:focus-visible,
.selectable-outline:active {
  box-shadow: 0 0 0 2px var(--color-ref-ffffff-95);
}

/* Docker settings, aligned with DESIGN.md tokens. */
.docker-settings {
  --ds-ink: var(--color-preview-900);
  --ds-muted: var(--color-preview-500);
  --ds-faint: var(--color-preview-400);
  --ds-line: var(--color-preview-200);
  --ds-soft: var(--color-ref-f8fafc);
  --ds-surface: var(--color-media);
  --ds-action: var(--color-ref-3b82f6);
  --ds-signal: var(--color-ref-0052d9);
  --ds-ok: var(--color-ref-166534);
  --ds-warn: var(--color-ref-92400e);
  --ds-ease: cubic-bezier(0.22, 1, 0.36, 1);

  color: var(--ds-ink);
  font-size: 15px;
  line-height: 1.6;
}

.night-settings .docker-settings {
  --ds-ink: var(--color-ref-e2e8f0);
  --ds-muted: var(--color-ref-94a3b8);
  --ds-faint: var(--color-ref-64748b);
  --ds-line: var(--color-ref-334155);
  --ds-soft: var(--color-ref-172235);
  --ds-surface: var(--color-preview-800);
  --ds-action: var(--color-ref-60a5fa);
  --ds-signal: var(--color-ref-93c5fd);
  --ds-ok: var(--color-ref-86efac);
  --ds-warn: var(--color-ref-fcd34d);
}

.ds-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.ds-head h3 {
  font-size: 19px;
  line-height: 1.3;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.ds-head p {
  margin-top: 3px;
  color: var(--ds-muted);
  font-size: 13px;
}

.ds-head-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
}

.ds-primary-btn,
.ds-text-btn {
  min-height: 34px;
  padding: 7px 12px;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 650;
  transition:
    background-color 160ms var(--ds-ease),
    border-color 160ms var(--ds-ease),
    color 160ms var(--ds-ease);
}

.ds-primary-btn {
  border: 1px solid var(--ds-action);
  background: var(--ds-action);
  color: var(--color-media);
}

.ds-primary-btn:hover:not(:disabled) {
  background: var(--color-ref-2563eb);
}

.ds-text-btn {
  border: 1px solid var(--ds-line);
  background: transparent;
  color: var(--ds-ink);
}

.ds-text-btn:hover:not(:disabled) {
  border-color: var(--ds-action);
  color: var(--ds-action);
}

.ds-primary-btn:disabled,
.ds-text-btn:disabled {
  opacity: 0.5;
  cursor: default;
}

.ds-connection {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  margin-top: 16px;
  padding: 10px 12px;
  border: 1px solid var(--ds-line);
  border-radius: 8px;
  background: var(--ds-soft);
  font-size: 13px;
}

.ds-dot {
  width: 7px;
  height: 7px;
  margin-top: 7px;
  border-radius: 50%;
  background: var(--ds-faint);
  flex: none;
}

.ds-connection.is-on .ds-dot {
  background: var(--ds-ok);
}

.ds-connection.is-off .ds-dot {
  background: var(--ds-warn);
}

.ds-connection strong {
  font-weight: 650;
}

.ds-connection p {
  margin-top: 3px;
  color: var(--ds-muted);
  font-size: 13px;
}

.ds-group {
  margin-top: 20px;
  padding-top: 18px;
  border-top: 1px solid var(--ds-line);
}

.ds-group h3 {
  margin-bottom: 12px;
  font-size: 15px;
  font-weight: 700;
}

.ds-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 20px;
  align-items: center;
}

.ds-copy strong {
  display: block;
  font-size: 15px;
  font-weight: 650;
}

.ds-copy p {
  margin-top: 3px;
  color: var(--ds-muted);
  font-size: 13px;
}

.ds-switch {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  cursor: pointer;
}

.ds-switch input {
  position: absolute;
  opacity: 0;
  pointer-events: none;
}

.ds-switch-track {
  position: relative;
  width: 42px;
  height: 24px;
  border: 1px solid var(--ds-line);
  border-radius: 999px;
  background: var(--ds-line);
  flex: none;
  transition:
    background-color 160ms var(--ds-ease),
    border-color 160ms var(--ds-ease);
}

.ds-switch-track::after {
  content: "";
  position: absolute;
  top: 2px;
  left: 2px;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: var(--color-media);
  box-shadow: 0 1px 2px color-mix(in srgb, var(--color-preview-900) 20%, transparent);
  transition: transform 160ms var(--ds-ease);
}

.ds-switch input:checked + .ds-switch-track {
  border-color: var(--ds-action);
  background: var(--ds-action);
}

.ds-switch input:checked + .ds-switch-track::after {
  transform: translateX(18px);
}

.ds-switch input:disabled + .ds-switch-track {
  opacity: 0.45;
  cursor: default;
}

.ds-switch-label {
  color: var(--ds-muted);
  font-size: 13px;
  white-space: nowrap;
}

.ds-subgrid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 24px;
  margin-top: 12px;
}

.ds-inline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 44px;
  border-top: 1px solid var(--ds-line);
  font-size: 13px;
}

.ds-field {
  display: grid;
  gap: 6px;
  padding: 10px 0;
  border-top: 1px solid var(--ds-line);
  font-size: 13px;
}

.ds-field > span {
  color: var(--ds-muted);
}

.ds-input-line {
  display: flex;
  align-items: center;
  gap: 8px;
}

.ds-input {
  width: 100%;
  min-height: 34px;
  padding: 6px 10px;
  border: 1px solid var(--ds-line);
  border-radius: 8px;
  background: var(--ds-surface);
  color: var(--ds-ink);
  font-size: 13px;
}

.ds-input--number {
  width: 78px;
  flex: none;
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.ds-input:disabled {
  background: var(--ds-soft);
  color: var(--ds-faint);
  cursor: default;
}

.ds-mini-preview {
  height: 160px;
  margin-top: 12px;
  padding: 10px;
  border-radius: 12px;
  background: var(--ds-soft);
}

.ds-preview {
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid var(--ds-line);
}

.ds-preview-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.ds-preview-head h3 {
  font-size: 15px;
  font-weight: 700;
}

.ds-preview-head span {
  color: var(--ds-muted);
  font-size: 13px;
}

.ds-preview-area {
  height: 360px;
  margin-top: 10px;
  padding: 12px;
  border-radius: 12px;
  background: var(--ds-soft);
}

.ds-preview-empty {
  height: 140px;
  margin-top: 10px;
  padding: 16px;
  border-radius: 12px;
  background: var(--ds-soft);
  color: var(--ds-muted);
  font-size: 13px;
  text-align: center;
}

.docker-settings :focus-visible {
  outline: 2px solid var(--ds-signal);
  outline-offset: 2px;
}

@media (max-width: 640px) {
  .ds-head {
    flex-direction: column;
  }

  .ds-row,
  .ds-subgrid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (prefers-reduced-motion: reduce) {
  .docker-settings *,
  .docker-settings *::before,
  .docker-settings *::after {
    transition-duration: 0.01ms;

  }
}
</style>
