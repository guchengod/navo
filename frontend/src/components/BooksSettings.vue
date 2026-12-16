<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import {
  booksApi,
  BooksAuthError,
  formatBytes,
  type BooksSettings,
  type BooksStats,
  type BookSource,
  type ScanStats,
} from "@/utils/booksApi";
import { storageApi, type StorageMountView, type StorageProfileView } from "@/utils/storageApi";

defineProps<{ embedded?: boolean }>();

type Emit = { (e: "changed"): void };
const emit = defineEmits<Emit>();

type Draft = {
  id: string;
  profileId: string;
  name: string;
  subPath: string;
  bucket: string;
  prefix: string;
  writeable: boolean;
  isDefault: boolean;
  ignore: string[];
};

const profiles = ref<StorageProfileView[]>([]);
const mounts = ref<StorageMountView[]>([]);

const emptyDraft = (): Draft => ({
  id: "",
  profileId: profiles.value[0]?.id || "",
  name: "",
  subPath: "",
  bucket: "",
  prefix: "",
  writeable: true,
  isDefault: mounts.value.length === 0,
  ignore: [],
});

const sources = ref<BookSource[]>([]);
const settings = ref<BooksSettings | null>(null);
const stats = ref<BooksStats | null>(null);
const scan = ref<ScanStats | null>(null);
const loading = ref(true);
const error = ref("");
const needLogin = ref(false);
const draft = ref<Draft | null>(null);
const saving = ref(false);
const testing = ref("");
const testResult = ref<{ id: string; ok: boolean; text: string } | null>(null);
const notice = ref("");
let pollTimer: number | null = null;

const editing = computed(() => !!draft.value);
const selectedProfile = computed(
  () => profiles.value.find((p) => p.id === draft.value?.profileId) || null,
);
const statsLine = computed(() => {
  const s = stats.value;
  if (!s) return "";
  return `${s.total} 本 · ${formatBytes(s.sizeBytes)}`;
});

async function load() {
  loading.value = true;
  error.value = "";
  needLogin.value = false;
  try {
    const [src, summary, p, m] = await Promise.all([
      booksApi.sources(),
      booksApi.summary().catch(() => null),
      storageApi.profiles().catch(() => ({ profiles: [] as StorageProfileView[] })),
      storageApi.mounts("books").catch(() => ({ mounts: [] as StorageMountView[] })),
    ]);
    sources.value = src.sources ?? [];
    profiles.value = p.profiles ?? [];
    mounts.value = m.mounts ?? [];
    settings.value = src.settings;
    if (summary) {
      stats.value = summary.stats;
      scan.value = summary.scan;
      if (summary.scan.running) schedulePoll();
    }
  } catch (e: unknown) {
    if (e instanceof BooksAuthError) needLogin.value = true;
    else error.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loading.value = false;
  }
}

async function refreshScan() {
  try {
    const res = await booksApi.scanStatus();
    scan.value = res.scan;
    if (res.scan.running) schedulePoll();
    else {
      await load();
      emit("changed");
    }
  } catch {
    // best effort
  }
}

function schedulePoll() {
  if (pollTimer !== null) return;
  pollTimer = window.setTimeout(() => {
    pollTimer = null;
    void refreshScan();
  }, 1500);
}

async function startScan() {
  notice.value = "";
  try {
    const res = await booksApi.scanStart();
    scan.value = res.scan;
    if (res.scan.running) schedulePoll();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "扫描失败";
  }
}

function startAdd() {
  draft.value = emptyDraft();
  testResult.value = null;
}

function startEdit(mount: StorageMountView) {
  draft.value = {
    id: mount.id,
    profileId: mount.profileId,
    name: mount.name,
    subPath: mount.subPath || "",
    bucket: mount.bucket || "",
    prefix: mount.prefix || "",
    writeable: !!mount.writeable,
    isDefault: !!mount.isDefault,
    ignore: mount.ignore || [],
  };
  testResult.value = null;
}

function cancelEdit() {
  draft.value = null;
  testResult.value = null;
}

async function saveDraft() {
  const d = draft.value;
  if (!d) return;
  saving.value = true;
  error.value = "";
  try {
    const payload = {
      profileId: d.profileId,
      component: "books" as const,
      name: d.name.trim(),
      subPath: d.subPath.trim(),
      bucket: d.bucket.trim(),
      prefix: d.prefix.trim(),
      writeable: d.writeable,
      recursive: true,
      ignore: d.ignore,
      isDefault: d.isDefault,
    };
    if (d.id) await storageApi.updateMount(d.id, payload);
    else await storageApi.createMount(payload);
    draft.value = null;
    await load();
    emit("changed");
    notice.value = "挂载已保存，点扫描建立索引";
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "保存失败";
  } finally {
    saving.value = false;
  }
}

async function removeSource(mount: StorageMountView) {
  if (!window.confirm(`移除数据源挂载「${mount.name}」？只删除挂载与索引，图书文件不会被删除。`)) return;
  try {
    await storageApi.deleteMount(mount.id);
    await load();
    emit("changed");
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "删除失败";
  }
}

async function testSource(mount: StorageMountView) {
  testing.value = mount.id;
  testResult.value = null;
  try {
    const res = await storageApi.testMount(mount.id);
    testResult.value = { id: mount.id, ok: true, text: `挂载可达 · ${res.latencyMs} ms` };
  } catch (e: unknown) {
    testResult.value = {
      id: mount.id,
      ok: false,
      text: e instanceof Error ? e.message : "挂载不可达",
    };
  } finally {
    testing.value = "";
  }
}

async function saveSettings(patch: Partial<BooksSettings>) {
  try {
    const res = await booksApi.updateSettings(patch);
    settings.value = res.settings;
    emit("changed");
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "保存设置失败";
  }
}

async function clearIndex() {
  if (!window.confirm("清空索引并重置阅读进度？图书文件不会被删除，但需要重新扫描。")) return;
  try {
    await booksApi.clearIndex();
    await load();
    emit("changed");
    notice.value = "索引已清空";
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "清空失败";
  }
}

function onFontSize(event: Event) {
  const value = Number((event.target as HTMLInputElement).value);
  if (settings.value) void saveSettings({ fontSize: value });
}

function onLineHeight(event: Event) {
  const value = Number((event.target as HTMLInputElement).value) / 10;
  if (settings.value) void saveSettings({ lineHeight: value });
}

onMounted(() => {
  void load();
});

onBeforeUnmount(() => {
  if (pollTimer !== null) window.clearTimeout(pollTimer);
});
</script>

<template>
  <div class="space-y-4 text-ink">
    <div v-if="needLogin" class="rounded-xl border border-line bg-surface p-4 text-sm">
      登录后才能配置书库。
    </div>

    <div v-else-if="loading" class="rounded-xl border border-line bg-surface p-4 text-xs text-ink-muted">
      载入中
    </div>

    <template v-else>
      <div v-if="error" class="rounded-xl border border-red-200 bg-red-50 p-3 text-xs text-red-700">
        {{ error }}
      </div>
      <div v-if="notice" class="rounded-xl border border-blue-200 bg-blue-50 p-3 text-xs text-blue-800">
        {{ notice }}
      </div>

      <!-- 概览与扫描 -->
      <section class="rounded-xl border border-line bg-surface p-4">
        <div class="flex flex-wrap items-center gap-2">
          <h3 class="text-sm font-bold">书库</h3>
          <span class="rounded-md bg-surface-raised px-1.5 py-0.5 text-xs font-semibold text-ink-secondary">
            {{ statsLine || "尚无索引" }}
          </span>
          <button
            type="button"
            class="ml-auto rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-media transition-colors hover:bg-blue-600 disabled:bg-line disabled:text-ink-muted"
            :disabled="scan?.running || !sources.length"
            @click="startScan"
          >
            {{ scan?.running ? "扫描中" : "扫描全部数据源" }}
          </button>
        </div>
        <p class="mt-1 text-xs leading-relaxed text-ink-muted">
          扫描只读取文件与内嵌元数据，不移动、不改名、不改写图书。支持 EPUB、PDF、CBZ、TXT、FB2，其他格式只提供下载。
        </p>
        <div v-if="scan?.running" class="mt-2 text-xs text-amber-700">
          已发现 {{ scan.scanned }} 个文件 · 新增 {{ scan.added }} · 更新 {{ scan.updated }} · 移除
          {{ scan.removed }}
        </div>
        <div v-else-if="scan?.finished" class="mt-2 text-xs text-ink-muted">
          上次扫描：{{ scan.scanned }} 个文件 · 新增 {{ scan.added }} · 更新 {{ scan.updated }} · 移除
          {{ scan.removed }}
        </div>
        <ul v-if="scan?.errors?.length" class="mt-2 space-y-0.5">
          <li v-for="(msg, i) in scan.errors" :key="i" class="font-mono text-xs text-ink-muted">
            {{ msg }}
          </li>
        </ul>
      </section>

      <!-- 数据源 -->
      <section class="rounded-xl border border-line bg-surface p-4">
        <div class="flex items-center gap-2">
          <h3 class="text-sm font-bold">数据源挂载</h3>
          <span class="text-xs text-ink-muted">连接在存储中心统一配置，这里只选连接与桶/子目录</span>
          <button
            type="button"
            class="ml-auto rounded-lg border border-line px-2.5 py-1 text-xs font-semibold text-ink-secondary hover:bg-surface-muted"
            @click="startAdd"
          >
            + 添加
          </button>
        </div>

        <ul class="mt-3 space-y-2">
          <li
            v-for="mount in mounts"
            :key="mount.id"
            class="rounded-lg border border-line bg-surface-muted p-3"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-xs font-bold">{{ mount.name }}</span>
              <span class="rounded bg-surface-raised px-1.5 text-xs font-semibold text-ink-secondary">
                {{ mount.profileType === "s3" ? "S3" : "本地" }}
              </span>
              <span v-if="mount.isDefault" class="rounded bg-blue-50 px-1.5 py-0.5 text-xs font-semibold text-blue-600">上传目标</span>
              <span
                class="text-xs font-semibold"
                :class="mount.writeable ? 'text-green-600' : 'text-ink-muted'"
              >
                {{ mount.writeable ? "可写" : "只读" }}
              </span>
              <div class="ml-auto flex items-center gap-1.5">
                <button
                  type="button"
                  class="rounded-md border border-line px-2 py-0.5 text-xs text-ink-secondary hover:bg-surface-raised disabled:opacity-50"
                  :disabled="testing === mount.id"
                  @click="testSource(mount)"
                >
                  {{ testing === mount.id ? "测试中" : "测试挂载" }}
                </button>
                <button
                  type="button"
                  class="rounded-md border border-line px-2 py-0.5 text-xs text-ink-secondary hover:bg-surface-raised"
                  @click="startEdit(mount)"
                >
                  编辑
                </button>
                <button
                  type="button"
                  class="rounded-md border border-red-200 px-2 py-0.5 text-xs text-red-600 hover:bg-red-50"
                  @click="removeSource(mount)"
                >
                  移除
                </button>
              </div>
            </div>
            <p class="mt-1 truncate font-mono text-xs text-ink-secondary">
              {{ mount.profileName }} · {{ mount.profileType === "s3" ? `${mount.bucket} / ${mount.prefix || ""}` : `${mount.profileRoot}${mount.subPath ? ` ＋ ${mount.subPath}` : ""}` }}
            </p>
            <p
              v-if="testResult && testResult.id === mount.id"
              class="mt-1 text-xs"
              :class="testResult.ok ? 'text-green-600' : 'text-red-600'"
            >
              {{ testResult.text }}
            </p>
          </li>
          <li v-if="!mounts.length" class="rounded-lg border border-dashed border-line-strong p-3 text-xs text-ink-muted">
            还没有挂载。{{ profiles.length ? "添加一个本地或 S3 挂载，然后扫描。" : "先到存储中心新建一条连接，再来添加挂载。" }}
          </li>
        </ul>

        <div v-if="editing && draft" class="mt-3 rounded-lg border border-line-strong p-3">
          <div class="grid gap-2 sm:grid-cols-2">
            <label class="flex flex-col gap-1 text-xs text-ink-muted">
              选择存储连接
              <select aria-label="选择存储连接" v-model="draft.profileId" class="rounded-lg border border-line px-2 py-1.5 text-xs text-ink">
                <option v-for="p in profiles" :key="p.id" :value="p.id">
                  {{ p.name }}（{{ p.type === "s3" ? "S3" : "本地" }}）
                </option>
              </select>
              <span v-if="selectedProfile" class="font-mono text-ink-muted">
                {{ selectedProfile.type === "s3" ? selectedProfile.endpoint : selectedProfile.root }}
              </span>
              <span v-else class="text-ink-muted">还没有连接，请先到存储中心新建。</span>
            </label>
            <label class="flex flex-col gap-1 text-xs text-ink-muted">
              挂载名称
              <input aria-label="挂载名称" v-model="draft.name" class="rounded-lg border border-line px-2 py-1.5 text-xs text-ink" placeholder="在书库中显示的名称" />
            </label>
            <template v-if="selectedProfile?.type === 's3'">
              <label class="flex flex-col gap-1 text-xs text-ink-muted">
                桶
                <input aria-label="桶" v-model="draft.bucket" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" placeholder="books" />
              </label>
              <label class="flex flex-col gap-1 text-xs text-ink-muted">
                前缀
                <input aria-label="前缀" v-model="draft.prefix" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" placeholder="library/" />
              </label>
            </template>
            <template v-else>
              <label class="flex flex-col gap-1 text-xs text-ink-muted sm:col-span-2">
                子目录（相对连接根目录）
                <input aria-label="子目录（相对连接根目录）" v-model="draft.subPath" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" placeholder="books/" />
              </label>
            </template>
          </div>

          <div class="mt-2 flex flex-wrap items-center gap-3 text-xs text-ink-secondary">
            <label class="flex items-center gap-1.5">
              <input aria-label="允许上传到这个挂载" v-model="draft.writeable" type="checkbox" class="accent-blue-500" />
              允许上传到这个挂载
            </label>
            <label class="flex items-center gap-1.5">
              <input aria-label="设为上传目标" v-model="draft.isDefault" type="checkbox" class="accent-blue-500" />
              设为上传目标
            </label>
          </div>
          <p class="mt-1 text-xs text-ink-muted">连接与密钥在存储中心维护；上传默认写入上传目标，未设置时写入第一个可写挂载。</p>

          <div class="mt-3 flex items-center gap-2">
            <button
              type="button"
              class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-media hover:bg-blue-600 disabled:bg-line"
              :disabled="saving || !draft.profileId"
              @click="saveDraft"
            >
              {{ saving ? "保存中" : "保存挂载" }}
            </button>
            <button type="button" class="rounded-lg border border-line px-3 py-1.5 text-xs" @click="cancelEdit">
              取消
            </button>
          </div>
        </div>
      </section>

      <!-- 阅读器默认值 -->
      <section v-if="settings" class="rounded-xl border border-line bg-surface p-4">
        <h3 class="text-sm font-bold">阅读器</h3>
        <p class="mt-1 text-xs text-ink-muted">这些默认值只影响在线阅读，不写入图书文件。</p>

        <div class="mt-3 grid gap-3 sm:grid-cols-2">
          <label class="flex flex-col gap-1 text-xs text-ink-muted">
            正文大小：{{ settings.fontSize }}px
            <input aria-label="正文大小： px"
              :value="settings.fontSize"
              type="range"
              min="13"
              max="26"
              step="1"
              class="accent-blue-500"
              @change="onFontSize"
            />
          </label>
          <label class="flex flex-col gap-1 text-xs text-ink-muted">
            行距：{{ settings.lineHeight.toFixed(1) }}
            <input aria-label="行距"
              :value="Math.round(settings.lineHeight * 10)"
              type="range"
              min="14"
              max="24"
              step="1"
              class="accent-blue-500"
              @change="onLineHeight"
            />
          </label>
        </div>

        <label class="mt-3 flex items-center gap-2 text-xs text-ink-secondary">
          <input aria-label="记住阅读位置并在打开时继续"
            :checked="settings.resumeProgress"
            type="checkbox"
            class="accent-blue-500"
            @change="saveSettings({ resumeProgress: ($event.target as HTMLInputElement).checked })"
          />
          记住阅读位置并在打开时继续
        </label>
      </section>

      <!-- 上传 -->
      <section v-if="settings" class="rounded-xl border border-line bg-surface p-4">
        <h3 class="text-sm font-bold">上传</h3>
        <label class="mt-2 flex items-center gap-2 text-xs text-ink-secondary">
          <input aria-label="允许从浏览器上传图书"
            :checked="settings.allowedUpload"
            type="checkbox"
            class="accent-blue-500"
            @change="saveSettings({ allowedUpload: ($event.target as HTMLInputElement).checked })"
          />
          允许从浏览器上传图书
        </label>
        <label class="mt-2 flex items-center gap-2 text-xs text-ink-muted">
          单文件上限
          <input aria-label="单文件上限 MB"
            :value="settings.maxUploadMB"
            type="number"
            min="1"
            max="8192"
            class="w-20 rounded-lg border border-line px-2 py-1 text-xs text-ink"
            @change="saveSettings({ maxUploadMB: Number(($event.target as HTMLInputElement).value) })"
          />
          MB
        </label>
        <p class="mt-1 text-xs text-ink-muted">文件写入第一个可写数据源，写入后自动触发扫描。</p>
      </section>

      <!-- 危险区 -->
      <section class="rounded-xl border border-red-200 bg-surface p-4">
        <h3 class="text-sm font-bold text-red-700">危险区</h3>
        <p class="mt-1 text-xs text-ink-muted">
          清空索引会移除书库条目与阅读进度，图书文件本身不会被删除，需要重新扫描。
        </p>
        <button
          type="button"
          class="mt-2 rounded-lg border border-red-300 px-3 py-1.5 text-xs font-semibold text-red-700 transition-colors hover:bg-red-50"
          @click="clearIndex"
        >
          清空索引
        </button>
      </section>
    </template>
  </div>
</template>
