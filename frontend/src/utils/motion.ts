import { animate } from "animejs";
import type { Directive } from "vue";

/**
 * 项目统一动效层（anime.js）
 *
 * 约定：
 * - 所有可编排动效（弹层进出、入场、切页、提示）都走这里，不要新写 CSS @keyframes。
 * - 时长与缓动对齐 DESIGN.md：150–260ms，ease-out 曲线，无弹性、不回弹。
 * - 尊重 prefers-reduced-motion：时长压到 1ms，等价于瞬时完成。
 */

export const MOTION = {
  instant: 100,
  fast: 160,
  base: 260,
  slow: 520,
} as const;

const easeOutQuart = (t: number) => 1 - Math.pow(1 - t, 4);
const easeOutQuad = (t: number) => 1 - Math.pow(1 - t, 2);

const reducedMotion = () =>
  typeof window !== "undefined" &&
  typeof window.matchMedia === "function" &&
  window.matchMedia("(prefers-reduced-motion: reduce)").matches;

const dur = (ms: number) => (reducedMotion() ? 1 : ms);

type TransitionDone = () => void;

/** 动画结束后清掉内联 transform，避免覆盖 Tailwind 的位置类 */
const clearTransform = (el: HTMLElement) => {
  el.style.transform = "";
};

export function fadeIn(el: HTMLElement, duration = MOTION.base, delay = 0) {
  return animate(el, {
    opacity: [0, 1],
    duration: dur(duration),
    delay: dur(delay),
    ease: easeOutQuart,
  });
}

/** Vue <Transition :css="false"> 的 enter/leave 钩子：纯透明度，最安全 */
export const enterFade = (el: Element, done: TransitionDone) => {
  animate(el, {
    opacity: [0, 1],
    duration: dur(MOTION.base),
    ease: easeOutQuart,
    onComplete: done,
  });
};

export const leaveFade = (el: Element, done: TransitionDone) => {
  animate(el, {
    opacity: [1, 0],
    duration: dur(MOTION.fast),
    ease: easeOutQuart,
    onComplete: done,
  });
};

/** 带位移的入场：只用于自身没有 Tailwind translate 类的元素 */
export const enterSlideDown = (el: Element, done: TransitionDone) => {
  const node = el as HTMLElement;
  animate(node, {
    opacity: [0, 1],
    translateY: [-16, 0],
    duration: dur(MOTION.slow),
    ease: easeOutQuart,
    onComplete: () => {
      clearTransform(node);
      done();
    },
  });
};

export const leaveSlideDown = (el: Element, done: TransitionDone) => {
  const node = el as HTMLElement;
  animate(node, {
    opacity: [1, 0],
    translateY: [0, -16],
    duration: dur(MOTION.base),
    ease: easeOutQuart,
    onComplete: () => {
      clearTransform(node);
      done();
    },
  });
};

export const enterSlideUp = (el: Element, done: TransitionDone) => {
  const node = el as HTMLElement;
  animate(node, {
    opacity: [0, 1],
    translateY: [10, 0],
    duration: dur(MOTION.base),
    ease: easeOutQuart,
    onComplete: () => {
      clearTransform(node);
      done();
    },
  });
};

export const leaveSlideUp = (el: Element, done: TransitionDone) => {
  const node = el as HTMLElement;
  animate(node, {
    opacity: [1, 0],
    translateY: [0, 10],
    duration: dur(MOTION.fast),
    ease: easeOutQuart,
    onComplete: () => {
      clearTransform(node);
      done();
    },
  });
};

/** 下拉/浮层：缩放 0.96 → 1 */
export const enterScale = (el: Element, done: TransitionDone) => {
  const node = el as HTMLElement;
  animate(node, {
    opacity: [0, 1],
    scale: [0.96, 1],
    translateY: [-6, 0],
    duration: dur(MOTION.base),
    ease: easeOutQuart,
    onComplete: () => {
      clearTransform(node);
      done();
    },
  });
};

export const leaveScale = (el: Element, done: TransitionDone) => {
  const node = el as HTMLElement;
  animate(node, {
    opacity: [1, 0],
    scale: [1, 0.96],
    translateY: [0, -6],
    duration: dur(MOTION.fast),
    ease: easeOutQuart,
    onComplete: () => {
      clearTransform(node);
      done();
    },
  });
};

export type OverlayVariant = "dialog" | "sheet" | "popover" | "context-menu";

const OVERLAY_TIMING: Record<OverlayVariant, { enter: number; leave: number; offsetY: number; scaleFrom: number }> = {
  dialog: { enter: 260, leave: 180, offsetY: 16, scaleFrom: 0.982 },
  sheet: { enter: 260, leave: 180, offsetY: 16, scaleFrom: 0.982 },
  popover: { enter: 80, leave: 90, offsetY: 0, scaleFrom: 0.998 },
  "context-menu": { enter: 80, leave: 90, offsetY: 0, scaleFrom: 0.998 },
};

/** 弹层进出：根节点做遮罩淡入，面板做位移与缩放 */
export function overlayEnter(root: Element, variant: OverlayVariant, done: TransitionDone) {
  const timing = OVERLAY_TIMING[variant];
  const panel = root.querySelector<HTMLElement>(".overlay-motion-panel");
  const node = root as HTMLElement;
  node.style.opacity = "0";
  if (!panel) {
    animate(node, { opacity: [0, 1], duration: dur(MOTION.fast), ease: easeOutQuart, onComplete: done });
    return;
  }
  animate(node, { opacity: [0, 1], duration: dur(MOTION.fast), ease: easeOutQuart });
  animate(panel, {
    opacity: [0, 1],
    translateY: [timing.offsetY, 0],
    scale: [timing.scaleFrom, 1],
    duration: dur(timing.enter),
    ease: easeOutQuart,
    onComplete: () => {
      clearTransform(panel);
      panel.style.transformOrigin = "";
      done();
    },
  });
}

export function overlayLeave(root: Element, variant: OverlayVariant, done: TransitionDone) {
  const timing = OVERLAY_TIMING[variant];
  const panel = root.querySelector<HTMLElement>(".overlay-motion-panel");
  const node = root as HTMLElement;
  if (!panel) {
    animate(node, { opacity: [1, 0], duration: dur(MOTION.instant), ease: easeOutQuart, onComplete: done });
    return;
  }
  animate(node, { opacity: [1, 0], duration: dur(MOTION.instant), ease: easeOutQuart });
  animate(panel, {
    opacity: [1, 0],
    translateY: [0, timing.offsetY],
    scale: [1, timing.scaleFrom],
    duration: dur(timing.leave),
    ease: easeOutQuart,
    onComplete: done,
  });
}

/** v-fade-in：元素挂载时播放一次入场，替代原来的 .animate-fade-in 类 */
export const vFadeIn: Directive<HTMLElement, number | undefined> = {
  mounted(el, binding) {
    const offset = typeof binding.value === "number" ? binding.value : 8;
    animate(el, {
      opacity: [0, 1],
      translateY: [offset, 0],
      duration: dur(MOTION.base),
      ease: easeOutQuart,
      onComplete: () => clearTransform(el),
    });
  },
};

/** 轨道定位：直接写位移，用于拖动跟手（1:1，不做补间） */
export function trackSet(el: HTMLElement, x: number) {
  el.style.transform = `translate3d(${x}px,0,0)`;
}

/** 轨道吸附：补间到目标位移，结束后写死内联值 */
export function trackTo(el: HTMLElement, x: number, duration: number = MOTION.slow) {
  animate(el, {
    translateX: x,
    duration: dur(duration),
    ease: easeOutQuad,
    onComplete: () => {
      el.style.transform = `translate3d(${x}px,0,0)`;
    },
  });
}

/** 供需要手动控制的场景使用，保持单一 import 来源 */
