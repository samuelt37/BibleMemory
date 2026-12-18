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
