import { createContext, useCallback, useContext } from "react";
import { SESSION_EXPIRED, errorText } from "./api";

export const SessionContext = createContext<{ expire: () => void }>({ expire: () => {} });

/**
 * Membungkus pemanggilan API: kalau sesi login habis, kembali ke halaman login.
 * Error lain diteruskan sebagai teks yang bisa langsung ditampilkan.
 */
export function useGuard() {
  const { expire } = useContext(SessionContext);
  return useCallback(
    async <T,>(p: Promise<T>): Promise<T> => {
      try {
        return await p;
      } catch (e) {
        const msg = errorText(e);
        if (msg === SESSION_EXPIRED) {
          expire();
          throw "Sesi login habis, silakan masuk lagi.";
        }
        throw msg;
      }
    },
    [expire],
  );
}
