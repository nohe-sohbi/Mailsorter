import { useCallback, useEffect, useRef, useState } from "react";
import { aiService } from "../../services/api";

// Following an analysis run in the background ("Trier avec l'IA" on more than
// a few mails: POST /api/ai/analyze-async, then GET /api/ai/jobs/{id}) until
// it ends. `job` is what the progress bar shows, null when none is followed.
//
// Following stops after POLL_FAILURES_MAX failed reads in a row (onLost): the
// button used to stay on "Analyse..." and the page asked every 2.5 s forever
// when the server was down or the job gone. Leaving the page stops it too:
// the pending timer is cleared, and a read still in flight finds the page gone
// and schedules nothing.
export const POLL_FAILURES_MAX = 5;

// How long between two reads: while the job runs, and after a failed read.
export const POLL_RUNNING_MS = 1500;
export const POLL_RETRY_MS = 2500;

export default function useAnalysisJob({ onEnd, onLost }) {
  const [job, setJob] = useState(null);
  const timer = useRef(null);
  const stopped = useRef(false);
  const failures = useRef(0);
  // The latest callbacks, read when a read ends: a timer set by an earlier
  // render must not call that render's closures.
  const handlers = useRef({ onEnd, onLost });
  handlers.current = { onEnd, onLost };

  useEffect(() => {
    // Set again on mount: StrictMode mounts, unmounts and mounts again in
    // development, and a flag left from the first unmount stopped every read.
    stopped.current = false;
    return () => {
      stopped.current = true;
      clearTimeout(timer.current);
    };
  }, []);

  // What the bar shows between the click and the server's first answer.
  const start = useCallback((total) => {
    setJob({ status: "queued", processed: 0, total });
  }, []);

  const clear = useCallback(() => setJob(null), []);

  const follow = useCallback((jobId) => {
    failures.current = 0;
    const read = async () => {
      if (stopped.current) return;
      try {
        const { data } = await aiService.getJob(jobId);
        if (stopped.current) return;
        failures.current = 0;
        setJob(data);
        if (data.status === "done" || data.status === "error") {
          setJob(null);
          await handlers.current.onEnd(data);
          return;
        }
        timer.current = setTimeout(read, POLL_RUNNING_MS);
      } catch (err) {
        if (stopped.current) return;
        failures.current += 1;
        if (failures.current >= POLL_FAILURES_MAX) {
          failures.current = 0;
          setJob(null);
          handlers.current.onLost(err);
          return;
        }
        timer.current = setTimeout(read, POLL_RETRY_MS);
      }
    };
    read();
  }, []);

  return { job, start, clear, follow };
}
