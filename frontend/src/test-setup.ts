import { config } from "@vue/test-utils";
import { vPressable } from "@/utils/pressable";
import { vFadeIn } from "@/utils/motion";

config.global.directives = {
  ...config.global.directives,
  pressable: vPressable,
  "fade-in": vFadeIn,
};
