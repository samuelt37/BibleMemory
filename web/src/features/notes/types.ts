export type Note = {
  id: number;
  filename: string;
  sourceType: "file" | "text";
  mimeType?: string;
  fileSize?: number;
  status: "processing" | "ready" | "failed";
  createdAt: string;
  updatedAt: string;
  rawText?: string;
  sourceName?: string | null; // null = private
  readOnly?: boolean;
  pending?: boolean; // owner only: waiting to be published
};

export type NoteFilters = {
  q?: string;
  book?: string | null;
  chapter?: string | null;
};

export interface NoteMedia {
  type: "video" | "image";
  url: string;
}