// Shared fetch layer: an in-memory cache so page navigation (Ingest <-> Pipeline
// <-> Story) re-renders instantly from cache while revalidating in the background,
// instead of flashing a loading state on every visit.
import { useCallback, useEffect, useState } from "react";

const cache = new Map();

export async function getJSON(url) {
  const res = await fetch(url);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `${res.status} ${res.statusText}`);
    err.data = data;
    throw err;
  }
  cache.set(url, data);
  return data;
}

async function sendJSON(method, url, body) {
  const res = await fetch(url, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body || {}),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `${res.status} ${res.statusText}`);
    err.data = data;
    throw err;
  }
  return data;
}

export function postJSON(url, body) {
  return sendJSON("POST", url, body);
}

export function putJSON(url, body) {
  return sendJSON("PUT", url, body);
}

export function deleteJSON(url) {
  return sendJSON("DELETE", url);
}

// invalidate drops one cached URL, or every cached URL starting with prefix
// when called with {prefix: true} — used after mutations so the next
// useJSON() render for an affected page fetches fresh data.
export function invalidate(urlOrPrefix, { prefix = false } = {}) {
  if (!prefix) {
    cache.delete(urlOrPrefix);
    return;
  }
  for (const key of cache.keys()) {
    if (key.startsWith(urlOrPrefix)) cache.delete(key);
  }
}

// useJSON renders cached data immediately (if present) and revalidates in the
// background; pass enabled=false to skip fetching (e.g. no vault selected yet).
export function useJSON(url, { enabled = true } = {}) {
  const [data, setData] = useState(() => (url ? cache.get(url) : undefined));
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(() => enabled && !!url && !cache.has(url));

  const reload = useCallback(async () => {
    if (!url) return;
    if (!cache.has(url)) setLoading(true);
    setError("");
    try {
      setData(await getJSON(url));
    } catch (e) {
      setError(String(e.message || e));
    } finally {
      setLoading(false);
    }
  }, [url]);

  useEffect(() => {
    if (!enabled || !url) return;
    setData(cache.get(url));
    reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [url, enabled]);

  return { data, error, loading, reload };
}
