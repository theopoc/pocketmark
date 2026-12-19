// Library auto-refresh while captures run. The server counts links whose
// capture is still `pending` or `processing` in `/api/stats`; once every
// capture is terminal (ready or failed) the library stops polling. Any later
// refresh, such as after a save, a re-capture or the tab becoming visible,
// schedules polling again when new work is pending. A capture waiting on a
// delayed automatic retry cannot change before `captureWait` seconds, so the
// next poll waits that long instead of refreshing an unchanged library.
export const CAPTURE_POLL_INTERVAL = 5000;

export function hasPendingCaptures(stats) {
  return Number(stats?.pending) > 0;
}

export function createCapturePolling({
  lifecycle,
  refresh,
  isHidden,
  interval = CAPTURE_POLL_INTERVAL,
}) {
  let timer = null;
  function stop() {
    if (timer === null) return;
    lifecycle.cancelTimeout(timer);
    timer = null;
  }
  function schedule(stats) {
    stop();
    if (!hasPendingCaptures(stats) || isHidden()) return false;
    timer = lifecycle.timeout(
      () => {
        timer = null;
        refresh();
      },
      Math.max(interval, Number(stats.captureWait) * 1000 || 0),
    );
    return true;
  }
  return {
    stop,
    // Called after every successful library load with that load's stats. A
    // failed load stops polling: its alert offers "Try again", and repeating
    // it on a timer would re-announce the alert and move focus.
    update: schedule,
    get active() {
      return timer !== null;
    },
  };
}
