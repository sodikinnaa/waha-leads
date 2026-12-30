// Halaman Chat ala WhatsApp Web: daftar chat di kiri, isi percakapan di
// kanan, panel leads bisa dibuka di sisi kanan. Pembagian komponennya
// mengikuti tata letak yuvraj24/WhatsApp-Clone (MIT): header daftar, kotak
// cari, item chat, header ruang chat, gelembung kiri/kanan, kotak ketik.
// Hanya nomor yang webhook sistem ini terpasang yang tampil.
// Bagian-bagiannya ada di features/chat; di sini hanya dirangkai.

import { useState } from "react";
import { DELETE_CHAT_INFO, DeleteDialog } from "@/components/delete-dialog";
import { LeadPanel } from "@/components/lead-panel";
import { SavedFilePicker } from "@/components/saved-files";
import { SendFileDialog } from "@/components/send-file";
import { ChatList } from "@/features/chat/chat-list";
import { ColdNotice } from "@/features/chat/cold-notice";
import { Composer } from "@/features/chat/composer";
import { EmptyRoom, NoAccounts } from "@/features/chat/empty-states";
import { chatKey, displayName, isGroup } from "@/features/chat/identity";
import { chatMarkdown } from "@/features/chat/markdown";
import { MessageList } from "@/features/chat/message-list";
import { RoomHeader } from "@/features/chat/room-header";
import { useDeepLink } from "@/features/chat/use-deep-link";
import { useInbox } from "@/features/chat/use-inbox";
import { useOutbox } from "@/features/chat/use-outbox";
import { useRoom } from "@/features/chat/use-room";
import { accountLabel } from "@/lib/accounts";
import { api, type InboxChat, type SendResult } from "@/lib/api";
import { useGuard } from "@/lib/session";

export function ChatPage({ onGoAccounts }: { onGoAccounts: () => void }) {
  const guard = useGuard();
  const inbox = useInbox();
  const { accounts, chats, setChats } = inbox;
  const [selected, setSelected] = useState<InboxChat | null>(null);
  const [panel, setPanel] = useState(true);
  const [deleting, setDeleting] = useState<InboxChat | null>(null);
  const room = useRoom(selected);
  const { lead } = room;
  const group = !!selected && isGroup(selected);
  const last = room.messages[room.messages.length - 1];

  const [chatCopied, setChatCopied] = useState("");
  async function copyChat(c: InboxChat) {
    const text = chatMarkdown(c, lead, room.messages);
    try {
      await navigator.clipboard.writeText(text);
      setChatCopied(room.key);
      setTimeout(() => setChatCopied(""), 2000);
    } catch {
      window.prompt("Salin isi chat ini:", text);
    }
  }

  // Data terbaru chat terpilih (nama, status leads) dari daftar.
  const sel = selected ? ([...chats, ...(inbox.groups ?? [])].find((c) => chatKey(c) === room.key) ?? selected) : null;

  const link = useDeepLink(accounts, selected, (c) => {
    inbox.setFilter("");
    setPanel(true);
    setSelected(c);
  });

  function openChat(c: InboxChat) {
    link.follow(c);
    setSelected(c);
    setPanel(true);
  }

  // Tampilkan kiriman di ruang chat dan daftar tanpa menunggu WAHA.
  function showSent(text: string, result?: SendResult) {
    const media = !!result?.file;
    const ts = Math.floor(Date.now() / 1000);
    room.stick.current = true;
    room.setMessages((ms) => [...ms, { id: "baru-" + ts, from_me: true, body: text, ts, has_media: media, file: result?.file }]);
    setChats((cs) =>
      cs
        .map((c) =>
          sel && chatKey(c) === room.key ? { ...c, last_body: text, last_from_me: true, last_at: ts, last_media: media } : c,
        )
        .sort((a, b) => b.last_at - a.last_at),
    );
    if (sel) setTimeout(() => void room.load(sel, true), 1500);
  }

  const out = useOutbox(group ? null : selected, room.key, showSent);

  if (accounts === null) {
    return <div className="p-6 text-ink-3">Memuat nomor WhatsApp…</div>;
  }
  if (!accounts.length) {
    return <NoAccounts error={inbox.error} onGoAccounts={onGoAccounts} />;
  }

  return (
    <div className="flex h-full min-h-0" onDragOver={out.onDragOver} onDrop={out.onDrop}>
      {/* Kiri: daftar chat */}
      <ChatList
        accounts={accounts}
        tab={inbox.tab}
        onTab={inbox.setTab}
        chats={chats}
        groups={inbox.groups}
        filter={inbox.filter}
        onFilter={(v) => {
          inbox.setFilter(v);
          setSelected(null);
        }}
        multi={inbox.multi}
        loading={inbox.loading}
        onReload={inbox.reload}
        error={inbox.error}
        warnings={inbox.warnings}
        needStore={inbox.needStore}
        activeKey={room.key}
        onOpen={openChat}
      />

      {/* Tengah: ruang chat */}
      <section
        className="relative flex min-w-0 flex-1 flex-col"
        onDragLeave={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node)) out.setDragging(false);
        }}
      >
        {out.dragging && sel && (
          <div className="pointer-events-none absolute inset-0 z-10 flex items-center justify-center border-2 border-dashed border-accent bg-accent-soft/80 text-accent">
            Lepas file untuk melampirkan (JPG, PNG, PDF)
          </div>
        )}
        {link.linkError && (
          <div role="alert" className="shrink-0 border-b border-l border-line bg-warn-soft px-4 py-1.5 text-sm text-warn">
            {link.linkError}
          </div>
        )}
        {!sel ? (
          <EmptyRoom count={accounts.length} />
        ) : (
          <>
            <RoomHeader
              chat={sel}
              lead={lead}
              accounts={accounts}
              copied={link.copied}
              onCopyLink={(id) => void link.copyLink(id)}
              chatCopied={chatCopied === room.key}
              onCopyChat={room.messages.length ? () => void copyChat(sel) : undefined}
              panelOpen={panel}
              onTogglePanel={() => setPanel((v) => !v)}
              loading={room.loading}
              onReload={() => void room.load(sel)}
              unanswered={last && !last.from_me ? last.id : ""}
              onAnswered={() => void room.load(sel, true)}
              onUseDraft={out.setDraft}
              onDelete={() => setDeleting(sel)}
            />
            <MessageList key={room.key} messages={room.messages} source={sel} contact={displayName(sel)} group={group} loading={room.loading} error={room.error} stick={room.stick} />
            {group && (
              <div className="shrink-0 border-t border-l border-line bg-paper px-4 py-3 text-center text-sm text-ink-3">
                Grup hanya bisa dibaca di sini.
              </div>
            )}
            {out.cold && (
              <ColdNotice preview={out.cold} sending={out.sending} onCancel={out.cancelCold} onConfirm={() => void out.sendCold()} />
            )}
            {out.error && (
              <div className="shrink-0 border-t border-l border-line bg-danger-soft px-4 py-1.5 text-sm text-danger">{out.error}</div>
            )}
            {!group && (
              <div className="border-l border-line">
                <Composer
                  text={out.draft}
                  setText={out.setDraft}
                  disabled={!!out.cold}
                  sending={out.sending}
                  onSend={() => void out.send()}
                  onFiles={out.pickFiles}
                  onSaved={out.openPicker}
                  // Isian {nama} dkk. dari leads chat ini; tanpa leads hanya nomornya.
                  fill={lead ?? { name: "", category: "", address: "", phone: sel.phone }}
                />
              </div>
            )}
          </>
        )}
      </section>

      <DeleteDialog
        open={!!deleting}
        title={`Hapus chat ${deleting ? displayName(deleting) : ""}?`}
        description={DELETE_CHAT_INFO}
        confirmLabel="Hapus chat"
        onClose={() => setDeleting(null)}
        onConfirm={async () => {
          if (!deleting) return;
          const key = chatKey(deleting);
          await guard(api.DeleteChat(deleting.server, deleting.session, deleting.chat_id));
          setChats((cs) => cs.filter((c) => chatKey(c) !== key));
          setSelected((s) => (s && chatKey(s) === key ? null : s));
        }}
      />

      {sel && out.picking && <SavedFilePicker onClose={out.closePicker} onPick={out.pickSaved} />}

      {sel && out.attach && (
        <SendFileDialog
          file={out.attach}
          initialCaption={out.draft.trim()}
          to={sel.chat_id}
          server={sel.server}
          session={sel.session}
          recipient={displayName(sel)}
          sender={accountLabel(accounts, sel.server, sel.session)}
          onClose={out.closeAttach}
          onSent={out.fileSent}
        />
      )}

      {/* Kanan: panel leads */}
      {sel && lead && panel && (
        <LeadPanel
          id={lead.id}
          accounts={accounts}
          inChat
          onClose={() => setPanel(false)}
          onDeleted={(id) => {
            room.setLead(null);
            setChats((cs) =>
              cs.map((c) =>
                c.lead_id === id ? { ...c, lead_id: undefined, lead_name: undefined, lead_status: undefined, lead_label: undefined } : c,
              ),
            );
            void room.load(sel, true);
          }}
          onChanged={(l) => {
            room.setLead(l);
            setChats((cs) =>
              cs.map((c) => (c.lead_id === l.id ? { ...c, lead_name: l.name, lead_status: l.status, lead_label: l.category } : c)),
            );
          }}
        />
      )}
    </div>
  );
}
