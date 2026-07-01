import { useCallback, useEffect, useRef, useState } from "react";

interface PollingState<T> {
  data: T | null;
  error: string | null;
  loading: boolean; // true only on the very first load
  refreshing: boolean; // true during any refetch
  refresh: () => Promise<void>;
}

// usePolling fetches once on mount, then re-fetches every `intervalMs` while the
// tab is visible. It keeps the last good data during refreshes so the UI never
// flashes empty. Pass intervalMs = 0 to fetch once and not poll.
export function usePolling<T>(fetcher: () => Promise<T>, intervalMs = 5000): PollingState<T> {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const fetcherRef = useRef(fetcher);
  fetcherRef.current = fetcher;

  const refresh = useCallback(async () => {
    setRefreshing(true);
    try {
      const next = await fetcherRef.current();
      setData(next);
      setError(null);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Request failed");
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    let stopped = false;
    void refresh();
    if (intervalMs <= 0) return;

    const tick = () => {
      if (!stopped && document.visibilityState === "visible") void refresh();
    };
    const timer = window.setInterval(tick, intervalMs);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [refresh, intervalMs]);

  return { data, error, loading, refreshing, refresh };
}
