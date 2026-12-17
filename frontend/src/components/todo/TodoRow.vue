<script setup lang="ts">
import { computed } from "vue";
import type { TodoItem } from "@/types";
import { dueLabel } from "@/composables/useTodoStore";

const props = defineProps<{ task: TodoItem }>();

const emit = defineEmits<{
  (e: "toggle", id: string): void;
  (e: "star", id: string): void;
  (e: "myday", id: string): void;
  (e: "open", id: string): void;
}>();

const due = computed(() => dueLabel(props.task.due));
const steps = computed(() => props.task.steps ?? []);
const stepsDone = computed(() => steps.value.filter((step) => step.done).length);
</script>

<template>
  <div class="td-row" :class="{ 'is-done': task.done }">
    <button
      type="button"
      class="td-check"
      :aria-label="task.done ? '取消完成' : '完成任务'"
      :aria-pressed="task.done"
      @click.stop="emit('toggle', task.id)"
    >
      <svg viewBox="0 0 20 20" aria-hidden="true">
        <path d="M4.6 10.6l3.4 3.3 7.4-7.6" />
      </svg>
    </button>

    <button type="button" class="td-body" @click.stop="emit('open', task.id)">
      <span class="td-title">{{ task.text }}</span>
      <span v-if="due || task.repeat || task.remind || steps.length" class="td-meta">
        <span v-if="due" class="td-bit" :class="{ 'is-overdue': due.overdue && !task.done }">
          <svg viewBox="0 0 20 20" aria-hidden="true">
            <rect x="3" y="4.6" width="14" height="12.4" rx="2" />
            <path d="M3 8.4h14M6.8 3v2.6M13.2 3v2.6" />
          </svg>
          {{ due.text }}
        </span>
        <span v-if="task.repeat" class="td-bit">
          <svg viewBox="0 0 20 20" aria-hidden="true">
            <path d="M4.4 8.2a5.6 5.6 0 0 1 9.6-2.6l1.6 1.5M15.6 11.8a5.6 5.6 0 0 1-9.6 2.6l-1.6-1.5" />
            <path d="M15.9 3.9v3.2h-3.2M4.1 16.1v-3.2h3.2" />
          </svg>
          {{ task.repeat }}
        </span>
        <span v-if="task.remind" class="td-bit">
          <svg viewBox="0 0 20 20" aria-hidden="true">
            <path d="M5.6 8.4a4.4 4.4 0 0 1 8.8 0c0 3.6 1.3 4.9 1.3 4.9H4.3s1.3-1.3 1.3-4.9z" />
            <path d="M8.4 15.4a1.8 1.8 0 0 0 3.2 0" />
          </svg>
          {{ task.remind }}
        </span>
        <span v-if="steps.length" class="td-bit">{{ stepsDone }} / {{ steps.length }}</span>
      </span>
      <span v-if="task.note" class="td-note">{{ task.note }}</span>
    </button>

    <div class="td-actions">
      <button
        type="button"
        class="td-icon"
        :aria-pressed="Boolean(task.myDay)"
        aria-label="加入我的一天"
        title="加入我的一天"
        @click.stop="emit('myday', task.id)"
      >
        <svg viewBox="0 0 20 20" aria-hidden="true">
          <circle cx="10" cy="10" r="3.4" />
          <path
            d="M10 1.8v1.7M10 16.5v1.7M1.8 10h1.7M16.5 10h1.7M4.2 4.2l1.2 1.2M14.6 14.6l1.2 1.2M15.8 4.2l-1.2 1.2M5.4 14.6l-1.2 1.2"
          />
        </svg>
      </button>
      <button
        type="button"
        class="td-icon"
        :class="{ 'is-starred': task.important }"
        :aria-pressed="Boolean(task.important)"
        aria-label="标记为重要"
        title="标记为重要"
        @click.stop="emit('star', task.id)"
      >
        <svg viewBox="0 0 20 20" aria-hidden="true">
          <path
            d="M10 2.6l2.3 4.66 5.15.75-3.73 3.63.88 5.13L10 14.35l-4.6 2.42.88-5.13-3.73-3.63 5.15-.75z"
          />
        </svg>
      </button>
    </div>
  </div>
</template>

<style scoped>
.td-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 7px 6px 8px 4px;
  border-radius: 8px;
  transition: background 120ms cubic-bezier(0.22, 1, 0.36, 1);
}
.td-row + .td-row {
  margin-top: 1px;
}
.td-row:hover,
.td-row:focus-within {
  background: var(--tw-hover, var(--color-ref-ffffff-9));
}

.td-check {
  flex: 0 0 auto;
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  margin-top: 1px;
  border-radius: 50%;
  border: 1px solid var(--tw-check, var(--color-media-50));
  color: transparent;
  transition:
    background 120ms cubic-bezier(0.22, 1, 0.36, 1),
    border-color 120ms cubic-bezier(0.22, 1, 0.36, 1),
    color 120ms cubic-bezier(0.22, 1, 0.36, 1);
}
.td-check svg {
  width: 12px;
  height: 12px;
  fill: none;
  stroke: currentColor;
  stroke-width: 2.2;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.td-row:hover .td-check {
  border-color: var(--tw-ink-2, var(--color-ref-ffffff-82));
  background: var(--color-ref-ffffff-8);
}
.td-row.is-done .td-check {
  background: var(--tw-accent, var(--color-ref-3b82f6));
  border-color: var(--tw-accent, var(--color-ref-3b82f6));
  color: var(--color-media);
}

.td-body {
  flex: 1 1 auto;
  min-width: 0;
  text-align: left;
  display: block;
}
.td-title {
  display: block;
  font-size: 14px;
  line-height: 1.45;
  color: var(--tw-ink, var(--color-media));
  overflow-wrap: anywhere;
}
.td-row.is-done .td-title {
  color: var(--tw-ink-4, var(--color-ref-ffffff-38));
  text-decoration: line-through;
  text-decoration-thickness: 1px;
}
.td-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 8px;
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.35;
  color: var(--tw-ink-3, var(--color-media-55));
}
.td-bit {
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
.td-bit svg {
  width: 13px;
  height: 13px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.6;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.td-bit.is-overdue {
  color: var(--color-ref-ffb4a8);
}
.td-note {
  display: -webkit-box;
  -webkit-line-clamp: 1;
  -webkit-box-orient: vertical;
  overflow: hidden;
  margin-top: 2px;
  font-size: 12px;
  line-height: 1.4;
  color: var(--tw-ink-3, var(--color-media-55));
}

.td-actions {
  display: flex;
  align-items: center;
  align-self: flex-start;
  margin-left: auto;
}
.td-icon {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 8px;
  color: var(--tw-ink-3, var(--color-media-55));
  opacity: 0;
  transition:
    background 120ms cubic-bezier(0.22, 1, 0.36, 1),
    color 120ms cubic-bezier(0.22, 1, 0.36, 1),
    opacity 120ms cubic-bezier(0.22, 1, 0.36, 1);
}
.td-icon svg {
  width: 16px;
  height: 16px;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.4;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.td-icon:hover {
  background: var(--color-media-10);
  color: var(--tw-ink, var(--color-media));
}
.td-icon[aria-pressed="true"] {
  opacity: 1;
}
.td-icon.is-starred {
  color: var(--tw-star, var(--color-ref-f59e0b));
}
.td-icon.is-starred svg {
  fill: currentColor;
  stroke: none;
}
.td-row:hover .td-icon,
.td-row:focus-within .td-icon {
  opacity: 1;
}

@media (pointer: coarse) {
  .td-check {
    position: relative;
    width: 2.75rem;
    height: 2.75rem;
    margin-top: -0.5rem;
    border: 0;
    background: transparent;
  }
  .td-check::before {
    content: "";
    position: absolute;
    left: 50%;
    top: 50%;
    width: 20px;
    height: 20px;
    transform: translate(-50%, -50%);
    border-radius: 50%;
    border: 1px solid var(--tw-check, var(--color-media-50));
    background: transparent;
    transition:
      background 120ms cubic-bezier(0.22, 1, 0.36, 1),
      border-color 120ms cubic-bezier(0.22, 1, 0.36, 1);
  }
  .td-check svg {
    position: relative;
    z-index: 1;
  }
  .td-row:hover .td-check {
    border-color: transparent;
    background: transparent;
  }
  .td-row:hover .td-check::before {
    border-color: var(--tw-ink-2, var(--color-ref-ffffff-82));
    background: var(--color-ref-ffffff-8);
  }
  .td-row.is-done .td-check {
    border-color: transparent;
    background: transparent;
  }
  .td-row.is-done .td-check::before {
    background: var(--tw-accent, var(--color-ref-3b82f6));
    border-color: var(--tw-accent, var(--color-ref-3b82f6));
  }
  .td-row {
    padding-top: 4px;
    padding-bottom: 4px;
  }
}

@container (max-width: 210px) {
  .td-row {
    gap: 8px;
    padding: 5px 4px;
  }
  .td-title {
    font-size: 12.5px;
  }
  .td-meta,
  .td-note {
    display: none;
  }
}
</style>
