import { ChevronDown } from "lucide-react";
import { useAuth } from "@clerk/clerk-react";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { usePublicSources, useSelectedSources } from "@/features/sources";

export function SourceFilter() {
  const { isSignedIn } = useAuth();
  const { data: sources = [] } = usePublicSources();
  const { sourceIds, onlySources, toggleSource, setOnlySources } =
    useSelectedSources();

  const names = sources
    .filter((s) => sourceIds.includes(s.id))
    .map((s) => s.name);
  const parts = [
    ...(isSignedIn && !onlySources ? ["My notes"] : []),
    ...(names.length > 2 ? [`${names.length} sources`] : names),
  ];
  const label = parts.join(" + ") || "Sources";

  return (
    <DropdownMenu>
      <DropdownMenuTrigger className="flex items-center gap-1 rounded-md border bg-background px-3 py-1.5 text-sm">
        {label}
        <ChevronDown size={14} />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-56">
        {isSignedIn && (
          <DropdownMenuCheckboxItem
            checked={!onlySources}
            disabled={sourceIds.length === 0}
            onCheckedChange={(checked) => setOnlySources(!checked)}
          >
            My notes
          </DropdownMenuCheckboxItem>
        )}
        {sources.length === 0 && (
          <p className="px-2 py-1.5 text-xs text-muted-foreground">
            No public sources yet
          </p>
        )}
        {sources.map((s) => (
          <DropdownMenuCheckboxItem
            key={s.id}
            checked={sourceIds.includes(s.id)}
            onCheckedChange={() => toggleSource(s.id)}
          >
            {s.name}
            {s.status === "draft" && (
              <span className="ml-2 text-xs text-muted-foreground">Draft</span>
            )}
          </DropdownMenuCheckboxItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
