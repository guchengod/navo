<template>
  <div class="network-indicator" :class="statusClass" :title="statusTooltip">
    <div class="indicator-dot" />
    <span class="indicator-text">{{ statusLabel }}</span>
    <span v-if="offlineQueueCount > 0" class="indicator-badge" :title="`${offlineQueueCount} 条待同步`">
      {{ offlineQueueCount }}
    </span>
  </div>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useMainStore } from "@/stores/main";

const store = useMainStore();
const offlineQueueCount = computed(() => store.offlineQueueCount);

// Expose isHttpPollingActive from sync store
const isHttpPollingActive = computed(() => {
  try {
    return store.isHttpPollingActive;
  } catch { return false; }
});

const networkMode = computed(() => {
  if (store.offlineQueueCount > 0) return "offline";
  if (store.isConnected) return "online";
  const wsStatus = store.status;
  const wsConnectingOrOpen = wsStatus === "CONNECTING" || wsStatus === "OPEN";
  if (isHttpPollingActive.value) return "http-sync";
  if (!store.isLogged) return "guest";
  if (wsConnectingOrOpen) return "degraded";
  return "offline";
});

const statusClass = computed(() => ({
  "mode--online": networkMode.value === "online",
  "mode--http-sync": networkMode.value === "http-sync",
  "mode--guest": networkMode.value === "guest",
  "mode--degraded": networkMode.value === "degraded",
  "mode--offline": networkMode.value === "offline",
}));

const statusLabel = computed(() => {
  if (store.offlineQueueCount > 0) return "队列中";
  if (store.isConnected) return "在线";
  const wsStatus = store.status;
  const wsConnectingOrOpen = wsStatus === "CONNECTING" || wsStatus === "OPEN";
  if (isHttpPollingActive.value) return "HTTP 同步";
  if (!store.isLogged) return "访客";
  if (wsConnectingOrOpen) return "连接中";
  return "离线";
});

const statusTooltip = computed(() => {
  if (store.offlineQueueCount > 0) return `${store.offlineQueueCount} 条离线数据待同步`;
  if (store.isConnected) return "WebSocket 已连接";
  const wsStatus = store.status;
  const wsConnectingOrOpen = wsStatus === "CONNECTING" || wsStatus === "OPEN";
  if (isHttpPollingActive.value) return "WebSocket 不可用，HTTP 轮询同步中（15s 间隔）";
  if (!store.isLogged) return "访客模式 · 数据已加载";
  if (wsConnectingOrOpen) return "WebSocket 连接中...";
  return "网络不可用";
});
</script>

<style scoped>
.network-indicator {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: 20px;
  font-size: 12px;
  font-weight: 500;
  transition: all 0.2s ease;
  user-select: none;
}

.indicator-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  transition: background-color 0.2s ease;
}

.indicator-text {
  white-space: nowrap;
}

.indicator-badge {
  background: var(--color-media-20);
  border-radius: 10px;
  padding: 1px 6px;
  font-size: 10px;
  min-width: 16px;
  text-align: center;
}

/* Online - Green */
.mode--online {
  background: var(--color-ref-22c55e-15);
  color: var(--color-ref-16a34a);
  border: 1px solid var(--color-ref-22c55e-30);
}
.mode--online .indicator-dot {
  background: var(--color-ref-22c55e);
  box-shadow: 0 0 6px var(--color-ref-22c55e-50);
}

/* Degraded - Yellow/Orange */
.mode--degraded {
  background: var(--color-ref-f59e0b-15);
  color: var(--color-ref-d97706);
  border: 1px solid var(--color-ref-f59e0b-30);
}
.mode--degraded .indicator-dot {
  background: var(--color-ref-f59e0b);
  box-shadow: 0 0 6px var(--color-ref-f59e0b-50);

}

/* HTTP Sync - Blue (working but non-optimal) */
.mode--http-sync {
  background: var(--color-ref-3b82f6-15);
  color: var(--color-ref-2563eb);
  border: 1px solid var(--color-ref-3b82f6-30);
}
.mode--http-sync .indicator-dot {
  background: var(--color-ref-3b82f6);
  box-shadow: 0 0 6px var(--color-ref-3b82f6-50);
}

/* Guest - Gray/Neutral */
.mode--guest {
  background: var(--color-ref-9ca3af-15);
  color: var(--color-preview-500);
  border: 1px solid var(--color-ref-9ca3af-30);
}
.mode--guest .indicator-dot {
  background: var(--color-preview-400);
}

/* Offline - Red */
.mode--offline {
  background: var(--color-ref-ef4444-15);
  color: var(--color-ref-dc2626);
  border: 1px solid var(--color-ref-ef4444-30);
}
.mode--offline .indicator-dot {
  background: var(--color-ref-ef4444);
  box-shadow: 0 0 6px var(--color-ref-ef4444-50);

}


</style>
