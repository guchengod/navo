export type Tone = "ok" | "warn" | "bad";
export type MetricKind = "cpu" | "mem" | "disk" | "temp";

export type Threshold = { warn: number; bad: number };

/**
 * 默认阈值。磁盘比 CPU 更早进关注态：NAS 上写入吃紧通常先发生在磁盘。
 * 温度条单独用 30 到 90 的区间映射，不按 0 到 100。
 */
export const THRESHOLDS: Record<MetricKind, Threshold> = {
  cpu: { warn: 75, bad: 90 },
  mem: { warn: 75, bad: 90 },
  disk: { warn: 80, bad: 90 },
  temp: { warn: 60, bad: 75 },
};

export const TEMP_RANGE = { min: 30, max: 90 };

export const STATUS_WORD: Record<Tone, string> = {
  ok: "正常",
  warn: "关注",
  bad: "告急",
};

const TONE_RANK: Record<Tone, number> = { ok: 0, warn: 1, bad: 2 };

export const clampPercent = (value: number): number => {
  if (!Number.isFinite(value)) return 0;
  return Math.min(100, Math.max(0, value));
};

export const toneFor = (kind: MetricKind, value: number): Tone => {
  const { warn, bad } = THRESHOLDS[kind];
  if (!Number.isFinite(value)) return "ok";
  if (value >= bad) return "bad";
  if (value >= warn) return "warn";
  return "ok";
};

export const worstTone = (tones: Tone[]): Tone =>
  tones.reduce<Tone>((acc, tone) => (TONE_RANK[tone] > TONE_RANK[acc] ? tone : acc), "ok");

/** 温度按 30 到 90 映射成计量条百分比，越界截断。 */
export const tempPercent = (temp: number): number => {
  if (!Number.isFinite(temp)) return 0;
  const { min, max } = TEMP_RANGE;
  return clampPercent(((temp - min) / (max - min)) * 100);
};

/** 内存占用用 active / total，used 把缓存算进去会误报。 */
export const memPercent = (active: number, total: number): number => {
  if (!Number.isFinite(active) || !Number.isFinite(total) || total <= 0) return 0;
  return clampPercent((active / total) * 100);
};
