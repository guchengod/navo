import { describe, expect, it } from 'vitest';
import {
  STATUS_WORD,
  THRESHOLDS,
  clampPercent,
  memPercent,
  tempPercent,
  toneFor,
  worstTone,
} from '../systemStatus';

describe('toneFor', () => {
  it('CPU 与内存按 75 / 90 分级', () => {
    expect(toneFor('cpu', 74.9)).toBe('ok');
    expect(toneFor('cpu', 75)).toBe('warn');
    expect(toneFor('mem', 89.9)).toBe('warn');
    expect(toneFor('mem', 90)).toBe('bad');
  });

  it('磁盘更早进入关注态', () => {
    expect(toneFor('disk', 79)).toBe('ok');
    expect(toneFor('disk', 80)).toBe('warn');
    expect(toneFor('disk', 90)).toBe('bad');
  });

  it('温度按 60 / 75 分级', () => {
    expect(toneFor('temp', 45)).toBe('ok');
    expect(toneFor('temp', 60)).toBe('warn');
    expect(toneFor('temp', 78)).toBe('bad');
  });

  it('非法值不制造告警', () => {
    expect(toneFor('cpu', Number.NaN)).toBe('ok');
  });
});

describe('worstTone', () => {
  it('取最严重的一档', () => {
    expect(worstTone(['ok', 'ok'])).toBe('ok');
    expect(worstTone(['ok', 'warn', 'ok'])).toBe('warn');
    expect(worstTone(['warn', 'bad'])).toBe('bad');
    expect(worstTone([])).toBe('ok');
  });
});

describe('计量百分比', () => {
  it('温度按 30 到 90 映射，越界截断', () => {
    expect(tempPercent(30)).toBe(0);
    expect(tempPercent(45)).toBe(25);
    expect(tempPercent(60)).toBe(50);
    expect(tempPercent(120)).toBe(100);
    expect(tempPercent(10)).toBe(0);
  });

  it('内存用 active / total', () => {
    expect(memPercent(8, 16)).toBe(50);
    expect(memPercent(0, 0)).toBe(0);
    expect(memPercent(20, 16)).toBe(100);
  });

  it('clampPercent 处理非法值', () => {
    expect(clampPercent(Number.NaN)).toBe(0);
    expect(clampPercent(-5)).toBe(0);
    expect(clampPercent(105)).toBe(100);
  });
});

describe('阈值与文案', () => {
  it('阈值锁定为设计稿数值', () => {
    expect(THRESHOLDS.cpu).toEqual({ warn: 75, bad: 90 });
    expect(THRESHOLDS.mem).toEqual({ warn: 75, bad: 90 });
    expect(THRESHOLDS.disk).toEqual({ warn: 80, bad: 90 });
    expect(THRESHOLDS.temp).toEqual({ warn: 60, bad: 75 });
  });

  it('状态词总是存在，颜色不是唯一语义', () => {
    expect(STATUS_WORD.ok).toBe('正常');
    expect(STATUS_WORD.warn).toBe('关注');
    expect(STATUS_WORD.bad).toBe('告急');
  });
});
