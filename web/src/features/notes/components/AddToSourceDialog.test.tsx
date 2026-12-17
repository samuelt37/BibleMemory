// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AddToSourceDialog } from "./AddToSourceDialog";

const api = vi.hoisted(() => ({
  fetchNoteSources: vi.fn(),
  setNoteSources: vi.fn(async () => {}),
  createSource: vi.fn(),
}));

vi.mock("../api/api", () => api);
vi.mock("@clerk/clerk-react", () => ({
  useAuth: () => ({
    getToken: async () => "tok",
    isLoaded: true,
    isSignedIn: true,
    userId: "u1",
  }),
}));

const onOpenChange = vi.fn();

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const renderDialog = (open = true) =>
  render(
    <QueryClientProvider client={new QueryClient()}>
      <AddToSourceDialog noteId={5} open={open} onOpenChange={onOpenChange} />
    </QueryClientProvider>,
  );

const save = () => screen.getByRole("button", { name: "Save" });

it("shows the user's sources with the current ones ticked", async () => {
  api.fetchNoteSources.mockResolvedValue([
    { id: 1, name: "jmac", selected: true },
    { id: 2, name: "piper", selected: false },
  ]);
  renderDialog();
  const jmac = (await screen.findByLabelText("jmac")) as HTMLInputElement;
  const piper = screen.getByLabelText("piper") as HTMLInputElement;
  expect(jmac.checked).toBe(true);
  expect(piper.checked).toBe(false);
  expect(api.fetchNoteSources).toHaveBeenCalledWith(5, "tok");
});

it("says that publishing the source is what makes the note public", async () => {
  api.fetchNoteSources.mockResolvedValue([]);
  renderDialog();
  expect(await screen.findByText(/anyone can read/i)).toBeTruthy();
});

it("does not load anything while closed", () => {
  renderDialog(false);
  expect(api.fetchNoteSources).not.toHaveBeenCalled();
});

it("saves exactly the ticked sources and closes", async () => {
  api.fetchNoteSources.mockResolvedValue([
    { id: 1, name: "jmac", selected: true },
    { id: 2, name: "piper", selected: false },
  ]);
  renderDialog();
  fireEvent.click(await screen.findByLabelText("piper"));
  fireEvent.click(screen.getByLabelText("jmac"));
  fireEvent.click(save());

  await waitFor(() =>
    expect(api.setNoteSources).toHaveBeenCalledWith(5, [2], "tok"),
  );
  await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
});

it("creates a new source and adds the note to it", async () => {
  api.fetchNoteSources.mockResolvedValue([
    { id: 1, name: "jmac", selected: true },
  ]);
  api.createSource.mockResolvedValue({
    id: 9,
    name: "Psalms",
    status: "draft",
    owned: true,
  });
  renderDialog();
  await screen.findByLabelText("jmac");
  fireEvent.change(screen.getByLabelText("New source name"), {
    target: { value: "  Psalms  " },
  });
  fireEvent.click(save());

  await waitFor(() =>
    expect(api.setNoteSources).toHaveBeenCalledWith(5, [1, 9], "tok"),
  );
  expect(api.createSource).toHaveBeenCalledWith("Psalms", "tok");
});

it("works for someone with no sources yet", async () => {
  api.fetchNoteSources.mockResolvedValue([]);
  api.createSource.mockResolvedValue({
    id: 3,
    name: "First",
    status: "draft",
    owned: true,
  });
  renderDialog();
  expect(await screen.findByText(/no sources yet/i)).toBeTruthy();
  fireEvent.change(screen.getByLabelText("New source name"), {
    target: { value: "First" },
  });
  fireEvent.click(save());
  await waitFor(() =>
    expect(api.setNoteSources).toHaveBeenCalledWith(5, [3], "tok"),
  );
});

it("shows the error and stays open when saving fails", async () => {
  api.fetchNoteSources.mockResolvedValue([
    { id: 1, name: "jmac", selected: false },
  ]);
  api.setNoteSources.mockRejectedValueOnce(new Error("forbidden"));
  renderDialog();
  fireEvent.click(await screen.findByLabelText("jmac"));
  fireEvent.click(save());

  expect(await screen.findByText(/could not save/i)).toBeTruthy();
  expect(onOpenChange).not.toHaveBeenCalledWith(false);
});
