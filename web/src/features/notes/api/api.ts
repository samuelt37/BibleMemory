import type { VerseRef, Chunk, DeletedRef } from "@/features/references";
import { apiFetch } from "@/lib/api";
import type { Note, NoteMedia, NoteSource, PublicSource, UserPermissions } from "../types";

export async function createChunk(
  noteId: number,
  content: string,
  refs: VerseRef[],
  token: string | null,
): Promise<Chunk> {
  const res = await apiFetch(`/notes/${noteId}/chunks`, token, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ content, refs }),
  });
  if (!res.ok) throw new Error("failed to create chunk");
  return res.json();
}

export async function deleteRef(
  noteId: number,
  ref: VerseRef,
  token: string | null,
): Promise<DeletedRef[]> {
  const { bookId, chapter, verseStart, endBookId, endChapter, verseEnd } = ref;
  const res = await apiFetch(`/notes/${noteId}/refs`, token, {
    method: "DELETE",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      bookId,
      chapter,
      verseStart,
      endBookId,
      endChapter,
      verseEnd,
    }),
  });
  if (!res.ok) throw new Error("failed to delete reference");
  return (await res.json()).deleted;
}

export async function fetchNoteCountsByBook(
  token: string | null,
): Promise<Record<number, number>> {
  const res = await apiFetch("/notes/counts-by-book", token);
  if (!res.ok) throw new Error("failed to load note counts");
  return res.json();
}

export async function fetchNoteMedia(
  noteId: number,
  token: string | null,
): Promise<NoteMedia | null> {
  const res = await apiFetch(`/public/notes/${noteId}/media`, token);
  if (res.status === 204) return null; // pdf, text, etc.
  if (!res.ok) throw new Error("failed to load media");
  return res.json();
}

export async function fetchPublicSources(token: string | null): Promise<PublicSource[]> {
  const res = await apiFetch("/public/sources", token);
  if (!res.ok) throw new Error("failed to load public sources");
  return res.json();
}

export async function fetchNotes(params: URLSearchParams, token: string | null): Promise<Note[]> {
  const qs = params.toString();
  const res = await apiFetch(`/public/notes${qs ? `?${qs}` : ""}`, token);
  if (!res.ok) throw new Error("Failed to fetch notes");
  return res.json();
}

export async function fetchNote(noteId: number, token: string | null) {
  const res = await apiFetch(`/public/notes/${noteId}`, token);
  if (!res.ok) throw new Error("Failed to fetch note");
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