import { useState } from "react";
import {
  ChevronLeft,
  ChevronRight,
  ChevronDown,
  LogIn,
  History,
  Bookmark,
  X,
  Upload,
  BookOpen,
  Send,
  EyeOff,
  Globe,
} from "lucide-react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import {
  SignedIn,
  SignedOut,
  SignInButton,
  UserButton,
} from "@clerk/clerk-react";
import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useBooks, dtoToBookRange, type BookInfo } from "@/features/scripture";
import {
  useReviewSession,
  useDeleteSession,
  useSessionBookmarks,
  useSessionHistory,
  type ReviewSession,
} from "@/features/review";
import {
  useSelectedSources,
  usePublicSources,
  useCanPublish,
  usePublishSource,
  useUnpublishSource,
  withSources,
  type PublicSource,
} from "@/features/sources";

function sessionLabel(session: ReviewSession, books: BookInfo[]): string {
  return session.ranges
    .map((dto) => {
      const book = books.find((b) => b.id === dto.startBookId)?.book ?? "";
      return dto.startChapter === dto.endChapter
        ? `${book} ${dto.startChapter}`
        : `${book} ${dto.startChapter}\u2013${dto.endChapter}`;
    })
    .join(", ");
}

function DropdownSection({
  label,
  icon,
  items,
  books,
  open,
  sidebarOpen,
  onToggle,
  onSelect,
  onDelete,
}: {
  label: string;
  icon: React.ReactNode;
  items: ReviewSession[];
  books: BookInfo[];
  open: boolean;
  sidebarOpen: boolean;
  onToggle: () => void;
  onSelect: (item: ReviewSession) => void;
  onDelete: (item: ReviewSession) => void;
}) {
  const safeItems = items ?? [];
  if (!sidebarOpen) {
    // collapsed sidebar — just show the icon, no dropdown
    return (
      <button
        type="button"
        className="flex items-center justify-center rounded-md p-2 hover:bg-muted"
        aria-label={label}
      >
        {icon}
      </button>
    );
  }

  return (
    <div className="flex flex-col">
      <button
        type="button"
        onClick={onToggle}
        className="flex items-center gap-2 rounded-md px-3 py-2 text-sm hover:bg-muted text-muted-foreground"
      >
        <ChevronDown
          size={14}
          className={`shrink-0 transition-transform ${open ? "" : "-rotate-90"}`}
        />
        <span className="font-medium">{label}</span>
      </button>

      {open && (
        <div className="ml-2 flex flex-col border-l pl-3">
          {safeItems.length === 0 ? (
            <p className="px-2 py-1.5 text-xs text-muted-foreground">
              Nothing yet
            </p>
          ) : (
            safeItems.map((item) => (
              <div
                key={item.id}
                className="group flex items-center gap-1 rounded-md hover:bg-muted"
              >
                <button
                  type="button"
                  onClick={() => onSelect(item)}
                  className="flex-1 truncate px-2 py-1.5 text-left text-sm"
                >
                  {sessionLabel(item, books)}
                </button>
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    onDelete(item);
                  }}
                  className="mr-1 rounded p-1 text-muted-foreground opacity-0 group-hover:opacity-100 hover:bg-accent/20 hover:text-foreground"
                  aria-label="Delete"
                >
                  <X size={14} />
                </button>
              </div>
            ))
          )}
        </div>
      )}
    </div>
  );
}

export function Sidebar() {
  const [open, setOpen] = useState(true);
  const [historyOpen, setHistoryOpen] = useState(true);
  const [bookmarksOpen, setBookmarksOpen] = useState(false);

  const { data: historyData } = useSessionHistory();
  const { data: bookmarksData } = useSessionBookmarks();
  const history = historyData ?? [];
  const bookmarks = bookmarksData ?? [];
  const { data: books = [] } = useBooks();
  const { loadRanges } = useReviewSession();
  const { mutate: deleteSession } = useDeleteSession();

  const navigate = useNavigate();
  const location = useLocation();

  const [sourcesOpen, setSourcesOpen] = useState(true);
  const { sourceIds, onlySources, selectOnly } = useSelectedSources();
  const { data: sources = [] } = usePublicSources();

  const { data: permissions } = useCanPublish();
  const canPublish = permissions?.canPublish === true;
  const { mutate: publish } = usePublishSource();
  const { mutate: unpublish } = useUnpublishSource();

  const handleSelect = (session: ReviewSession) => {
    const bookRanges = session.ranges.map((dto, i) =>
      dtoToBookRange(dto, books, i + 1),
    );
    loadRanges(bookRanges);
    if (location.pathname !== "/") {
      navigate(withSources("/", sourceIds, onlySources));
    }
  };

  const handleDelete = (session: ReviewSession) => {
    deleteSession(session.id);
  };

  const handlePublish = (s: PublicSource) => {
    const n = s.pendingCount;
    const notes = `${n} note${n === 1 ? "" : "s"}`;
    if (
      window.confirm(
        `Publish ${notes} in "${s.name}"? Anyone, including people who are not signed in, will be able to read ${n === 1 ? "it" : "them"}.`,
      )
    ) {
      publish(s.id);
    }
  };

  return (
    <TooltipProvider delay={0}>
      <div
        className={`flex h-screen flex-col border-r bg-background transition-all duration-300 ${
          open ? "w-56" : "w-16"
        }`}
      >
        <div className="flex items-center justify-between p-2">
          {open ? (
            <Link
              to={withSources("/", sourceIds, onlySources)}
              className="flex items-center gap-2 px-2 font-semibold hover:opacity-80"
            >
              <img src="/favicon.svg" alt="" className="size-6 shrink-0" />
              BibleReview
            </Link>
          ) : null}
          <Button variant="ghost" size="icon" onClick={() => setOpen(!open)}>
            {open ? <ChevronLeft size={18} /> : <ChevronRight size={18} />}
          </Button>
        </div>

        <div className="flex flex-col gap-1 p-2 overflow-y-auto">
          <SignedIn>
            {/* Prominent, elevated position */}
            {open ? (
              <Link
                to="/notes"
                className="flex items-center gap-3 rounded-md bg-primary text-primary-foreground px-3 py-2.5 text-sm font-medium hover:bg-primary/90 mb-2"
              >
                <Upload size={18} className="shrink-0" />
                <span>Upload notes</span>
              </Link>
            ) : (
              <Tooltip>
                <TooltipTrigger
                  render={
                    <Link
                      to="/notes"
                      className="flex items-center justify-center rounded-md bg-primary text-primary-foreground p-2.5 hover:bg-primary/90 mb-2"
                    >
                      <Upload size={18} />
                    </Link>
                  }
                />
                <TooltipContent side="right">Upload notes</TooltipContent>
              </Tooltip>
            )}
            <DropdownSection
              label="Saved Sessions"
              icon={<Bookmark size={18} />}
              items={bookmarks}
              books={books}
              open={bookmarksOpen}
              sidebarOpen={open}
              onToggle={() => setBookmarksOpen((o) => !o)}
              onSelect={handleSelect}
              onDelete={handleDelete}
            />
            <DropdownSection
              label="Previous Sessions"
              icon={<History size={18} />}
              items={history}
              books={books}
              open={historyOpen}
              sidebarOpen={open}
              onToggle={() => setHistoryOpen((o) => !o)}
              onSelect={handleSelect}
              onDelete={handleDelete}
            />
          </SignedIn>
          {open && sources.length > 0 && (
            <div className="flex flex-col">
              <button
                type="button"
                onClick={() => setSourcesOpen((o) => !o)}
                aria-expanded={sourcesOpen}
                className="flex items-center gap-2 rounded-md px-3 py-2 text-sm hover:bg-muted text-muted-foreground"
              >
                <ChevronDown
                  size={14}
                  className={`shrink-0 transition-transform ${sourcesOpen ? "" : "-rotate-90"}`}
                />
                <span className="font-medium">Public notes</span>
              </button>

              {sourcesOpen && (
                <div className="ml-2 flex flex-col border-l pl-3">
                  {sources.map((s) => {
                    const selected = sourceIds.includes(s.id);
                    return (
                      <div
                        key={s.id}
                        className="flex items-center gap-1 rounded-md hover:bg-muted"
                      >
                        <button
                          type="button"
                          aria-pressed={selected}
                          onClick={() => selectOnly(s.id)}
                          className={`min-w-0 flex-1 truncate px-2 py-1.5 text-left text-sm`}
                        >
                          {s.name}
                          {s.status === "draft" && (
                            <span className="ml-2 text-xs text-muted-foreground">
                              Draft
                            </span>
                          )}
                        </button>

                        <div className="flex shrink-0 items-center">
                          <Link
                            to={withSources("/notes", [s.id], true)}
                            aria-label={`Browse ${s.name}`}
                            className="rounded p-1 text-muted-foreground hover:text-foreground"
                          >
                            <BookOpen size={14} />
                          </Link>
                          {s.owned && canPublish && s.pendingCount > 0 && (
                            <button
                              type="button"
                              aria-label={`Publish ${s.pendingCount} new note${s.pendingCount === 1 ? "" : "s"} in ${s.name}`}
                              onClick={() => handlePublish(s)}
                              className="rounded p-1 text-muted-foreground hover:text-foreground"
                            >
                              <Send size={14} />
                            </button>
                          )}
                          {s.owned && s.status === "published" && (
                            <button
                              type="button"
                              aria-label={`Unpublish ${s.name}`}
                              onClick={() => unpublish(s.id)}
                              className="rounded p-1 text-muted-foreground hover:text-foreground"
                            >
                              <EyeOff size={14} />
                            </button>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}
            </div>
          )}

          {!open && sources.length > 0 && (
            <button
              type="button"
              onClick={() => setOpen(true)}
              aria-label="Public notes"
              className="flex items-center justify-center rounded-md p-2 hover:bg-muted"
            >
              <Globe size={18} />
            </button>
          )}
        </div>

        <div className="flex-1" />

        <div className="border-t px-2 h-14 flex items-center">
          <SignedOut>
            <SignInButton mode="modal">
              <Button
                variant="ghost"
                className="w-full justify-start gap-3 px-3"
              >
                <LogIn size={18} className="shrink-0" />
                {open && <span>Log in</span>}
              </Button>
            </SignInButton>
          </SignedOut>
          <SignedIn>
            <UserButton />
          </SignedIn>
        </div>
      </div>
    </TooltipProvider>
  );
}
