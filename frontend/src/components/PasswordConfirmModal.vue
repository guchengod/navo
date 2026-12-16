<script setup lang="ts">
import { ref, watch, nextTick } from "vue";
import { useMainStore } from "../stores/main";
import OverlayMotion from "@/components/base/OverlayMotion.vue";

const props = defineProps<{
  show: boolean;
  title?: string;
  onSuccess: () => void;
}>();

const emit = defineEmits(["update:show"]);
const store = useMainStore();

const password = ref("");
const inputRef = ref<HTMLInputElement | null>(null);
const errorMsg = ref("");

watch(
  () => props.show,
  (newVal) => {
    if (newVal) {
      password.value = "";
      errorMsg.value = "";
      nextTick(() => {
        inputRef.value?.focus();
      });
    }
  },
);

const close = () => emit("update:show", false);

const confirm = async () => {
  try {
    const success = await store.login(store.username || "admin", password.value);
    if (success) {
      props.onSuccess();
      close();
    }
  } catch (e: unknown) {
    errorMsg.value = (e instanceof Error ? e.message : null) || "密码错误，请重试";
    password.value = "";
    inputRef.value?.focus();
  }
};
</script>

<template>
  <OverlayMotion
    :show="show"
    :z-index="60"
    overlay-class="bg-black/50 backdrop-blur-sm p-4"
    panel-class="max-w-sm"
    @close="close"
  >
    <div class="bg-white rounded-xl shadow-2xl w-full overflow-hidden border border-gray-100">
      <div class="px-6 py-4 border-b border-gray-100 flex justify-between items-center bg-gray-50">
        <h3 class="font-bold text-gray-800">{{ title || "请输入密码确认操作" }}</h3>
        <button @click="close" aria-label="关闭" class="text-gray-500 hover:text-gray-600 leading-none text-xl">
          &times;
        </button>
      </div>

      <div class="p-6">
        <div class="mb-4">
          <input aria-label="请输入管理员密码"
            ref="inputRef"
            v-model="password"
            type="password"
            placeholder="请输入管理员密码"
            class="w-full px-4 py-3 rounded-lg border border-gray-200 focus:border-blue-500 outline-none transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] text-center text-lg tracking-widest"
            @keyup.enter="confirm"
          />
          <p v-if="errorMsg" class="text-red-500 text-xs mt-2 text-center">{{ errorMsg }}</p>
        </div>

        <div class="flex gap-3">
          <button
            @click="close"
            class="flex-1 bg-gray-100 text-gray-600 py-2.5 rounded-lg font-bold hover:bg-gray-200 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter]"
          >
            取消
          </button>
          <button
            @click="confirm"
            class="flex-1 bg-blue-600 text-white py-2.5 rounded-lg font-bold hover:bg-blue-700 transition-[color,background-color,border-color,box-shadow,opacity,transform,filter] shadow-md"
          >
            确认
          </button>
        </div>
      </div>
    </div>
  </OverlayMotion>
</template>
