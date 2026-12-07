import { describe, expect, it } from 'vitest';
import { formatBytes, formatRate, formatRelative, formatUptime } from '../format';

const GIB = 1024 * 1024 * 1024;

describe('formatBytes', () => {
  it('保留一位小数到 10 以下，10 以上取整', () => {
    expect(formatBytes(8.2 * GIB)).toBe('8.2G');
    expect(formatBytes(16 * GIB)).toBe('16G');
    expect(formatBytes(190 * GIB)).toBe('190G');
  });

  it('超过 1024G 进位到 T', () => {
    expect(formatBytes(2.6 * 1024 * GIB)).toBe('2.6T');
  });

  it('空值与负数回落到 0B', () => {
    expect(formatBytes(0)).toBe('0B');
    expect(formatBytes(-1)).toBe('0B');
    expect(formatBytes(Number.NaN)).toBe('0B');
  });
});

describe('formatRate', () => {
  it('按 1024 进制输出 K 与 M', () => {
    expect(formatRate(1024 * 1024)).toBe('1M');
    expect(formatRate(512 * 1024)).toBe('512K');
    expect(formatRate(1.2 * 1024 * 1024)).toBe('1.2M');
  });

  it('零与负数输出 0', () => {
    expect(formatRate(0)).toBe('0');
    expect(formatRate(-5)).toBe('0');
  });
});

describe('formatUptime', () => {
  it('超过一天给天与时', () => {
    expect(formatUptime(2 * 86400 + 4 * 3600)).toBe('2 天 4 时');
  });

  it('不足一天给时与分', () => {
    expect(formatUptime(11 * 3600 + 20 * 60)).toBe('11 时 20 分');
  });

  it('不足一小时给分', () => {
    expect(formatUptime(8 * 60)).toBe('8 分');
    expect(formatUptime(0)).toBe('0 分');
  });
});

describe('formatRelative', () => {
  const now = 1_700_000_000_000;

  it('按秒、分、时、天分级', () => {
    expect(formatRelative(now - 12_000, now)).toBe('12 秒前');
    expect(formatRelative(now - 4 * 60_000, now)).toBe('4 分钟前');
    expect(formatRelative(now - 2 * 3600_000, now)).toBe('2 小时前');
    expect(formatRelative(now - 3 * 86400_000, now)).toBe('3 天前');
  });

  it('没有时间戳时返回未知', () => {
    expect(formatRelative(0, now)).toBe('未知');
  });
});
