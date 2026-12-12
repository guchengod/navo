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

defineProps<{ embedded?: boolean }>();

type Emit = { (e: "changed"): void };
const emit = defineEmits<Emit>();

type Draft = {
  id: string;
  name: string;
  type: "local" | "s3";
  root: string;
  endpoint: string;
  region: string;
  bucket: string;
  prefix: string;
  accessKey: string;
  secret: string;
  pathStyle: boolean;
  writeable: boolean;
};

const emptyDraft = (): Draft => ({
  id: "",
  name: "",
  type: "local",
  root: "",
  endpoint: "",
  region: "auto",
  bucket: "",
  prefix: "",
  accessKey: "",
  secret: "",
  pathStyle: false,
  writeable: true,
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
    const [src, summary] = await Promise.all([booksApi.sources(), booksApi.summary().catch(() => null)]);
    sources.value = src.sources ?? [];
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

function startEdit(source: BookSource) {
  draft.value = {
    id: source.id,
    name: source.name,
    type: source.type,
    root: source.root ?? "",
    endpoint: source.endpoint ?? "",
    region: source.region ?? "auto",
    bucket: source.bucket ?? "",
    prefix: source.prefix ?? "",
    accessKey: source.accessKey ?? "",
    secret: "",
    pathStyle: !!source.pathStyle,
    writeable: !!source.writeable,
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
      name: d.name,
      type: d.type,
      root: d.root,
      endpoint: d.endpoint,
      region: d.region,
      bucket: d.bucket,
      prefix: d.prefix,
      accessKey: d.accessKey,
      pathStyle: d.pathStyle,
      writeable: d.writeable,
      ...(d.secret ? { secret: d.secret } : {}),
    };
    if (d.id) await booksApi.updateSource(d.id, payload);
    else await booksApi.createSource(payload);
    draft.value = null;
    await load();
    emit("changed");
    notice.value = "数据源已保存，点扫描建立索引";
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "保存失败";
  } finally {
    saving.value = false;
  }
}

async function removeSource(source: BookSource) {
  if (!window.confirm(`删除数据源「${source.name}」？只删除索引，图书文件不会被删除。`)) return;
  try {
    await booksApi.deleteSource(source.id);
    await load();
    emit("changed");
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "删除失败";
  }
}

async function testSource(source: BookSource) {
  testing.value = source.id;
  testResult.value = null;
  try {
    const res = await booksApi.testSource(source.id);
    testResult.value = { id: source.id, ok: res.ok, text: `连接正常 · ${res.latencyMs} ms` };
  } catch (e: unknown) {
    testResult.value = {
      id: source.id,
      ok: false,
      text: e instanceof Error ? e.message : "连接失败",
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
  <div class="space-y-4 text-gray-800">
    <div v-if="needLogin" class="rounded-xl border border-gray-200 bg-white p-4 text-sm">
      登录后才能配置书库。
    </div>

    <div v-else-if="loading" class="rounded-xl border border-gray-200 bg-white p-4 text-xs text-gray-500">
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
      <section class="rounded-xl border border-gray-200 bg-white p-4">
        <div class="flex flex-wrap items-center gap-2">
          <h3 class="text-sm font-bold">书库</h3>
          <span class="rounded-md bg-gray-100 px-1.5 py-0.5 text-[11px] font-semibold text-gray-600">
            {{ statsLine || "尚无索引" }}
          </span>
          <button
            type="button"
            class="ml-auto rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white transition-colors hover:bg-blue-600 disabled:bg-gray-200 disabled:text-gray-400"
            :disabled="scan?.running || !sources.length"
            @click="startScan"
          >
            {{ scan?.running ? "扫描中" : "扫描全部数据源" }}
          </button>
        </div>
        <p class="mt-1 text-xs leading-relaxed text-gray-500">
          扫描只读取文件与内嵌元数据，不移动、不改名、不改写图书。支持 EPUB、PDF、CBZ、TXT、FB2，其他格式只提供下载。
        </p>
        <div v-if="scan?.running" class="mt-2 text-[11px] text-amber-700">
          已发现 {{ scan.scanned }} 个文件 · 新增 {{ scan.added }} · 更新 {{ scan.updated }} · 移除
          {{ scan.removed }}
        </div>
        <div v-else-if="scan?.finished" class="mt-2 text-[11px] text-gray-500">
          上次扫描：{{ scan.scanned }} 个文件 · 新增 {{ scan.added }} · 更新 {{ scan.updated }} · 移除
          {{ scan.removed }}
        </div>
        <ul v-if="scan?.errors?.length" class="mt-2 space-y-0.5">
          <li v-for="(msg, i) in scan.errors" :key="i" class="font-mono text-[10px] text-gray-500">
            {{ msg }}
          </li>
        </ul>
      </section>

      <!-- 数据源 -->
      <section class="rounded-xl border border-gray-200 bg-white p-4">
        <div class="flex items-center gap-2">
          <h3 class="text-sm font-bold">数据源</h3>
          <span class="text-[11px] text-gray-400">本地目录与 S3 兼容存储可以同时存在</span>
          <button
            type="button"
            class="ml-auto rounded-lg border border-gray-200 px-2.5 py-1 text-xs font-semibold text-gray-700 hover:bg-gray-50"
            @click="startAdd"
          >
            + 添加
          </button>
        </div>

        <ul class="mt-3 space-y-2">
          <li
            v-for="source in sources"
            :key="source.id"
            class="rounded-lg border border-gray-200 bg-[#f8fafc] p-3"
          >
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-xs font-bold">{{ source.name }}</span>
              <span class="rounded bg-gray-200/70 px-1.5 text-[10px] font-semibold text-gray-700">
                {{ source.type === "s3" ? "S3" : "本地" }}
              </span>
              <span
                class="text-[10px] font-semibold"
                :class="source.writeable ? 'text-green-700' : 'text-gray-500'"
              >
                {{ source.writeable ? "可写" : "只读" }}
              </span>
              <div class="ml-auto flex items-center gap-1.5">
                <button
                  type="button"
                  class="rounded-md border border-gray-200 px-2 py-0.5 text-[11px] text-gray-600 hover:bg-white disabled:opacity-50"
                  :disabled="testing === source.id"
                  @click="testSource(source)"
                >
                  {{ testing === source.id ? "测试中" : "测试连接" }}
                </button>
                <button
                  type="button"
                  class="rounded-md border border-gray-200 px-2 py-0.5 text-[11px] text-gray-600 hover:bg-white"
                  @click="startEdit(source)"
                >
                  编辑
                </button>
                <button
                  type="button"
                  class="rounded-md border border-red-200 px-2 py-0.5 text-[11px] text-red-600 hover:bg-red-50"
                  @click="removeSource(source)"
                >
                  删除
                </button>
              </div>
            </div>
            <p class="mt-1 truncate font-mono text-[11px] text-gray-600">
              {{ source.type === "s3" ? `${source.bucket} / ${source.prefix || ""}` : source.root }}
            </p>
            <p
              v-if="testResult && testResult.id === source.id"
              class="mt-1 text-[11px]"
              :class="testResult.ok ? 'text-green-700' : 'text-red-600'"
            >
              {{ testResult.text }}
            </p>
          </li>
          <li v-if="!sources.length" class="rounded-lg border border-dashed border-gray-300 p-3 text-xs text-gray-500">
            还没有数据源。添加一个本地目录或 S3 桶，然后扫描。
          </li>
        </ul>

        <div v-if="editing && draft" class="mt-3 rounded-lg border border-gray-300 p-3">
          <div class="grid gap-2 sm:grid-cols-2">
            <label class="flex flex-col gap-1 text-[11px] text-gray-500">
              名称
              <input v-model="draft.name" class="rounded-lg border border-gray-200 px-2 py-1.5 text-xs text-gray-800" placeholder="本机图书" />
            </label>
            <label class="flex flex-col gap-1 text-[11px] text-gray-500">
              类型
              <select v-model="draft.type" class="rounded-lg border border-gray-200 px-2 py-1.5 text-xs text-gray-800">
                <option value="local">本地目录</option>
                <option value="s3">S3 兼容</option>
              </select>
            </label>

            <template v-if="draft.type === 'local'">
              <label class="flex flex-col gap-1 text-[11px] text-gray-500 sm:col-span-2">
                绝对路径
                <input v-model="draft.root" class="rounded-lg border border-gray-200 px-2 py-1.5 font-mono text-xs" placeholder="/volume1/books" />
              </label>
            </template>

            <template v-else>
              <label class="flex flex-col gap-1 text-[11px] text-gray-500">
                Endpoint
                <input v-model="draft.endpoint" class="rounded-lg border border-gray-200 px-2 py-1.5 font-mono text-xs" placeholder="https://minio.local:9000" />
              </label>
              <label class="flex flex-col gap-1 text-[11px] text-gray-500">
                区域
                <input v-model="draft.region" class="rounded-lg border border-gray-200 px-2 py-1.5 font-mono text-xs" placeholder="auto" />
              </label>
              <label class="flex flex-col gap-1 text-[11px] text-gray-500">
                桶
                <input v-model="draft.bucket" class="rounded-lg border border-gray-200 px-2 py-1.5 font-mono text-xs" placeholder="books" />
              </label>
              <label class="flex flex-col gap-1 text-[11px] text-gray-500">
                前缀
                <input v-model="draft.prefix" class="rounded-lg border border-gray-200 px-2 py-1.5 font-mono text-xs" placeholder="library/" />
              </label>
              <label class="flex flex-col gap-1 text-[11px] text-gray-500">
                Access Key
                <input v-model="draft.accessKey" class="rounded-lg border border-gray-200 px-2 py-1.5 font-mono text-xs" />
              </label>
              <label class="flex flex-col gap-1 text-[11px] text-gray-500">
                Secret
                <input
                  v-model="draft.secret"
                  type="password"
                  class="rounded-lg border border-gray-200 px-2 py-1.5 font-mono text-xs"
                  :placeholder="draft.id ? '留空表示不修改' : 'Secret Key'"
                />
              </label>
            </template>
          </div>

          <div class="mt-2 flex flex-wrap items-center gap-3 text-[11px] text-gray-600">
            <label class="flex items-center gap-1.5">
              <input v-model="draft.writeable" type="checkbox" class="accent-blue-500" />
              允许上传到这个数据源
            </label>
            <label v-if="draft.type === 's3'" class="flex items-center gap-1.5">
              <input v-model="draft.pathStyle" type="checkbox" class="accent-blue-500" />
              路径风格寻址（MinIO 需要）
            </label>
          </div>

          <div class="mt-3 flex items-center gap-2">
            <button
              type="button"
              class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-600 disabled:bg-gray-200"
              :disabled="saving"
              @click="saveDraft"
            >
              {{ saving ? "保存中" : "保存数据源" }}
            </button>
            <button type="button" class="rounded-lg border border-gray-200 px-3 py-1.5 text-xs" @click="cancelEdit">
              取消
            </button>
          </div>
        </div>
      </section>

      <!-- 阅读器默认值 -->
      <section v-if="settings" class="rounded-xl border border-gray-200 bg-white p-4">
        <h3 class="text-sm font-bold">阅读器</h3>
        <p class="mt-1 text-xs text-gray-500">这些默认值只影响在线阅读，不写入图书文件。</p>

        <div class="mt-3 grid gap-3 sm:grid-cols-2">
          <label class="flex flex-col gap-1 text-[11px] text-gray-500">
            正文大小：{{ settings.fontSize }}px
            <input
              :value="settings.fontSize"
              type="range"
              min="13"
              max="26"
              step="1"
              class="accent-blue-500"
              @change="onFontSize"
            />
          </label>
          <label class="flex flex-col gap-1 text-[11px] text-gray-500">
            行距：{{ settings.lineHeight.toFixed(1) }}
            <input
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

        <label class="mt-3 flex items-center gap-2 text-xs text-gray-700">
          <input
            :checked="settings.resumeProgress"
            type="checkbox"
            class="accent-blue-500"
            @change="saveSettings({ resumeProgress: ($event.target as HTMLInputElement).checked })"
          />
          记住阅读位置并在打开时继续
        </label>
      </section>

      <!-- 上传 -->
      <section v-if="settings" class="rounded-xl border border-gray-200 bg-white p-4">
        <h3 class="text-sm font-bold">上传</h3>
        <label class="mt-2 flex items-center gap-2 text-xs text-gray-700">
          <input
            :checked="settings.allowedUpload"
            type="checkbox"
            class="accent-blue-500"
            @change="saveSettings({ allowedUpload: ($event.target as HTMLInputElement).checked })"
          />
          允许从浏览器上传图书
        </label>
        <label class="mt-2 flex items-center gap-2 text-[11px] text-gray-500">
          单文件上限
          <input
            :value="settings.maxUploadMB"
            type="number"
            min="1"
            max="8192"
            class="w-20 rounded-lg border border-gray-200 px-2 py-1 text-xs text-gray-800"
            @change="saveSettings({ maxUploadMB: Number(($event.target as HTMLInputElement).value) })"
          />
          MB
        </label>
        <p class="mt-1 text-[11px] text-gray-400">文件写入第一个可写数据源，写入后自动触发扫描。</p>
      </section>

      <!-- 危险区 -->
      <section class="rounded-xl border border-red-200 bg-white p-4">
        <h3 class="text-sm font-bold text-red-700">危险区</h3>
        <p class="mt-1 text-xs text-gray-500">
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
