import { computed, ref } from "vue";
import type { TodoItem, TodoStep } from "@/types";

/**
 * 待办挂件与日历挂件之间的共享数据层。
 *
 * 待办挂在 props.widget.data 上，日历只读投影，所以这里做两件事：
 * 1. 保存每个待办挂件归一化后的任务，日历据此画日期圆点；
 * 2. 提供「请求编辑某个任务」的通道，日历里点标题可以让待办挂件打开弹框。
 *
 * 注意：这里不承担持久化，写回仍由 TodoWidget 自己的保存链路负责。
 */

export type TodoSmartListId = "myday" | "important" | "planned" | "tasks";

export const TODO_SMART_LISTS: { id: TodoSmartListId; name: string }[] = [
  { id: "myday", name: "我的一天" },
  { id: "important", name: "重要" },
  { id: "planned", name: "已规划" },
  { id: "tasks", name: "任务" },
];

const sources = ref<Record<string, TodoItem[]>>({});
const editRequest = ref<{ taskId: string; at: number } | null>(null);

/* ---------------- 日期工具（本地时区） ---------------- */

const pad = (n: number) => String(n).padStart(2, "0");

export function dateKey(date: Date): string {
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

export function todayKey(): string {
  return dateKey(new Date());
}

export function shiftDay(days: number): string {
  const d = new Date();
  d.setHours(0, 0, 0, 0);
  d.setDate(d.getDate() + days);
  return dateKey(d);
}

/** 只有日期没有时间；过期判断以本地「今天」为界 */
export function dueLabel(due?: string | null): { text: string; overdue: boolean } | null {
  if (!due) return null;
  const today = todayKey();
  if (due === today) return { text: "今天", overdue: false };
  if (due === shiftDay(1)) return { text: "明天", overdue: false };
  if (due === shiftDay(-1)) return { text: "昨天", overdue: true };
  const parts = due.split("-");
  const text = `${Number(parts[1])}月${Number(parts[2])}日`;
  return { text, overdue: due < today };
}

/* ---------------- 归一化 ---------------- */

function normalizeSteps(value: unknown): TodoStep[] {
  if (!Array.isArray(value)) return [];
  return value
    .map((step, index) => {
      if (!step || typeof step !== "object") return null;
      const s = step as Partial<TodoStep>;
      if (typeof s.text !== "string" || !s.text) return null;
      return {
        id: typeof s.id === "string" && s.id ? s.id : `step-${index}`,
        text: s.text,
        done: Boolean(s.done),
      };
    })
    .filter((step): step is TodoStep => step !== null);
}

/**
 * 兼容老数据：只有 id/text/done 时也能渲染，新字段缺省即不显示。
 * id 缺失时用下标兜底，避免每次归一化都生成新 key 导致行被重建。
 */
export function normalizeTodoEntries(value: unknown): TodoItem[] {
  if (!Array.isArray(value)) return [];
  return value
    .map((item, index) => {
      if (!item || typeof item !== "object") return null;
      const raw = item as Partial<TodoItem>;
      if (typeof raw.text !== "string") return null;
      const entry: TodoItem = {
        id: typeof raw.id === "string" && raw.id ? raw.id : `todo-${index}`,
        text: raw.text,
        done: Boolean(raw.done),
      };
      if (typeof raw.due === "string" && raw.due) entry.due = raw.due;
      if (raw.important) entry.important = true;
      if (raw.myDay) entry.myDay = true;
      if (typeof raw.note === "string" && raw.note) entry.note = raw.note;
      if (typeof raw.repeat === "string" && raw.repeat) entry.repeat = raw.repeat;
      if (typeof raw.remind === "string" && raw.remind) entry.remind = raw.remind;
      const steps = normalizeSteps(raw.steps);
      if (steps.length) entry.steps = steps;
      if (typeof raw.createdAt === "number") entry.createdAt = raw.createdAt;
      if (typeof raw.completedAt === "number") entry.completedAt = raw.completedAt;
      return entry;
    })
    .filter((item): item is TodoItem => item !== null);
}

/* ---------------- 筛选 ---------------- */

export function taskMatchesList(task: TodoItem, listId: string): boolean {
  if (listId === "myday") return Boolean(task.myDay);
  if (listId === "important") return Boolean(task.important);
  if (listId === "planned") return Boolean(task.due);
  return true;
}

/* ---------------- 注册表 ---------------- */

export function registerTodoSource(widgetId: string, items: TodoItem[]) {
  sources.value = { ...sources.value, [widgetId]: items };
}

export function unregisterTodoSource(widgetId: string) {
  if (!(widgetId in sources.value)) return;
  const next = { ...sources.value };
  delete next[widgetId];
  sources.value = next;
}

export function requestTodoEdit(taskId: string) {
  editRequest.value = { taskId, at: Date.now() };
}

export const allTodoTasks = computed<TodoItem[]>(() =>
  Object.values(sources.value).reduce<TodoItem[]>((acc, list) => acc.concat(list), []),
);

/** 日历用：dateKey -> 该天任务 */
export const todoTasksByDate = computed<Record<string, TodoItem[]>>(() => {
  const map: Record<string, TodoItem[]> = {};
  for (const task of allTodoTasks.value) {
    if (!task.due) continue;
    (map[task.due] ||= []).push(task);
  }
  return map;
});

export function useTodoStore() {
  return {
    allTodoTasks,
    todoTasksByDate,
    editRequest,
    registerTodoSource,
    unregisterTodoSource,
    requestTodoEdit,
  };
}
