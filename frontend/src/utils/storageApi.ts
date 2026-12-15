/**
 * Storage centre API client. Profiles are shared connections (local root or
 * S3 endpoint + credentials); mounts attach one component (gallery / books /
 * music) to a profile. Mirrors galleryApi conventions: bearer token from
 * localStorage, 204 becomes void, errors surface the backend message.
 */

export type StorageComponent = "gallery" | "books" | "music" | "transfer";

export interface StorageProfileRef {
  id: string;
  component: StorageComponent | string;
  name: string;
}

export interface StorageProfileView {
  id: string;
  name: string;
  type: "local" | "s3";
  root?: string;
  endpoint?: string;
  region?: string;
  accessKey?: string;
  pathStyle?: boolean;
  hasSecret?: boolean;
  note?: string;
  refCount: number;
  refs: StorageProfileRef[];
}

export interface StorageMountView {
  id: string;
  profileId: string;
  component: StorageComponent | string;
  name: string;
  subPath?: string;
  bucket?: string;
  prefix?: string;
  writeable?: boolean;
  recursive?: boolean;
  ignore?: string[];
  isDefault?: boolean;
  profileName: string;
  profileType: "local" | "s3";
  profileRoot?: string;
  profileEndpoint?: string;
}

export interface ProfilePayload {
  name: string;
  type: "local" | "s3";
  root?: string;
  endpoint?: string;
  region?: string;
  accessKey?: string;
  secret?: string;
  pathStyle?: boolean;
  note?: string;
}

export interface MountPayload {
  profileId: string;
  component: StorageComponent;
  name: string;
  subPath?: string;
  bucket?: string;
  prefix?: string;
  writeable?: boolean;
  recursive?: boolean;
  ignore?: string[];
  isDefault?: boolean;
}

export class StorageAuthError extends Error {
  constructor() {
    super("登录后查看存储中心");
    this.name = "StorageAuthError";
  }
}

const token = () => localStorage.getItem("flat-nas-token") || "";

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers || {});
  const bearer = token();
  if (bearer) headers.set("Authorization", `Bearer ${bearer}`);
  if (init.body && !(init.body instanceof FormData)) headers.set("Content-Type", "application/json");
  const res = await fetch(`/api/storage${path}`, { ...init, headers });
  if (res.status === 401) throw new StorageAuthError();
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const message = typeof data?.error === "string" ? data.error : `HTTP ${res.status}`;
    throw new Error(message);
  }
  return data as T;
}

export const storageApi = {
  profiles: () => request<{ profiles: StorageProfileView[] }>("/profiles"),
  createProfile: (payload: ProfilePayload) =>
    request<{ profile: StorageProfileView }>("/profiles", { method: "POST", body: JSON.stringify(payload) }),
  updateProfile: (id: string, payload: ProfilePayload) =>
    request<{ profile: StorageProfileView }>(`/profiles/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),
  deleteProfile: (id: string) =>
    request<void>(`/profiles/${encodeURIComponent(id)}`, { method: "DELETE" }),
  testProfile: (id: string) =>
    request<{ ok: boolean; latencyMs: number }>(`/profiles/${encodeURIComponent(id)}/test`, { method: "POST" }),
  mounts: (component?: StorageComponent | string) =>
    request<{ mounts: StorageMountView[] }>(component ? `/mounts?component=${encodeURIComponent(component)}` : "/mounts"),
  createMount: (payload: MountPayload) =>
    request<{ mount: StorageMountView }>("/mounts", { method: "POST", body: JSON.stringify(payload) }),
  updateMount: (id: string, payload: MountPayload) =>
    request<{ mount: StorageMountView }>(`/mounts/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(payload),
    }),
  deleteMount: (id: string) =>
    request<void>(`/mounts/${encodeURIComponent(id)}`, { method: "DELETE" }),
  testMount: (id: string) =>
    request<{ ok: boolean; latencyMs: number }>(`/mounts/${encodeURIComponent(id)}/test`, { method: "POST" }),
};

export const componentLabel = (component: string): string => {
  switch (component) {
    case "gallery":
      return "图库";
    case "books":
      return "书库";
    case "music":
      return "音乐";
    case "transfer":
      return "文件传输助手";
    default:
      return component;
  }
};
