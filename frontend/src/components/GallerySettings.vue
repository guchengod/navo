<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useMainStore } from "@/stores/main";
import {
  galleryApi,
  uploadGalleryFile,
  type GallerySource,
  type GalleryTag,
} from "@/utils/galleryApi";
import { storageApi, type StorageMountView, type StorageProfileView } from "@/utils/storageApi";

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

interface MountDraft {
  profileId: string;
  name: string;
  subPath: string;
  bucket: string;
  prefix: string;
  writeable: boolean;
  recursive: boolean;
  ignore: string;
  isDefault: boolean;
}

interface UploadTask {
  file: File;
  pct: number;
  status: "wait" | "uploading" | "done" | "error";
  error?: string;
}

const store = useMainStore();
const sources = ref<GallerySource[]>([]);
const profiles = ref<StorageProfileView[]>([]);
const mounts = ref<StorageMountView[]>([]);
const tags = ref<GalleryTag[]>([]);
const loading = ref(true);
const error = ref("");
const notice = ref("");
const draft = ref<MountDraft | null>(null);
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
    const [res, p, m] = await Promise.all([
      galleryApi.sources(),
      storageApi.profiles().catch(() => ({ profiles: [] as StorageProfileView[] })),
      storageApi.mounts("gallery").catch(() => ({ mounts: [] as StorageMountView[] })),
    ]);
    sources.value = res.sources ?? [];
    tags.value = res.tags ?? [];
    profiles.value = p.profiles ?? [];
    mounts.value = m.mounts ?? [];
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

const selectedProfile = computed(
  () => profiles.value.find((p) => p.id === draft.value?.profileId) || null,
);

function startAdd() {
  editingId.value = "";
  draft.value = {
    profileId: profiles.value[0]?.id || "",
    name: "照片库",
    subPath: "photos/",
    bucket: "",
    prefix: "photos/",
    writeable: false,
    recursive: true,
    ignore: "@eaDir, .DS_Store",
    isDefault: mounts.value.length === 0,
  };
}

function startEdit(mount: StorageMountView) {
  editingId.value = mount.id;
  draft.value = {
    profileId: mount.profileId,
    name: mount.name,
    subPath: mount.subPath || "",
    bucket: mount.bucket || "",
    prefix: mount.prefix || "",
    writeable: !!mount.writeable,
    recursive: mount.recursive !== false,
    ignore: (mount.ignore || []).join(", "),
    isDefault: !!mount.isDefault,
  };
}

async function saveMount() {
  const d = draft.value;
  if (!d) return;
  saving.value = true;
  notice.value = "";
  try {
    const payload = {
      profileId: d.profileId,
      component: "gallery" as const,
      name: d.name.trim(),
      subPath: d.subPath.trim(),
      bucket: d.bucket.trim(),
      prefix: d.prefix.trim(),
      writeable: d.writeable,
      recursive: d.recursive,
      ignore: d.ignore.split(",").map((s) => s.trim()).filter(Boolean),
      isDefault: d.isDefault,
    };
    if (editingId.value) {
      await storageApi.updateMount(editingId.value, payload);
    } else {
      await storageApi.createMount(payload);
    }
    draft.value = null;
    editingId.value = "";
    await refresh();
    notice.value = "挂载已保存";
  } catch (e: unknown) {
    notice.value = e instanceof Error ? e.message : "保存失败";
  } finally {
    saving.value = false;
  }
}

async function testMount(id: string) {
  testing.value = id;
  notice.value = "";
  try {
    const res = await storageApi.testMount(id);
    notice.value = `挂载可达 · ${res.latencyMs} ms`;
  } catch (e: unknown) {
    notice.value = e instanceof Error ? e.message : "挂载不可达";
  } finally {
    testing.value = "";
  }
}

async function deleteMount(id: string) {
  if (deleting.value !== id) {
    deleting.value = id;
    return;
  }
  try {
    await storageApi.deleteMount(id);
    deleting.value = "";
    if (widgetData.value.sourceId === id) patchWidget({ sourceId: "" });
    if (uploadSourceId.value === id) uploadSourceId.value = "";
    await refresh();
    notice.value = "挂载已移除，照片文件不受影响";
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

    <!-- 数据源挂载（连接在存储中心配置） -->
    <section class="space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <h4 class="text-sm font-bold text-gray-900">数据源挂载</h4>
        <span class="text-xs text-gray-500">{{ mounts.length }} 个 · {{ writeableSources.length }} 个可上传</span>
        <div class="ml-auto flex gap-2">
          <button
            type="button"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-xs font-medium text-gray-600 hover:bg-gray-50 disabled:opacity-50"
            :disabled="!profiles.length"
            @click="startAdd"
          >
            添加挂载
          </button>
        </div>
      </div>
      <p class="text-xs text-gray-500">这里只选择存储连接并填写子路径或桶前缀；Endpoint 与密钥在设置顶部的存储中心统一维护。</p>

      <div v-if="loading" class="text-xs text-gray-500">读取挂载…</div>
      <div v-else-if="!mounts.length" class="rounded-lg border border-dashed border-gray-300 px-3 py-5 text-center text-xs text-gray-500">
        还没有数据源挂载。{{ profiles.length ? "添加一个本地或 S3 挂载即可浏览照片。" : "先到存储中心新建一条连接，再来添加挂载。" }}
      </div>
      <div v-else class="divide-y divide-gray-100 rounded-xl border border-gray-200">
        <div v-for="mount in mounts" :key="mount.id" class="flex flex-wrap items-start gap-3 px-3 py-2.5">
          <span class="rounded border border-gray-200 px-1.5 py-0.5 font-mono text-xs text-gray-500">
            {{ mount.profileType === "s3" ? "S3" : "本地" }}
          </span>
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-1.5">
              <span class="truncate text-sm font-semibold text-gray-900">{{ mount.name }}</span>
              <span v-if="mount.isDefault" class="rounded bg-blue-50 px-1.5 py-0.5 text-xs text-blue-600">默认</span>
              <span v-if="mount.id === widgetData.sourceId" class="rounded bg-blue-50 px-1.5 py-0.5 text-xs text-blue-600">当前</span>
              <span v-if="mount.writeable" class="rounded bg-gray-100 px-1.5 py-0.5 text-xs text-gray-600">可上传</span>
            </div>
            <p class="truncate font-mono text-xs text-gray-500">
              {{ mount.profileName }} · {{ mount.profileType === "s3" ? `${mount.bucket} / ${mount.prefix || ""}` : `${mount.profileRoot}${mount.subPath ? ` ＋ ${mount.subPath}` : ""}` }}
            </p>
          </div>
          <div class="flex flex-wrap items-center gap-1">
            <button
              type="button"
              class="rounded-md border border-gray-200 px-2 py-1 text-xs text-gray-600 hover:bg-gray-50 disabled:opacity-50"
              :disabled="testing === mount.id"
              @click="testMount(mount.id)"
            >
              {{ testing === mount.id ? "测试中" : "测试" }}
            </button>
            <button
              type="button"
              class="rounded-md border border-gray-200 px-2 py-1 text-xs text-gray-600 hover:bg-gray-50"
              @click="startEdit(mount)"
            >
              编辑
            </button>
            <button
              type="button"
              class="rounded-md border px-2 py-1 text-xs"
              :class="deleting === mount.id ? 'border-red-300 bg-red-50 text-red-600' : 'border-gray-200 text-gray-600 hover:bg-gray-50'"
              @click="deleteMount(mount.id)"
            >
              {{ deleting === mount.id ? "确认删除" : "删除" }}
            </button>
          </div>
        </div>
      </div>

      <div v-if="draft" class="space-y-3 rounded-xl border border-gray-200 bg-gray-50 p-3">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs font-bold text-gray-900">{{ editingId ? "编辑挂载" : "添加挂载" }}</span>
        </div>
        <div class="grid gap-3 md:grid-cols-2">
          <label class="flex flex-col gap-1 text-xs text-gray-500">
            选择存储连接
            <select aria-label="选择存储连接 （ ） 还没有连接，请先到存储中心新建。" v-model="draft.profileId" class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900">
              <option v-for="p in profiles" :key="p.id" :value="p.id">
                {{ p.name }}（{{ p.type === "s3" ? "S3" : "本地" }}）
              </option>
            </select>
            <span v-if="selectedProfile" class="font-mono text-gray-500">
              {{ selectedProfile.type === "s3" ? selectedProfile.endpoint : selectedProfile.root }}
            </span>
            <span v-else class="text-gray-500">还没有连接，请先到存储中心新建。</span>
          </label>
          <label class="flex flex-col gap-1 text-xs text-gray-500">
            挂载名称
            <input aria-label="挂载名称" v-model="draft.name" class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" placeholder="在图库中显示的名称" />
          </label>
          <template v-if="selectedProfile?.type === 's3'">
            <label class="flex flex-col gap-1 text-xs text-gray-500">
              桶（Bucket）
              <input aria-label="桶（Bucket）" v-model="draft.bucket" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" placeholder="media" />
            </label>
            <label class="flex flex-col gap-1 text-xs text-gray-500">
              前缀（Prefix）
              <input aria-label="前缀（Prefix）" v-model="draft.prefix" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" placeholder="photos/" />
            </label>
          </template>
          <template v-else>
            <label class="flex flex-col gap-1 text-xs text-gray-500 md:col-span-2">
              子目录（相对连接根目录）
              <input aria-label="子目录（相对连接根目录） 留空表示连接根目录；禁止以 .. 跳出根目录。" v-model="draft.subPath" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" placeholder="photos/" />
              <span class="text-gray-500">留空表示连接根目录；禁止以 .. 跳出根目录。</span>
            </label>
          </template>
          <label class="flex flex-col gap-1 text-xs text-gray-500 md:col-span-2">
            忽略规则（逗号分隔）
            <input aria-label="忽略规则（逗号分隔）" v-model="draft.ignore" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" />
          </label>
        </div>
        <div class="flex flex-wrap items-center gap-4 text-xs text-gray-600">
          <label class="flex items-center gap-2">
            <input aria-label="允许上传" v-model="draft.writeable" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
            允许上传
          </label>
          <label class="flex items-center gap-2">
            <input aria-label="包含子目录" v-model="draft.recursive" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
            包含子目录
          </label>
          <label class="flex items-center gap-2">
            <input aria-label="设为默认数据源" v-model="draft.isDefault" type="checkbox" class="h-4 w-4 rounded border-gray-300 text-blue-600" />
            设为默认数据源
          </label>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-600 disabled:opacity-60"
            :disabled="saving || !draft.profileId"
            @click="saveMount"
          >
            {{ saving ? "保存中…" : "保存挂载" }}
          </button>
          <button type="button" class="rounded-lg px-2.5 py-1.5 text-xs text-gray-500" @click="draft = null; editingId = ''">
            取消
          </button>
          <span class="text-xs text-gray-500">连接与密钥在存储中心维护，这里只选连接与位置</span>
        </div>
      </div>
    </section>

    <!-- 上传 -->
    <section class="space-y-2">
      <h4 class="text-sm font-bold text-gray-900">上传图片</h4>
      <p class="text-xs text-gray-500">写入选中的可上传数据源，上传后自动生成缩略图。</p>
      <div class="grid gap-2 md:grid-cols-2">
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          写入数据源
          <select aria-label="写入数据源" v-model="uploadSourceId" class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900">
            <option v-for="source in writeableSources" :key="source.id" :value="source.id">
              {{ source.name }}
            </option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          目标目录
          <input aria-label="目标目录" v-model="uploadPrefix" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900" placeholder="2024/06" />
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
        <div v-for="task in queue.slice(-4)" :key="task.file.name + task.status" class="flex items-center gap-2 text-xs">
          <span class="w-40 truncate text-gray-700">{{ task.file.name }}</span>
          <span class="h-1 flex-1 overflow-hidden rounded bg-gray-100">
            <span class="block h-full bg-gray-800" :style="{ width: `${task.pct}%` }"></span>
          </span>
          <span class="w-16 text-right font-mono" :class="task.status === 'error' ? 'text-red-500' : 'text-gray-500'">
            {{ task.status === "error" ? task.error : task.status === "done" ? "已上传" : `${task.pct}%` }}
          </span>
        </div>
      </div>
      <input aria-label="上传壁纸图片" ref="fileInput" class="sr-only" type="file" multiple accept="image/jpeg,image/png,image/webp,image/gif" @change="onFiles" />
    </section>

    <!-- 标签 -->
    <section class="space-y-2">
      <div class="flex items-center gap-2">
        <h4 class="text-sm font-bold text-gray-900">标签</h4>
        <span class="text-xs text-gray-500">{{ tags.length }} 个</span>
      </div>
      <div v-if="tags.length" class="divide-y divide-gray-100 rounded-xl border border-gray-200">
        <div v-for="tag in tags" :key="tag.id" class="flex flex-wrap items-center gap-2 px-3 py-2 text-xs">
          <span class="font-semibold text-gray-900">{{ tag.name }}</span>
          <span class="font-mono text-xs text-gray-500">{{ tag.kind === "prefix" ? "前缀" : "扩展名" }} {{ tag.value }}</span>
          <label class="ml-auto flex items-center gap-1.5 text-xs text-gray-500">
            <input aria-label="轮播" type="checkbox" class="h-3.5 w-3.5 rounded border-gray-300" :checked="tag.carousel" @change="toggleTag(tag)" />
            轮播
          </label>
          <button type="button" class="rounded-md border border-gray-200 px-2 py-0.5 text-xs text-gray-600 hover:bg-gray-50" @click="deleteTag(tag.id)">
            删除
          </button>
        </div>
      </div>
      <div class="grid gap-2 md:grid-cols-[1fr_auto_1fr_auto]">
        <input aria-label="标签名" v-model="tagDraft.name" class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm" placeholder="标签名" />
        <select aria-label="kind" v-model="tagDraft.kind" class="rounded-lg border border-gray-200 px-2 py-1.5 text-sm">
          <option value="prefix">前缀</option>
          <option value="ext">扩展名</option>
        </select>
        <input aria-label="2024/06 或 png" v-model="tagDraft.value" class="font-mono rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm" placeholder="2024/06 或 png" />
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
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          默认数据源
          <select aria-label="默认数据源 全部数据源（聚合）"
            :value="widgetData.sourceId || ''"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('sourceId', $event)"
          >
            <option value="">全部数据源（聚合）</option>
            <option v-for="source in sources" :key="source.id" :value="source.id">{{ source.name }}</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          默认标签
          <select aria-label="默认标签 全部"
            :value="widgetData.tagId || ''"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('tagId', $event)"
          >
            <option value="">全部</option>
            <option v-for="tag in tags" :key="tag.id" :value="tag.id">{{ tag.name }}</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          排序
          <select aria-label="排序 最新在前 最早在前 文件名"
            :value="widgetData.sort || 'mtime-desc'"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('sort', $event)"
          >
            <option value="mtime-desc">最新在前</option>
            <option value="mtime-asc">最早在前</option>
            <option value="name">文件名</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          首屏张数
          <select aria-label="首屏张数 12 24 60"
            :value="String(widgetData.limit ?? 24)"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('limit', $event)"
          >
            <option value="12">12</option>
            <option value="24">24</option>
            <option value="60">60</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          缩略图宽度
          <select aria-label="缩略图宽度 320 px 440 px 720 px"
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
            <input aria-label="日期分组" type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.groupByDate ?? false" @change="setWidgetValue('groupByDate', $event)" />
            日期分组
          </label>
          <label class="flex items-center gap-1.5">
            <input aria-label="显示文件名" type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.showNames ?? true" @change="setWidgetValue('showNames', $event)" />
            显示文件名
          </label>
        </div>
      </div>
    </section>

    <!-- 轮播 -->
    <section class="space-y-2">
      <h4 class="text-sm font-bold text-gray-900">轮播</h4>
      <div class="grid gap-3 md:grid-cols-2">
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          间隔
          <select aria-label="间隔 3 秒 5 秒 8 秒"
            :value="String(widgetData.carouselInterval ?? 5000)"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('carouselInterval', $event)"
          >
            <option value="3000">3 秒</option>
            <option value="5000">5 秒</option>
            <option value="8000">8 秒</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          过渡
          <select aria-label="过渡 淡入 横向滑动"
            :value="widgetData.carouselTransition || 'fade'"
            class="rounded-lg border border-gray-200 px-2.5 py-1.5 text-sm text-gray-900"
            @change="setWidgetValue('carouselTransition', $event)"
          >
            <option value="fade">淡入</option>
            <option value="slide">横向滑动</option>
          </select>
        </label>
        <label class="flex flex-col gap-1 text-xs text-gray-500">
          减少动效
          <select aria-label="减少动效 暂停 仍然播放"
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
            <input aria-label="循环" type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.carouselLoop ?? true" @change="setWidgetValue('carouselLoop', $event)" />
            循环
          </label>
          <label class="flex items-center gap-1.5">
            <input aria-label="随机" type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.carouselShuffle ?? false" @change="setWidgetValue('carouselShuffle', $event)" />
            随机
          </label>
          <label class="flex items-center gap-1.5">
            <input aria-label="进度条" type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.carouselProgress ?? true" @change="setWidgetValue('carouselProgress', $event)" />
            进度条
          </label>
          <label class="flex items-center gap-1.5">
            <input aria-label="悬停暂停" type="checkbox" class="h-4 w-4 rounded border-gray-300" :checked="widgetData.carouselPause ?? true" @change="setWidgetValue('carouselPause', $event)" />
            悬停暂停
          </label>
        </div>
      </div>
    </section>

    <p class="text-xs text-gray-500">
      上传上限 20 MB/张；支持 JPG、PNG、WebP、GIF；HEIC 与 RAW 暂不生成缩略图。
    </p>
  </div>
</template>
