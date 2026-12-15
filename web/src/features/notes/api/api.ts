import type { VerseRef, Chunk, DeletedRef } from "@/features/references";
import { apiFetch } from "@/lib/api";
import type { Note, NoteMedia, PublicSource } from "../types";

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