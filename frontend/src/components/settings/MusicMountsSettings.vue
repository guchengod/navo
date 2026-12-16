<script setup lang="ts">
/**
 * Music library mounts: which storage connections the player reads from and
 * where uploads land. The builtin music directory arrives as a migrated
 * local mount; additional local or S3 mounts merge into the same library.
 */
import { computed, onMounted, ref } from "vue";
import {
  storageApi,
  type MountPayload,
  type StorageComponent,
  type StorageMountView,
  type StorageProfileView,
} from "@/utils/storageApi";

const props = withDefaults(
  defineProps<{
    component?: StorageComponent;
    title?: string;
    hint?: string;
    emptyText?: string;
    targetLabel?: string;
  }>(),
  {
    component: "music",
    title: "音乐库挂载",
    hint: "内置音乐目录已自动登记为本地挂载。挂载本地目录或 S3 后，歌曲会合并进同一列表并可直接播放；连接在存储中心统一维护。上传时可在设置页选择目标数据源，每条可写挂载都可接收上传。",
    emptyText: "还没有音乐挂载。先到存储中心建一条连接，再在这里添加。",
    targetLabel: "上传目标",
  },
);

const profiles = ref<StorageProfileView[]>([]);
const mounts = ref<StorageMountView[]>([]);
const loading = ref(true);
const error = ref("");
const notice = ref("");
const draft = ref<(MountPayload & { id: string }) | null>(null);
const saving = ref(false);
const testing = ref("");
const testResult = ref<{ id: string; ok: boolean; text: string } | null>(null);
const deletingId = ref("");

const selectedProfile = computed(() =>
  profiles.value.find((p) => p.id === draft.value?.profileId) || null,
);

async function refresh() {
  loading.value = true;
  error.value = "";
  try {
    const [p, m] = await Promise.all([storageApi.profiles(), storageApi.mounts(props.component)]);
    profiles.value = p.profiles ?? [];
    mounts.value = m.mounts ?? [];
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loading.value = false;
  }
}

function startAdd() {
  testResult.value = null;
  draft.value = {
    id: "",
    profileId: profiles.value[0]?.id || "",
    component: props.component,
    name: props.component === "transfer" ? "新传输目录" : "新音乐库",
    subPath: "",
    bucket: "",
    prefix: "",
    writeable: false,
    recursive: true,
    ignore: [],
    isDefault: false,
  };
}

function startEdit(m: StorageMountView) {
  testResult.value = null;
  draft.value = {
    id: m.id,
    profileId: m.profileId,
    component: props.component,
    name: m.name,
    subPath: m.subPath || "",
    bucket: m.bucket || "",
    prefix: m.prefix || "",
    writeable: !!m.writeable,
    recursive: m.recursive !== false,
    ignore: m.ignore || [],
    isDefault: !!m.isDefault,
  };
}

async function saveDraft() {
  const d = draft.value;
  if (!d) return;
  saving.value = true;
  error.value = "";
  try {
    const payload: MountPayload = {
      profileId: d.profileId,
      component: props.component,
      name: d.name.trim(),
      subPath: d.subPath?.trim(),
      bucket: d.bucket?.trim(),
      prefix: d.prefix?.trim(),
      writeable: d.writeable,
      recursive: d.recursive,
      ignore: d.ignore,
      isDefault: d.isDefault,
    };
    // isDefault without writeable would never receive uploads; backend also
    // falls back to the first writable mount, but surface it here.
    if (payload.isDefault && !payload.writeable) payload.writeable = true;
    if (d.id) await storageApi.updateMount(d.id, payload);
    else await storageApi.createMount(payload);
    draft.value = null;
    notice.value = props.component === "transfer" ? "传输挂载已保存" : "音乐挂载已保存";
    await refresh();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "保存失败";
  } finally {
    saving.value = false;
  }
}

async function testMount(m: StorageMountView) {
  testing.value = m.id;
  testResult.value = null;
  try {
    const res = await storageApi.testMount(m.id);
    testResult.value = { id: m.id, ok: true, text: `挂载可达 · ${res.latencyMs} ms` };
  } catch (e: unknown) {
    testResult.value = { id: m.id, ok: false, text: e instanceof Error ? e.message : "挂载不可达" };
  } finally {
    testing.value = "";
  }
}

async function removeMount(m: StorageMountView) {
  if (deletingId.value !== m.id) {
    deletingId.value = m.id;
    return;
  }
  try {
    await storageApi.deleteMount(m.id);
    deletingId.value = "";
    notice.value = "挂载已移除，文件不受影响";
    await refresh();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "删除失败";
  }
}

function locationOf(m: StorageMountView): string {
  if (m.profileType === "s3") return `${m.profileEndpoint} · ${m.bucket} / ${m.prefix || ""}`;
  return m.subPath ? `${m.profileRoot} ＋ ${m.subPath}` : m.profileRoot || "";
}

onMounted(() => void refresh());
</script>

<template>
  <section class="rounded-xl border border-line bg-surface p-4">
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="text-sm font-bold">{{ title }}</h3>
      <span class="text-xs text-ink-muted">
        {{ mounts.length }} 个来源 · 可写挂载都可接收上传
      </span>
      <button
        type="button"
        class="ml-auto rounded-lg border border-line px-2.5 py-1 text-xs font-semibold text-ink-secondary hover:bg-surface-muted disabled:opacity-50"
        :disabled="!profiles.length"
        @click="startAdd"
      >
        + 添加挂载
      </button>
    </div>
    <p class="mt-1 text-xs leading-relaxed text-ink-muted">
      {{ hint }}
    </p>

    <div v-if="error" class="mt-3 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-600">
      {{ error }}
      <button type="button" class="ml-2 underline" @click="refresh">重试</button>
    </div>
    <div v-if="notice" class="mt-3 rounded-lg border border-line bg-surface-muted px-3 py-2 text-xs text-ink-secondary">
      {{ notice }}
    </div>

    <div v-if="loading" class="mt-3 text-xs text-ink-muted">载入中…</div>
    <div v-else-if="!mounts.length" class="mt-3 rounded-lg border border-dashed border-line-strong p-3 text-xs text-ink-muted">
      {{ emptyText }}
    </div>
    <ul v-else class="mt-3 space-y-2">
      <li v-for="m in mounts" :key="m.id" class="rounded-lg border border-line bg-surface-muted p-3">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs font-bold">{{ m.name }}</span>
          <span class="rounded bg-surface-raised px-1.5 text-xs font-semibold text-ink-secondary">
            {{ m.profileType === "s3" ? "S3" : "本地" }}
          </span>
          <span v-if="m.isDefault" class="rounded bg-blue-50 px-1.5 py-0.5 text-xs font-semibold text-blue-600">{{ targetLabel }}</span>
          <span class="text-xs font-semibold" :class="m.writeable ? 'text-green-600' : 'text-ink-muted'">
            {{ m.writeable ? "可写" : "只读" }}
          </span>
          <span class="ml-auto flex flex-wrap items-center gap-1.5">
            <button
              type="button"
              class="rounded-md border border-line px-2 py-0.5 text-xs text-ink-secondary hover:bg-surface-raised disabled:opacity-50"
              :disabled="testing === m.id"
              @click="testMount(m)"
            >
              {{ testing === m.id ? "测试中" : "测试" }}
            </button>
            <button
              type="button"
              class="rounded-md border border-line px-2 py-0.5 text-xs text-ink-secondary hover:bg-surface-raised"
              @click="startEdit(m)"
            >
              编辑
            </button>
            <button
              type="button"
              class="rounded-md border px-2 py-0.5 text-xs"
              :class="deletingId === m.id ? 'border-red-300 bg-red-50 text-red-600' : 'border-red-200 text-red-600 hover:bg-red-50'"
              @click="removeMount(m)"
            >
              {{ deletingId === m.id ? "确认删除" : "删除" }}
            </button>
          </span>
        </div>
        <p class="mt-1 truncate font-mono text-xs text-ink-secondary">{{ m.profileName }} · {{ locationOf(m) }}</p>
        <p
          v-if="testResult && testResult.id === m.id"
          class="mt-1 text-xs font-semibold"
          :class="testResult.ok ? 'text-green-600' : 'text-red-600'"
        >
          {{ testResult.text }}
        </p>
      </li>
    </ul>

    <div v-if="draft" class="mt-3 rounded-lg border border-line-strong p-3">
      <div class="text-xs font-bold">{{ draft.id ? "编辑挂载" : "添加挂载" }}</div>
      <div class="mt-3 grid gap-2 sm:grid-cols-2">
        <label class="flex flex-col gap-1 text-xs text-ink-muted">
          选择存储连接
          <select aria-label="选择存储连接 （ ） 先到存储中心新建一条连接。" v-model="draft.profileId" class="rounded-lg border border-line px-2 py-1.5 text-xs text-ink">
            <option v-for="p in profiles" :key="p.id" :value="p.id">
              {{ p.name }}（{{ p.type === "s3" ? "S3" : "本地" }}）
            </option>
          </select>
          <span v-if="selectedProfile" class="font-mono text-ink-muted">
            {{ selectedProfile.type === "s3" ? selectedProfile.endpoint : selectedProfile.root }}
          </span>
          <span v-else class="text-ink-muted">先到存储中心新建一条连接。</span>
        </label>
        <label class="flex flex-col gap-1 text-xs text-ink-muted">
          挂载名称
          <input aria-label="挂载名称" v-model="draft.name" class="rounded-lg border border-line px-2 py-1.5 text-xs text-ink" :placeholder="component === 'transfer' ? '在文件传输助手中显示的名称' : '在音乐库中显示的名称'" />
        </label>
        <template v-if="selectedProfile?.type === 'local'">
          <label class="flex flex-col gap-1 text-xs text-ink-muted sm:col-span-2">
            子目录（相对连接根目录）
            <input aria-label="子目录（相对连接根目录）" v-model="draft.subPath" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" :placeholder="component === 'transfer' ? 'transfer/' : 'music/'" />
          </label>
        </template>
        <template v-else>
          <label class="flex flex-col gap-1 text-xs text-ink-muted">
            桶（Bucket）
            <input aria-label="桶（Bucket）" v-model="draft.bucket" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" :placeholder="component === 'transfer' ? 'transfer' : 'music'" />
          </label>
          <label class="flex flex-col gap-1 text-xs text-ink-muted">
            前缀（Prefix）
            <input aria-label="前缀（Prefix）" v-model="draft.prefix" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" :placeholder="component === 'transfer' ? 'transfer/' : 'music/'" />
          </label>
        </template>
      </div>
      <div class="mt-2 flex flex-wrap gap-4 text-xs text-ink-secondary">
        <label class="flex items-center gap-1.5">
          <input aria-label="允许上传到此挂载" v-model="draft.writeable" type="checkbox" class="accent-blue-500" />
          允许上传到此挂载
        </label>
        <label class="flex items-center gap-1.5">
          <input aria-label="递归扫描子文件夹" v-model="draft.recursive" type="checkbox" class="accent-blue-500" />
          递归扫描子文件夹
        </label>
        <label class="flex items-center gap-1.5">
          <input aria-label="设为上传目标" v-model="draft.isDefault" type="checkbox" class="accent-blue-500" />
          设为上传目标
        </label>
      </div>
      <div class="mt-3 flex items-center gap-2">
        <button
          type="button"
          class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-600 disabled:bg-line"
          :disabled="saving || !draft.profileId"
          @click="saveDraft"
        >
          {{ saving ? "保存中" : "保存挂载" }}
        </button>
        <button type="button" class="rounded-lg border border-line px-3 py-1.5 text-xs" @click="draft = null">取消</button>
      </div>
    </div>
  </section>
</template>
