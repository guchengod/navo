<template>
  <div v-if="isProxyAvailable" class="flex items-center gap-2">
    <span class="text-xs text-ink-muted font-medium">代理</span>
    <label class="relative inline-flex items-center cursor-pointer">
      <input aria-label="启用代理"
        type="checkbox"
        :checked="modelValue"
        @change="$emit('update:modelValue', ($event.target as HTMLInputElement).checked)"
        class="sr-only peer"
      />
      <div
        class="relative w-7 h-4 bg-line peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-media after:absolute after:top-[0.125rem] after:left-[0.125rem] after:bg-surface after:border-line-strong after:border after:rounded-full after:h-3 after:w-3 after:transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] peer-checked:bg-blue-500"
      ></div>
    </label>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted } from "vue";

defineProps<{
  modelValue: boolean;
}>();

defineEmits<{
  (e: "update:modelValue", value: boolean): void;
}>();

const isProxyAvailable = ref(false);

onMounted(async () => {
  try {
    const res = await fetch("/api/config/proxy-status");
    const data = await res.json();
    isProxyAvailable.value = data.available;
  } catch (e) {
    console.warn("Failed to check proxy status", e);
    isProxyAvailable.value = false;
  }
});
</script>
