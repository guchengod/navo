import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import MiniPlayerPanel from "../MiniPlayerPanel.vue";

const tracks = Array.from({ length: 12 }, (_, i) => `artist${i} - song${i}.mp3`);
const upNext = Array.from({ length: 7 }, (_, i) => `queue${i} - track${i}.mp3`);

function mountPanel(overrides: Record<string, unknown> = {}) {
  return mount(MiniPlayerPanel, {
    props: {
      open: true,
      tracks,
      currentName: tracks[0],
      isPlaying: false,
      currentTime: 30,
      duration: 120,
      volume: 0.7,
      upNext,
      playbackMode: "random",
      artClass: "art--slate",
      discInitial: "风",
      ...overrides,
    },
    global: {
      stubs: {
        OverlayMotion: {
          props: ["panelClass"],
          template: '<div :data-panel-class="panelClass"><slot /></div>',
        },
        MusicDisc: { template: "<span />" },
      },
    },
  });
}

type Wrapper = ReturnType<typeof mountPanel>;

function btnByLabel(wrapper: Wrapper, label: string) {
  const match = wrapper.findAll("button").find((b) => b.attributes("aria-label") === label);
  if (!match) throw new Error(`button not found: ${label}`);
  return match;
}

const queueSection = (w: Wrapper) => {
  const section = w.find('section[aria-label="待播放列表"]');
  if (!section.exists()) throw new Error("queue section missing");
  return section;
};

describe("MiniPlayerPanel redesign", () => {
  it("moves the transport into the header and uses an icon mode button", () => {
    const w = mountPanel();
    const header = w.find("header");
    expect(header.find('[aria-label="播放模式：随机播放"]').exists()).toBe(true);
    expect(header.find('[aria-label="上一首"]').exists()).toBe(true);
    expect(header.find('[aria-label="下一首"]').exists()).toBe(true);
    expect(header.find('input[aria-label="音量"]').exists()).toBe(true);
    expect(header.findAll(".mini-tbtn").length).toBe(3);
  });

  it("puts progress under the header, before the tabs, and removes the footer", () => {
    const w = mountPanel();
    const html = w.html();
    expect(w.findAll('input[aria-label="播放进度"]').length).toBe(1);
    expect(html.indexOf('aria-label="播放进度"')).toBeLessThan(html.indexOf('role="tablist"'));
    expect(w.text()).not.toContain("MP3 / FLAC");
  });

  it("drives both range fills with --val", () => {
    const w = mountPanel({ currentTime: 30, duration: 120, volume: 0.4 });
    expect(w.find('input[aria-label="播放进度"]').attributes("style")).toContain("--val: 25%");
    expect(w.find('input[aria-label="音量"]').attributes("style")).toContain("--val: 40%");
  });

  it("places play-all and shuffle icons in the queue header and emits", async () => {
    const w = mountPanel();
    const head = queueSection(w).find("div");
    expect(head.find('[aria-label="播放全部"]').exists()).toBe(true);
    expect(head.find('[aria-label="随机播放"]').exists()).toBe(true);
    await head.find('[aria-label="播放全部"]').trigger("click");
    await head.find('[aria-label="随机播放"]').trigger("click");
    expect(w.emitted("playAll")).toHaveLength(1);
    expect(w.emitted("shuffleAll")).toHaveLength(1);
  });

  it("pages the queue and keeps absolute positions for move/play", async () => {
    const w = mountPanel();
    const rowIdx = () =>
      queueSection(w)
        .findAll("[data-queue-row]")
        .map((r) => r.find("span").text());
    expect(rowIdx()).toEqual(["1", "2", "3", "4", "5"]);
    await btnByLabel(w, "下一页").trigger("click");
    expect(rowIdx()).toEqual(["6", "7"]);
    const upButtons = queueSection(w)
      .findAll("[data-queue-row] button")
      .filter((b) => b.attributes("title") === "上移");
    await upButtons[0].trigger("click");
    expect(w.emitted("upMove")?.[0]).toEqual([5, -1]);
  });

  it("pages all songs, puts list actions in the table header, and resets on search", async () => {
    const w = mountPanel();
    await w
      .findAll("button")
      .find((b) => b.text() === "全部歌曲")!
      .trigger("click");

    expect(w.find(".songs-head").exists()).toBe(true);
    expect(w.find(".songs-head").find('[aria-label="播放全部"]').exists()).toBe(true);
    expect(w.find(".songs-head").find('[aria-label="随机播放"]').exists()).toBe(true);
    expect(w.text()).toContain("共 12 首 · 第 1 / 3 页");

    await btnByLabel(w, "下一页").trigger("click");
    expect(w.text()).toContain("第 2 / 3 页");
    await btnByLabel(w, "下一页").trigger("click");
    expect(w.text()).toContain("第 3 / 3 页");
    expect(w.findAll('[aria-current="page"]').map((b) => b.text())).toContain("3");
    // last page holds the remaining two tracks only
    const shown = () => w.findAll("[data-song-row] b").map((b) => b.text());
    expect(shown()).toEqual(["song10", "song11"]);

    await w.find('input[aria-label="搜索歌曲"]').setValue("song1");
    expect(w.text()).not.toContain("第 3 / 3 页");
    expect(w.text()).not.toContain("下一页");
    expect(shown().length).toBe(3);
  });

  it("keeps progress but drops transport in the lyrics view", async () => {
    const w = mountPanel();
    await w.find("header button").trigger("click");
    expect(w.text()).toContain("返回列表");
    expect(w.find('input[aria-label="播放进度"]').exists()).toBe(true);
    expect(w.find('[aria-label="播放模式：随机播放"]').exists()).toBe(false);
  });

  it("fixes the panel size on desktop", () => {
    const w = mountPanel();
    const panelClass = w.find("[data-panel-class]").attributes("data-panel-class") || "";
    expect(panelClass).toContain("sm:h-[40rem]");
    expect(panelClass).toContain("sm:max-h-[92vh]");
  });

  it("shows covers in queue rows and falls back to a local cover or nothing", () => {
    const w = mountPanel({
      musicMeta: {
        [upNext[0]]: { coverUrl: "https://example.com/q.jpg" },
        [upNext[1]]: { embeddedCover: true },
      },
    });
    const imgs = queueSection(w).findAll("img[data-cover]");
    expect(imgs.length).toBe(2);
    expect(imgs[0].attributes("src")).toContain("example.com/q.jpg");
    expect(imgs[1].attributes("src")).toContain("/api/music/cover?file=");
  });

  it("shows covers in song rows", async () => {
    const w = mountPanel({
      musicMeta: { [tracks[2]]: { coverUrl: "https://example.com/s.jpg" } },
    });
    await w
      .findAll("button")
      .find((b) => b.text() === "全部歌曲")!
      .trigger("click");
    const imgs = w.findAll("[data-song-row] img[data-cover]");
    expect(imgs.length).toBe(1);
    expect(imgs[0].attributes("src")).toContain("example.com/s.jpg");
  });
});
