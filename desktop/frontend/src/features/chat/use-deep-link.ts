// Link per leads (#chat/<id>): buka ruang chat dari link, jaga alamat browser,
// dan salin link.

import { useEffect, useState } from "react";
import { api, errorText, type Account, type InboxChat } from "@/lib/api";
import { chatHash, chatLink, leadFromHash } from "@/lib/chatlink";
import { useGuard } from "@/lib/session";

export function useDeepLink(accounts: Account[] | null, selected: InboxChat | null, open: (c: InboxChat) => void) {
  const guard = useGuard();
  // Leads yang diminta lewat link #chat/<id>.
  const [wanted, setWanted] = useState(() => leadFromHash());
  const [linkError, setLinkError] = useState("");
  const [copied, setCopied] = useState("");

  useEffect(() => {
    const onHash = () => setWanted(leadFromHash());
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  // Buka ruang chat lewat nomor yang memegang leads itu. Chatnya tidak harus
  // ada di daftar (yang hanya berisi chat terbaru).
  useEffect(() => {
    setLinkError("");
    if (!accounts?.length || !wanted || selected?.lead_id === wanted) return;
    let stale = false;
    guard(api.Lead(wanted))
      .then(({ lead: l }) => {
        if (stale) return;
        if (!l.wa_session) return setLinkError("Leads ini belum dipegang nomor mana pun, jadi belum ada ruang chatnya.");
        if (!accounts.some((a) => a.server === l.wa_server && a.session === l.wa_session))
          return setLinkError(`Nomor ${l.wa_session} tidak tampil di Chat: webhook-nya belum terpasang.`);
        open({
          server: l.wa_server,
          session: l.wa_session,
          chat_id: `${l.phone}@c.us`,
          name: l.name,
          phone: l.phone,
          last_body: "",
          last_from_me: false,
          last_at: 0,
          last_media: false,
          lead_id: l.id,
          lead_name: l.name,
          lead_status: l.status,
          lead_label: l.category,
        });
      })
      .catch((e) => {
        if (!stale) setLinkError(errorText(e));
      });
    return () => {
      stale = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [accounts, wanted, guard]);

  // Alamat di browser mengikuti chat yang dibuka, supaya bisa disalin.
  function follow(c: InboxChat) {
    const id = c.lead_id ?? null;
    history.replaceState(null, "", id ? chatHash(id) : location.pathname + location.search);
    setWanted(id);
    setLinkError("");
  }

  async function copyLink(leadId: number) {
    const { baseUrl } = await api.GetSettings();
    const url = chatLink(baseUrl, leadId);
    try {
      await navigator.clipboard.writeText(url);
      setCopied(url);
      setTimeout(() => setCopied(""), 2000);
    } catch {
      window.prompt("Salin link chat ini:", url);
    }
  }

  return { linkError, copied: !!copied, follow, copyLink };
}
