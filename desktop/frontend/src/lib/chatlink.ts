// Link langsung ke ruang chat satu leads: <dashboard>/#chat/<id leads>.
// Bagian setelah # tidak dikirim ke server dan tetap ada saat harus login dulu.

export const chatHash = (leadId: number) => `#chat/${leadId}`;

export function leadFromHash(hash: string = location.hash): number | null {
  const m = /^#chat\/(\d+)$/.exec(hash);
  return m ? Number(m[1]) : null;
}

export const chatLink = (baseUrl: string, leadId: number) =>
  `${baseUrl.replace(/\/+$/, "")}/dashboard/${chatHash(leadId)}`;
