/**
 * Books component API client. Mirrors galleryApi conventions: bearer token from
 * localStorage, 401 becomes BooksAuthError so the widget can ask for a login.
 */

export interface BookSource {
  id: string;
  name: string;
  type: "local" | "s3";
  root?: string;
  endpoint?: string;
  region?: string;
  bucket?: string;
  prefix?: string;
  accessKey?: string;
  pathStyle?: boolean;
  writeable?: boolean;
  ignore?: string[];
  hasSecret?: boolean;
}

export interface BookChapter {
  title: string;
  level: number;
  href: string;
  index: number;
}

export type BookFormat = "epub" | "pdf" | "cbz" | "txt" | "fb2" | "mobi" | "other";

export interface Book {
  id: string;
  sourceId: string;
  sourceName: string;
  key: string;
  name: string;
  format: BookFormat;
  title: string;
  author?: string;
  series?: string;
  volume?: number;
  language?: string;
  size: number;
  mtime: string;
  cover?: boolean;
  coverV?: number;
  chapters?: BookChapter[];
  pageCount?: number;
  encrypted?: boolean;
  readable: boolean;
  note?: string;
}

export interface BookLinks {
  cover?: string;
  file: string;
  text?: string;
  chapters?: string[];
  pages?: string[];
}

export interface BookProgress {
  bookId: string;
  chapter: number;
  percent: number;
  offset?: number;
  locator?: string;
  updatedAt: string;
}

export interface BookEntry {
  book: Book;
  links: BookLinks;
  progress?: BookProgress;
}

export interface BooksStats {
  total: number;
  sizeBytes: number;
  byFormat: Record<string, number>;
  reading: number;
  finished: number;
  unread: number;
}

export interface ScanStats {
  running: boolean;
  scanned: number;
  added: number;
  updated: number;
  removed: number;
  errors: string[] | null;
  started?: string;
  finished?: string;
}

export interface BooksSettings {
  maxUploadMB: number;
  fontSize: number;
  lineHeight: number;
  resumeProgress: boolean;
  allowedUpload: boolean;
}

export interface BooksSummary {
  stats: BooksStats;
  current: BookEntry | Record<string, never>;
  shelf?: BookEntry[];
  recent: Book[];
  sources: BookSource[];
  scan: ScanStats;
  config: BooksSettings;
}

export interface BooksListResult {
  items: BookEntry[];
  total: number;
  offset: number;
  next: number;
  stats: BooksStats;
}

export class BooksAuthError extends Error {
  constructor() {
    super("登录后查看书库");
    this.name = "BooksAuthError";
  }
}

const token = () => localStorage.getItem("flat-nas-token") || "";

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers || {});
  const bearer = token();
  if (bearer) headers.set("Authorization", `Bearer ${bearer}`);
  if (init.body && !(init.body instanceof FormData)) headers.set("Content-Type", "application/json");
  const res = await fetch(`/api/books${path}`, { ...init, headers });
  if (res.status === 401) throw new BooksAuthError();
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const message = typeof data?.error === "string" ? data.error : `HTTP ${res.status}`;
    throw new Error(message);
  }
  return data as T;
}

export const booksApi = {
  summary: () => request<BooksSummary>("/summary"),
  list: (params: {
    query?: string;
    filter?: string;
    format?: string;
    offset?: number;
    limit?: number;
  }) => {
    const q = new URLSearchParams();
    if (params.query) q.set("query", params.query);
    if (params.filter) q.set("filter", params.filter);
    if (params.format) q.set("format", params.format);
    if (params.offset) q.set("offset", String(params.offset));
    if (params.limit) q.set("limit", String(params.limit));
    return request<BooksListResult>(`/list?${q.toString()}`);
  },
  get: (id: string) => request<BookEntry>(`/item/${encodeURIComponent(id)}`),
  saveProgress: (id: string, payload: { chapter: number; percent: number; offset?: number; locator?: string }) =>
    request<{ progress: BookProgress }>(`/item/${encodeURIComponent(id)}/progress`, {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  scanStart: () => request<{ started: boolean; scan: ScanStats }>("/scan", { method: "POST" }),
  scanStatus: () => request<{ scan: ScanStats }>("/scan"),
  sources: () => request<{ sources: BookSource[]; settings: BooksSettings }>("/sources"),
  createSource: (payload: Partial<BookSource> & { secret?: string }) =>
    request<{ source: BookSource }>("/sources", { method: "POST", body: JSON.stringify(payload) }),
  updateSource: (id: string, payload: Partial<BookSource> & { secret?: string }) =>
    request<{ source: BookSource }>(`/sources/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),
  deleteSource: (id: string) =>
    request<void>(`/sources/${encodeURIComponent(id)}`, { method: "DELETE" }),
  testSource: (id: string) =>
    request<{ ok: boolean; latencyMs: number }>(`/sources/${encodeURIComponent(id)}/test`, {
      method: "POST",
    }),
  updateSettings: (payload: Partial<BooksSettings>) =>
    request<{ settings: BooksSettings }>("/settings", {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),
  clearIndex: () => request<{ ok: boolean }>("/index/clear", { method: "POST" }),
};

export function uploadBook(file: File, onProgress: (percent: number) => void): Promise<{ name: string }> {
  return new Promise((resolve, reject) => {
    const form = new FormData();
    form.set("file", file);
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/books/upload");
    const bearer = token();
    if (bearer) xhr.setRequestHeader("Authorization", `Bearer ${bearer}`);
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) onProgress(Math.round((event.loaded / event.total) * 100));
    };
    xhr.onload = () => {
      let data: { name?: string; error?: string } = {};
      try {
        data = JSON.parse(xhr.responseText || "{}");
      } catch {
        data = {};
      }
      if (xhr.status >= 200 && xhr.status < 300 && data.name) {
        resolve({ name: data.name });
        return;
      }
      reject(new Error(data.error || `上传失败 (${xhr.status})`));
    };
    xhr.onerror = () => reject(new Error("网络错误"));
    xhr.send(form);
  });
}

export function formatBytes(bytes: number): string {
  if (!bytes) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value >= 10 || unit === 0 ? Math.round(value) : value.toFixed(1)} ${units[unit]}`;
}

export const FORMAT_LABEL: Record<string, string> = {
  epub: "EPUB",
  pdf: "PDF",
  cbz: "CBZ",
  txt: "TXT",
  fb2: "FB2",
  mobi: "MOBI",
  other: "其他",
};
