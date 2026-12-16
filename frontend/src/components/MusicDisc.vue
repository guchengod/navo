<script setup lang="ts">
import { computed, ref, watch } from "vue";

const props = withDefaults(
  defineProps<{
    initial: string;
    artClass?: string;
    isPlaying?: boolean;
    /** 传入 0–1 显示外圈进度环；null 不显示 */
    progress?: number | null;
    labelClass?: string;
    coverUrl?: string;
  }>(),
  {
    artClass: "art--slate",
    isPlaying: false,
    progress: null,
    labelClass: "h-6 w-6 text-xs",
    coverUrl: "",
  },
);

const CIRCUMFERENCE = 150.796;
const ringOffset = computed(
  () => CIRCUMFERENCE * (1 - Math.min(1, Math.max(0, props.progress ?? 0))),
);
const coverFailed = ref(false);
watch(
  () => props.coverUrl,
  () => {
    coverFailed.value = false;
  },
);
</script>

<template>
  <div class="relative shrink-0">
    <svg
      v-if="progress !== null"
      class="absolute inset-0 h-full w-full -rotate-90"
      viewBox="0 0 52 52"
      aria-hidden="true"
    >
      <circle
        cx="26"
        cy="26"
        r="24"
        fill="none"
        stroke-width="3"
        class="stroke-disc-ring"
      />
      <circle
        cx="26"
        cy="26"
        r="24"
        fill="none"
        stroke="var(--color-ref-3b82f6)"
        stroke-width="3"
        stroke-linecap="round"
        :stroke-dasharray="CIRCUMFERENCE"
        :stroke-dashoffset="ringOffset"
      />
    </svg>
    <span
      class="disc absolute grid animate-spin place-items-center rounded-full"
      :class="progress !== null ? 'inset-1' : 'inset-0'"
      :style="{
        animationDuration: '7s',
        animationPlayState: isPlaying ? 'running' : 'paused',
      }"
    >
      <img decoding="async" loading="lazy"
        v-if="coverUrl && !coverFailed"
        :src="coverUrl"
        alt=""
        @error="coverFailed = true"
        class="absolute inset-0 h-full w-full rounded-full object-cover"
      />
      <span
        v-if="!coverUrl || coverFailed"
        class="disc-label grid place-items-center rounded-full border border-media-35 font-bold text-media"
        :class="[artClass, labelClass]"
        >{{ initial }}</span
      >
    </span>
  </div>
</template>

<style scoped>
.disc {
  background: repeating-radial-gradient(circle at center, var(--color-ref-20262f) 0 2px, var(--color-ref-39434f) 2px 4px);
}
:global(.dark) .disc {
  background: repeating-radial-gradient(circle at center, var(--color-ref-141a21) 0 2px, var(--color-ref-232d38) 2px 4px);
}
.disc::after {
  content: "";
  position: absolute;
  width: 5px;
  height: 5px;
  border-radius: 999px;
  background: var(--color-media-85);
}
.disc-label.art--clay {
  background: var(--color-ref-8a4a3a);
}
.disc-label.art--slate {
  background: var(--color-ref-37475d);
}
.disc-label.art--teal {
  background: var(--color-ref-2d4f4f);
}
.disc-label.art--moss {
  background: var(--color-ref-46543f);
}
.disc-label.art--plum {
  background: var(--color-ref-4a3a52);
}
.disc-label.art--rust {
  background: var(--color-ref-7c3b2e);
}
.disc-label.art--idle {
  background: var(--color-preview-500);
}
@media (prefers-reduced-motion: reduce) {

}
</style>
