<script setup lang="ts">
/* eslint-disable vue/no-mutating-props */
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { useStorage, useDebounceFn } from "@vueuse/core";
import type { TodoItem, WidgetConfig } from "@/types";
import { useMainStore } from "../stores/main";
import { useResumeRefresh } from "@/composables/useResumeRefresh";
import {
  TODO_SMART_LISTS,
  normalizeTodoEntries,
  registerTodoSource,
  taskMatchesList,
  todayKey,
  unregisterTodoSource,
  useTodoStore,
} from "@/composables/useTodoStore";
import TodoRow from "./todo/TodoRow.vue";
import TodoTaskModal from "./todo/TodoTaskModal.vue";

const props = defineProps<{ widget: WidgetConfig }>();

const store = useMainStore();
const newItem = ref("");
const saveStatus = ref<"saved" | "saving" | "unsaved">("saved");
// LAN 判定只是一种"偏好"。在隧道/反代场景下 socket 可能实际断开，
// 此时仍需要保留 HTTP 轮询兜底，避免 Todo 永久不同步。
const shouldUseSocket = computed(() => store.isLanModeInited && store.effectiveIsLan && store.isConnected);
const TODO_POLL_INTERVAL_MS = 10000;
const TODO_POLL_TIMEOUT_MS = 8000;
const TODO_LOCAL_CHANGE_GRACE_MS = 8000;
let pollTimer: ReturnType<typeof setTimeout> | null = null;
let pollController: AbortController | null = null;
let lastLocalMutationAt = 0;

const stopPolling = () => {
  if (pollTimer) {
    clearTimeout(pollTimer);
    pollTimer = null;
  }
  if (pollController) {
    pollController.abort();
    pollController = null;
  }
};

const scheduleNextPoll = () => {
  if (pollTimer) clearTimeout(pollTimer);
  if (!store.isLogged || shouldUseSocket.value || document.visibilityState === "hidden") return;
  pollTimer = setTimeout(() => {
    void pollRemote();
  }, TODO_POLL_INTERVAL_MS);
};

const pollRemote = async (force = false) => {
  if (!store.isLogged) return;
  if (shouldUseSocket.value && !force) {
    stopPolling();
    return;
  }
  if (!force) {
    if (saveStatus.value !== "saved") {
      scheduleNextPoll();
      return;
    }
    if (Date.now() - lastLocalMutationAt < TODO_LOCAL_CHANGE_GRACE_MS) {
      scheduleNextPoll();
      return;
    }
  }

  pollController?.abort();
  const controller = new AbortController();
  pollController = controller;
  const timeoutTimer = setTimeout(() => controller.abort(), TODO_POLL_TIMEOUT_MS);

  try {
    const res = await fetch(`/api/widgets/${encodeURIComponent(props.widget.id)}`, {
      headers: store.getHeaders(),
      cache: "no-store",
      signal: controller.signal,
    });
    if (!res.ok) throw new Error(res.statusText);
    const payload = (await res.json()) as { success?: boolean; data?: unknown };
    if (!payload.success) throw new Error("todo payload invalid");
    const nextItems = normalizeTodoEntries(payload.data);
    const currentItems = normalizeTodoEntries(props.widget.data);
    if (JSON.stringify(currentItems) !== JSON.stringify(nextItems)) {
      props.widget.data = nextItems;
    }
  } catch {
    // Ignore transient polling failures and try again next cycle.
  } finally {
    clearTimeout(timeoutTimer);
    if (pollController === controller) {
      pollController = null;
    }
    scheduleNextPoll();
  }
};

const pushUpdate = useDebounceFn(() => {
  if (!store.isLogged || !shouldUseSocket.value) return;
  store.wsSend({
    type: "todo_update",
    payload: {
      token: store.token || localStorage.getItem("flat-nas-token"),
      widgetId: props.widget.id,
      content: props.widget.data,
    },
  });
}, 100);

const persistSave = useDebounceFn(async () => {
  if (!store.isLogged) return;
  saveStatus.value = "saving";
  try {
    const ok = await store.saveSingleWidget(props.widget.id, {
      data: props.widget.data,
      enable: props.widget.enable,
    });
    if (ok) {
      pushUpdate();
    }
  } finally {
    saveStatus.value = "saved";
    scheduleNextPoll();
  }
}, 500);

// 本地持久化备份：防止网络断开时数据丢失
const localBackup = useStorage<TodoItem[]>(`flatnas-todo-backup-${props.widget.id}`, []);
// 记录最后一次清空操作的时间戳，用于区分"主动清空"和"数据丢失"
const lastClearedAt = useStorage<number>(`flatnas-todo-last-cleared-${props.widget.id}`, 0);

watch(
  () => props.widget.data,
  (newVal) => {
    const isRecentLocalChange = Date.now() - lastLocalMutationAt < 2000;

    // 只有当新值是有效数据时才更新备份
    if (Array.isArray(newVal) && newVal.length > 0) {
      localBackup.value = newVal;
    }
    // 如果是用户主动清空（在最近2秒内有过本地操作），记录清空时间戳
    // 这样下次刷新页面时就不会错误恢复了
    if (isRecentLocalChange && (!Array.isArray(newVal) || newVal.length === 0)) {
      localBackup.value = [];
      lastClearedAt.value = Date.now();
    }
    // Removed auto-save here to prevent loop with backend updates
  },
  { deep: true },
);

onMounted(() => {
  const isEmptyData = !Array.isArray(props.widget.data) || props.widget.data.length === 0;
  const hasBackup = localBackup.value.length > 0;
  const isRecentClear = Date.now() - lastClearedAt.value < 60000; // 1分钟内的清空操作

  // 只有当：1.数据为空 2.有备份 3.不是最近的主动清空，才恢复备份
  if (isEmptyData && hasBackup && !isRecentClear) {
    props.widget.data = localBackup.value;
    // 立即保存，确保恢复的数据同步到服务端
    persistSave();
  }
  if (store.isLogged && !shouldUseSocket.value) {
    void pollRemote(true);
  }
  document.addEventListener("pointerdown", handleDocPointerDown, true);
  window.addEventListener("scroll", handleViewportChange, true);
  window.addEventListener("resize", handleViewportChange);
});

onUnmounted(() => {
  stopPolling();
  unregisterTodoSource(props.widget.id);
  document.removeEventListener("pointerdown", handleDocPointerDown, true);
  window.removeEventListener("scroll", handleViewportChange, true);
  window.removeEventListener("resize", handleViewportChange);
});

const handleSave = () => {
  lastLocalMutationAt = Date.now();
  saveStatus.value = "unsaved";
  persistSave();
};

/* ---------------- 视图状态 ---------------- */

const activeList = useStorage<string>(`flatnas-todo-list-${props.widget.id}`, "tasks");
const listOpen = ref(false);
const completedOpen = ref(true);
const openTaskId = ref<string | null>(null);

// 列表浮层必须 teleport 到 body：挂件的 overflow:hidden 与 backdrop-filter
// 会裁切子孙元素，也会成为 position:fixed 的包含块。
const listBtnRef = ref<HTMLElement | null>(null);
const listPopRef = ref<HTMLElement | null>(null);
const listPopStyle = ref<Record<string, string>>({});

const closeListPop = () => {
  listOpen.value = false;
};

const positionListPop = () => {
  const btn = listBtnRef.value;
  const pop = listPopRef.value;
  if (!btn || !pop) return;
  const rect = btn.getBoundingClientRect();
  const width = pop.offsetWidth || 190;
  const height = pop.offsetHeight || 180;
  const left = Math.min(Math.max(8, rect.right - width), window.innerWidth - width - 8);
  let top = rect.bottom + 6;
  if (top + height > window.innerHeight - 8) {
    top = Math.max(8, rect.top - height - 6);
  }
  listPopStyle.value = { left: `${left}px`, top: `${top}px` };
};

const toggleListPop = async () => {
  if (listOpen.value) {
    closeListPop();
    return;
  }
  const btn = listBtnRef.value;
  if (btn) {
    const rect = btn.getBoundingClientRect();
    listPopStyle.value = { left: `${Math.max(8, rect.right - 190)}px`, top: `${rect.bottom + 6}px` };
  }
  listOpen.value = true;
  await nextTick();
  positionListPop();
};

const selectList = (listId: string) => {
  activeList.value = listId;
  closeListPop();
};

const handleDocPointerDown = (event: PointerEvent) => {
  if (!listOpen.value) return;
  const target = event.target as Node | null;
  if (!target) return;
  if (listPopRef.value?.contains(target) || listBtnRef.value?.contains(target)) return;
  closeListPop();
};

const handleViewportChange = () => {
  if (listOpen.value) closeListPop();
};

const allTasks = computed<TodoItem[]>(() => normalizeTodoEntries(props.widget.data));

const activeListName = computed(
  () => TODO_SMART_LISTS.find((list) => list.id === activeList.value)?.name ?? "任务",
);

const scopedTasks = computed(() => allTasks.value.filter((task) => taskMatchesList(task, activeList.value)));
const openTasks = computed(() => scopedTasks.value.filter((task) => !task.done));
const doneTasks = computed(() => scopedTasks.value.filter((task) => task.done));

const listCounts = computed<Record<string, number>>(() => {
  const counts: Record<string, number> = {};
  for (const list of TODO_SMART_LISTS) {
    counts[list.id] = allTasks.value.filter((task) => !task.done && taskMatchesList(task, list.id)).length;
  }
  return counts;
});

const activeTask = computed<TodoItem | null>(() => {
  if (!openTaskId.value) return null;
  return allTasks.value.find((task) => task.id === openTaskId.value) ?? null;
});

const widgetOpacity = computed(() =>
  Math.min(0.85, Math.max(0.15, props.widget.opacity ?? 0.35)),
);

/* ---------------- 数据写入 ---------------- */

const rawItems = () => {
  if (!Array.isArray(props.widget.data)) props.widget.data = [];
  return props.widget.data as TodoItem[];
};

const findRaw = (taskId: string): TodoItem | undefined =>
  rawItems().find((item) => item && item.id === taskId);

const add = () => {
  const text = newItem.value.trim();
  if (!text) return;
  const items = rawItems();
  const task: TodoItem = {
    id: `${Date.now()}`,
    text,
    done: false,
    createdAt: Date.now(),
  };
  if (activeList.value === "myday") task.myDay = true;
  if (activeList.value === "important") task.important = true;
  if (activeList.value === "planned") task.due = todayKey();
  items.push(task);
  newItem.value = "";
  handleSave();
};

const toggleTask = (taskId: string) => {
  const item = findRaw(taskId);
  if (!item) return;
  item.done = !item.done;
  item.completedAt = item.done ? Date.now() : undefined;
  handleSave();
};

const toggleStar = (taskId: string) => {
  const item = findRaw(taskId);
  if (!item) return;
  item.important = !item.important;
  handleSave();
};

const toggleMyDay = (taskId: string) => {
  const item = findRaw(taskId);
  if (!item) return;
  item.myDay = !item.myDay;
  handleSave();
};

const openTask = (taskId: string) => {
  openTaskId.value = taskId;
};

const applyPatch = (patch: Partial<TodoItem>) => {
  if (!openTaskId.value) return;
  const item = findRaw(openTaskId.value);
  if (!item) return;
  Object.assign(item, patch);
  if (patch.done === true) item.completedAt = Date.now();
  if (patch.done === false) item.completedAt = undefined;
  handleSave();
};

const removeActive = () => {
  if (!openTaskId.value) return;
  const items = rawItems();
  const index = items.findIndex((item) => item && item.id === openTaskId.value);
  if (index >= 0) items.splice(index, 1);
  openTaskId.value = null;
  handleSave();
};

/* ---------------- 拖拽排序 ---------------- */

const dragIndex = ref<number | null>(null);
const dropIndex = ref<number | null>(null);
const dragTaskId = ref<string | null>(null);

const onDragStart = (index: number, taskId: string, event: DragEvent) => {
  dragIndex.value = index;
  dragTaskId.value = taskId;
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData("text/plain", taskId);
  }
};

const onDragOver = (index: number) => {
  if (dragIndex.value === null) return;
  dropIndex.value = index;
};

const onDragEnd = () => {
  dragIndex.value = null;
  dropIndex.value = null;
  dragTaskId.value = null;
};

const moveTask = (draggedId: string, targetId: string) => {
  const items = rawItems();
  const fromIndex = items.findIndex((item) => item && item.id === draggedId);
  const toIndex = items.findIndex((item) => item && item.id === targetId);
  if (fromIndex < 0 || toIndex < 0 || fromIndex === toIndex) return;
  const [moved] = items.splice(fromIndex, 1);
  items.splice(toIndex, 0, moved);
  handleSave();
};

const onDrop = (index: number) => {
  const draggedId = dragTaskId.value;
  const target = openTasks.value[index];
  if (draggedId && target && draggedId !== target.id) {
    moveTask(draggedId, target.id);
  }
  onDragEnd();
};

/* ---------------- 与日历共享 ---------------- */

watch(
  allTasks,
  (tasks) => {
    registerTodoSource(props.widget.id, tasks);
  },
  { immediate: true },
);

const { editRequest } = useTodoStore();
watch(editRequest, (request) => {
  if (!request) return;
  if (allTasks.value.some((task) => task.id === request.taskId)) {
    openTaskId.value = request.taskId;
  }
});

/* ---------------- 轮询与可见性 ---------------- */

useResumeRefresh({
  enabled: () => store.isLogged,
  onHidden: () => {
    stopPolling();
  },
  onVisible: () => {
    if (!shouldUseSocket.value) {
      void pollRemote(true);
    }
  },
  onOnline: () => {
    if (!shouldUseSocket.value) {
      void pollRemote(true);
    }
  },
});

watch(
  [() => store.isLogged, shouldUseSocket],
  ([isLogged, useSocket]) => {
    if (!isLogged) {
      stopPolling();
      return;
    }
    if (useSocket) {
      stopPolling();
      return;
    }
    void pollRemote(true);
  },
);

const handleScrollIsolation = (e: WheelEvent) => {
  const el = e.currentTarget as HTMLDivElement;
  const { scrollTop, scrollHeight, clientHeight } = el;
  const delta = e.deltaY;

  const isAtTop = scrollTop <= 0;
  const isAtBottom = scrollTop + clientHeight >= scrollHeight - 1;

  if ((isAtTop && delta < 0) || (isAtBottom && delta > 0)) {
    e.preventDefault();
    e.stopPropagation();
  }
};

const listIcon = computed(() => {
  switch (activeList.value) {
    case "myday":
      return "sun";
    case "important":
      return "star";
    case "planned":
      return "calendar";
    default:
      return "home";
  }
});
</script>

<template>
  <div
    class="todo-widget w-full h-full rounded-2xl border border-media-10 overflow-hidden flex flex-col text-media p-3"
    :style="{
      backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${widgetOpacity} * 100%), transparent)`,
      color: widget.textColor || 'var(--color-media)',
    }"
  >
    <div class="relative flex items-center gap-1.5 pb-2">
      <svg
        v-if="listIcon === 'sun'"
        class="h-4 w-4 flex-none"
        style="color: var(--color-ref-f59e0b)"
        viewBox="0 0 20 20"
        fill="none"
        stroke="currentColor"
        stroke-width="1.4"
        stroke-linecap="round"
      >
        <circle cx="10" cy="10" r="3.4" />
        <path
          d="M10 1.8v1.7M10 16.5v1.7M1.8 10h1.7M16.5 10h1.7M4.2 4.2l1.2 1.2M14.6 14.6l1.2 1.2M15.8 4.2l-1.2 1.2M5.4 14.6l-1.2 1.2"
        />
      </svg>
      <svg
        v-else-if="listIcon === 'star'"
        class="h-4 w-4 flex-none"
        style="color: var(--color-ref-f59e0b)"
        viewBox="0 0 20 20"
        fill="none"
        stroke="currentColor"
        stroke-width="1.4"
      >
        <path d="M10 2.6l2.3 4.66 5.15.75-3.73 3.63.88 5.13L10 14.35l-4.6 2.42.88-5.13-3.73-3.63 5.15-.75z" />
      </svg>
      <svg
        v-else-if="listIcon === 'calendar'"
        class="h-4 w-4 flex-none"
        viewBox="0 0 20 20"
        fill="none"
        stroke="currentColor"
        stroke-width="1.4"
      >
        <rect x="3" y="4.6" width="14" height="12.4" rx="2" />
        <path d="M3 8.4h14M6.8 3v2.6M13.2 3v2.6" />
      </svg>
      <svg v-else class="h-4 w-4 flex-none" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.4">
        <path d="M3.2 8.9L10 3.4l6.8 5.5v7.1a1 1 0 0 1-1 1H4.2a1 1 0 0 1-1-1z" />
        <path d="M7.9 17V12h4.2v5" />
      </svg>
      <span class="truncate text-xs font-bold">{{ activeListName }}</span>
      <span v-if="openTasks.length" class="flex-none text-xs text-media-55">{{ openTasks.length }} 项</span>
      <span class="flex-1"></span>
      <button
        type="button"
        class="grid h-6 w-6 place-items-center rounded-lg text-media-60 transition-colors hover:bg-surface/10 hover:text-media"
        aria-label="切换列表"
        @click.stop="toggleListPop"
        ref="listBtnRef"
      >
        <svg class="h-4 w-4" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.4">
          <path d="M6.6 5.4h10.2M6.6 10h10.2M6.6 14.6h10.2" />
          <circle cx="3.4" cy="5.4" r=".9" fill="currentColor" />
          <circle cx="3.4" cy="10" r=".9" fill="currentColor" />
          <circle cx="3.4" cy="14.6" r=".9" fill="currentColor" />
        </svg>
      </button>

      <Teleport to="body">
        <div
          v-if="listOpen"
          ref="listPopRef"
          class="fixed z-[90] min-w-[11.25rem] rounded-lg border border-media-15 bg-[var(--color-ref-161a21-96)] p-1.5 shadow-xl"
          :style="listPopStyle"
          @click.stop
        >
          <div class="px-2 py-1 text-xs font-semibold tracking-wide text-media-60">智能列表</div>
          <button
            v-for="list in TODO_SMART_LISTS"
            :key="list.id"
            type="button"
            class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[0.8125rem] transition-colors hover:bg-surface/10"
            :class="list.id === activeList ? 'bg-surface/10 text-media' : 'text-media-70'"
            :aria-current="list.id === activeList"
            @click="selectList(list.id)"
          >
            <span class="flex-1 truncate">{{ list.name }}</span>
            <span class="text-xs text-media-60">{{ listCounts[list.id] || "" }}</span>
          </button>
        </div>
      </Teleport>
    </div>

    <div
      class="scrollbar-hide -mx-1 flex-1 overflow-y-auto overscroll-contain px-1"
      @wheel="handleScrollIsolation"
    >
      <div
        v-for="(task, index) in openTasks"
        :key="task.id"
        class="todo-drag"
        :class="{
          'is-dragging': dragIndex === index,
          'is-drop': dropIndex === index && dragIndex !== index,
        }"
        draggable="true"
        @dragstart="onDragStart(index, task.id, $event)"
        @dragover.prevent="onDragOver(index)"
        @drop.prevent="onDrop(index)"
        @dragend="onDragEnd"
      >
        <TodoRow
          :task="task"
          @toggle="toggleTask"
          @star="toggleStar"
          @myday="toggleMyDay"
          @open="openTask"
        />
      </div>


      <div
        v-if="!openTasks.length && !doneTasks.length"
        class="flex flex-col items-center gap-1.5 px-3 py-6 text-center text-xs leading-relaxed text-media-55"
      >
        <svg class="h-10 w-10 text-media-60" viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="1.4">
          <circle cx="24" cy="24" r="17" />
          <path d="M17 24.6l4.6 4.6 9.4-9.8" />
        </svg>
        <span>{{ activeList === 'myday' ? '我的一天是空的。' : '这个列表是空的。' }}</span>
        <span class="text-media-60">在下方添加第一条任务。</span>
      </div>
    </div>

    <div v-if="doneTasks.length" class="mt-1 flex-none border-t border-media-10 pt-1">
      <button
        type="button"
        class="flex w-full items-center gap-1.5 rounded-lg px-1 py-1 text-xs font-semibold text-media-55 transition-colors hover:bg-surface/10"
        :aria-expanded="completedOpen"
        @click="completedOpen = !completedOpen"
      >
        <svg
          class="h-3.5 w-3.5 transition-transform"
          :class="{ '-rotate-90': !completedOpen }"
          viewBox="0 0 20 20"
          fill="none"
          stroke="currentColor"
          stroke-width="1.6"
        >
          <path d="M5.4 7.8L10 12.4l4.6-4.6" />
        </svg>
        已完成 {{ doneTasks.length }}
      </button>
      <div v-if="completedOpen" class="scrollbar-hide max-h-32 overflow-y-auto">
        <TodoRow
          v-for="task in doneTasks"
          :key="task.id"
          :task="task"
          @toggle="toggleTask"
          @star="toggleStar"
          @myday="toggleMyDay"
          @open="openTask"
        />
      </div>
    </div>

    <div class="mt-2 flex items-center gap-2 border-t border-media-10 pt-2">
      <svg class="h-[1.125rem] w-[1.125rem] flex-none text-media-70" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5">
        <path d="M10 4.2v11.6M4.2 10h11.6" />
      </svg>
      <input
        v-model="newItem"
        class="min-w-0 flex-1 bg-transparent text-sm text-media outline-none placeholder:text-media-50"
        placeholder="添加任务"
        aria-label="添加任务"
        @keyup.enter="add"
      />
      <span v-if="saveStatus !== 'saved'" class="flex-none text-xs text-media-60">
        {{ saveStatus === "saving" ? "保存中…" : "待保存" }}
      </span>
    </div>

    <TodoTaskModal
      :show="Boolean(openTaskId)"
      :task="activeTask"
      :status="saveStatus"
      @close="openTaskId = null"
      @patch="applyPatch"
      @remove="removeActive"
    />
  </div>
</template>

<style scoped>
.todo-widget {
  container-type: inline-size;
}

.todo-drag {
  position: relative;
  cursor: grab;
}
.todo-drag:active {
  cursor: grabbing;
}
.todo-drag.is-dragging {
  opacity: 0.45;
}
.todo-drag.is-drop::before {
  content: '';
  position: absolute;
  left: 4px;
  right: 4px;
  top: -1px;
  height: 2px;
  border-radius: 2px;
  background: var(--todo-accent, var(--color-ref-3b82f6));
}

.scrollbar-hide::-webkit-scrollbar {
  display: none;
}
.scrollbar-hide {
  scrollbar-width: none;
}
</style>
