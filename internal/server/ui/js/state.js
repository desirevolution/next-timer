// Merge HTTP snapshots and live events. A write invalidates any read that
// started before it completed. For equal timestamps, prefer the live event.
export function createStateSync(request, render) {
  let pending = null, revision = 0, latest = -Infinity;

  function apply(state) {
    if (state.server_now_ms < latest) return;
    latest = state.server_now_ms;
    revision++;
    render(state);
  }

  function reload() {
    if (pending) return pending;
    const start = revision;
    const read = request('/state').then(state => {
      if (pending !== read) return;
      if (start === revision || state.server_now_ms > latest) apply(state);
    }).catch(error => {
      if (pending === read && start === revision) throw error;
    }).finally(() => {
      if (pending === read) pending = null;
    });
    pending = read;
    return read;
  }

  async function mutate(path, method, body) {
    const start = revision;
    const result = await request(path, method, body);
    pending = null;
    if (result && Array.isArray(result.timers) && Number.isFinite(result.server_now_ms)) {
      // Reordering and renaming return snapshots directly.
      if (start === revision || result.server_now_ms > latest) apply(result);
      else if (result.server_now_ms === latest) await reload().catch(console.warn);
    } else {
      // A failed refresh must not turn a successful POST into a failed start.
      await reload().catch(console.warn);
    }
    return result;
  }

  function reconnect() {
    pending = null;
    revision++;
    latest = -Infinity;
  }

  return {reload, mutate, apply, reconnect};
}
