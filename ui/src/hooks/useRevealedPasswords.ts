import { useCallback, useEffect, useRef, useState } from "react";

interface VersionedRecord {
  id: string;
  updated: string;
}

export const PASSWORD_VISIBLE_MS = 30000;

const useRevealedPasswords = () => {
  const [revealed, setRevealed] = useState<Record<string, { password: string; updated: string; expiresAt: number }>>({});
  const generation = useRef({ value: 0 });
  const requests = useRef(new Map<string, number>());
  const timers = useRef(new Map<string, ReturnType<typeof setTimeout>>());

  const clear = useCallback(() => {
    generation.current.value++;
    timers.current.forEach(clearTimeout);
    timers.current.clear();
    requests.current.clear();
    setRevealed({});
  }, []);

  const hide = useCallback((id: string) => {
    requests.current.set(id, (requests.current.get(id) ?? 0) + 1);
    clearTimeout(timers.current.get(id));
    timers.current.delete(id);
    setRevealed((previous) => {
      const next = { ...previous };
      delete next[id];
      return next;
    });
  }, []);

  const show = useCallback(
    async (record: VersionedRecord, readPassword: () => Promise<string>) => {
      const currentGeneration = generation.current.value;
      const ticket = (requests.current.get(record.id) ?? 0) + 1;
      requests.current.set(record.id, ticket);
      const password = await readPassword();
      if (generation.current.value !== currentGeneration || requests.current.get(record.id) !== ticket || document.hidden) return;
      clearTimeout(timers.current.get(record.id));
      setRevealed((previous) => ({ ...previous, [record.id]: { password, updated: record.updated, expiresAt: Date.now() + PASSWORD_VISIBLE_MS } }));
      timers.current.set(
        record.id,
        setTimeout(() => hide(record.id), PASSWORD_VISIBLE_MS)
      );
    },
    [hide]
  );

  useEffect(() => {
    const lifecycle = generation.current;
    const activeTimers = timers.current;
    const visibilityChanged = () => {
      if (document.hidden) clear();
    };
    window.addEventListener("blur", clear);
    document.addEventListener("visibilitychange", visibilityChanged);
    return () => {
      window.removeEventListener("blur", clear);
      document.removeEventListener("visibilitychange", visibilityChanged);
      lifecycle.value++;
      activeTimers.forEach(clearTimeout);
      activeTimers.clear();
    };
  }, [clear]);

  const get = (record: VersionedRecord) => {
    const value = revealed[record.id];
    return value?.updated === record.updated && value.expiresAt > Date.now() ? value.password : undefined;
  };
  return { get, show, hide, clear };
};

export default useRevealedPasswords;
