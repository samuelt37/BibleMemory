import { apiFetch } from "@/lib/api";
import type { NoteSource, PublicSource, UserPermissions } from "../types";

export async function fetchPublicSources(token: string | null): Promise<PublicSource[]> {
  const res = await apiFetch("/public/sources", token);
  if (!res.ok) throw new Error("failed to load public sources");
  return res.json();
}

export async function fetchPermissions(token: string | null): Promise<UserPermissions> {
  const res = await apiFetch("/me/permissions", token);
  return res.json();
}

export async function fetchNoteSources(noteId: number, token: string | null): Promise<NoteSource[]> {
  const res = await apiFetch(`/notes/${noteId}/sources`, token);
  return res.json();
}

export async function setNoteSources(noteId: number, sourceIds: number[], token: string | null): Promise<void> {
  await apiFetch(`/notes/${noteId}/sources`, token, {
    method: "PUT",
    body: JSON.stringify({ sourceIds }),
  });
}

export async function createSource(name: string, token: string | null): Promise<PublicSource> {
  const res = await apiFetch("/public/sources", token, {
    method: "POST",
    body: JSON.stringify({ name }),
  });
  return res.json();
}

export async function publishSource(sourceId: number, token: string | null): Promise<number> {
  const res = await apiFetch(`/public/sources/${sourceId}/publish`, token, { method: "POST" });
  return (await res.json()).published;
}

export async function unpublishSource(sourceId: number, token: string | null): Promise<void> {
  await apiFetch(`/public/sources/${sourceId}/unpublish`, token, { method: "POST" });
}

export async function deleteSource(sourceId: number, token: string | null): Promise<void> {
  await apiFetch(`/public/sources/${sourceId}`, token, { method: "DELETE" });
}