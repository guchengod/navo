const UNITS = ["B", "K", "M", "G", "T", "P"];

/** 把一个校验过的数字按 1024 进制降幂，保证 < 10 保留一位小数，>= 10 取整。 */
const scale = (value: number): { value: number; unit: number } => {
  let next = value;
  let unit = 0;
  while (next >= 1024 && unit < UNITS.length - 1) {
    next /= 1024;
    unit += 1;
  }
  return { value: next, unit };
};

const trim = (value: number, digits: number): string =>
  String(value >= 10 ? Math.round(value) : Number(value.toFixed(digits)));

/**
 * 字节格式化：8.2G / 16G / 190G / 2.6T。
 * 非有限值或负数返回 "0B"，调用方不需要再判空。
 */
export const formatBytes = (bytes: number, digits = 1): string => {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0B";
  const { value, unit } = scale(bytes);
  return `${trim(value, digits)}${UNITS[unit]}`;
};

/**
 * 网速格式化：1.0M / 512K / 96B。
 * 单位是字节每秒，调用方直接传 rx_sec / tx_sec。
 */
export const formatRate = (bytesPerSecond: number, digits = 1): string => {
  if (!Number.isFinite(bytesPerSecond) || bytesPerSecond <= 0) return "0";
  const { value, unit } = scale(bytesPerSecond);
  if (unit === 0) return `${Math.round(value)}B`;
  return `${trim(value, digits)}${UNITS[unit]}`;
};

/**
 * 运行时长：2 天 4 时 / 11 时 20 分 / 8 分。
 * 不返回 "2.0 天" 这种带小数的形式，读起来更接近口语。
 */
export const formatUptime = (seconds: number): string => {
  if (!Number.isFinite(seconds) || seconds <= 0) return "0 分";
  const total = Math.floor(seconds);
  const days = Math.floor(total / 86400);
  const hours = Math.floor((total % 86400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  if (days > 0) return `${days} 天 ${hours} 时`;
  if (hours > 0) return `${hours} 时 ${minutes} 分`;
  return `${minutes} 分`;
};

/** 相对时间：12 秒前 / 4 分钟前 / 2 小时前 / 3 天前。 */
export const formatRelative = (from: number, now = Date.now()): string => {
  if (!Number.isFinite(from) || from <= 0) return "未知";
  const seconds = Math.max(0, Math.round((now - from) / 1000));
  if (seconds < 60) return `${seconds} 秒前`;
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) return `${minutes} 分钟前`;
  const hours = Math.round(minutes / 60);
  if (hours < 24) return `${hours} 小时前`;
  return `${Math.round(hours / 24)} 天前`;
};
