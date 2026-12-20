// Interval polling that pauses while the tab is hidden and stops for good on dispose (docs/ADMIN-DESIGN.md §10.4).

export interface Poller {
  /** Runs the task now and restarts the interval. */
  now(): void;
  stop(): void;
}

/**
 * Calls `task` every `intervalMs` while the document is visible. It never overlaps runs: the next tick is scheduled
 * after the previous task settles. Becoming visible again triggers an immediate run.
 */
export function poll(task: () => Promise<unknown> | void, intervalMs: number): Poller {
  let timer: ReturnType<typeof setTimeout> | null = null;
  let stopped = false;
  let running = false;

  const clear = (): void => {
    if (timer !== null) clearTimeout(timer);
    timer = null;
  };
  const schedule = (): void => {
    clear();
    if (stopped || document.hidden) return;
    timer = setTimeout(run, intervalMs);
  };
  async function run(): Promise<void> {
    timer = null;
    if (stopped || running || document.hidden) return;
    running = true;
    try {
      await task();
    } catch {
      // The task renders its own error state; polling keeps going.
    } finally {
      running = false;
      schedule();
    }
  }
  const onVisibility = (): void => {
    if (document.hidden) clear();
    else void run();
  };
  document.addEventListener("visibilitychange", onVisibility);
  schedule();

  return {
    now: () => {
      clear();
      void run();
    },
    stop: () => {
      stopped = true;
      clear();
      document.removeEventListener("visibilitychange", onVisibility);
    },
  };
}
