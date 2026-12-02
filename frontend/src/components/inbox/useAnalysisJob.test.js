import React, { act } from "react";
import { createRoot } from "react-dom/client";
import useAnalysisJob, {
  POLL_FAILURES_MAX,
  POLL_RETRY_MS,
  POLL_RUNNING_MS,
} from "./useAnalysisJob";
import { aiService } from "../../services/api";

// Following a background analysis: it ends on "done" or "error", it gives up
// after POLL_FAILURES_MAX failed reads in a row, and leaving the page stops
// it. The reads are the real hook's, against a mocked API and fake timers.

jest.mock("../../services/api", () => {
  const actual = jest.requireActual("../../services/api");
  return { ...actual, aiService: { ...actual.aiService, getJob: jest.fn() } };
});

globalThis.IS_REACT_ACT_ENVIRONMENT = true;

let container;
let root;
let hook;
const onEnd = jest.fn();
const onLost = jest.fn();

function Probe() {
  hook = useAnalysisJob({ onEnd, onLost });
  return null;
}

beforeEach(() => {
  jest.useFakeTimers();
  aiService.getJob.mockReset();
  onEnd.mockReset();
  onLost.mockReset();
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
  act(() => root.render(<Probe />));
});

afterEach(() => {
  act(() => root.unmount());
  container.remove();
  jest.useRealTimers();
});

// Lets the pending read settle, then moves the clock by ms.
const tick = async (ms) => {
  await act(async () => {});
  await act(async () => {
    jest.advanceTimersByTime(ms);
  });
  await act(async () => {});
};

test("follows the job until it is done, then hands its result over", async () => {
  aiService.getJob
    .mockResolvedValueOnce({ data: { status: "running", processed: 3, total: 12 } })
    .mockResolvedValueOnce({ data: { status: "done", processed: 12, total: 12, suggestionsCreated: 9 } });

  act(() => hook.start(12));
  expect(hook.job).toEqual({ status: "queued", processed: 0, total: 12 });

  act(() => hook.follow("job-1"));
  await act(async () => {});
  expect(hook.job).toMatchObject({ status: "running", processed: 3 });

  await tick(POLL_RUNNING_MS);
  expect(aiService.getJob).toHaveBeenCalledTimes(2);
  expect(onEnd).toHaveBeenCalledWith(expect.objectContaining({ status: "done", suggestionsCreated: 9 }));
  expect(hook.job).toBeNull();
  expect(onLost).not.toHaveBeenCalled();
});

test("an analysis that ends in an error is handed over the same way", async () => {
  aiService.getJob.mockResolvedValueOnce({
    data: { status: "error", error: "Analyse interrompue par un redémarrage du serveur. Relancez-la." },
  });
  act(() => hook.follow("job-1"));
  await act(async () => {});
  expect(onEnd).toHaveBeenCalledWith(expect.objectContaining({ status: "error" }));
  expect(hook.job).toBeNull();
});

test(`gives up after ${POLL_FAILURES_MAX} failed reads in a row, and asks no more`, async () => {
  aiService.getJob.mockRejectedValue(new Error("network"));
  act(() => hook.follow("job-1"));
  for (let i = 1; i < POLL_FAILURES_MAX; i++) {
    await tick(POLL_RETRY_MS);
  }
  await act(async () => {});
  expect(aiService.getJob).toHaveBeenCalledTimes(POLL_FAILURES_MAX);
  expect(onLost).toHaveBeenCalledTimes(1);
  expect(hook.job).toBeNull();

  await tick(POLL_RETRY_MS * 4);
  expect(aiService.getJob).toHaveBeenCalledTimes(POLL_FAILURES_MAX);
});

test("a read that works again resets the count of failures", async () => {
  const fail = () => Promise.reject(new Error("network"));
  aiService.getJob.mockImplementationOnce(fail);
  for (let i = 0; i < POLL_FAILURES_MAX - 2; i++) aiService.getJob.mockImplementationOnce(fail);
  aiService.getJob.mockResolvedValueOnce({ data: { status: "running", processed: 1, total: 12 } });
  for (let i = 0; i < POLL_FAILURES_MAX - 1; i++) aiService.getJob.mockImplementationOnce(fail);
  aiService.getJob.mockResolvedValueOnce({ data: { status: "done" } });

  act(() => hook.follow("job-1"));
  for (let i = 0; i < 2 * POLL_FAILURES_MAX + 2; i++) {
    await tick(POLL_RETRY_MS);
  }
  expect(onLost).not.toHaveBeenCalled();
  expect(onEnd).toHaveBeenCalledWith(expect.objectContaining({ status: "done" }));
});

test("leaving the page stops the following", async () => {
  aiService.getJob.mockResolvedValue({ data: { status: "running", processed: 1, total: 12 } });
  act(() => hook.follow("job-1"));
  await act(async () => {});
  expect(aiService.getJob).toHaveBeenCalledTimes(1);

  act(() => root.unmount());
  root = createRoot(container);
  await tick(POLL_RUNNING_MS * 5);
  expect(aiService.getJob).toHaveBeenCalledTimes(1);
  expect(onEnd).not.toHaveBeenCalled();
});

test("follows under StrictMode, which mounts the hook twice in development", async () => {
  act(() => root.unmount());
  root = createRoot(container);
  act(() =>
    root.render(
      <React.StrictMode>
        <Probe />
      </React.StrictMode>,
    ),
  );
  aiService.getJob.mockResolvedValueOnce({ data: { status: "done" } });
  act(() => hook.follow("job-1"));
  await act(async () => {});
  expect(aiService.getJob).toHaveBeenCalledTimes(1);
  expect(onEnd).toHaveBeenCalledWith(expect.objectContaining({ status: "done" }));
});
