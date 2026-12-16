<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useMainStore } from "../stores/main";
import { storageApi, type StorageMountView } from "@/utils/storageApi";

const props = defineProps<{ embedded?: boolean }>();
const store = useMainStore();

const mounts = ref<StorageMountView[]>([]);
const loadingMounts = ref(true);
const mountsError = ref("");
const writableMounts = computed(() => mounts.value.filter((m) => m.writeable));
const defaultMountName = computed(() => mounts.value.find((m) => m.isDefault)?.name || "");

const chunkOptions = [1, 2, 5, 10, 20];
const concurrencyOptions = [1, 2, 3, 4, 5];

onMounted(() => {
  if (store.appConfig.transferChunkSizeMb == null) store.appConfig.transferChunkSizeMb = 5;
  if (store.appConfig.transferMaxConcurrency == null) store.appConfig.transferMaxConcurrency = 2;
  if (store.appConfig.transferUploadMountId == null) store.appConfig.transferUploadMountId = "";
  void loadMounts();
});

async function loadMounts() {
  loadingMounts.value = true;
  mountsError.value = "";
  try {
    const m = await storageApi.mounts("transfer");
    mounts.value = m.mounts ?? [];
  } catch (e: unknown) {
    mountsError.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loadingMounts.value = false;
  }
}

const regenerating = ref(false);
const thumbStats = ref<{ processed: number; generated: number; errors: string[] } | null>(null);
const thumbError = ref("");

async function regenerateThumbs() {
  if (regenerating.value) return;
  if (!window.confirm("重新生成全部缩略图可能需要一些时间，确定继续吗？")) return;
  regenerating.value = true;
  thumbError.value = "";
  thumbStats.value = null;
  try {
    const res = await fetch("/api/transfer/regenerate-thumbs", {
      method: "POST",
      headers: { ...store.getHeaders(), "Content-Type": "application/json" },
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const data = (await res.json().catch(() => ({}))) as {
      processed?: number;
      generated?: number;
      errors?: unknown[];
    };
    thumbStats.value = {
      processed: Number(data.processed || 0),
      generated: Number(data.generated || 0),
      errors: Array.isArray(data.errors) ? data.errors.map((x) => String(x)) : [],
    };
  } catch (e: unknown) {
    thumbError.value = e instanceof Error ? e.message : "重新生成失败";
  } finally {
    regenerating.value = false;
  }
}
</script>

<template>
  <div v-fade-in class="space-y-4">
    <h3 v-if="!props.embedded" class="text-lg font-bold mb-2 text-ink border-b border-line pb-2">
      文件传输助手设置
    </h3>
    <p v-if="!props.embedded" class="text-xs text-ink-muted mb-2">
      上传目标、分块与并发、缩略图管理都在这里，改动即时保存。
    </p>

    <section class="rounded-xl bg-surface-muted px-4 py-3">
      <h4 class="text-xs font-bold text-ink">上传设置</h4>
      <p class="mt-1 text-xs leading-relaxed text-ink-muted">
        只影响之后新发起的上传；已经开始或断点续传的任务沿用原来的目标与分块。
      </p>
      <div class="mt-3 space-y-3">
        <label class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs font-medium text-ink-secondary">
          <span class="min-w-24">默认上传目标</span>
          <select aria-label="默认上传目标 跟随挂载默认"
            v-model="store.appConfig.transferUploadMountId"
            :disabled="loadingMounts || !writableMounts.length"
            class="rounded-lg border border-line bg-surface px-2 py-1.5 text-xs text-ink-secondary disabled:opacity-50"
            @change="store.markDirty()"
          >
            <option value="">跟随挂载默认{{ defaultMountName ? `（${defaultMountName}）` : "" }}</option>
            <option v-for="m in writableMounts" :key="m.id" :value="m.id">
              {{ m.name }}{{ m.isDefault ? "（默认）" : "" }}
            </option>
          </select>
        </label>
        <p v-if="mountsError" class="text-xs text-red-500">{{ mountsError }}</p>
        <p v-else-if="!loadingMounts && !writableMounts.length" class="text-xs leading-relaxed text-ink-muted">
          暂无可写挂载：先在上方数据源添加一条可写挂载，这里才能选择默认上传目标。
        </p>
        <p v-else class="text-xs leading-relaxed text-ink-muted">
          在文件传输助手里仍可临时切换上传目标；这里保存的是每次打开时的默认选择。
        </p>

        <label class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs font-medium text-ink-secondary">
          <span class="min-w-24">分块大小</span>
          <select aria-label="分块大小 MB"
            v-model.number="store.appConfig.transferChunkSizeMb"
            class="rounded-lg border border-line bg-surface px-2 py-1.5 text-xs text-ink-secondary"
            @change="store.markDirty()"
          >
            <option v-for="n in chunkOptions" :key="n" :value="n">{{ n }} MB</option>
          </select>
        </label>
        <p class="text-xs leading-relaxed text-ink-muted">
          值越大，请求次数越少；失败时需要重传的分块也越大。弱网建议 1–2 MB。
        </p>

        <label class="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs font-medium text-ink-secondary">
          <span class="min-w-24">并发上传数</span>
          <select aria-label="并发上传数"
            v-model.number="store.appConfig.transferMaxConcurrency"
            class="rounded-lg border border-line bg-surface px-2 py-1.5 text-xs text-ink-secondary"
            @change="store.markDirty()"
          >
            <option v-for="n in concurrencyOptions" :key="n" :value="n">{{ n }}</option>
          </select>
        </label>
        <p class="text-xs leading-relaxed text-ink-muted">
          同时上传的文件数。弱网或小硬盘设备建议 1–2，网络较好时可适当调高。
        </p>
      </div>
    </section>

    <section class="rounded-xl bg-surface-muted px-4 py-3">
      <h4 class="text-xs font-bold text-ink">缩略图</h4>
      <p class="mt-1 text-xs leading-relaxed text-ink-muted">
        上传完成后自动生成 64 / 128 / 256 三种尺寸。更换存储位置或缩略图缺失时，可在这里全部重新生成。
      </p>
      <button
        type="button"
        class="mt-2 rounded-lg bg-blue-600 px-3 py-1.5 text-xs font-medium text-media transition-colors hover:bg-blue-500 disabled:opacity-50"
        :disabled="regenerating"
        @click="regenerateThumbs"
      >
        {{ regenerating ? "正在重新生成…" : "重新生成全部缩略图" }}
      </button>
      <p v-if="regenerating" class="mt-2 text-xs text-blue-600">
        正在重新生成全部缩略图，完成后这里会显示统计。
      </p>
      <template v-else-if="thumbStats">
        <p class="mt-2 text-xs tabular-nums text-ink-secondary">
          已处理 {{ thumbStats.processed }} · 生成 {{ thumbStats.generated }} · 失败 {{ thumbStats.errors.length }}
        </p>
        <ul v-if="thumbStats.errors.length" class="mt-1 list-disc pl-5 text-xs leading-relaxed text-red-500">
          <li v-for="(e, i) in thumbStats.errors.slice(0, 5)" :key="i">{{ e }}</li>
          <li v-if="thumbStats.errors.length > 5">其余 {{ thumbStats.errors.length - 5 }} 条失败未展开</li>
        </ul>
      </template>
      <p v-else-if="thumbError" class="mt-2 text-xs text-red-500">{{ thumbError }}</p>
      <p v-else class="mt-2 text-xs text-ink-muted">尚未执行重新生成。</p>
    </section>
  </div>
</template>
