<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useMainStore } from "@/stores/main";
import type { WidgetConfig } from "@/types";
import { useResumeRefresh } from "@/composables/useResumeRefresh";
import { formatBytes, formatRate, formatRelative, formatUptime } from "@/utils/format";
import {
  STATUS_WORD,
  clampPercent,
  memPercent,
  tempPercent,
  toneFor,
  worstTone,
  type Tone,
} from "@/utils/systemStatus";

type SystemStats = {
  cpu: {
    currentLoad: number;
    currentLoadUser: number;
    currentLoadSystem: number;
    manufacturer?: string;
    brand?: string;
    speed?: number;
    cores?: number;
  };
  mem: { total: number; used: number; active: number; available: number };
  disk: { fs: string; type: string; size: number; used: number; use: number; mount: string }[];
  network: { iface: string; rx_sec: number; tx_sec: number }[];
  temp: { main: number; cores: number[]; max: number };
  uptime: number;
  os?: {
    distro: string;
    release: string;
    codename: string;
    kernel: string;
    arch: string;
    hostname: string;
  };
};

/** 一行计量的完整描述，模板只负责排版。 */
type Metric = {
  key: string;
  label: string;
  /** 计量条百分比 */
  pct: number;
  value: string;
  unit?: string;
  /** 副行说明，例如「剩 190G」 */
  sub?: string;
  /** 结论句里跟在数值后的补充 */
  note?: string;
  tone: Tone;
};

type Tier = "mini" | "stack" | "row" | "detail" | "wide";

const GIB = 1024 * 1024 * 1024;
const POLL_INTERVAL = 60000;
const MAX_FAILURES = 3;

const store = useMainStore();
const props = defineProps<{ widget?: WidgetConfig }>();

const stats = ref<SystemStats | null>(null);
const lastUpdatedAt = ref<number | null>(null);
const failures = ref(0);
const failureDetail = ref<{ status?: number; reason: string } | null>(null);
const nowTick = ref(Date.now());

let pollTimer: ReturnType<typeof setInterval> | null = null;
let tickTimer: ReturnType<typeof setInterval> | null = null;

const useMock = computed(() => Boolean(props.widget?.data?.useMock));

const columns = computed(() => props.widget?.w ?? 1);
const rowsSpan = computed(() => props.widget?.h ?? 1);

/** 四档布局：宽度决定能不能并排，高度决定要不要明细。 */
const tier = computed<Tier>(() => {
  if (columns.value >= 4 && rowsSpan.value >= 2) return "wide";
  if (columns.value >= 2 && rowsSpan.value >= 2) return "detail";
  if (columns.value >= 2) return "row";
  if (rowsSpan.value >= 2) return "stack";
  return "mini";
});

const failed = computed(() => failures.value >= MAX_FAILURES);
// 单次失败可能只是网络抖动，两次失败或读数超过一个半轮询周期才算过期
const stale = computed(
  () =>
    Boolean(stats.value) &&
    !failed.value &&
    (failures.value >= 2 ||
      (lastUpdatedAt.value !== null &&
        nowTick.value - lastUpdatedAt.value > POLL_INTERVAL * 1.5)),
);

/* ------------------------------ 计量 ------------------------------ */

const cpuMetric = computed<Metric>(() => {
  const cpu = stats.value?.cpu;
  const load = cpu?.currentLoad ?? 0;
  const user = Number.isFinite(cpu?.currentLoadUser) ? (cpu?.currentLoadUser as number) : 0;
  const system = Number.isFinite(cpu?.currentLoadSystem) ? (cpu?.currentLoadSystem as number) : 0;
  return {
    key: "cpu",
    label: "CPU",
    pct: clampPercent(load),
    value: String(Math.round(load)),
    unit: "%",
    sub: `user ${user.toFixed(1)} · sys ${system.toFixed(1)}`,
    tone: toneFor("cpu", load),
  };
});

const tempMetric = computed<Metric | null>(() => {
  const temp = stats.value?.temp;
  if (!temp || !Number.isFinite(temp.main) || temp.main <= 0) return null;
  const peak = Number.isFinite(temp.max) ? temp.max : 0;
  const peakLabel = peak > temp.main ? `峰值 ${Math.round(peak)}°C` : undefined;
  return {
    key: "temp",
    label: "温度",
    pct: tempPercent(temp.main),
    value: String(Math.round(temp.main)),
    unit: "°C",
    sub: peakLabel,
    note: peakLabel,
    tone: toneFor("temp", temp.main),
  };
});

const memMetric = computed<Metric | null>(() => {
  const mem = stats.value?.mem;
  if (!mem || !Number.isFinite(mem.total) || mem.total <= 0) return null;
  const pct = memPercent(mem.active, mem.total);
  const remaining = Number.isFinite(mem.available) ? mem.available : mem.total - mem.active;
  return {
    key: "mem",
    label: "内存",
    pct,
    value: (mem.active / GIB).toFixed(1),
    unit: `/${Math.round(mem.total / GIB)}G`,
    sub: `剩 ${formatBytes(remaining)}`,
    note: `剩 ${formatBytes(remaining)}`,
    tone: toneFor("mem", pct),
  };
});

const diskMetrics = computed<Metric[]>(() => {
  const disks = stats.value?.disk ?? [];
  return [...disks]
    .sort((a, b) => b.use - a.use)
    .map((disk, index) => ({
      key: `disk-${disk.mount}-${index}`,
      label: `磁盘 ${disk.mount}`,
      pct: clampPercent(disk.use),
      value: String(Math.round(disk.use)),
      unit: "%",
      sub: `剩 ${formatBytes(Math.max(0, disk.size - disk.used))}`,
      note: `剩 ${formatBytes(Math.max(0, disk.size - disk.used))}`,
      tone: toneFor("disk", disk.use),
    }));
});

const netRows = computed(() => {
  const list = stats.value?.network ?? [];
  const active = list.filter((item) => item.rx_sec > 0 || item.tx_sec > 0);
  const picked = active.length > 0 ? active : list.slice(0, 1);
  return picked.map((item, index) => ({
    key: `net-${item.iface}-${index}`,
    iface: item.iface,
    rx: formatRate(item.rx_sec),
    tx: formatRate(item.tx_sec),
  }));
});

const allMetrics = computed<Metric[]>(() =>
  [cpuMetric.value, tempMetric.value, memMetric.value, ...diskMetrics.value].filter(
    (item): item is Metric => Boolean(item),
  ),
);

const tone = computed<Tone>(() => worstTone(allMetrics.value.map((item) => item.tone)));

/** 取最严重的一项；同级时取百分比更高的那一项。 */
const worstMetric = computed<Metric | null>(() => {
  if (tone.value === "ok") return null;
  return allMetrics.value.reduce<Metric | null>((acc, item) => {
    if (item.tone !== tone.value) return acc;
    if (!acc) return item;
    return item.pct > acc.pct ? item : acc;
  }, null);
});

/* ------------------------------ 标题与结论 ------------------------------ */

const hostname = computed(() => stats.value?.os?.hostname || "系统状态");

const osLine = computed(() => {
  if (failed.value) return "接口不可用";
  const os = stats.value?.os;
  if (!os) return "正在读取";
  return [os.distro, os.release].filter(Boolean).join(" ");
});

const statusWord = computed(() => {
  if (failed.value) return "不可用";
  if (stale.value) return "数据过期";
  if (!stats.value) return "等待";
  return STATUS_WORD[tone.value];
});

const statusTone = computed<Tone | "idle">(() => {
  if (failed.value) return "bad";
  if (stale.value) return "warn";
  if (!stats.value) return "idle";
  return tone.value;
});

const verdictTone = computed<Tone | "idle">(() =>
  stale.value ? "warn" : stats.value ? tone.value : "idle",
);

const cpuSpec = computed(() => {
  const cpu = stats.value?.cpu;
  const parts: string[] = [];
  if (cpu?.cores) parts.push(`${cpu.cores} 核`);
  if (cpu?.speed) parts.push(`${cpu.speed.toFixed(1)}GHz`);
  return parts.join(" · ");
});

const kernelLabel = computed(() => {
  const kernel = stats.value?.os?.kernel;
  return kernel ? `Linux ${kernel}` : "内核未知";
});

const uptimeLabel = computed(() =>
  stats.value ? `运行 ${formatUptime(stats.value.uptime)}` : "运行未知",
);

const lastReadLabel = computed(() =>
  lastUpdatedAt.value ? `上次读取 ${formatRelative(lastUpdatedAt.value, nowTick.value)}` : "尚未读取",
);

const staleLabel = computed(() =>
  lastUpdatedAt.value ? `最后一次读数在 ${formatRelative(lastUpdatedAt.value, nowTick.value)}` : "尚无读数",
);

/* ------------------------------ 分档取行 ------------------------------ */

const showFoot = computed(
  () => stale.value || failed.value || tier.value === "detail" || tier.value === "wide",
);

const miniMetrics = computed<Metric[]>(() => {
  const list = [cpuMetric.value, memMetric.value, diskMetrics.value[0]].filter(
    (item): item is Metric => Boolean(item),
  );
  return showFoot.value ? list.slice(0, 2) : list;
});

const stackMetrics = computed<Metric[]>(() =>
  [cpuMetric.value, tempMetric.value, memMetric.value, diskMetrics.value[0]].filter(
    (item): item is Metric => Boolean(item),
  ),
);

const rowMetrics = computed<Metric[]>(() => {
  const list = [cpuMetric.value, memMetric.value, diskMetrics.value[0]].filter(
    (item): item is Metric => Boolean(item),
  );
  return showFoot.value ? list.slice(0, 2) : list;
});

const detailMetrics = computed<Metric[]>(() =>
  [cpuMetric.value, tempMetric.value, memMetric.value, ...diskMetrics.value.slice(0, 2)].filter(
    (item): item is Metric => Boolean(item),
  ),
);

const heroMetric = computed<Metric>(() => tempMetric.value ?? cpuMetric.value);

const skeletonLabels = computed(() => {
  if (tier.value === "wide") return ["计算", "内存", "存储", "网络"];
  if (tier.value === "mini" || tier.value === "stack") return ["CPU", "内存"];
  return ["CPU", "内存", "磁盘"];
});

/* ------------------------------ 取数与轮询 ------------------------------ */

const stopPolling = () => {
  if (pollTimer) clearInterval(pollTimer);
  pollTimer = null;
};

const startPolling = () => {
  stopPolling();
  pollTimer = setInterval(() => {
    if (document.visibilityState === "hidden") return;
    void fetchSystemStats();
  }, POLL_INTERVAL);
};

const registerFailure = (status: number | undefined, reason: string) => {
  failures.value += 1;
  failureDetail.value = { status, reason };
  if (failures.value >= MAX_FAILURES) stopPolling();
};

const fetchSystemStats = async () => {
  if (useMock.value) {
    stats.value = {
      cpu: {
        currentLoad: 15,
        currentLoadUser: 10,
        currentLoadSystem: 5,
        manufacturer: "Intel",
        brand: "Core i9-9900K",
        speed: 3.6,
        cores: 8,
      },
      mem: {
        total: 16 * GIB,
        used: 8 * GIB,
        active: 8 * GIB,
        available: 8 * GIB,
      },
      disk: [
        {
          fs: "/dev/sda1",
          type: "ext4",
          size: 500 * GIB,
          used: 200 * GIB,
          use: 40,
          mount: "/",
        },
      ],
      network: [{ iface: "eth0", rx_sec: 1024 * 1024, tx_sec: 512 * 1024 }],
      temp: { main: 45, cores: [], max: 45 },
      uptime: 3600 * 24 * 2,
      os: {
        distro: "Mock OS",
        release: "1.0",
        codename: "Mocky",
        kernel: "5.15.0",
        arch: "x64",
        hostname: "mock-server",
      },
    };
    lastUpdatedAt.value = Date.now();
    failures.value = 0;
    failureDetail.value = null;
    return;
  }

  try {
    const response = await fetch("/api/system/stats", { headers: store.getHeaders() });
    if (!response.ok) {
      registerFailure(response.status, `接口返回 ${response.status}`);
      return;
    }
    const payload = await response.json();
    if (!payload?.success || !payload?.data) {
      registerFailure(undefined, "返回内容不是系统数据");
      return;
    }
    stats.value = payload.data as SystemStats;
    lastUpdatedAt.value = Date.now();
    failures.value = 0;
    failureDetail.value = null;
    if (!pollTimer) startPolling();
  } catch (error) {
    console.warn("System stats request failed", error);
    registerFailure(undefined, "请求没有到达后端");
  }
};

const retry = () => {
  failures.value = 0;
  failureDetail.value = null;
  void fetchSystemStats();
  startPolling();
};

useResumeRefresh({
  onHidden: () => {
    stopPolling();
  },
  onVisible: () => {
    void fetchSystemStats();
    startPolling();
  },
  onOnline: () => {
    void fetchSystemStats();
    startPolling();
  },
});

onMounted(() => {
  void fetchSystemStats();
  startPolling();
  tickTimer = setInterval(() => {
    nowTick.value = Date.now();
  }, 10000);
});

onUnmounted(() => {
  stopPolling();
  if (tickTimer) clearInterval(tickTimer);
  tickTimer = null;
});
</script>

<template>
  <div class="sys" :class="[`layout-${tier}`, `tone-${verdictTone}`, { 'is-stale': stale }]">
    <div class="head">
      <span class="id">
        <span class="host" :title="hostname">{{ hostname }}</span>
        <span class="os">{{ osLine }}</span>
      </span>
      <span class="status" :class="statusTone" aria-live="polite">
        <i class="dot" aria-hidden="true"></i>{{ statusWord }}
      </span>
    </div>

    <!-- 接口失败：不展示旧读数 -->
    <template v-if="failed">
      <p class="verdict bad">拿不到系统数据</p>
      <div v-if="tier === 'detail' || tier === 'wide'" class="rows">
        <div class="row">
          <span class="k auto">接口</span>
          <span class="m say">/api/system/stats</span>
          <span class="v">{{ failureDetail?.status ?? "异常" }}</span>
        </div>
        <div class="row">
          <span class="k auto">原因</span>
          <span class="m say">{{ failureDetail?.reason ?? "请求失败" }}</span>
        </div>
        <div class="row">
          <span class="k auto">下一步</span>
          <span class="m say">确认后端已开启系统监控，或当前账号有读取权限</span>
        </div>
      </div>
      <div class="foot">
        <span class="mono">连续失败 {{ failures }} 次</span>
        <button class="btn" type="button" @click="retry">重试</button>
      </div>
    </template>

    <!-- 首次读取：不画数字 -->
    <template v-else-if="!stats">
      <p class="verdict">首次读取中</p>
      <div v-if="tier === 'wide'" class="cols">
        <div v-for="label in skeletonLabels" :key="label" class="col">
          <p class="ch">{{ label }}</p>
          <div class="big dim">···</div>
          <span class="meter"><i style="width: 0%" /></span>
        </div>
      </div>
      <div v-else class="rows">
        <div v-for="label in skeletonLabels" :key="label" class="row">
          <span class="k">{{ label }}</span>
          <span class="m"><span class="meter"><i style="width: 0%" /></span></span>
          <span class="v dim">···</span>
        </div>
      </div>
      <div class="foot">
        <span class="mono">超时 5 秒</span>
        <span>正在重试</span>
      </div>
    </template>

    <!-- 1×1：主读数 + 三行计量 + 网络 + 运行时长 -->
    <template v-else-if="tier === 'mini'">
      <p class="hero">
        <span class="n">{{ heroMetric.value }}</span>
        <span class="u">{{ heroMetric.unit }}</span>
      </p>
      <div v-for="item in miniMetrics" :key="item.key" class="mini" :class="item.tone">
        <div class="mini-top">
          <span>{{ item.label }}</span>
          <span class="v">{{ item.value }}<span class="u">{{ item.unit }}</span></span>
        </div>
        <span class="meter"><i :style="{ width: `${item.pct}%` }" /></span>
      </div>
      <div v-if="!showFoot" class="mini net">
        <div class="mini-top">
          <span>网络</span>
          <span class="if">{{ netRows[0]?.iface ?? "无活动接口" }}</span>
          <span v-if="netRows.length" class="v">↓{{ netRows[0].rx }} ↑{{ netRows[0].tx }}</span>
        </div>
      </div>
      <div v-if="!showFoot" class="foot mini-facts">
        <span class="mono">{{ uptimeLabel }}</span>
      </div>
    </template>

    <!-- 单列高挂件：竖排计量 -->
    <template v-else-if="tier === 'stack'">
      <div class="rows stack">
        <div v-for="item in stackMetrics" :key="item.key" class="mini" :class="item.tone">
          <div class="mini-top">
            <span>{{ item.label }}</span>
            <span class="v">{{ item.value }}<span class="u">{{ item.unit }}</span></span>
          </div>
          <span class="meter"><i :style="{ width: `${item.pct}%` }" /></span>
        </div>
      </div>
    </template>

    <!-- 2×1 与 3×1：行式计量 -->
    <template v-else-if="tier === 'row'">
      <div class="rows">
        <div v-for="item in rowMetrics" :key="item.key" class="row" :class="item.tone">
          <span class="k" :title="item.label">{{ item.label }}</span>
          <span class="m"><span class="meter"><i :style="{ width: `${item.pct}%` }" /></span></span>
          <span class="v">{{ item.value }}<span class="u">{{ item.unit }}</span></span>
        </div>
      </div>
    </template>

    <!-- 2×2：结论 + 明细 + 页脚 -->
    <template v-else-if="tier === 'detail'">
      <p class="verdict" :class="verdictTone">
        <template v-if="stale">{{ staleLabel }}</template>
        <template v-else-if="worstMetric">
          {{ worstMetric.label }} <b>{{ worstMetric.value }}{{ worstMetric.unit }}</b
          ><template v-if="worstMetric.note">，{{ worstMetric.note }}</template>
        </template>
        <template v-else>全部正常</template>
      </p>
      <div class="rows">
        <div v-for="item in detailMetrics" :key="item.key" class="row" :class="item.tone">
          <span class="k" :title="item.label">{{ item.label }}</span>
          <span class="m"><span class="meter"><i :style="{ width: `${item.pct}%` }" /></span></span>
          <span class="v">{{ item.value }}<span class="u">{{ item.unit }}</span></span>
        </div>
        <div v-for="item in netRows.slice(0, 1)" :key="item.key" class="row wide-v">
          <span class="k">网络</span>
          <span class="m say">{{ item.iface }}</span>
          <span class="v">↓{{ item.rx }} ↑{{ item.tx }}</span>
        </div>
        <div v-if="netRows.length === 0" class="row wide-v">
          <span class="k">网络</span>
          <span class="m say">无活动接口</span>
        </div>
      </div>
      <div class="foot">
        <span class="mono">{{ kernelLabel }}</span>
        <span>{{ uptimeLabel }}</span>
      </div>
    </template>

    <!-- 4×2：四列，数值在上、计量在下 -->
    <template v-else>
      <p class="verdict" :class="verdictTone">
        <template v-if="stale">{{ staleLabel }}</template>
        <template v-else-if="worstMetric">
          {{ worstMetric.label }} <b>{{ worstMetric.value }}{{ worstMetric.unit }}</b
          ><template v-if="worstMetric.note">，{{ worstMetric.note }}</template>
        </template>
        <template v-else>全部正常</template>
      </p>
      <div class="cols">
        <div class="col">
          <p class="ch">计算</p>
          <div class="g" :class="cpuMetric.tone">
            <div class="big">{{ cpuMetric.value }}<span class="u">{{ cpuMetric.unit }}</span></div>
            <span class="meter"><i :style="{ width: `${cpuMetric.pct}%` }" /></span>
            <p class="sm">{{ cpuMetric.sub }}</p>
            <p v-if="cpuSpec" class="sm">{{ cpuSpec }}</p>
          </div>
          <div v-if="tempMetric" class="g" :class="tempMetric.tone">
            <div class="big">{{ tempMetric.value }}<span class="u">{{ tempMetric.unit }}</span></div>
            <span class="meter"><i :style="{ width: `${tempMetric.pct}%` }" /></span>
            <p v-if="tempMetric.sub" class="sm">{{ tempMetric.sub }}</p>
          </div>
        </div>
        <div class="col">
          <p class="ch">内存</p>
          <div v-if="memMetric" class="g" :class="memMetric.tone">
            <div class="big">{{ memMetric.value }}<span class="u">{{ memMetric.unit }}</span></div>
            <span class="meter"><i :style="{ width: `${memMetric.pct}%` }" /></span>
            <p class="sm">{{ memMetric.sub }}</p>
            <p class="sm">共 {{ Math.round((stats?.mem.total ?? 0) / GIB) }}G</p>
          </div>
        </div>
        <div class="col">
          <p class="ch">存储</p>
          <div v-for="item in diskMetrics.slice(0, 2)" :key="item.key" class="g" :class="item.tone">
            <div class="kv">
              <span>{{ item.label }}</span>
              <span class="v">{{ item.value }}<span class="u">{{ item.unit }}</span></span>
            </div>
            <span class="meter"><i :style="{ width: `${item.pct}%` }" /></span>
            <p class="sm">{{ item.sub }}</p>
          </div>
          <p v-if="diskMetrics.length > 2" class="sm more">还有 {{ diskMetrics.length - 2 }} 个挂载点</p>
          <p v-else-if="diskMetrics.length === 0" class="sm">无挂载点数据</p>
        </div>
        <div class="col">
          <p class="ch">网络</p>
          <div v-for="item in netRows.slice(0, 2)" :key="item.key" class="g">
            <div class="kv">
              <span>{{ item.iface }}</span>
              <span class="v">↓{{ item.rx }}</span>
            </div>
            <p class="sm">↑{{ item.tx }}</p>
          </div>
          <p v-if="netRows.length === 0" class="sm">无活动接口</p>
        </div>
      </div>
      <div class="foot">
        <span class="mono">{{ lastReadLabel }}</span>
        <span>{{ POLL_INTERVAL / 1000 }} 秒轮询</span>
      </div>
    </template>

    <!-- 数据过期：保留旧值但给出出口 -->
    <div v-if="stale" class="foot">
      <span class="mono">轮询已暂停</span>
      <button class="btn" type="button" @click="retry">重试</button>
    </div>
  </div>
</template>

<style scoped>
.sys {
  --sys-bg: rgba(255, 255, 255, 0.8);
  --sys-line: rgba(17, 24, 39, 0.1);
  --sys-track: rgba(17, 24, 39, 0.1);
  --sys-text: #111827;
  --sys-text-2: #6b7280;
  --sys-tone: #2563eb;
  --sys-ok: #15803d;
  --sys-warn: #b45309;
  --sys-bad: #dc2626;
  --sys-focus: #0052d9;

  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  min-width: 0;
  padding: 10px 12px;
  overflow: hidden;
  border: 1px solid var(--sys-line);
  border-radius: 16px;
  background: var(--sys-bg);
  backdrop-filter: blur(12px) saturate(1.15);
  -webkit-backdrop-filter: blur(12px) saturate(1.15);
  color: var(--sys-text);
  font-family: inherit;
  line-height: 1.3;
  transition: opacity 160ms cubic-bezier(0.22, 1, 0.36, 1);
}

@media (prefers-color-scheme: dark) {
  .sys {
    --sys-bg: rgba(31, 41, 55, 0.78);
    --sys-line: rgba(255, 255, 255, 0.14);
    --sys-track: rgba(255, 255, 255, 0.1);
    --sys-text: #f9fafb;
    --sys-text-2: rgba(249, 250, 251, 0.66);
    --sys-tone: #8ec0ff;
    --sys-ok: #74e0a4;
    --sys-warn: #fbcb62;
    --sys-bad: #ff9d9d;
    --sys-focus: #8ec0ff;
  }
}

/* 页眉 */
.head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  min-height: 15px;
  margin-bottom: 8px;
}

.id {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.host {
  overflow: hidden;
  font-size: 13px;
  font-weight: 600;
  letter-spacing: -0.01em;
  line-height: 1.15;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.os {
  overflow: hidden;
  color: var(--sys-text-2);
  font-size: 11px;
  line-height: 1.15;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 窄档只留主机名，发行版让位给读数 */
.layout-mini .os,
.layout-stack .os {
  display: none;
}

.status {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 5px;
  color: var(--sys-text);
  font-size: 11px;
  font-weight: 600;
  line-height: 1.15;
  white-space: nowrap;
}

.dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--sys-ok);
}

.status.warn {
  color: var(--sys-warn);
}

.status.warn .dot {
  background: var(--sys-warn);
}

.status.bad {
  color: var(--sys-bad);
}

.status.bad .dot {
  background: var(--sys-bad);
}

.status.idle {
  color: var(--sys-text-2);
}

.status.idle .dot {
  background: var(--sys-text-2);
}

/* 结论句 */
.verdict {
  margin: 0 0 8px;
  overflow: hidden;
  color: var(--sys-text-2);
  font-size: 11px;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.verdict b {
  color: var(--sys-text);
  font-weight: 600;
}

.verdict.warn b {
  color: var(--sys-warn);
}

.verdict.bad {
  color: var(--sys-bad);
}

.verdict.bad b {
  color: var(--sys-bad);
}

/* 行式计量 */
.rows {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.rows.stack {
  gap: 8px;
}

.row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 24px;
  min-width: 0;
}

.row .k {
  flex: none;
  width: 66px;
  overflow: hidden;
  color: var(--sys-text-2);
  font-size: 11px;
  font-weight: 500;
  line-height: 1.2;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row .k.auto {
  width: auto;
  min-width: 42px;
}

.row .m {
  flex: 1 1 auto;
  min-width: 18px;
}

.row .m.say {
  overflow: hidden;
  color: var(--sys-text-2);
  font-size: 11px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row .v {
  flex: none;
  width: 62px;
  color: var(--sys-text);
  font-family: ui-monospace, SFMono-Regular, "SF Mono", Consolas, monospace;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.01em;
  text-align: right;
  white-space: nowrap;
}

.row.wide-v .v {
  width: auto;
  min-width: 0;
  font-size: 11px;
}

.row .u {
  color: var(--sys-text-2);
  font-size: 0.92em;
}

.row.warn .v {
  color: var(--sys-warn);
}

.row.bad .v {
  color: var(--sys-bad);
}

.row .v.dim {
  color: var(--sys-text-2);
  letter-spacing: 0.08em;
}

/* 计量槽：固定 5px 实 2px 空的 LED 刻度，只有压力才换色 */
.meter {
  position: relative;
  display: block;
  width: 100%;
  height: 6px;
  overflow: hidden;
  border-radius: 1px;
  background: var(--sys-track);
}

.meter i {
  position: absolute;
  inset: 0 auto 0 0;
  display: block;
  border-radius: 1px;
  background: var(--sys-tone);
  transition:
    width 320ms cubic-bezier(0.22, 1, 0.36, 1),
    background-color 160ms linear;
  -webkit-mask-image: repeating-linear-gradient(90deg, #000 0 5px, transparent 5px 7px);
  mask-image: repeating-linear-gradient(90deg, #000 0 5px, transparent 5px 7px);
}

.row.warn .meter i,
.mini.warn .meter i,
.g.warn .meter i {
  background: var(--sys-warn);
}

.row.bad .meter i,
.mini.bad .meter i,
.g.bad .meter i {
  background: var(--sys-bad);
}

/* 1×1 */
.hero {
  display: flex;
  align-items: baseline;
  gap: 2px;
  margin: 0 0 8px;
}

.hero .n {
  font-family: ui-monospace, SFMono-Regular, "SF Mono", Consolas, monospace;
  font-size: 26px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  letter-spacing: -0.03em;
  line-height: 1;
}

.hero .u {
  color: var(--sys-text-2);
  font-size: 11px;
}

.mini {
  margin-top: 6px;
  min-width: 0;
}

/* 1×1 高度最紧，收紧两处间距避免计量条贴边 */
.layout-mini .hero {
  margin-bottom: 1px;
}

.layout-mini .mini {
  margin-top: 2px;
}

.rows.stack .mini {
  margin-top: 0;
}

.mini-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 6px;
  color: var(--sys-text-2);
  font-size: 11px;
  line-height: 1.2;
}

.mini-top .v {
  color: var(--sys-text);
  font-family: ui-monospace, SFMono-Regular, "SF Mono", Consolas, monospace;
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.mini-top .u {
  color: var(--sys-text-2);
}

.mini.warn .v {
  color: var(--sys-warn);
}

.mini.bad .v {
  color: var(--sys-bad);
}

.mini .meter {
  height: 4px;
  margin-top: 3px;
}

/* 1×1 密度：字号降一级，三条计量 + 网络行 + 运行时长 */
.layout-mini .host {
  font-size: 11px;
}

.layout-mini .status {
  gap: 4px;
  font-size: 10px;
}

.layout-mini .dot {
  width: 5px;
  height: 5px;
}

.layout-mini .head {
  min-height: 0;
  margin-bottom: 2px;
}

.layout-mini .hero .n {
  font-size: 17px;
}

.layout-mini .hero .u {
  font-size: 9px;
}

.layout-mini .mini-top {
  gap: 4px;
  font-size: 10px;
  line-height: 1.1;
}

.layout-mini .mini-top .v {
  font-size: 10.5px;
}

.layout-mini .mini .meter {
  height: 2px;
  margin-top: 0;
}

.layout-mini .mini.net .mini-top {
  justify-content: flex-start;
}

.layout-mini .mini.net .if {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  color: var(--sys-text-2);
  font-size: 9px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.layout-mini .mini.net .v {
  font-size: 9px;
}

.layout-mini .foot.mini-facts {
  border-top: 0;
  padding-top: 0;
  font-size: 10px;
  line-height: 1.15;
}

/* 4×2 四列 */
.cols {
  display: grid;
  flex: 1 1 auto;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  min-height: 0;
}

.col {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.ch {
  margin: 0 0 2px;
  color: var(--sys-text-2);
  font-size: 11px;
  font-weight: 600;
  line-height: 1.3;
}

.big {
  color: var(--sys-text);
  font-family: ui-monospace, SFMono-Regular, "SF Mono", Consolas, monospace;
  font-size: 18px;
  font-variant-numeric: tabular-nums;
  font-weight: 600;
  letter-spacing: -0.02em;
  line-height: 1.1;
}

.big.dim {
  color: var(--sys-text-2);
  letter-spacing: 0.08em;
}

.big .u {
  color: var(--sys-text-2);
  font-size: 11px;
  letter-spacing: 0;
}

.g {
  min-width: 0;
  padding-bottom: 2px;
}

.g + .g {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--sys-line);
}

.g .meter {
  margin-top: 5px;
}

.g .big {
  margin-top: 2px;
}

.g.warn .big {
  color: var(--sys-warn);
}

.g.bad .big {
  color: var(--sys-bad);
}

.sm {
  margin: 5px 0 0;
  overflow: hidden;
  color: var(--sys-text-2);
  font-size: 11px;
  line-height: 1.35;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sm.more {
  margin-top: 6px;
}

.kv {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  color: var(--sys-text-2);
  font-size: 11px;
}

.kv .v {
  color: var(--sys-text);
  font-family: ui-monospace, SFMono-Regular, "SF Mono", Consolas, monospace;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.kv .u {
  color: var(--sys-text-2);
}

.g.warn .kv .v {
  color: var(--sys-warn);
}

.g.bad .kv .v {
  color: var(--sys-bad);
}

/* 页脚 */
.foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: auto;
  padding-top: 8px;
  border-top: 1px solid var(--sys-line);
  color: var(--sys-text-2);
  font-size: 11px;
  line-height: 1.3;
}

.foot .mono {
  overflow: hidden;
  font-family: ui-monospace, SFMono-Regular, "SF Mono", Consolas, monospace;
  font-variant-numeric: tabular-nums;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.btn {
  flex: none;
  padding: 4px 8px;
  border: 1px solid var(--sys-line);
  border-radius: 6px;
  background: transparent;
  color: var(--sys-text);
  cursor: pointer;
  font-family: inherit;
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  transition: background-color 160ms cubic-bezier(0.22, 1, 0.36, 1);
}

.btn:hover {
  background: var(--sys-track);
}

.btn:focus-visible {
  outline: 2px solid var(--sys-focus);
  outline-offset: 2px;
}

.is-stale {
  opacity: 0.86;
}

@media (prefers-reduced-motion: reduce) {
  .sys,
  .meter i,
  .btn {
    transition: none;
  }
}
</style>
