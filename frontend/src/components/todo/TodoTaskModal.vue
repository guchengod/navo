<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import type { TodoItem, TodoStep } from "@/types";
import OverlayMotion from "@/components/base/OverlayMotion.vue";
import { dueLabel, shiftDay } from "@/composables/useTodoStore";

const props = defineProps<{
  show: boolean;
  task: TodoItem | null;
  status?: "saved" | "saving" | "unsaved";
}>();

const emit = defineEmits<{
  (e: "close"): void;
  (e: "patch", patch: Partial<TodoItem>): void;
  (e: "remove"): void;
}>();

const draft = ref<TodoItem | null>(null);
const showDue = ref(false);
const confirmDelete = ref(false);
const newStep = ref("");

const cloneTask = (task: TodoItem | null): TodoItem | null =>
  task ? { ...task, steps: (task.steps ?? []).map((step) => ({ ...step })) } : null;

watch(
  () => [props.show, props.task?.id] as const,
  () => {
    draft.value = cloneTask(props.task);
    showDue.value = false;
    confirmDelete.value = false;
    newStep.value = "";
  },
  { immediate: true },
);

watch(
  () => props.task,
  (task) => {
    if (!task) return;
    draft.value = cloneTask(task);
  },
  { deep: true },
);

const due = computed(() => dueLabel(draft.value?.due));
const steps = computed<TodoStep[]>(() => draft.value?.steps ?? []);
const stepsDone = computed(() => steps.value.filter((step) => step.done).length);

const patch = (payload: Partial<TodoItem>) => {
  if (!draft.value) return;
  Object.assign(draft.value, payload);
  emit("patch", payload);
};

const setDue = (value: string | null) => {
  patch({ due: value });
  showDue.value = false;
};

const toggleStep = (step: TodoStep) => {
  patch({
    steps: steps.value.map((item) =>
      item.id === step.id ? { ...item, done: !item.done } : item,
    ),
  });
};

const addStep = () => {
  const text = newStep.value.trim();
  if (!text) return;
  patch({
    steps: [...steps.value, { id: `step-${Date.now()}`, text, done: false }],
  });
  newStep.value = "";
};

const handleKeydown = (event: KeyboardEvent) => {
  if (!props.show) return;
  if (event.key === "Escape") {
    event.stopPropagation();
    emit("close");
  }
};

onMounted(() => window.addEventListener("keydown", handleKeydown));
onUnmounted(() => window.removeEventListener("keydown", handleKeydown));

const statusText = computed(() => {
  if (props.status === "saving") return "保存中…";
  if (props.status === "unsaved") return "待保存";
  return "已保存";
});
</script>

<template>
  <OverlayMotion
    :show="show && Boolean(draft)"
    :z-index="60"
    close-on-overlay
    overlay-class="bg-black/25 p-4"
    panel-class="max-w-lg"
    @close="emit('close')"
  >
    <div
      v-if="draft"
      class="w-full overflow-hidden rounded-2xl bg-surface text-ink shadow-2xl dark:bg-gray-800 dark:text-gray-100"
    >
      <div
        class="flex items-center gap-2 border-b border-line px-5 py-3 dark:border-gray-700"
      >
        <span class="text-xs font-semibold tracking-wide text-ink-muted">任务详情</span>
        <span class="flex-1"></span>
        <button
          type="button"
          class="rounded-md px-2 py-1 text-xl leading-none text-ink-muted transition-colors hover:text-ink-secondary dark:hover:text-gray-200"
          aria-label="关闭"
          @click="emit('close')"
        >
          &times;
        </button>
      </div>

      <div class="flex max-h-[70vh] flex-col gap-3 overflow-y-auto px-5 py-4">
        <textarea
          :value="draft.text"
          rows="2"
          aria-label="任务标题"
          class="w-full resize-none rounded-md border border-transparent px-1 py-1 text-lg font-semibold leading-snug outline-none transition-colors hover:bg-surface-muted focus:border-blue-500 dark:hover:bg-gray-700/60"
          :class="{ 'text-ink-muted line-through dark:text-ink-muted': draft.done }"
          @input="patch({ text: ($event.target as HTMLTextAreaElement).value })"
        ></textarea>

        <div class="relative flex flex-wrap gap-2">
          <button
            type="button"
            class="inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs transition-colors"
            :class="
              due?.overdue && !draft.done
                ? 'border-red-400 text-red-500'
                : 'border-line text-ink-secondary hover:border-line-strong hover:bg-surface-muted dark:border-gray-600 dark:text-ink-faint dark:hover:bg-gray-700'
            "
            :aria-expanded="showDue"
            @click="showDue = !showDue"
          >
            <svg class="h-4 w-4" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.4">
              <rect x="3" y="4.6" width="14" height="12.4" rx="2" />
              <path d="M3 8.4h14M6.8 3v2.6M13.2 3v2.6" />
            </svg>
            {{ due ? due.text : "添加截止日期" }}
          </button>

          <label
            class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-line px-2.5 text-xs text-ink-secondary dark:border-gray-600 dark:text-ink-faint"
          >
            <svg class="h-4 w-4" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.4">
              <path d="M4.4 8.2a5.6 5.6 0 0 1 9.6-2.6l1.6 1.5M15.6 11.8a5.6 5.6 0 0 1-9.6 2.6l-1.6-1.5" />
              <path d="M15.9 3.9v3.2h-3.2M4.1 16.1v-3.2h3.2" />
            </svg>
            <select
              :value="draft.repeat || ''"
              aria-label="重复"
              class="bg-transparent outline-none"
              @change="patch({ repeat: ($event.target as HTMLSelectElement).value })"
            >
              <option value="">不重复</option>
              <option value="每天">每天</option>
              <option value="工作日">工作日</option>
              <option value="每周">每周</option>
              <option value="每月">每月</option>
              <option value="每年">每年</option>
            </select>
          </label>

          <button
            type="button"
            class="inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs transition-colors"
            :class="
              draft.remind
                ? 'border-blue-500 bg-blue-50 text-blue-600 dark:bg-blue-500/15 dark:text-blue-300'
                : 'border-line text-ink-secondary hover:bg-surface-muted dark:border-gray-600 dark:text-ink-faint dark:hover:bg-gray-700'
            "
            :aria-pressed="Boolean(draft.remind)"
            @click="patch({ remind: draft.remind ? '' : '09:00' })"
          >
            <svg class="h-4 w-4" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.4">
              <path d="M5.6 8.4a4.4 4.4 0 0 1 8.8 0c0 3.6 1.3 4.9 1.3 4.9H4.3s1.3-1.3 1.3-4.9z" />
              <path d="M8.4 15.4a1.8 1.8 0 0 0 3.2 0" />
            </svg>
            {{ draft.remind ? draft.remind : "提醒我" }}
          </button>

          <button
            type="button"
            class="inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs transition-colors"
            :class="
              draft.myDay
                ? 'border-blue-500 bg-blue-50 text-blue-600 dark:bg-blue-500/15 dark:text-blue-300'
                : 'border-line text-ink-secondary hover:bg-surface-muted dark:border-gray-600 dark:text-ink-faint dark:hover:bg-gray-700'
            "
            :aria-pressed="Boolean(draft.myDay)"
            @click="patch({ myDay: !draft.myDay })"
          >
            <svg class="h-4 w-4" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.4">
              <circle cx="10" cy="10" r="3.4" />
              <path
                d="M10 1.8v1.7M10 16.5v1.7M1.8 10h1.7M16.5 10h1.7M4.2 4.2l1.2 1.2M14.6 14.6l1.2 1.2M15.8 4.2l-1.2 1.2M5.4 14.6l-1.2 1.2"
              />
            </svg>
            {{ draft.myDay ? "已在我的一天" : "加入我的一天" }}
          </button>

          <button
            type="button"
            class="inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs transition-colors"
            :class="
              draft.important
                ? 'border-amber-400 text-amber-600 dark:text-amber-300'
                : 'border-line text-ink-secondary hover:bg-surface-muted dark:border-gray-600 dark:text-ink-faint dark:hover:bg-gray-700'
            "
            :aria-pressed="Boolean(draft.important)"
            @click="patch({ important: !draft.important })"
          >
            <svg
              class="h-4 w-4"
              viewBox="0 0 20 20"
              :fill="draft.important ? 'currentColor' : 'none'"
              stroke="currentColor"
              stroke-width="1.4"
            >
              <path d="M10 2.6l2.3 4.66 5.15.75-3.73 3.63.88 5.13L10 14.35l-4.6 2.42.88-5.13-3.73-3.63 5.15-.75z" />
            </svg>
            {{ draft.important ? "重要" : "标记为重要" }}
          </button>

          <div
            v-if="showDue"
            class="absolute left-0 top-9 z-20 flex flex-wrap items-center gap-1.5 rounded-lg border border-line bg-surface p-2 shadow-lg dark:border-gray-600 dark:bg-gray-700"
          >
            <button
              v-for="option in [
                { label: '今天', value: shiftDay(0) },
                { label: '明天', value: shiftDay(1) },
                { label: '下周', value: shiftDay(7) },
              ]"
              :key="option.label"
              type="button"
              class="rounded-md border border-line px-2.5 py-1 text-xs text-ink-secondary hover:border-line-strong hover:bg-surface-muted dark:border-gray-500 dark:text-gray-200 dark:hover:bg-gray-600"
              @click="setDue(option.value)"
            >
              {{ option.label }}
            </button>
            <input
              type="date"
              class="rounded-md border border-line px-2 py-1 text-xs text-ink-secondary outline-none dark:border-gray-500 dark:bg-gray-700 dark:text-gray-200"
              :value="draft.due || ''"
              aria-label="选择日期"
              @change="setDue(($event.target as HTMLInputElement).value || null)"
            />
            <button
              type="button"
              class="rounded-md px-2 py-1 text-xs text-ink-muted hover:text-ink-secondary dark:hover:text-gray-200"
              @click="setDue(null)"
            >
              清除
            </button>
          </div>
        </div>

        <div class="flex flex-col gap-0.5">
          <div class="flex items-center gap-2 px-1 text-xs font-semibold text-ink-muted">
            步骤
            <span v-if="steps.length" class="font-normal">{{ stepsDone }} / {{ steps.length }}</span>
          </div>
          <div
            v-for="step in steps"
            :key="step.id"
            class="flex items-start gap-2 rounded-md px-1 py-1 hover:bg-surface-muted dark:hover:bg-gray-700/60"
          >
            <button
              type="button"
              class="mt-0.5 grid h-4 w-4 flex-none place-items-center rounded-lg border transition-colors"
              :class="
                step.done
                  ? 'border-blue-500 bg-blue-500 text-white'
                  : 'border-gray-400 text-transparent hover:border-gray-500'
              "
              :aria-pressed="step.done"
              :aria-label="step.text"
              @click="toggleStep(step)"
            >
              <svg class="h-2.5 w-2.5" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2.4">
                <path d="M4.6 10.6l3.4 3.3 7.4-7.6" />
              </svg>
            </button>
            <span
              class="flex-1 break-words text-sm leading-snug"
              :class="{ 'text-ink-muted line-through dark:text-ink-muted': step.done }"
              >{{ step.text }}</span
            >
          </div>
          <div class="flex items-center gap-2 px-1 py-1">
            <svg class="h-4 w-4 text-ink-faint" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.6">
              <path d="M10 4.2v11.6M4.2 10h11.6" />
            </svg>
            <input
              v-model="newStep"
              placeholder="添加步骤"
              aria-label="添加步骤"
              class="flex-1 bg-transparent text-sm outline-none placeholder:text-ink-muted"
              @keydown.enter.prevent="addStep"
            />
          </div>
        </div>

        <div class="flex flex-col gap-1">
          <span class="px-1 text-xs font-semibold text-ink-muted">备注</span>
          <textarea
            :value="draft.note || ''"
            placeholder="添加备注"
            aria-label="备注"
            class="min-h-[4.625rem] w-full resize-y rounded-lg border border-line px-2.5 py-2 text-sm outline-none transition-colors focus:border-blue-500 dark:border-gray-600 dark:bg-gray-800"
            @input="patch({ note: ($event.target as HTMLTextAreaElement).value })"
          ></textarea>
        </div>
      </div>

      <div
        class="flex items-center gap-2 border-t border-line px-4 py-2.5 dark:border-gray-700"
      >
        <template v-if="confirmDelete">
          <button
            type="button"
            class="rounded-lg px-3 py-1.5 text-xs font-semibold text-red-600 hover:bg-red-50 dark:hover:bg-red-500/10"
            @click="emit('remove')"
          >
            确认删除
          </button>
          <button
            type="button"
            class="rounded-lg border border-line px-3 py-1.5 text-xs text-ink-secondary dark:border-gray-600 dark:text-ink-faint"
            @click="confirmDelete = false"
          >
            取消
          </button>
        </template>
        <button
          v-else
          type="button"
          class="inline-flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-xs text-red-600 hover:bg-red-50 dark:hover:bg-red-500/10"
          @click="confirmDelete = true"
        >
          <svg class="h-3.5 w-3.5" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5">
            <path d="M4 6.2h12M7.8 6.2V4.4h4.4v1.8M5.6 6.2l.7 9.4a1 1 0 0 0 1 .9h5.4a1 1 0 0 0 1-.9l.7-9.4" />
          </svg>
          删除
        </button>
        <span class="flex-1"></span>
        <span class="text-xs text-ink-muted">{{ statusText }}</span>
        <button
          type="button"
          class="rounded-lg bg-blue-500 px-3.5 py-1.5 text-xs font-semibold text-white transition-colors hover:bg-blue-600"
          @click="patch({ done: !draft.done })"
        >
          {{ draft.done ? "标记为未完成" : "完成" }}
        </button>
      </div>
    </div>
  </OverlayMotion>
</template>
