import { useState } from "react";
import { useAuth } from "@clerk/clerk-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { createSource, fetchNoteSources, setNoteSources } from "../api/api";

type Props = {
  noteId: number;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

function Form({ noteId, onOpenChange }: Omit<Props, "open">) {
  const { getToken, isLoaded, userId } = useAuth();
  const queryClient = useQueryClient();
  const { data: sources = [], isLoading } = useQuery({
    queryKey: ["note-sources", noteId, userId],
    queryFn: async () => fetchNoteSources(noteId, await getToken()),
    enabled: isLoaded,
  });

  // null until the user changes something; then the ticked ids
  const [picked, setPicked] = useState<Set<number> | null>(null);
  const [newName, setNewName] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const selected =
    picked ?? new Set(sources.filter((s) => s.selected).map((s) => s.id));

  const toggle = (id: number) => {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setPicked(next);
  };

  const save = async () => {
    setSaving(true);
    setError(null);
    try {
      const token = await getToken();
      const ids = [...selected];
      const name = newName.trim();
      if (name) ids.push((await createSource(name, token)).id);
      await setNoteSources(noteId, ids, token);
      queryClient.invalidateQueries({ queryKey: ["notes"] });
      queryClient.invalidateQueries({ queryKey: ["public-sources"] });
      queryClient.invalidateQueries({ queryKey: ["note-sources"] });
      onOpenChange(false);
    } catch {
      setError("Could not save. Try again.");
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>Add to source</DialogTitle>
        <DialogDescription>
          Notes you add stay hidden until you publish the source. Once it is
          published, anyone can read them, including people who are not signed
          in.
        </DialogDescription>
      </DialogHeader>

      <div className="flex flex-col gap-2">
        {isLoading ? (
          <p className="text-sm text-muted-foreground">Loading…</p>
        ) : sources.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            You have no sources yet. Create one below.
          </p>
        ) : (
          sources.map((s) => (
            <label key={s.id} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={selected.has(s.id)}
                onChange={() => toggle(s.id)}
              />
              {s.name}
            </label>
          ))
        )}
        <input
          type="text"
          aria-label="New source name"
          placeholder="New source name"
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          maxLength={100}
          className="mt-2 rounded-md border px-3 py-1.5 text-sm"
        />
        {error && <p className="text-sm text-destructive">{error}</p>}
      </div>

      <DialogFooter>
        <Button variant="ghost" onClick={() => onOpenChange(false)}>
          Cancel
        </Button>
        <Button onClick={save} disabled={saving}>
          Save
        </Button>
      </DialogFooter>
    </>
  );
}

export function AddToSourceDialog({ noteId, open, onOpenChange }: Props) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <Form noteId={noteId} onOpenChange={onOpenChange} />
      </DialogContent>
    </Dialog>
  );
}
