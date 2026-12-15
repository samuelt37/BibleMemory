import { useEffect, useRef, useState } from "react";
import { ReviewCard } from "../components/ReviewCard";
import {
  RangeCard,
  useBooks,
  type BookRange,
  type ScriptureRangeDTO,
  type BookInfo,
  bookRangeToDTO,
  BookSelect,
} from "@/features/scripture";
import { Button } from "@/components/ui/button";
import { API_URL } from "@/constants/config";
import type { ReviewUnit, ReviewResult } from "../types";
import { useReviewSession } from "../context/ReviewSessionContext";
import { useSaveSession, useSessionHistory } from "../api/useSessions";
import { SignedOut, SignInButton, useUser, useAuth } from "@clerk/clerk-react";
import { BookOpen, Loader2, X } from "lucide-react";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { NoteView } from "@/features/notes/components/NoteView";
import { useNavigate } from "react-router-dom";
import { refColor } from "@/features/references/lib/refColors";
import type { NoteRef } from "@/features/references/types";
import { useQuery } from "@tanstack/react-query";
import { fetchNoteCountsByBook } from "@/features/notes/api/api";
import {
  useSelectedSources,
  usePublicSources,
  withSources,
} from "@/features/notes/api/useNotes";

function buildReviewUnits(ranges: BookRange[]): ReviewUnit[] {
  const units: ReviewUnit[] = [];
  const pos = (p: BookRange["start"]) =>
    `${p.book} ${p.chapter}${p.verse !== null ? `:${p.verse}` : ""}`;
  for (const r of ranges) {
    units.push({
      key: `range-${r.id}`,
      label:
        pos(r.start) === pos(r.end)
          ? pos(r.start)
          : `${pos(r.start)} \u2013 ${pos(r.end)}`,
      range: r,
    });
  }

  return units;
}

function rangesSignature(ranges: BookRange[]): string {
  return ranges
    .map(
      (r) =>
        `${r.start.bookId}:${r.start.chapter}:${r.start.verse ?? ""}-${r.end.bookId}:${r.end.chapter}:${r.end.verse ?? ""}`,
    )
    .sort()
    .join("|");
}

function sessionSignatureFromDTO(ranges: ScriptureRangeDTO[]): string {
  return ranges
    .map(
      (r) =>
        `${r.startBookId}:${r.startChapter}:${r.startVerse ?? ""}-${r.endBookId}:${r.endChapter}:${r.endVerse ?? ""}`,
    )
    .sort()
    .join("|");
}

function notesUrlForUnit(u: ReviewUnit, sourceIds: number[]) {
  const { start, end } = u.range;
  const params = new URLSearchParams({ book: String(start.bookId) });

  // only filter by chapter when the range stays inside one chapter
  if (start.bookId === end.bookId && start.chapter === end.chapter) {
    params.set("chapter", String(start.chapter));
  }

  return withSources(`/notes?${params.toString()}`, sourceIds);
}

export function ReviewPage() {
  const { data: books = [], isPending, isError } = useBooks();
  const navigate = useNavigate();

  const {
    ranges,
    setRanges,
    loadVersion,
    newRangeId,
    answers,
    setAnswers,
    results,
    setResults,
  } = useReviewSession();
  const { mutate: saveSession } = useSaveSession();
  const { data: history = [] } = useSessionHistory();
  const { isSignedIn } = useUser();
  const { getToken, isLoaded } = useAuth();
  const { sourceIds, toggleSource } = useSelectedSources();
  const { data: sources = [] } = usePublicSources();
  const [retryIn, setRetryIn] = useState(0);
  useEffect(() => {
    if (retryIn <= 0) return;
    const t = setTimeout(() => setRetryIn((s) => s - 1), 1000);
    return () => clearTimeout(t);
  }, [retryIn]);

  const reviewUnits = buildReviewUnits(ranges);

  const [isChecking, setIsChecking] = useState(false);

  const abortRef = useRef<AbortController | null>(null);
  useEffect(() => () => abortRef.current?.abort(), []);

  const liveKeysRef = useRef<Set<string>>(new Set());
  useEffect(() => {
    liveKeysRef.current = new Set(reviewUnits.map((u) => u.key));
  });

  useEffect(() => {
    if (reviewUnits.length === 0) abortRef.current?.abort();
  }, [reviewUnits.length]);

  const [openNote, setOpenNote] = useState<{
    note: NoteRef;
    colorIndex: number;
  } | null>(null);

  useEffect(() => {
    abortRef.current?.abort();
    setIsChecking(false);
    setOpenNote(null);
  }, [loadVersion]);

  const updateRange = (id: number, patch: Partial<BookRange>) => {
    abortRef.current?.abort();
    setRanges((prev) =>
      prev.map((r) => (r.id === id ? { ...r, ...patch } : r)),
    );
    setResults((prev) => {
      const { [`range-${id}`]: _removed, ...rest } = prev;
      return rest;
    });
  };

  const removeRange = (id: number) => {
    setRanges((prev) => prev.filter((r) => r.id !== id));
    const key = `range-${id}`;
    const without = <T,>(prev: Record<string, T>) => {
      const next = { ...prev };
      delete next[key];
      return next;
    };
    setAnswers(without);
    setResults(without);
  };

  const addRange = (book: BookInfo) => {
    const id = newRangeId();
    const pos = { book: book.book, bookId: book.id, chapter: 1, verse: null };
    setRanges((prev) => [
      ...prev,
      {
        id,
        start: { ...pos },
        end: { ...pos, chapter: book.chapters },
      },
    ]);
  };

  const { data: noteCounts } = useQuery({
    queryKey: ["note-counts-by-book"],
    queryFn: async () => fetchNoteCountsByBook(await getToken()),
    enabled: !!isSignedIn,
  });

  async function handleCheckAll() {
    if (reviewUnits.length === 0) return;

    abortRef.current?.abort(); // a newer check replaces an older one
    const controller = new AbortController();
    abortRef.current = controller;
    setIsChecking(true);

    try {
      if (isSignedIn) {
        const signature = rangesSignature(ranges);
        const duplicate = history.find(
          (session) => sessionSignatureFromDTO(session.ranges) === signature,
        );

        if (!duplicate) {
          saveSession(ranges.map(bookRangeToDTO));
        }
      }

      const scriptureRanges = reviewUnits.map((u) => ({
        start: {
          book: u.range.start.bookId,
          chapter: u.range.start.chapter,
          verse: u.range.start.verse,
        },
        end: {
          book: u.range.end.bookId,
          chapter: u.range.end.chapter,
          verse: u.range.end.verse,
        },
      }));

      const answersList = reviewUnits.map((u) => answers[u.key] ?? "");

      const token = isSignedIn ? await getToken() : null;
      const headers: Record<string, string> = {
        "Content-Type": "application/json",
      };
      if (token) {
        headers["Authorization"] = `Bearer ${token}`;
      }

      const res = await fetch(`${API_URL}/check`, {
        method: "POST",
        headers,
        body: JSON.stringify({
          scripture: { translation: "KJV", ranges: scriptureRanges },
          answers: answersList,
          sourceIds,
        }),
        signal: controller.signal,
      });

      if (res.status === 429) {
        setRetryIn(Number(res.headers.get("Retry-After")) || 10);
        return;
      }

      if (!res.ok) {
        console.error("Check failed:", res.status);
        return;
      }

      const resultsList: ReviewResult[] = await res.json();

      const resultsByUnit: Record<string, ReviewResult> = {};
      reviewUnits.forEach((u, i) => {
        if (resultsList[i]) resultsByUnit[u.key] = resultsList[i];
      });

      setResults((prev) => {
        const next = { ...prev };
        for (const [key, value] of Object.entries(resultsByUnit)) {
          if (liveKeysRef.current.has(key)) next[key] = value; // skip closed cards
        }
        return next;
      });
    } catch (e) {
      if ((e as Error).name === "AbortError") return; // cancelled on purpose
      console.error("Check failed:", e);
    } finally {
      if (abortRef.current === controller) setIsChecking(false);
    }
  }

  return (
    <div className="flex flex-1 flex-col min-h-0">
      <div className="flex-1 overflow-y-auto p-6 flex flex-col gap-4">
        <div className="flex flex-row flex-wrap gap-3 items-start">
          {ranges.map((r) => (
            <RangeCard
              key={r.id}
              range={r}
              books={books}
              onUpdate={updateRange}
              onRemove={removeRange}
            />
          ))}
          {sources
            .filter((s) => sourceIds.includes(s.id))
            .map((s) => (
              <div
                key={s.id}
                className="h-10 flex items-center gap-2 rounded-lg border border-primary bg-primary/10 px-3 text-sm"
              >
                {s.name}
                <button
                  type="button"
                  onClick={() => toggleSource(s.id)}
                  aria-label={`Remove ${s.name}`}
                >
                  <X size={14} />
                </button>
              </div>
            ))}
          {isPending ? (
            <div className="h-10 flex items-center gap-2 rounded-lg border border-border px-4 text-sm text-muted-foreground">
              <span className="h-4 w-4 animate-spin rounded-full border-2 border-muted-foreground border-t-transparent" />
              Waking up server…
            </div>
          ) : isError ? (
            <div className="h-10 flex items-center rounded-lg border border-border px-4 text-sm text-destructive">
              Failed to load books
            </div>
          ) : (
            <BookSelect
              books={books}
              value={null}
              placeholder="+ Add"
              onChange={(b) => {
                if (b) addRange(b);
              }}
              noteCounts={noteCounts}
              className="appearance-none h-10 rounded-lg border border-border px-4 text-sm text-muted-foreground bg-transparent focus:outline-none focus:ring-2 focus:ring-ring cursor-pointer"
            />
          )}
        </div>

        {ranges.length === 0 ? (
          <div className="flex-1 flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
            <BookOpen
              size={32}
              className="text-muted-foreground"
              strokeWidth={1.5}
            />
            <div className="flex flex-col gap-1.5 max-w-sm">
              <p className="text-base font-semibold">
                Nothing to summarize yet
              </p>
              <p className="text-sm text-muted-foreground">
                Add a passage above to start reviewing your memory.
              </p>
            </div>
            <SignedOut>
              <p className="text-xs text-muted-foreground mt-2 pt-3 border-t max-w-sm">
                <SignInButton mode="modal">
                  <button
                    type="button"
                    className="font-semibold underline underline-offset-2 hover:text-foreground"
                  >
                    Log in
                  </button>
                </SignInButton>{" "}
                to upload your own notes and factor them into grading.
              </p>
            </SignedOut>
          </div>
        ) : (
          <div className="flex flex-col gap-4">
            {reviewUnits.map((u) => (
              <ReviewCard
                key={u.key}
                sectionTitle={u.label}
                value={answers[u.key] ?? ""}
                onChange={(value) =>
                  setAnswers((prev) => ({ ...prev, [u.key]: value }))
                }
                result={results[u.key]}
                onOpen={(note, colorIndex) => {
                  setOpenNote({ note, colorIndex });
                }}
                onViewAllNotes={() => navigate(notesUrlForUnit(u, sourceIds))}
              />
            ))}

            <Dialog
              open={openNote !== null}
              onOpenChange={(o) => !o && setOpenNote(null)}
            >
              <DialogContent className="max-h-[80vh] overflow-y-auto">
                <DialogTitle className="sr-only">Note</DialogTitle>
                {openNote && (
                  <NoteView
                    noteId={openNote.note.noteId}
                    highlight={openNote.note.noteQuote}
                    markClass={refColor(openNote.colorIndex).mark}
                  />
                )}
              </DialogContent>
            </Dialog>
          </div>
        )}
      </div>

      <div className="border-t bg-background px-6 h-14 flex items-center justify-end shrink-0">
        <Button
          onClick={handleCheckAll}
          disabled={isChecking || retryIn > 0 || !isLoaded}
        >
          {isChecking ? (
            <>
              <Loader2 size={16} className="mr-2 animate-spin" />
              Checking...
            </>
          ) : retryIn > 0 ? (
            `Try again in ${retryIn} seconds`
          ) : (
            "Check"
          )}
        </Button>
      </div>
    </div>
  );
}
