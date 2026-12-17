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

export type PublicSource = {
  id: number;
  name: string;
  status: "draft" | "published"; // derived by the server
  owned: boolean;
  pendingCount: number;
};

export type NoteSource = {
  id: number;
  name: string;
  selected: boolean;
};

export type UserPermissions = {
  canPublish: boolean;
};