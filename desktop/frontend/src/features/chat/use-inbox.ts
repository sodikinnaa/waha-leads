// Nomor yang tampil di Chat dan daftar chatnya, diperbarui berkala.

import { useCallback, useEffect, useMemo, useState } from "react";
import { api, errorText, type Account, type InboxChat } from "@/lib/api";
import { useGuard } from "@/lib/session";

const CHATS_EVERY = 30_000;

export function useInbox() {
  const guard = useGuard();
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const [filter, setFilter] = useState(""); // "" = semua nomor, selain itu "server/session"
  const [chats, setChats] = useState<InboxChat[]>([]);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    guard(api.InboxAccounts())
      .then((a) => setAccounts(a ?? []))
      .catch((e) => {
        setAccounts([]);
        setError(errorText(e));
      });
  }, [guard]);

  const [fServer, fSession] = useMemo(() => {
    if (!filter) return ["", ""];
    const i = filter.indexOf("/");
    return [filter.slice(0, i), filter.slice(i + 1)];
  }, [filter]);

  const load = useCallback(
    async (quiet = false) => {
      if (!quiet) setLoading(true);
      try {
        const r = await guard(api.InboxChats(fServer, fSession));
        setChats(r.chats ?? []);
        setWarnings(r.warnings ?? []);
        setError("");
      } catch (e) {
        setError(errorText(e));
      } finally {
        if (!quiet) setLoading(false);
      }
    },
    [guard, fServer, fSession],
  );

  // Daftar chat: muat saat nomor berganti, lalu perbarui berkala (tab terlihat saja).
  useEffect(() => {
    if (!accounts?.length) return;
    void load();
    const t = setInterval(() => {
      if (!document.hidden) void load(true);
    }, CHATS_EVERY);
    return () => clearInterval(t);
  }, [accounts, load]);

  const multi = !fSession && (accounts?.length ?? 0) > 1;

  return { accounts, filter, setFilter, multi, chats, setChats, warnings, error, loading, reload: () => void load() };
}
