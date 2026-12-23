// Isi ruang chat yang sedang dibuka, diperbarui berkala.

import { useCallback, useEffect, useRef, useState } from "react";
import { api, errorText, type InboxChat, type InboxMessage, type Lead } from "@/lib/api";
import { useGuard } from "@/lib/session";
import { chatKey } from "./identity";

const ROOM_EVERY = 10_000;

export function useRoom(selected: InboxChat | null) {
  const guard = useGuard();
  const [messages, setMessages] = useState<InboxMessage[]>([]);
  const [lead, setLead] = useState<Lead | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const current = useRef("");
  const stick = useRef(true);

  const load = useCallback(
    async (c: InboxChat, quiet = false) => {
      const key = chatKey(c);
      if (!quiet) setLoading(true);
      try {
        const r = await guard(api.InboxMessages(c.server, c.session, c.chat_id));
        if (current.current !== key) return; // sudah pindah chat
        setMessages(r.messages ?? []);
        setLead(r.lead ?? null);
        setError("");
      } catch (e) {
        if (current.current === key) setError(errorText(e));
      } finally {
        if (current.current === key && !quiet) setLoading(false);
      }
    },
    [guard],
  );

  // Muat saat chat dipilih, lalu perbarui berkala.
  const key = selected ? chatKey(selected) : "";
  useEffect(() => {
    current.current = key;
    if (!selected) return;
    setMessages([]);
    setLead(null);
    setError("");
    stick.current = true;
    void load(selected);
    const t = setInterval(() => {
      if (!document.hidden) void load(selected, true);
    }, ROOM_EVERY);
    return () => clearInterval(t);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, load]);

  return { key, messages, setMessages, lead, setLead, error, loading, stick, load };
}
