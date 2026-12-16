<script setup lang="ts">
import { useMainStore } from "../stores/main";
import { VueDraggable } from "vue-draggable-plus";
import type { SearchEngine } from "@/types";

const store = useMainStore();
const props = defineProps<{ embedded?: boolean }>();

const addSearchEngine = () => {
  const id = Date.now().toString();
  const key = "custom-" + id;
  const label = "新搜索引擎";
  const urlTemplate = "https://example.com/search?q={q}";

  if (!store.appConfig.searchEngines) {
    store.appConfig.searchEngines = [];
  }
  store.appConfig.searchEngines.push({ id, key, label, urlTemplate });
};

const removeSearchEngine = (key: string) => {
  const list = (store.appConfig.searchEngines || []).filter((e: SearchEngine) => e.key !== key);
  store.appConfig.searchEngines = list;
  if (store.appConfig.defaultSearchEngine === key) {
    store.appConfig.defaultSearchEngine = list[0]?.key || "";
  }
};
</script>

<template>
  <div class="space-y-6">
    <h3 v-if="!props.embedded" class="text-lg font-bold mb-2 text-ink border-b border-line pb-2">
      搜索引擎设置
    </h3>
    <div v-if="!props.embedded" class="text-xs text-ink-muted mb-2">
      拖拽调整优先级；设置默认或开启“记住上次选择”。
    </div>
    <VueDraggable
      v-model="store.appConfig.searchEngines"
      :animation="300"
      :forceFallback="true"
      handle=".drag-handle"
      class="space-y-3"
      ghost-class="opacity-50"
      fallback-class="drag-fallback"
    >
      <div
        v-for="e in store.appConfig.searchEngines"
        :key="e.id"
        class="p-3 rounded-xl border border-line bg-surface-muted hover:bg-surface transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] flex flex-col gap-2"
      >
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2 flex-1">
            <div
              class="drag-handle cursor-grab active:cursor-grabbing text-ink-muted hover:text-ink-secondary p-1 select-none"
            >
              <svg
                xmlns="http://www.w3.org/2000/svg"
                class="h-5 w-5"
                fill="none"
                viewBox="0 0 24 24"
                stroke="currentColor"
              >
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  stroke-width="2"
                  d="M4 6h16M4 12h16M4 18h16"
                />
              </svg>
            </div>
            <input aria-label="名称"
              v-model="e.label"
              class="font-bold text-ink-secondary bg-transparent border-b border-transparent focus:border-blue-500 outline-none w-24"
            />
            <span class="text-xs text-ink-muted font-mono select-none">{{ e.key }}</span>
          </div>
          <div class="flex items-center gap-2">
            <label
              class="flex items-center gap-1 text-xs px-2 py-1 rounded-lg cursor-pointer transition-colors"
              :class="{
                'text-blue-600 font-bold bg-blue-50 border-blue-100':
                  store.appConfig.defaultSearchEngine === e.key,
              }"
            >
              <span>{{
                store.appConfig.defaultSearchEngine === e.key ? "当前默认" : "设为默认"
              }}</span>
              <input aria-label="默认搜索引擎"
                type="radio"
                :value="e.key"
                v-model="store.appConfig.defaultSearchEngine"
                class="accent-blue-500 w-3 h-3 cursor-pointer"
              />
            </label>
            <button
              class="text-xs text-red-500 hover:underline px-1"
              @click="removeSearchEngine(e.key)"
            >
              删除
            </button>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <label class="text-xs text-ink-muted">URL 模板</label>
          <input aria-label="URL 模板"
            v-model="e.urlTemplate"
            class="flex-1 px-3 py-2 border border-line rounded-lg text-xs focus:border-blue-500 outline-none"
            placeholder="例如：https://example.com/search?q={q}"
          />
        </div>
      </div>
    </VueDraggable>
    <div class="flex items-center gap-3">
      <button
        @click="addSearchEngine"
        class="flex-1 p-2 border-2 border-dashed border-line rounded-xl text-ink-muted hover:border-blue-400 hover:text-blue-500 hover:bg-blue-50 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] text-sm font-bold"
      >
        + 添加搜索引擎
      </button>
    </div>
  </div>
</template>

<style scoped>
.drag-fallback {
  opacity: 1;
  background: var(--color-surface);
  border: 1px solid var(--color-ref-3b82f6);
  box-shadow: 0 10px 15px -3px var(--color-overlay-10), 0 4px 6px -2px var(--color-overlay-5);
  transform: scale(1.02);
  cursor: grabbing;
  z-index: 9999;
}
</style>
