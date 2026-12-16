<script setup lang="ts">
/* eslint-disable vue/no-mutating-props */
import { ref, shallowRef, computed, onMounted, onUnmounted, watch } from "vue";
import type { WidgetConfig } from "@/types";
import { useMainStore } from "../stores/main";
type LunarModule = typeof import("lunar-javascript");
const lunarLib = shallowRef<LunarModule | null>(null);
import { todayKey, useTodoStore } from "@/composables/useTodoStore";

const props = defineProps<{ widget: WidgetConfig }>();
const store = useMainStore();

// Default to 'day' if not set
if (!props.widget.data) {
  props.widget.data = { style: "day" };
}

// Ensure reactivity if data is replaced
watch(
  () => props.widget.data,
  (newVal) => {
    if (!newVal) {
      props.widget.data = { style: "day" };
    }
  },
  { deep: true },
);

// Reactive date
const now = ref(new Date());
let timer: number | null = null;

onMounted(() => {
  void import("lunar-javascript").then((mod) => {
    lunarLib.value = mod;
  });
  // Sync with minute
  setTimeout(
    () => {
      now.value = new Date();
      timer = setInterval(() => {
        now.value = new Date();
      }, 60000) as unknown as number;
    },
    (60 - new Date().getSeconds()) * 1000,
  );
});

onUnmounted(() => {
  if (timer) clearInterval(timer);
});

// Day View Data
const dayNum = computed(() => now.value.getDate());
const weekDay = computed(
  () => ["周日", "周一", "周二", "周三", "周四", "周五", "周六"][now.value.getDay()],
);
const yearMonth = computed(
  () => `${now.value.getFullYear()}.${now.value.getMonth() + 1}.${now.value.getDate()}`,
);

const lunarDate = computed(() => {
  const lib = lunarLib.value;
  if (!lib) return "";
  const d = lib.Lunar.fromDate(now.value);
  return `${d.getMonthInChinese()}月${d.getDayInChinese()}`;
});

const lunarYear = computed(() => {
  const lib = lunarLib.value;
  if (!lib) return "";
  const d = lib.Lunar.fromDate(now.value);
  return `${d.getYearInGanZhi()}${d.getYearShengXiao()}年`;
});

const MEMORIAL_DAYS: Record<string, string> = {
  "1-10": "警察",
  "4-15": "全民",
  "4-24": "航天",
  "5-4": "五四",
  "7-1": "建党",
  "8-19": "医师",
  "9-3": "抗战",
  "9-30": "烈士",
  "11-8": "记者",
  "11-9": "消防",
  "12-13": "公祭",
};

// Month View Data
const currentMonth = ref(new Date());

const calendarDays = computed(() => {
  const lib = lunarLib.value;
  if (!lib) return [];
  const year = currentMonth.value.getFullYear();
  const month = currentMonth.value.getMonth();

  const firstDay = new Date(year, month, 1);
  const lastDay = new Date(year, month + 1, 0);

  const days = [];

  // Padding for start of week (Sunday start)
  const startPadding = firstDay.getDay();
  for (let i = 0; i < startPadding; i++) {
    days.push({ day: "", current: false, today: false, lunar: "", labelOnly: false, key: "" });
  }

  // Days of month
  for (let i = 1; i <= lastDay.getDate(); i++) {
    const isToday =
      i === now.value.getDate() &&
      month === now.value.getMonth() &&
      year === now.value.getFullYear();

    const date = new Date(year, month, i);
    const lunar = lib.Lunar.fromDate(date);
    const jieqi = lunar.getJieQi();

    let label = "";
    let origin: "none" | "jieqi" | "solarFest" | "lunarFest" | "holiday" = "none";

    const solar = lib.Solar.fromDate(date);
    const sFest = solar.getFestivals();
    if (sFest && sFest.length > 0) {
      label = sFest[0];
      origin = "solarFest";
    }

    if (!label) {
      const lFest = lunar.getFestivals();
      if (lFest && lFest.length > 0) {
        label = lFest[0];
        origin = "lunarFest";
      }
    }

    if (!label) {
      try {
        const holiday = lib.HolidayUtil.getHoliday(year, month + 1, i);
        if (holiday && !holiday.isWork()) {
          label = holiday.getName();
          origin = "holiday";
        }
      } catch {}
    }

    if (!label) {
      const k = `${month + 1}-${i}`;
      const m = MEMORIAL_DAYS[k];
      if (m) {
        label = m;
        origin = "solarFest";
      }
    }

    if (!label && jieqi) {
      label = jieqi;
      origin = "jieqi";
    }

    if (!label) {
      let lunarStr = lunar.getDayInChinese();
      if (lunarStr === "初一") lunarStr = lunar.getMonthInChinese() + "月";
      label = lunarStr;
      origin = "none";
    }

    // Remove trailing '节' when the origin is a festival/holiday label
    if (origin === "solarFest" || origin === "lunarFest" || origin === "holiday") {
      label = label.replace(/节$/, "");
    }

    if (label.length > 4) label = label.substring(0, 4);

    days.push({
      day: i,
      current: true,
      today: isToday,
      lunar: label,
      origin,
      key: `${year}-${String(month + 1).padStart(2, "0")}-${String(i).padStart(2, "0")}`,
    });
  }

  return days;
});

// Styles: day, month-lunar, month-memorial
const styles = ["day", "month-lunar", "month-memorial"] as const;
const toggleStyle = () => {
  if (!props.widget.data) props.widget.data = {};
  const cur = props.widget.data.style || "day";
  let idx = styles.indexOf(cur as (typeof styles)[number]);
  if (idx === -1) idx = 0; // Default to day if unknown style

  const next = styles[(idx + 1) % styles.length];
  props.widget.data.style = next;
  store.markDirty();
  void store.saveData();
};

const nextMonth = () => {
  currentMonth.value = new Date(
    currentMonth.value.getFullYear(),
    currentMonth.value.getMonth() + 1,
    1,
  );
};
const prevMonth = () => {
  currentMonth.value = new Date(
    currentMonth.value.getFullYear(),
    currentMonth.value.getMonth() - 1,
    1,
  );
};

const goToday = () => {
  currentMonth.value = new Date();
};

const isHovered = ref(false);

/* ---------------- 与待办挂件联动 ---------------- */
const { todoTasksByDate, requestTodoEdit } = useTodoStore();
const selectedDate = ref<string | null>(null);

const tasksOn = (key?: string) => (key ? (todoTasksByDate.value[key] ?? []) : []);
const selectedTasks = computed(() => tasksOn(selectedDate.value ?? undefined));
const todayTasks = computed(() => tasksOn(todayKey()));
const todaySummary = computed(() => {
  const list = todayTasks.value;
  const open = list.filter((task) => !task.done);
  if (!open.length) return list.length ? "今天的事都做完了" : "今天没有到期任务";
  const first = open[0].text;
  const short = first.length > 10 ? `${first.slice(0, 10)}…` : first;
  return `今日 ${open.length} 项 · ${short}`;
});
const selectedLabel = computed(() => {
  if (!selectedDate.value) return "";
  const parts = selectedDate.value.split("-");
  return `${Number(parts[1])}月${Number(parts[2])}日 · ${selectedTasks.value.length} 项`;
});
const toggleDay = (key: string) => {
  selectedDate.value = selectedDate.value === key ? null : key;
};
</script>

<template>
  <div
    class="w-full h-full relative overflow-hidden group transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
    @mouseenter="isHovered = true"
    @mouseleave="isHovered = false"
    :class="[
      widget.textColor ? '' : 'text-media',
      'rounded-2xl border border-media-10',
    ]"
    :style="{
      backgroundColor: `color-mix(in srgb, var(--color-overlay) calc(${widget.opacity ?? 0.35} * 100%), transparent)`,
      color: widget.textColor || undefined,
    }"
  >
    <button
      @click.stop="toggleStyle"
      class="absolute top-2 right-2 z-20 opacity-0 group-hover:opacity-100 transition-opacity p-1.5 rounded-lg hover:bg-overlay-10 active:scale-95"
      title="切换视图"
      :class="widget.data?.style !== 'day' ? 'text-media-70' : 'text-media'"
    >
      <svg
        xmlns="http://www.w3.org/2000/svg"
        fill="none"
        viewBox="0 0 24 24"
        stroke-width="1.5"
        stroke="currentColor"
        class="w-4 h-4"
      >
        <path
          stroke-linecap="round"
          stroke-linejoin="round"
          d="M7.5 21L3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5"
        />
      </svg>
    </button>

    <div v-pressable
      v-if="widget.data?.style === 'day'"
      class="w-full h-full flex flex-row cursor-pointer relative overflow-hidden"
      @click="toggleStyle"
    >
      <div
        class="absolute right-0 bottom-0 text-7xl md:text-9xl font-bold opacity-5 pointer-events-none select-none leading-none -mb-4 -mr-4"
      >
        {{ dayNum }}
      </div>
      <div
        class="w-1/3 h-full flex flex-col items-start justify-center border-r border-media-10 bg-overlay-5 flex-shrink-0 pl-4"
      >
        <div class="text-sm md:text-base font-bold shadow-text opacity-90 mb-1">
          {{ now.getMonth() + 1 }}月
        </div>
        <div class="text-4xl md:text-5xl font-bold shadow-text leading-none">
          {{ dayNum }}
        </div>
      </div>
      <div
        class="flex-1 h-full flex flex-col justify-center px-3 z-10 min-w-0 relative overflow-hidden"
      >
        <div
          class="absolute left-0 top-0 text-7xl md:text-9xl font-bold opacity-5 pointer-events-none select-none leading-none -mt-4 -ml-4"
        >
          {{ now.getMonth() + 1 }}
        </div>
        <div class="text-xs md:text-xs tracking-widest uppercase mb-0.5">
          {{ yearMonth }}
        </div>
        <div class="text-lg md:text-2xl font-bold opacity-90 leading-tight truncate">
          {{ lunarDate }}
        </div>
        <div class="flex items-center gap-2 mt-1">
          <span
            class="text-xs md:text-xs bg-surface/20 px-1.5 py-0.5 rounded whitespace-nowrap"
          >
            {{ weekDay }}
          </span>
          <span class="text-xs md:text-xs truncate">{{ lunarYear }}</span>
        </div>
        <div class="mt-1 truncate text-xs md:text-xs text-media-70">
          {{ todaySummary }}
        </div>
      </div>
    </div>

    <div v-else class="w-full h-full flex flex-col p-2 md:p-3 min-h-0">
      <div class="flex items-center justify-center gap-1 mb-1 leading-none">
        <button aria-label="上个月"
          @click.stop="prevMonth"
          class="p-0.5 md:p-1 hover:bg-surface/10 rounded text-media-70 transition-colors"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 20 20"
            fill="currentColor"
            class="w-3.5 h-3.5 md:w-4 md:h-4"
          >
            <path
              fill-rule="evenodd"
              d="M12.79 5.23a.75.75 0 01-.02 1.06L8.832 10l3.938 3.71a.75.75 0 11-1.04 1.08l-4.5-4.25a.75.75 0 010-1.08l4.5-4.25a.75.75 0 011.06.02z"
              clip-rule="evenodd"
            />
          </svg>
        </button>
        <span v-pressable
          class="text-xs md:text-sm font-bold cursor-pointer select-none text-media"
          @click="goToday"
        >
          {{ currentMonth.getFullYear() }}.{{ currentMonth.getMonth() + 1 }}
        </span>
        <button aria-label="下个月"
          @click.stop="nextMonth"
          class="p-0.5 md:p-1 hover:bg-surface/10 rounded text-media-70 transition-colors"
        >
          <svg
            xmlns="http://www.w3.org/2000/svg"
            viewBox="0 0 20 20"
            fill="currentColor"
            class="w-3.5 h-3.5 md:w-4 md:h-4"
          >
            <path
              fill-rule="evenodd"
              d="M7.21 14.77a.75.75 0 01.02-1.06L11.168 10 7.23 6.29a.75.75 0 111.04-1.08l4.5 4.25a.75.75 0 010 1.08l-4.5 4.25a.75.75 0 01-1.06-.02z"
              clip-rule="evenodd"
            />
          </svg>
        </button>
      </div>

      <div
        class="grid grid-cols-7 gap-0.5 md:gap-1 text-center text-xs md:text-[0.75rem] leading-none text-media-60"
      >
        <div v-for="d in ['日', '一', '二', '三', '四', '五', '六']" :key="d" class="font-medium">
          {{ d }}
        </div>
      </div>

      <div
        class="calendar-days-grid grid grid-cols-7 gap-0 md:gap-0.5 text-center flex-1 min-h-0 overflow-y-auto text-xs md:text-[0.75rem] content-start text-media-90"
      >
        <div v-pressable
          v-for="(d, i) in calendarDays"
          :key="i"
          class="aspect-auto md:aspect-square flex items-center justify-center rounded-xl transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
          :class="{
            'text-blue-300 font-bold': d.today,
            'hover:bg-surface/10': d.current && !d.today,
            'bg-surface/10': d.key && selectedDate === d.key,
            invisible: !d.current,
            'cursor-pointer': d.current,
          }"
          @click="d.current && d.key && toggleDay(d.key)"
        >
          <div class="flex flex-col items-center justify-center leading-none py-0 md:py-0.5">
            <span v-if="d.day" class="text-sm md:text-base font-bold">{{
              d.today ? "[" + d.day + "]" : d.day
            }}</span>
            <span
              v-if="
                widget.data?.style === 'month-lunar' ||
                (widget.data?.style === 'month-memorial' &&
                  (d.origin === 'holiday' || d.origin === 'solarFest' || d.origin === 'lunarFest'))
              "
              class="text-xs md:text-xs opacity-80 mt-0 whitespace-nowrap"
              :class="{ 'scale-90': d.lunar.length > 3 }"
              >{{ d.today ? "[" + d.lunar + "]" : d.lunar }}</span
            >
            <span
              v-if="d.key && tasksOn(d.key).length"
              class="mt-0.5 flex h-[0.25rem] items-center gap-[0.125rem] leading-none"
            >
              <i
                v-for="task in tasksOn(d.key).filter((item) => !item.done).slice(0, 3)"
                :key="task.id"
                class="h-1 w-1 rounded-full bg-surface/85"
              ></i>
              <i
                v-if="!tasksOn(d.key).some((item) => !item.done)"
                class="h-1 w-1 rounded-full bg-surface/35"
              ></i>
              <span
                v-if="tasksOn(d.key).filter((item) => !item.done).length > 3"
                class="text-xs leading-none opacity-70"
                >+{{ tasksOn(d.key).filter((item) => !item.done).length - 3 }}</span
              >
            </span>
          </div>
        </div>
      </div>

      <div
        v-if="selectedDate"
        class="absolute inset-x-1 bottom-1 z-30 max-h-[70%] overflow-y-auto rounded-lg border border-media-15 bg-[var(--color-ref-161a21-94)] p-1.5 shadow-lg"
        @click.stop
      >
        <div class="px-1.5 pb-1 text-xs text-media-50">{{ selectedLabel }}</div>
        <button
          v-for="task in selectedTasks"
          :key="task.id"
          type="button"
          class="flex w-full items-center gap-1.5 rounded-md px-1.5 py-1 text-left text-xs transition-colors hover:bg-surface/10"
          :class="task.done ? 'text-media-60 line-through' : 'text-media-85'"
          @click="requestTodoEdit(task.id)"
        >
          <span class="flex-1 truncate">{{ task.text }}</span>
        </button>
        <div v-if="!selectedTasks.length" class="px-1.5 py-1 text-xs text-media-60">
          这天没有任务。
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.calendar-days-grid {
  scrollbar-width: none;
  -ms-overflow-style: none;
}

.calendar-days-grid::-webkit-scrollbar {
  width: 0;
  height: 0;
}

.group:hover .calendar-days-grid {
  scrollbar-width: thin;
  scrollbar-color: var(--color-overlay-25) transparent;
}

.group:hover .calendar-days-grid::-webkit-scrollbar {
  width: 6px;
}

.group:hover .calendar-days-grid::-webkit-scrollbar-thumb {
  background-color: var(--color-overlay-25);
  border-radius: 9999px;
}
</style>
