import { useEffect, useState } from "react";
import { NativeSelect } from "@/components/ui/input";
import { api, type Account, type AccountFilter } from "./api";
import { useGuard } from "./session";
import { formatPhone } from "./utils";

/** Daftar nomor WA (sesi WAHA) untuk label dan pilihan. Gagal = daftar kosong. */
export function useAccounts() {
  const guard = useGuard();
  const [accounts, setAccounts] = useState<Account[]>([]);
  useEffect(() => {
    guard(api.Accounts())
      .then((a) => setAccounts((a ?? []).filter((x) => !x.error && x.session)))
      .catch(() => {});
  }, [guard]);
  return accounts;
}

/** Label nomor WA: nomor HP (dan nama profil) kalau dikenal, selain itu nama sesi. */
export function accountLabel(accounts: Account[], server: string, session: string): string {
  if (!session) return "";
  const a = accounts.find((x) => x.session === session && (!server || x.server === server));
  if (!a?.phone) return session;
  return formatPhone(a.phone) + (a.push_name ? ` · ${a.push_name}` : "");
}

export const ALL: AccountFilter = { server: "", session: "" };
const NONE = "-";

/** Dropdown filter: semua nomor, per nomor, atau yang belum dipegang. */
export function AccountFilterSelect({
  accounts,
  value,
  onChange,
  className,
}: {
  accounts: Account[];
  value: AccountFilter;
  onChange: (v: AccountFilter) => void;
  className?: string;
}) {
  const multiServer = new Set(accounts.map((a) => a.server)).size > 1;
  const key = value.session === NONE ? NONE : value.session ? `${value.server}/${value.session}` : "";
  return (
    <NativeSelect
      aria-label="Filter nomor WA"
      className={className}
      value={key}
      onChange={(e) => {
        const v = e.target.value;
        if (!v) return onChange(ALL);
        if (v === NONE) return onChange({ server: "", session: NONE });
        const i = v.indexOf("/");
        onChange({ server: v.slice(0, i), session: v.slice(i + 1) });
      }}
    >
      <option value="">Semua nomor WA</option>
      {accounts.map((a) => (
        <option key={a.server + "/" + a.session} value={`${a.server}/${a.session}`}>
          {accountLabel(accounts, a.server, a.session)}
          {multiServer ? ` (${a.server})` : a.phone ? ` (${a.session})` : ""}
        </option>
      ))}
      <option value={NONE}>Belum dipegang nomor</option>
    </NativeSelect>
  );
}
