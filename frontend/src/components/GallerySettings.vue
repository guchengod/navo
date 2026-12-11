<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useMainStore } from "@/stores/main";
import {
  galleryApi,
  uploadGalleryFile,
  type GallerySource,
  type GalleryTag,
} from "@/utils/galleryApi";

defineProps<{ embedded?: boolean }>();

interface WidgetData {
  sourceId?: string;
  tagId?: string;
  limit?: number;
  sort?: "mtime-desc" | "mtime-asc" | "name";
  thumbWidth?: number;
  groupByDate?: boolean;
  showNames?: boolean;
  carouselInterval?: number;
  carouselTransition?: "fade" | "slide";
  carouselLoop?: boolean;
  carouselShuffle?: boolean;
  carouselProgress?: boolean;
  carouselPause?: boolean;
  carouselReduced?: "pause" | "keep";
}

interface SourceDraft {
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
  recursive: boolean;
  ignore: string;
}

interface UploadTask {
  file: File;
  pct: number;
  status: "wait" | "uploading" | "done" | "error";
  error?: string;
}

const store = useMainStore();
const sources = ref<GallerySource[]>([]);
const tags = ref<GalleryTag[]>([]);
const loading = ref(true);
const error = ref("");
const notice = ref("");
const draft = ref<SourceDraft | null>(null);
const editingId = ref("");
const testing = ref("");
const deleting = ref("");
const saving = ref(false);

const tagDraft = ref({ name: "", kind: "prefix" as "prefix" | "ext", value: "", carousel: true });
const tagSaving = ref(false);

const uploadSourceId = ref("");
const uploadPrefix = ref("");
const queue = ref<UploadTask[]>([]);
const uploading = ref(false);
const fileInput = ref<HTMLInputElement | null>(null);

const galleryWidget = computed(() => store.widgets.find((w) => w.type === "gallery") || null);
const widgetData = computed(() => (galleryWidget.value?.data || {}) as WidgetData);
const writeableSources = computed(() => sources.value.filter((s) => s.writeable));
const canUpload = computed(
  () => !!writeableSources.value.find((s) => s.id === uploadSourceId.value),
);

async function refresh() {
  loading.value = true;
  error.value = "";
  try {
    const res = await galleryApi.sources();
    sources.value = res.sources ?? [];
    tags.value = res.tags ?? [];
    if (!uploadSourceId.value) {
      uploadSourceId.value = (res.sources ?? []).find((s) => s.writeable)?.id || "";
    }
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loading.value = false;
  }
}

function patchWidget(patch: Partial<WidgetData>) {
  if (!galleryWidget.value) return;
  galleryWidget.value.data = { ...(galleryWidget.value.data || {}), ...patch };
  store.markDirty();
}

function setWidgetValue(key: keyof WidgetData, event: Event) {
  const target = event.target as HTMLInputElement | HTMLSelectElement;
  const value = target.type === "checkbox" ? (target as HTMLInputElement).checked : target.value;
  if (key === "limit" || key === "carouselInterval" || key === "thumbWidth") {
    patchWidget({ [key]: Number(value) } as Partial<WidgetData>);
  } else if (
    key === "carouselLoop" ||
    key === "carouselShuffle" ||
    key === "carouselProgress" ||
    key === "carouselPause" ||
    key === "groupByDate" ||
    key === "showNames"
  ) {
    patchWidget({ [key]: Boolean(value) } as Partial<WidgetData>);
  } else {
    patchWidget({ [key]: value } as Partial<WidgetData>);
  }
}

function startAdd(type: "local" | "s3") {
  editingId.value = "";
  draft.value = {
    name: type === "local" ? "照片库" : "S3 归档",
    type,
    root: "",
    endpoint: "https://s3.us-east-1.amazonaws.com",
    region: "us-east-1",
    bucket: "",
    prefix: "",
    accessKey: "",
    secret: "",
    pathStyle: false,
    writeable: false,
    recursive: true,
    ignore: "@eaDir, .DS_Store",
  };
}

function startEdit(source: GallerySource) {
  editingId.value = source.id;
  draft.value = {
    name: source.name,
    type: source.type,
    root: source.root || "",
    endpoint: source.endpoint || "https://s3.us-east-1.amazonaws.com",
    region: source.region || "us-east-1",
    bucket: source.bucket || "",
    prefix: source.prefix || "",
    accessKey: "",
    secret: "",
    pathStyle: !!source.pathStyle,
    writeable: !!source.writeable,
    recursive: source.recursive !== false,
    ignore: (source.ignore || []).join(", "),
  };
}

async function saveSource() {
  if (!draft.value) return;
  saving.value = true;
  notice.value = "";
  try {
    const payload = {
      name: draft.value.name,
      type: draft.value.type,
      root: draft.value.root,
      endpoint: draft.value.endpoint,
      region: draft.value.region,
      bucket: draft.value.bucket,
      prefix: draft.value.prefix,
      accessKey: draft.value.accessKey,
      secret: draft.value.secret,
      pathStyle: draft.value.pathStyle,
      writeable: draft.value.writeable,
      recursive: draft.value.recursive,
      ignore: draft.value.ignore
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean),
    };
    if (editingId.value) {
      await galleryApi.updateSource(editingId.value, payload);
    } else {
      await galleryApi.createSource(payload);
    }
    draft.value = null;
    editingId.value = "";
    await refresh();
    notice.value = "数据源已保存";
  } catch (e: unknown) {
    notice.value = e instanceof Error ? e.message : "保存失败";
  } finally {
    saving.value = false;
  }
}

async function testSource(id: string) {
  testing.value = id;
  notice.value = "";
  try {
    const res = await galleryApi.testSource(id);
    notice.value = `连接成功 · ${res.latencyMs} ms`;
  } catch (e: unknown) {
    notice.value = e instanceof Error ? e.message : "连接失败";
  } finally {
    testing.value = "";
  }
}

async function deleteSource(id: string) {
  if (deleting.value !== id) {
    deleting.value = id;
    return;
  }
  try {
    await galleryApi.deleteSource(id);
    deleting.value = "";
    await refresh();
    notice.value = "数据源已删除";
  } catch (e: unknown) {
    notice.value = e instanceof Error ? e.message : "删除失败";
  }
}

async function addTag() {
  if (!tagDraft.value.name.trim() || !tagDraft.value.value.trim()) return;
  tagSaving.value = true;
  try {
    await galleryApi.createTag({
      name: tagDraft.value.name.trim(),
      kind: tagDraft.value.kind,
      value: tagDraft.value.value.trim(),
      carousel: tagDraft.value.carousel,
    });
    tagDraft.value = { name: "", kind: "prefix", value: "", carousel: true };
    await refresh();
    notice.value = "标签已保存";
  } catch (e: unknown) {
    notice.value = e instanceof Error ? e.message : "标签保存失败";
  } finally {
    tagSaving.value = false;
  }
}

async function toggleTag(tag: GalleryTag) {
  try {
    await galleryApi.updateTag(tag.id, { ...tag, carousel: !tag.carousel });
    await refresh();
  } catch (e: unknown) {
    notice.value = e instanceof Error ? e.message : "更新失败";
  }
}

async function deleteTag(id: string) {
  try {
    await galleryApi.deleteTag(id);
    await refresh();
    notice.value = "标签已删除";
  } catch (e: unknown) {
    notice.value = e instanceof Error ? e.message : "删除失败";
  }
}

function pickFiles() {
  fileInput.value?.click();
}

async function onFiles(event: Event) {
  const input = event.target as HTMLInputElement;
  const files = input.files ? Array.from(input.files) : [];
  input.value = "";
  if (!files.length || !canUpload.value) return;
  for (const file of files) queue.value.push({ file, pct: 0, status: "wait" });
  if (uploading.value) return;
  uploading.value = true;
  for (const task of queue.value) {
    if (task.status !== "wait") continue;
    task.status = "uploading";
    try {
      await uploadGalleryFile(task.file, uploadSourceId.value, uploadPrefix.value.trim(), (pct) => {
        task.pct = pct;
      });
      task.status = "done";
    } catch (e: unknown) {
      task.status = "error";
      task.error = e instanceof Error ? e.message : "上传失败";
    }
  }
  uploading.value = false;
  notice.value = `上传完成 ${queue.value.filter((t) => t.status === "done").length} / ${queue.value.length}`;
}

onMounted(() => {
  void refresh();
});
</script>

<template>
  <div class="space-y-6">
    <div v-if="error" class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-600">
      {{ error }}
      <button type="button" class="ml-2 underline" @click="refresh">重试</button>
    </div>
    <div v-if="notice" class="rounded-lg border border-gray-200 bg-gray-50 px-3 py-2 text-xs text-gray-600">
      {{ notice }}
    </div>
    <div v-if="!galleryWidget" class="rounded-lg border border-dashed border-gray-300 px-3 py-6 text-center text-xs text-gray-500">
      先在组件列表里启用图库，再配置数据源。
    </div>

    <!-- 数据源 -->
    <section class="space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <h4 class="text-sm font-bold text-gray-900">数据源</h4>
        <span class="text-[11px] text-gray-400">{{ sources.length }} 个 · {{ writeableSources.length }} 个可上传</span>
        <div class="ml-auto flex gap-2">
          <button
            type="button"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-xs font-medium text-gray-600 hover:bg-gray-50"
            @click="startAdd('local')"
          >
            添加本地目录
          </button>
          <button
            type="button"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-xs font-medium text-gray-600 hover:bg-gray-50"
            @click="startAdd('s3')"
          >
            添加 S3
          </button>
        </div>
      </div>

      <div v-if="loading" class="text-xs text-gray-500">读取数据源…</div>
      <div v-else-if="!sources.length" class="rounded-lg border border-dashed border-gray-300 px-3 py-5 text-center text-xs text-gray-500">
        还没有数据源。添加一个只读目录，或允许上传的目录。
      </div>
      <div v-else class="divide-y divide-gray-100 rounded-xl border border-gray-200">
        <div v-for="source in sources" :key="source.id" class="flex flex-wrap items-start gap-3 px-3 py-2.5">
          <span class="rounded border border-gray-200 px-1.5 py-0.5 font-mono text-[10px] text-gray-500">
            {{ source.type === "s3" ? "S3" : "本地" }}
          </span>
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="truncate text-sm font-semibold text-gray-900">{{ source.name }}</span>
              <span v-if="source.id === widgetData.sourceId" class="rounded bg-blue-50 px-1.5 py-0.5 text-[10px] text-blue-600">当前</span>
              <span v-if="source.writeable" class="rounded bg-gray-100 px-1.5 py-0.5 text-[10px] text-gray-600">可上传</span>
            </div>
            <p class="truncate font-mono text-[11px] text-gray-500">
              {{ source.type === "s3" ? `${source.bucket} / ${source.prefix || ""}` : source.root }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-1">
            <button
              type="button"
              class="rounded-md border border-gray-200 px-2 py-1 text-[11px] text-gray-600 hover:bg-gray-50 disabled:opacity-50"
              :disabled="testing === source.id"
              @click="testSource(source.id)"
            >
              {{ testing === source.id ? "测试中" : "测试" }}
            </button>
            <button
              type="button"
              class="rounded-md border border-gray-200 px-2 py-1 text-[11px] text-gray-600 hover:bg-gray-50"
              @click="startEdit(source)"
            >
              编辑
            </button>
            <button
              type="button"
              class="rounded-md border px-2 py-1 text-[11px]"
              :class="deleting === source.id ? 'border-red-300 bg-red-50 text-red-600' : 'border-gray-200 text-gray-600 hover:bg-gray-50'"
              @click="deleteSource(source.id)"
            >
              {{ deleting === source.id ? "确认删除" : "删除" }}
            </button>
          </div>
        </div>
      </div>

      <div v-if="draft" class="space-y-3 rounded-xl border border-gray-200 bg-gray-50 p-3">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs font-bold text-gray-900">{{ editingId ? "编辑数据源" : "添加数据源" }}</span>
          <div class="ml-auto flex gap-1">
            <button
              type="button"
              class="rounded-md px-2 py-1 text-[11px]"
              :class="draft.type === 'local' ? 'bg-gray-900 text-white' : 'text-gray-500 hover:bg-gray-100'"
              @click="draft.type = 'local'"
            >
              本地目录
            </button>
            <button
              type="button"
              class="rounded-md px-2 py-1 text-[11px]"
              :class="draft.type === 's3' ? 'bg-gray-900 text-white' : 'text-gray-500 hover:bg-gray-100'"
              @click="draft.type = 's3'"
            >
              S3
            </button>
          </div>
        </div>
        <div class="grid gap-3 md:grid-cols-2">
          <label class="flex flex-col gap-1 text-[11px] text-gray-500">
            名称
            <input v-model="draft.name" class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" />
          </label>
          <template v-if="draft.type === 'local'">
            <label class="flex flex-col gap-1 text-[11px] text-gray-500 md:col-span-2">
              目录路径
              <input v-model="draft.root" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" placeholder="/mnt/photos" />
            </label>
            <label class="flex items-center gap-2 text-xs text-gray-600">
              <input v-model="draft.recursive" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
              包含子目录
            </label>
            <label class="flex items-center gap-2 text-xs text-gray-600">
              <input v-model="draft.writeable" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
              允许上传
            </label>
            <label class="flex flex-col gap-1 text-[11px] text-gray-500 md:col-span-2">
              忽略规则（逗号分隔）
              <input v-model="draft.ignore" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" />
            </label>
          </template>
          <template v-else>
            <label class="flex flex-col gap-1 text-[11px] text-gray-500 md:col-span-2">
              Endpoint
              <input v-model="draft.endpoint" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" />
            </label>
            <label class="flex flex-col gap-1 text-[11px] text-gray-500">
              Region
              <input v-model="draft.region" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" />
            </label>
            <label class="flex flex-col gap-1 text-[11px] text-gray-500">
              Bucket
              <input v-model="draft.bucket" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" />
            </label>
            <label class="flex flex-col gap-1 text-[11px] text-gray-500">
              Prefix
              <input v-model="draft.prefix" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" />
            </label>
            <label class="flex flex-col gap-1 text-[11px] text-gray-500">
              Access Key
              <input v-model="draft.accessKey" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" />
            </label>
            <label class="flex flex-col gap-1 text-[11px] text-gray-500">
              Secret Key
              <input v-model="draft.secret" type="password" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" placeholder="留空则不修改" />
            </label>
            <label class="flex items-center gap-2 text-xs text-gray-600">
              <input v-model="draft.pathStyle" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
              Path-style
            </label>
            <label class="flex items-center gap-2 text-xs text-gray-600">
              <input v-model="draft.writeable" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
              允许上传（限 Prefix）
            </label>
          </template>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-600 disabled:opacity-60"
            :disabled="saving"
            @click="saveSource"
          >
            {{ saving ? "保存中…" : "保存数据源" }}
          </button>
          <button type="button" class="rounded-lg px-2.5 py-1.5 text-xs text-gray-500" @click="draft = null">
            取消
          </button>
          <span class="text-[11px] text-gray-400">密钥只写不读，保存后不再回显</span>
        </div>
      </div>
    </section>

    <!-- 上传 -->
    <section class="space-y-2">
      <h4 class="text-sm font-bold text-gray-900">上传图片</h4>
      <p class="text-[11px] text-gray-400">写入选中的可上传数据源，上传后自动生成缩略图。</p>
      <div class="grid gap-2 md:grid-cols-2">
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          写入数据源
          <select v-model="uploadSourceId" class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900">
            <option v-for="source in writeableSources" :key="source.id" :value="source.id">
              {{ source.name }}
            </option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          目标目录
          <input v-model="uploadPrefix" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" placeholder="2024/06" />
        </label>
      </div>
      <button
        type="button"
        class="rounded-lg border border-dashed border-gray-300 px-3 py-3 text-xs text-gray-500 hover:border-gray-400 disabled:opacity-50"
        :disabled="!canUpload || uploading"
        @click="pickFiles"
      >
        {{ canUpload ? "选择图片，单张不超过 20 MB" : "没有可上传的数据源，先开启「允许上传」" }}
      </button>
      <div v-if="queue.length" class="space-y-1">
        <div v-for="task in queue.slice(-4)" :key="task.file.name + task.status" class="flex items-center gap-2 text-[11px]">
          <span class="w-40 truncate text-gray-700">{{ task.file.name }}</span>
          <span class="h-1 flex-1 overflow-hidden rounded bg-gray-100">
            <span class="block h-full bg-gray-800" :style="{ width: `${task.pct}%` }"></span>
          </span>
          <span class="w-16 text-right font-mono" :class="task.status === 'error' ? 'text-red-500' : 'text-gray-500'">
            {{ task.status === "error" ? task.error : task.status === "done" ? "已上传" : `${task.pct}%` }}
          </span>
        </div>
      </div>
      <input ref="fileInput" class="sr-only" type="file" multiple accept="image/jpeg,image/png,image/webp,image/gif" @change="onFiles" />
    </section>

    <!-- 标签 -->
    <section class="space-y-2">
      <div class="flex items-center gap-2">
        <h4 class="text-sm font-bold text-gray-900">标签</h4>
        <span class="text-[11px] text-gray-400">{{ tags.length }} 个</span>
      </div>
      <div v-if="tags.length" class="divide-y divide-gray-100 rounded-xl border border-gray-200">
        <div v-for="tag in tags" :key="tag.id" class="flex flex-wrap items-center gap-2 px-3 py-2 text-xs">
          <span class="font-semibold text-gray-900">{{ tag.name }}</span>
          <span class="font-mono text-[11px] text-gray-500">{{ tag.kind === "prefix" ? "前缀" : "扩展名" }} {{ tag.value }}</span>
          <label class="ml-auto flex items-center gap-1.5 text-[11px] text-gray-500">
            <input type="checkbox" class="h-3.5 w-3.5 rounded border-gray-300" :checked="tag.carousel" @change="toggleTag(tag)" />
            轮播
          </label>
          <button type="button" class="rounded-md border border-gray-200 px-2 py-0.5 text-[11px] text-gray-600 hover:bg-gray-50" @click="deleteTag(tag.id)">
            删除
          </button>
        </div>
      </div>
      <div class="grid gap-2 md:grid-cols-[1fr_auto_1fr_auto]">
        <input v-model="tagDraft.name" class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm" placeholder="标签名" />
        <select v-model="tagDraft.kind" class="rounded-lg border border-gray-200 px-2 py-1.5 text-sm">
          <option value="prefix">前缀</option>
          <option value="ext">扩展名</option>
        </select>
        <input v-model="tagDraft.value" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm" placeholder="2024/06 或 png" />
        <button
          type="button"
          class="rounded-lg border border-gray-200 px-3 py-1.5 text-xs font-medium text-gray-600 hover:bg-gray-50 disabled:opacity-50"
          :disabled="tagSaving"
          @click="addTag"
        >
          添加
        </button>
      </div>
    </section>

    <!-- 显示 -->
    <section class="space-y-2">
      <h4 class="text-sm font-bold text-gray-900">显示</h4>
      <div class="grid gap-3 md:grid-cols-2">
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          默认数据源
          <select
            :value="widgetData.sourceId || sources[0]?.id || ''"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('sourceId', $event)"
          >
            <option v-for="source in sources" :key="source.id" :value="source.id">{{ source.name }}</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          默认标签
          <select
            :value="widgetData.tagId || ''"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('tagId', $event)"
          >
            <option value="">全部</option>
            <option v-for="tag in tags" :key="tag.id" :value="tag.id">{{ tag.name }}</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          排序
          <select
            :value="widgetData.sort || 'mtime-desc'"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('sort', $event)"
          >
            <option value="mtime-desc">最新在前</option>
            <option value="mtime-asc">最早在前</option>
            <option value="name">文件名</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          首屏张数
          <select
            :value="String(widgetData.limit ?? 24)"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('limit', $event)"
          >
            <option value="12">12</option>
            <option value="24">24</option>
            <option value="60">60</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          缩略图宽度
          <select
            :value="String(widgetData.thumbWidth ?? 440)"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('thumbWidth', $event)"
          >
            <option value="320">320 px</option>
            <option value="440">440 px</option>
            <option value="720">720 px</option>
          </select>
        </label>
        <div class="flex items-end gap-4 pb-1 text-xs text-gray-600">
          <label class="flex items-center gap-1.5">
            <input type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.groupByDate ?? false" @change="setWidgetValue('groupByDate', $event)" />
            日期分组
          </label>
          <label class="flex items-center gap-1.5">
            <input type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.showNames ?? true" @change="setWidgetValue('showNames', $event)" />
            显示文件名
          </label>
        </div>
      </div>
    </section>

    <!-- 轮播 -->
    <section class="space-y-2">
      <h4 class="text-sm font-bold text-gray-900">轮播</h4>
      <div class="grid gap-3 md:grid-cols-2">
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          间隔
          <select
            :value="String(widgetData.carouselInterval ?? 5000)"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('carouselInterval', $event)"
          >
            <option value="3000">3 秒</option>
            <option value="5000">5 秒</option>
            <option value="8000">8 秒</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          过渡
          <select
            :value="widgetData.carouselTransition || 'fade'"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('carouselTransition', $event)"
          >
            <option value="fade">淡入</option>
            <option value="slide">横向滑动</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-[11px] text-gray-500">
          减少动效
          <select
            :value="widgetData.carouselReduced || 'pause'"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('carouselReduced', $event)"
          >
            <option value="pause">暂停</option>
            <option value="keep">仍然播放</option>
          </select>
        </label>
        <div class="flex items-end gap-4 pb-1 text-xs text-gray-600">
          <label class="flex items-center gap-1.5">
            <input type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.carouselLoop ?? true" @change="setWidgetValue('carouselLoop', $event)" />
            循环
          </label>
          <label class="flex items-center gap-1.5">
            <input type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.carouselShuffle ?? false" @change="setWidgetValue('carouselShuffle', $event)" />
            随机
          </label>
          <label class="flex items-center gap-1.5">
            <input type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.carouselProgress ?? true" @change="setWidgetValue('carouselProgress', $event)" />
            进度条
          </label>
          <label class="flex items-center gap-1.5">
            <input type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.carouselPause ?? true" @change="setWidgetValue('carouselPause', $event)" />
            悬停暂停
          </label>
        </div>
      </div>
    </section>

    <p class="text-[11px] text-gray-400">
      上传上限 20 MB/张；支持 JPG、PNG、WebP、GIF；HEIC 与 RAW 暂不生成缩略图。
    </p>
  </div>
</template>
