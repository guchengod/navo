import { describe, expect, it } from "vitest";
import {
  buildMusicStreamUrl,
  musicDisplayName,
  musicMountIdFromKey,
  stripMusicMountPrefix,
} from "./musicMeta";

const UUID = "002a0409-778d-4779-a28e-65aeca799f03";

describe("musicMeta mount-key helpers", () => {
  it("strips the mount UUID prefix from store keys", () => {
    expect(stripMusicMountPrefix(`${UUID}:驼铃.wav`)).toBe("驼铃.wav");
    expect(stripMusicMountPrefix(`${UUID}:sub/驼铃.wav`)).toBe("sub/驼铃.wav");
    expect(musicMountIdFromKey(`${UUID}:驼铃.wav`)).toBe(UUID);
  });

  it("leaves bare paths and legitimate colon filenames untouched", () => {
    expect(stripMusicMountPrefix("驼铃.wav")).toBe("驼铃.wav");
    expect(stripMusicMountPrefix("Live: At Wembley.mp3")).toBe("Live: At Wembley.mp3");
    expect(musicMountIdFromKey("驼铃.wav")).toBeUndefined();
  });

  it("shows only the basename in lists", () => {
    expect(musicDisplayName(`${UUID}:驼铃.wav`)).toBe("驼铃.wav");
    expect(musicDisplayName(`${UUID}:sub/驼铃.wav`)).toBe("驼铃.wav");
    expect(musicDisplayName("sub/驼铃.wav")).toBe("驼铃.wav");
  });

  it("builds mount stream URLs for qualified keys and explicit mount ids", () => {
    expect(buildMusicStreamUrl(`${UUID}:驼铃.wav`)).toBe(
      `/api/music/file?mount=${UUID}&path=${encodeURIComponent("驼铃.wav")}`,
    );
    expect(buildMusicStreamUrl("sub/驼铃.wav", UUID)).toBe(
      `/api/music/file?mount=${UUID}&path=${encodeURIComponent("sub/驼铃.wav")}`,
    );
    expect(buildMusicStreamUrl(`${UUID}:sub/驼铃.wav`, UUID)).toBe(
      `/api/music/file?mount=${UUID}&path=${encodeURIComponent("sub/驼铃.wav")}`,
    );
  });

  it("returns undefined for builtin files", () => {
    expect(buildMusicStreamUrl("驼铃.wav")).toBeUndefined();
    expect(buildMusicStreamUrl("sub/驼铃.wav")).toBeUndefined();
  });
});
