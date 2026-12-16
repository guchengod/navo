<script setup lang="ts">
/**
 * Storage centre settings: shared connections (profiles) live here exactly
 * once. Gallery, books and music only attach mounts to a profile, so this
 * page owns every root path, endpoint and credential.
 */
import { computed, onMounted, ref } from "vue";
import {
  componentLabel,
  storageApi,
  type StorageMountView,
  type StorageProfileView,
} from "@/utils/storageApi";

defineProps<{ embedded?: boolean }>();
const emit = defineEmits<{ (e: "goto-component", component: string): void }>();

interface ProfileDraft {
  name: string;
  type: "local" | "s3";
  root: string;
  endpoint: string;
  region: string;
  accessKey: string;
  secret: string;
  pathStyle: boolean;
  note: string;
}

const profiles = ref<StorageProfileView[]>([]);
const mounts = ref<StorageMountView[]>([]);
const loading = ref(true);
const error = ref("");
const notice = ref("");
const noticeOk = ref(false);
const draft = ref<ProfileDraft | null>(null);
const editingId = ref("");
const saving = ref(false);
const showSecret = ref(false);
const testing = ref("");
const testResult = ref<{ id: string; ok: boolean; text: string } | null>(null);
const deletingId = ref("");

const editing = computed(() => !!draft.value);
const needCount = computed(() => profiles.value.reduce((n, p) => n + (p.refCount > 0 ? 1 : 0), 0));

function say(text: string, ok = true) {
  notice.value = text;
  noticeOk.value = ok;
}

async function refresh() {
  loading.value = true;
  error.value = "";
  try {
    const [p, m] = await Promise.all([storageApi.profiles(), storageApi.mounts()]);
    profiles.value = p.profiles ?? [];
    mounts.value = m.mounts ?? [];
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "加载失败";
  } finally {
    loading.value = false;
  }
}

function startAdd(type: "local" | "s3") {
  editingId.value = "";
  showSecret.value = false;
  testResult.value = null;
  draft.value = {
    name: type === "local" ? "本地存储" : "S3 存储",
    type,
    root: "",
    endpoint: "https://minio.home:9000",
    region: "auto",
    accessKey: "",
    secret: "",
    pathStyle: false,
    note: "",
  };
}

function startEdit(p: StorageProfileView) {
  editingId.value = p.id;
  showSecret.value = false;
  testResult.value = null;
  draft.value = {
    name: p.name,
    type: p.type,
    root: p.root || "",
    endpoint: p.endpoint || "",
    region: p.region || "auto",
    accessKey: p.accessKey || "",
    secret: "",
    pathStyle: !!p.pathStyle,
    note: p.note || "",
  };
}

async function saveDraft() {
  const d = draft.value;
  if (!d) return;
  saving.value = true;
  error.value = "";
  try {
    const payload = {
      name: d.name.trim(),
      type: d.type,
      root: d.root.trim(),
      endpoint: d.endpoint.trim(),
      region: d.region.trim(),
      accessKey: d.accessKey.trim(),
      secret: d.secret,
      pathStyle: d.pathStyle,
      note: d.note.trim(),
    };
    if (editingId.value) {
      await storageApi.updateProfile(editingId.value, payload);
      say("连接已保存，引用它的挂载立即生效。");
    } else {
      await storageApi.createProfile(payload);
      say("连接已创建。去图库、书库或音乐里添加挂载即可使用。");
    }
    draft.value = null;
    editingId.value = "";
    await refresh();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "保存失败";
  } finally {
    saving.value = false;
  }
}

async function testProfile(p: StorageProfileView) {
  testing.value = p.id;
  testResult.value = null;
  try {
    const res = await storageApi.testProfile(p.id);
    testResult.value = { id: p.id, ok: true, text: `连接正常 · ${res.latencyMs} ms` };
  } catch (e: unknown) {
    testResult.value = { id: p.id, ok: false, text: e instanceof Error ? e.message : "连接失败" };
  } finally {
    testing.value = "";
  }
}

async function removeProfile(p: StorageProfileView) {
  if (p.refCount > 0) {
    say(`「${p.name}」仍被 ${p.refCount} 处引用，先到对应组件移除挂载。`, false);
    return;
  }
  if (deletingId.value !== p.id) {
    deletingId.value = p.id;
    return;
  }
  try {
    await storageApi.deleteProfile(p.id);
    deletingId.value = "";
    say("连接已删除，存储里的文件不受影响。");
    await refresh();
  } catch (e: unknown) {
    error.value = e instanceof Error ? e.message : "删除失败";
  }
}

function locationOf(p: StorageProfileView): string {
  return p.type === "s3" ? `${p.endpoint} · 区域 ${p.region || "auto"}` : p.root || "";
}

function mountLocation(m: StorageMountView): string {
  if (m.profileType === "s3") return `${m.bucket} / ${m.prefix || ""}`;
  const sub = m.subPath || "";
  return m.profileRoot ? (sub ? `${m.profileRoot} ＋ ${sub}` : m.profileRoot) : sub;
}

onMounted(() => void refresh());
</script>

<template>
  <div class="space-y-4 text-ink">
    <div v-if="error" class="rounded-xl border border-red-200 bg-red-50 p-3 text-xs text-red-700">
      {{ error }}
      <button type="button" class="ml-2 underline" @click="refresh">重试</button>
    </div>
    <div
      v-if="notice"
      class="rounded-xl border p-3 text-xs"
      :class="noticeOk ? 'border-blue-200 bg-blue-50 text-blue-800' : 'border-amber-200 bg-amber-50 text-amber-800'"
    >
      {{ notice }}
    </div>

    <section class="rounded-xl border border-line bg-surface p-4">
      <div class="flex flex-wrap items-center gap-2">
        <h3 class="text-sm font-bold">存储连接</h3>
        <span class="text-xs text-ink-muted">
          共 {{ profiles.length }} 个<span v-if="needCount"> · {{ needCount }} 个被引用中</span>
        </span>
        <span class="ml-auto flex gap-2">
          <button
            type="button"
            class="rounded-lg border border-line px-2.5 py-1 text-xs font-semibold text-ink-secondary hover:bg-surface-muted"
            @click="startAdd('local')"
          >
            + 本地目录
          </button>
          <button
            type="button"
            class="rounded-lg bg-blue-500 px-3 py-1 text-xs font-semibold text-white transition-colors hover:bg-blue-600"
            @click="startAdd('s3')"
          >
            + S3 连接
          </button>
        </span>
      </div>
      <p class="mt-1 text-xs leading-relaxed text-ink-muted">
        连接只在这里配置一次：本地填根目录，S3 填端点与密钥。图库、书库、音乐只引用连接并填写子路径或桶前缀，不再重复填写密钥。
      </p>

      <div v-if="loading" class="mt-3 text-xs text-ink-muted">载入中…</div>
      <div
        v-else-if="!profiles.length && !editing"
        class="mt-3 rounded-lg border border-dashed border-line-strong p-4 text-center text-xs text-ink-muted"
      >
        还没有存储连接。先新建一条本地目录或 S3 连接，再去对应组件里添加挂载。
      </div>
      <ul v-else class="mt-3 space-y-2">
        <li v-for="p in profiles" :key="p.id" class="rounded-lg border border-line bg-surface-muted p-3">
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-xs font-bold">{{ p.name }}</span>
            <span class="rounded bg-surface-raised px-1.5 text-xs font-semibold text-ink-secondary">
              {{ p.type === "s3" ? "S3 兼容" : "本地目录" }}
            </span>
            <span v-if="p.type === 's3'" class="rounded bg-surface-raised px-1.5 text-xs font-semibold text-ink-secondary">
              {{ p.hasSecret ? "密钥已保存" : "未保存密钥" }}
            </span>
            <span class="rounded bg-surface-raised px-1.5 text-xs font-semibold text-ink-secondary">
              被引用 {{ p.refCount }} 处
            </span>
            <span class="ml-auto flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                class="rounded-md border border-line px-2 py-0.5 text-xs text-ink-secondary hover:bg-surface-raised disabled:opacity-50"
                :disabled="testing === p.id"
                @click="testProfile(p)"
              >
                {{ testing === p.id ? "测试中" : "测试连接" }}
              </button>
              <button
                type="button"
                class="rounded-md border border-line px-2 py-0.5 text-xs text-ink-secondary hover:bg-surface-raised"
                @click="startEdit(p)"
              >
                编辑
              </button>
              <button
                type="button"
                class="rounded-md border px-2 py-0.5 text-xs disabled:opacity-50"
                :class="deletingId === p.id ? 'border-red-300 bg-red-50 text-red-600' : 'border-red-200 text-red-600 hover:bg-red-50'"
                :disabled="p.refCount > 0"
                :title="p.refCount > 0 ? '仍有引用，先移除挂载' : ''"
                @click="removeProfile(p)"
              >
                {{ deletingId === p.id ? "确认删除" : "删除" }}
              </button>
            </span>
          </div>
          <p class="mt-1 truncate font-mono text-xs text-ink-secondary">{{ locationOf(p) }}</p>
          <p v-if="p.refs?.length" class="mt-1 flex flex-wrap gap-1.5">
            <button
              v-for="r in p.refs"
              :key="r.id"
              type="button"
              class="rounded border border-line bg-surface px-1.5 py-0.5 text-xs font-semibold text-ink-secondary hover:border-blue-300 hover:text-blue-600"
              @click="emit('goto-component', r.component)"
            >
              {{ componentLabel(r.component) }} · {{ r.name }}
            </button>
          </p>
          <p
            v-if="testResult && testResult.id === p.id"
            class="mt-1 text-xs font-semibold"
            :class="testResult.ok ? 'text-green-600' : 'text-red-600'"
          >
            {{ testResult.text }}
          </p>
        </li>
      </ul>

      <!-- 新建 / 编辑连接 -->
      <div v-if="editing && draft" class="mt-3 rounded-lg border border-line-strong p-3">
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs font-bold">{{ editingId ? "编辑连接" : "新建连接" }}</span>
          <span class="ml-auto flex gap-1">
            <button
              type="button"
              class="rounded-md px-2 py-1 text-xs"
              :class="draft.type === 'local' ? 'bg-gray-900 text-white' : 'text-ink-muted hover:bg-surface-raised'"
              :disabled="!!editingId"
              @click="draft.type = 'local'"
            >
              本地目录
            </button>
            <button
              type="button"
              class="rounded-md px-2 py-1 text-xs"
              :class="draft.type === 's3' ? 'bg-gray-900 text-white' : 'text-ink-muted hover:bg-surface-raised'"
              :disabled="!!editingId"
              @click="draft.type = 's3'"
            >
              S3 兼容
            </button>
          </span>
        </div>
        <p v-if="editingId" class="mt-1 text-xs text-ink-muted">已有引用的连接不能改类型；需要换类型时新建一条连接。</p>

        <div class="mt-3 grid gap-2 sm:grid-cols-2">
          <label class="flex flex-col gap-1 text-xs text-ink-muted">
            连接名称
            <input aria-label="连接名称" v-model="draft.name" class="rounded-lg border border-line px-2 py-1.5 text-xs text-ink" placeholder="例如：家庭 MinIO" />
          </label>
          <label class="flex flex-col gap-1 text-xs text-ink-muted">
            备注（可选）
            <input aria-label="备注（可选）" v-model="draft.note" class="rounded-lg border border-line px-2 py-1.5 text-xs text-ink" placeholder="仅自己可见" />
          </label>
          <template v-if="draft.type === 'local'">
            <label class="flex flex-col gap-1 text-xs text-ink-muted sm:col-span-2">
              根目录（绝对路径）
              <input aria-label="根目录（绝对路径） 必须是 FlatNas 所在机器上的真实路径；Docker 部署时填容器内挂载路径。" v-model="draft.root" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" placeholder="/volume1/media" />
              <span class="text-ink-muted">必须是 FlatNas 所在机器上的真实路径；Docker 部署时填容器内挂载路径。</span>
            </label>
          </template>
          <template v-else>
            <label class="flex flex-col gap-1 text-xs text-ink-muted">
              Endpoint
              <input aria-label="Endpoint" v-model="draft.endpoint" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" placeholder="https://minio.home:9000" />
            </label>
            <label class="flex flex-col gap-1 text-xs text-ink-muted">
              区域
              <input aria-label="区域" v-model="draft.region" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" placeholder="auto" />
            </label>
            <label class="flex flex-col gap-1 text-xs text-ink-muted">
              Access Key
              <input aria-label="Access Key" v-model="draft.accessKey" class="rounded-lg border border-line px-2 py-1.5 font-mono text-xs" />
            </label>
            <label class="flex flex-col gap-1 text-xs text-ink-muted">
              Secret Key
              <span class="flex gap-1.5">
                <input aria-label="Secret Key 桶不在连接里配置，各组件挂载时选桶与前缀。"
                  v-model="draft.secret"
                  :type="showSecret ? 'text' : 'password'"
                  class="min-w-0 flex-1 rounded-lg border border-line px-2 py-1.5 font-mono text-xs"
                  :placeholder="editingId ? '留空表示不修改' : 'Secret Key'"
                  autocomplete="new-password"
                />
                <button type="button" class="rounded-lg border border-line px-2 text-xs text-ink-secondary" @click="showSecret = !showSecret">
                  {{ showSecret ? "隐藏" : "显示" }}
                </button>
              </span>
              <span class="text-ink-muted">桶不在连接里配置，各组件挂载时选桶与前缀。</span>
            </label>
          </template>
        </div>
        <label v-if="draft.type === 's3'" class="mt-2 flex items-center gap-1.5 text-xs text-ink-secondary">
          <input aria-label="路径风格寻址（MinIO 需要）" v-model="draft.pathStyle" type="checkbox" class="accent-blue-500" />
          路径风格寻址（MinIO 需要）
        </label>
        <div class="mt-3 flex items-center gap-2">
          <button
            type="button"
            class="rounded-lg bg-blue-500 px-3 py-1.5 text-xs font-semibold text-white hover:bg-blue-600 disabled:bg-line"
            :disabled="saving"
            @click="saveDraft"
          >
            {{ saving ? "保存中" : "保存连接" }}
          </button>
          <button type="button" class="rounded-lg border border-line px-3 py-1.5 text-xs" @click="draft = null; editingId = ''">
            取消
          </button>
        </div>
      </div>
    </section>

    <section class="rounded-xl border border-line bg-surface p-4">
      <div class="flex items-center gap-2">
        <h3 class="text-sm font-bold">引用关系</h3>
        <span class="text-xs text-ink-muted">连接改一次，下表挂载同步生效；点组件名去改挂载</span>
      </div>
      <div v-if="!mounts.length" class="mt-3 rounded-lg border border-dashed border-line-strong p-3 text-xs text-ink-muted">
        还没有挂载。到图库、书库或音乐设置页添加。
      </div>
      <ul v-else class="mt-3 divide-y divide-line">
        <li v-for="m in mounts" :key="m.id" class="flex flex-wrap items-center gap-2 py-2">
          <button
            type="button"
            class="rounded bg-surface-raised px-1.5 py-0.5 text-xs font-semibold text-ink-secondary hover:bg-blue-50 hover:text-blue-600"
            @click="emit('goto-component', m.component)"
          >
            {{ componentLabel(m.component) }}
          </button>
          <span class="text-xs font-semibold">{{ m.name }}</span>
          <span v-if="m.isDefault" class="rounded bg-blue-50 px-1.5 py-0.5 text-xs font-semibold text-blue-600">默认</span>
          <span class="font-mono text-xs text-ink-muted">{{ m.profileName }} · {{ mountLocation(m) }}</span>
          <span class="ml-auto text-xs" :class="m.writeable ? 'font-semibold text-green-700' : 'text-ink-muted'">
            {{ m.writeable ? "可写" : "只读" }}
          </span>
        </li>
      </ul>
    </section>
  </div>
</template>
