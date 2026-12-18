import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useAuth } from "@clerk/clerk-react";
import { useSearchParams } from "react-router-dom";
import { deleteSource, fetchPermissions, fetchPublicSources, publishSource, unpublishSource } from "./api";

export function useSelectedSources() {
  const [searchParams, setSearchParams] = useSearchParams();
  const sourceIds = [...new Set(
    (searchParams.get("source") ?? "")
      .split(",")
      .map(Number)
      .filter((n) => Number.isInteger(n) && n > 0),
  )];
  // with nothing selected there is nothing to restrict to
  const onlySources = searchParams.get("only") === "sources" && sourceIds.length > 0;

  const update = (ids: number[], only: boolean) => {
    setSearchParams((prev) => {
      const next = new URLSearchParams(prev);
      if (ids.length) {
        next.set("source", ids.join(","));
        if (only) next.set("only", "sources");
        else next.delete("only");
      } else {
        next.delete("source");
        next.delete("only");
      }
      return next;
    }, { replace: true });
  };

  // add or remove one source, keeping the "my notes" setting
  const toggleSource = (id: number) =>
    update(
      sourceIds.includes(id) ? sourceIds.filter((s) => s !== id) : [...sourceIds, id],
      onlySources,
    );

  // sidebar click: show just this source (clicking it again leaves it selected)
  const selectOnly = (id: number) => update([id], true);

  // review page: add a source and keep the others; adding it again changes nothing
  const addSource = (id: number) => {
    if (!sourceIds.includes(id)) update([...sourceIds, id], onlySources);
  };

  const setOnlySources = (only: boolean) => update(sourceIds, only);

  return { sourceIds, onlySources, toggleSource, selectOnly, addSource, setOnlySources };
}

export function withSources(path: string, ids: number[], only = false) {
  if (!ids.length) return path;
  const [base, qs] = path.split("?");
  const params = new URLSearchParams(qs);
  params.set("source", ids.join(","));
  if (only) params.set("only", "sources");
  return `${base}?${params}`;
}

export function usePublicSources() {
  const { getToken, isLoaded, userId } = useAuth();
  return useQuery({
    queryKey: ["public-sources", userId],
    queryFn: async () => fetchPublicSources(await getToken()),
    enabled: isLoaded,
  });
}

export function useCanPublish() {
  const { getToken, isLoaded, isSignedIn, userId } = useAuth();
  return useQuery({
    queryKey: ["permissions", userId],
    queryFn: async () => fetchPermissions(await getToken()),
    enabled: isLoaded && !!isSignedIn,
  });
}

function useSourceMutation(call: (id: number, token: string | null) => Promise<unknown>) {
  const { getToken } = useAuth();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (sourceId: number) => call(sourceId, await getToken()),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["public-sources"] });
      queryClient.invalidateQueries({ queryKey: ["notes"] });
    },
  });
}

export const usePublishSource = () => useSourceMutation(publishSource);
export const useUnpublishSource = () => useSourceMutation(unpublishSource);
export const useDeleteSource = () => useSourceMutation(deleteSource);