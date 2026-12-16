<script setup lang="ts">
/* eslint-disable vue/no-mutating-props */
import { ref, onMounted, onUnmounted, computed, watch } from "vue";
import type { WidgetConfig } from "@/types";
import { useMainStore } from "../stores/main";

const props = defineProps<{ widget: WidgetConfig }>();
const store = useMainStore();

// Default style
if (!props.widget.data) {
  props.widget.data = { style: "digital" };
}

watch(
  () => props.widget.data,
  (newVal) => {
    if (!newVal) {
      props.widget.data = { style: "digital" };
    }
  },
  { deep: true },
);

const styles = ["digital", "analog", "retro"];
const styleIndex = computed(() => {
  const s = props.widget.data?.style || "digital";
  return styles.indexOf(s) === -1 ? 0 : styles.indexOf(s);
});

const toggleStyle = () => {
  if (!props.widget.data) props.widget.data = {};
  const nextIndex = (styleIndex.value + 1) % styles.length;
  props.widget.data.style = styles[nextIndex];
  store.markDirty();
  void store.saveData();
};

const now = ref(new Date());
let timer: ReturnType<typeof setInterval> | null = null;

const updateTime = () => {
  now.value = new Date();
};

const startTimer = () => {
  updateTime();
  if (timer) clearInterval(timer);
  timer = setInterval(updateTime, 1000);
};

const stopTimer = () => {
  if (timer) clearInterval(timer);
  timer = null;
};

const handleVisibilityChange = () => {
  if (document.visibilityState === "hidden") stopTimer();
  else startTimer();
};

onMounted(() => {
  startTimer();
  document.addEventListener("visibilitychange", handleVisibilityChange);
});

onUnmounted(() => {
  stopTimer();
  document.removeEventListener("visibilitychange", handleVisibilityChange);
});

// Digital Logic
const timeStr = computed(() => now.value.toLocaleTimeString("zh-CN", { hour12: false }));
const dateStr = computed(() => now.value.toLocaleDateString());

// Analog Logic
const seconds = computed(() => now.value.getSeconds() + now.value.getMilliseconds() / 1000);
const minutes = computed(() => now.value.getMinutes() + seconds.value / 60);
const hours = computed(() => (now.value.getHours() % 12) + minutes.value / 60);

const secDeg = computed(() => seconds.value * 6);
const minDeg = computed(() => minutes.value * 6);
const hourDeg = computed(() => hours.value * 30);
</script>

<template>
  <div
    class="w-full h-full relative group transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] overflow-hidden rounded-2xl border border-media-10"
    :class="[
      widget.data?.style === 'digital'
        ? ` hover:bg-overlay-30 ${!widget.textColor ? 'text-media' : ''}`
        : widget.data?.style === 'retro'
          ? `${!widget.textColor ? 'text-ink' : ''} border-[var(--color-ref-8b5a2b)]`
          : `${!widget.textColor ? 'text-ink' : ''}`,
    ]"
    :style="{
      backgroundColor:
        widget.data?.style === 'digital'
          ? `color-mix(in srgb, var(--color-overlay) calc(${widget.opacity ?? 0.2} * 100%), transparent)`
          : widget.data?.style === 'retro'
            ? `color-mix(in srgb, var(--color-ref-e8dcc4) calc(${widget.opacity ?? 1} * 100%), transparent)`
            : `color-mix(in srgb, var(--color-media) calc(${widget.opacity ?? 0.9} * 100%), transparent)`,
      color: widget.textColor
    }"
  >
    <!-- Toggle Button -->
    <button
      @click.stop="toggleStyle"
      class="absolute top-2 right-2 z-20 opacity-0 group-hover:opacity-100 transition-opacity p-1.5 rounded-lg hover:bg-overlay-10 active:scale-95"
      title="切换风格"
      :class="widget.data?.style === 'digital' ? 'text-media' : 'text-ink-secondary'"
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
          d="M9.53 16.122a3 3 0 00-5.78 1.128 2.25 2.25 0 01-2.4 2.245 4.5 4.5 0 008.4-2.245c0-.399-.078-.78-.22-1.128zm0 0a15.998 15.998 0 003.388-1.62m-5.043-.025a15.994 15.994 0 011.622-3.395m3.42 3.42a15.995 15.995 0 004.764-4.648l3.876-5.814a1.151 1.151 0 00-1.597-1.597L14.146 6.32a15.996 15.996 0 00-4.649 4.763m3.42 3.42a6.776 6.776 0 00-3.42-3.42"
        />
      </svg>
    </button>

    <!-- Digital Style -->
    <div
      v-if="widget.data?.style === 'digital'"
      class="w-full h-full flex flex-col items-center justify-center"
    >
      <div class="text-4xl font-mono font-bold">{{ timeStr }}</div>
      <div class="text-sm opacity-80 mt-1">{{ dateStr }}</div>
    </div>

    <!-- Analog Style (Modern) -->
    <div
      v-else-if="widget.data?.style === 'analog'"
      class="w-full h-full flex items-center justify-center p-2"
    >
      <div class="relative w-full max-w-[8.75rem] aspect-square">
        <!-- Clock Face -->
        <svg viewBox="0 0 100 100" class="w-full h-full drop-shadow-md">
          <circle cx="50" cy="50" r="48" fill="white" stroke="var(--color-preview-200)" stroke-width="2" />

          <!-- Hour Markers -->
          <g v-for="i in 12" :key="i" :transform="`rotate(${i * 30} 50 50)`">
            <line
              x1="50"
              y1="6"
              x2="50"
              y2="10"
              stroke="var(--color-preview-700)"
              stroke-width="2"
              stroke-linecap="round"
            />
          </g>

          <!-- Hands -->
          <line
            x1="50"
            y1="50"
            x2="50"
            y2="25"
            stroke="var(--color-preview-800)"
            stroke-width="3"
            stroke-linecap="round"
            :transform="`rotate(${hourDeg} 50 50)`"
          />
          <line
            x1="50"
            y1="50"
            x2="50"
            y2="15"
            stroke="var(--color-preview-600)"
            stroke-width="2"
            stroke-linecap="round"
            :transform="`rotate(${minDeg} 50 50)`"
          />
          <line
            x1="50"
            y1="50"
            x2="50"
            y2="10"
            stroke="var(--color-ref-ef4444)"
            stroke-width="1"
            stroke-linecap="round"
            :transform="`rotate(${secDeg} 50 50)`"
          />

          <!-- Center Dot -->
          <circle cx="50" cy="50" r="2" fill="var(--color-ref-ef4444)" />
        </svg>
      </div>
    </div>

    <!-- Retro Style (Pocket Watch) -->
    <div
      v-else-if="widget.data?.style === 'retro'"
      class="w-full h-full flex items-center justify-center p-2"
    >
      <div class="relative w-full max-w-[8.75rem] aspect-square">
        <!-- Top Ring -->
        <div
          class="absolute -top-1 left-1/2 -translate-x-1/2 w-4 h-4 border-2 border-[var(--color-ref-8b5a2b)] rounded-full z-0"
        ></div>
        <div class="absolute -top-0.5 left-1/2 -translate-x-1/2 w-2 h-1 bg-[var(--color-ref-8b5a2b)] z-0"></div>

        <svg viewBox="0 0 100 100" class="w-full h-full drop-shadow-lg relative z-10">
          <!-- Outer Rim -->
          <circle cx="50" cy="50" r="48" fill="var(--color-ref-fcf8ed)" stroke="var(--color-ref-8b5a2b)" stroke-width="3" />
          <circle cx="50" cy="50" r="45" fill="none" stroke="var(--color-ref-d4b483)" stroke-width="1" />

          <!-- Roman Numerals (Simplified) -->
          <text
            v-for="(n, i) in [
              'XII',
              'I',
              'II',
              'III',
              'IV',
              'V',
              'VI',
              'VII',
              'VIII',
              'IX',
              'X',
              'XI',
            ]"
            :key="i"
            x="50"
            y="16"
            text-anchor="middle"
            class="text-xs font-serif font-bold fill-[var(--color-ref-5c3a1e)]"
            :transform="`rotate(${i * 30} 50 50)`"
          >
            {{ n }}
          </text>

          <!-- Decorative inner circle -->
          <circle cx="50" cy="50" r="25" fill="none" stroke="var(--color-ref-e8dcc4)" stroke-width="0.5" />

          <!-- Hands (Ornate) -->
          <!-- Hour -->
          <path d="M48,50 L50,28 L52,50 Z" fill="var(--color-ref-2c1810)" :transform="`rotate(${hourDeg} 50 50)`" />
          <!-- Minute -->
          <path d="M49,50 L50,18 L51,50 Z" fill="var(--color-ref-2c1810)" :transform="`rotate(${minDeg} 50 50)`" />
          <!-- Second -->
          <line
            x1="50"
            y1="50"
            x2="50"
            y2="12"
            stroke="var(--color-ref-8b5a2b)"
            stroke-width="0.5"
            :transform="`rotate(${secDeg} 50 50)`"
          />

          <circle cx="50" cy="50" r="1.5" fill="var(--color-ref-8b5a2b)" />
        </svg>
      </div>
    </div>
  </div>
</template>
