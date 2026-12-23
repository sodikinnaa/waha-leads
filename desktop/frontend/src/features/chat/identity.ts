import type { InboxChat } from "@/lib/api";
import { formatPhone } from "@/lib/utils";

export const chatKey = (c: { server: string; session: string; chat_id: string }) => `${c.server}/${c.session}/${c.chat_id}`;
export const accKey = (a: { server: string; session: string }) => `${a.server}/${a.session}`;

export function displayName(c: Pick<InboxChat, "lead_name" | "name" | "phone">) {
  return c.lead_name || c.name || formatPhone(c.phone) || "Nomor tersembunyi";
}
