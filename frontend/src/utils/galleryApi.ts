export interface GallerySource {
  id: string;
  name: string;
  type: "local" | "s3";
  root?: string;
  endpoint?: string;
  region?: string;
  bucket?: string;
  prefix?: string;
  pathStyle?: boolean;
  writeable?: boolean;
  recursive?: boolean;
  ignore?: string[];
  hasSecret?: boolean;
}

export interface GalleryTag {
  id: string;
  name: string;
  kind: "prefix" | "ext";
  value: string;
  carousel?: boolean;
}

export interface GalleryItem {
  key: string;
  name: string;
  size: number;
  mtime: string;
  kind: "photo" | "video" | "unsupported";
  sourceId?: string;
  sourceName?: string;
  w?: number;
  h?: number;
  thumb?: string;
  file?: string;
}

export interface GalleryListResult {
  source: GallerySource;
  items: GalleryItem[];
  total: number;
  offset: number;
  nextOffset: number;
}

export interface GallerySourcesResult {
  sources: GallerySource[];
  tags: GalleryTag[];
}

export class GalleryAuthError extends Error {
  constructor() {
    super("登录后查看图库");
    this.name = "GalleryAuthError";
  }
}

const token = () => localStorage.getItem("flat-nas-token") || "";

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers || {});
  const bearer = token();
  if (bearer) headers.set("Authorization", `Bearer ${bearer}`);
  if (init.body && !(init.body instanceof FormData)) headers.set("Content-Type", "application/json");
  const res = await fetch(`/api/gallery${path}`, { ...init, headers });
  if (res.status === 401) throw new GalleryAuthError();
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const message = typeof data?.error === "string" ? data.error : `HTTP ${res.status}`;
    throw new Error(message);
  }
  return data as T;
}

export const galleryApi = {
  sources: () => request<GallerySourcesResult>("/sources"),
  createSource: (payload: Partial<GallerySource> & { secret?: string }) =>
    request<{ source: GallerySource }>("/sources", { method: "POST", body: JSON.stringify(payload) }),
  updateSource: (id: string, payload: Partial<GallerySource> & { secret?: string }) =>
    request<{ source: GallerySource }>(`/sources/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),
  deleteSource: (id: string) =>
    request<void>(`/sources/${encodeURIComponent(id)}`, { method: "DELETE" }),
  testSource: (id: string) =>
    request<{ ok: boolean; latencyMs: number }>(`/sources/${encodeURIComponent(id)}/test`, {
      method: "POST",
    }),
  tags: () => request<{ tags: GalleryTag[] }>("/tags"),
  createTag: (payload: Partial<GalleryTag>) =>
    request<{ tag: GalleryTag }>("/tags", { method: "POST", body: JSON.stringify(payload) }),
  updateTag: (id: string, payload: Partial<GalleryTag>) =>
    request<{ tag: GalleryTag }>(`/tags/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),
  deleteTag: (id: string) => request<void>(`/tags/${encodeURIComponent(id)}`, { method: "DELETE" }),
  list: (params: {
    source: string;
    tag?: string;
    sort?: string;
    offset?: number;
    limit?: number;
  }) => {
    const q = new URLSearchParams();
    q.set("source", params.source);
    if (params.source) q.set("source", params.source);
    if (params.sort) q.set("sort", params.sort);
    if (params.offset) q.set("offset", String(params.offset));
    if (params.limit) q.set("limit", String(params.limit));
    return request<GalleryListResult>(`/list?${q.toString()}`);
  },
};

export function uploadGalleryFile(
  file: File,
  source: string,
  prefix: string,
  onProgress: (percent: number) => void,
): Promise<{ item: GalleryItem }> {
  return new Promise((resolve, reject) => {
    const form = new FormData();
    form.set("file", file);
    form.set("source", source);
    form.set("prefix", prefix);
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/gallery/upload");
    const bearer = token();
    if (bearer) xhr.setRequestHeader("Authorization", `Bearer ${bearer}`);
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) onProgress(Math.round((event.loaded / event.total) * 100));
    };
    xhr.onload = () => {
      let data: { item?: GalleryItem; error?: string } = {};
      try {
        data = JSON.parse(xhr.responseText || "{}");
      } catch {
        data = {};
      }
      if (xhr.status >= 200 && xhr.status < 300 && data.item) {
        onProgress(100);
        resolve({ item: data.item });
        return;
      }
      reject(new Error(data.error || `HTTP ${xhr.status}`));
    };
    xhr.onerror = () => reject(new Error("上传失败，网络错误"));
    xhr.send(form);
  });
}

export function formatBytes(bytes: number): string {
  if (!bytes) return "0 B";
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(1)} GB`;
  if (bytes >= 1024 ** 2) return `${(bytes / 1024 ** 2).toFixed(1)} MB`;
  return `${Math.max(1, Math.round(bytes / 1024))} KB`;
}

export function formatTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return new Intl.DateTimeFormat("zh-CN", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(d);
}
