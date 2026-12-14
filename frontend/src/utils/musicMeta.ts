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
