// Completed music metadata stored server-side by the meta completion APIs
// (backend/handlers/music_meta.go), keyed by music file relative path.
export interface MusicMetaEntry {
  title?: string;
  artist?: string;
  album?: string;
  year?: string;
  genre?: string;
  isrc?: string;
  mbid?: string;
  releaseMbid?: string;
  coverUrl?: string;
  embeddedCover?: boolean;
  durationSec?: number;
}

export type MusicMetaMap = Record<string, MusicMetaEntry>;

export interface MusicMetaCandidate {
  mbid: string;
  title: string;
  artist: string;
  album?: string;
  date?: string;
  releaseMbid?: string;
  durationSec?: number;
  score: number;
}

const MOUNT_UUID_RE =
  /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;

/**
 * Non-builtin music mounts key files as "<mountUUID>:<relativePath>" (see
 * musicMountKey in backend/handlers/music_mounts.go). Display code must show
 * only the relative part; the prefix is an internal store key, not a title.
 * Only UUID-shaped prefixes are stripped so legitimate filenames containing
 * a colon ("Live: At Wembley.mp3") stay untouched.
 */
export const stripMusicMountPrefix = (p: string): string => {
  const idx = p.indexOf(":");
  if (idx <= 0) return p;
  const prefix = p.slice(0, idx);
  if (prefix.includes("/") || !MOUNT_UUID_RE.test(prefix)) return p;
  return p.slice(idx + 1);
};

export const musicMountIdFromKey = (p: string): string | undefined => {
  const idx = p.indexOf(":");
  if (idx <= 0) return undefined;
  const prefix = p.slice(0, idx);
  return !prefix.includes("/") && MOUNT_UUID_RE.test(prefix) ? prefix : undefined;
};

/** Basename shown in lists: relative path without any mount prefix. */
export const musicDisplayName = (p: string): string => {
  const rel = stripMusicMountPrefix(p);
  return rel.split("/").pop() || rel;
};

/**
 * Stream URL for a mount-qualified store key, for tracks that lost their
 * streamUrl (persisted playlists). Returns undefined for builtin files,
 * which keep using the /music static route.
 */
export const buildMusicStreamUrl = (key: string, mountId?: string): string | undefined => {
  const parsed = musicMountIdFromKey(key);
  const mid = mountId || parsed;
  if (!mid) return undefined;
  const rel = key.startsWith(`${mid}:`) ? key.slice(mid.length + 1) : stripMusicMountPrefix(key);
  if (!rel) return undefined;
  return `/api/music/file?mount=${encodeURIComponent(mid)}&path=${encodeURIComponent(rel)}`;
};
