"""Tes interaksi tampilan aplikasi desktop, di mode contoh (data fiktif, tanpa backend).

Cara menjalankan (dari folder desktop/frontend):

    npm run build
    npx vite preview --port 4173 &
    pip install playwright && python -m playwright install chromium   # sekali saja
    python tests/ui_check.py                    # atau: UI_URL=http://localhost:5173 python tests/ui_check.py

Pakai Chrome yang sudah terpasang dengan CHROME_PATH=/usr/bin/google-chrome.
Tes ini benar-benar mengubah data (status, catatan, jadwal, sesi) lalu memeriksa
hasilnya di layar. Keluar dengan kode 1 kalau ada yang gagal.
"""

import os
import re
import sys
from datetime import datetime, timedelta
from zoneinfo import ZoneInfo

from playwright.sync_api import Page, expect, sync_playwright

URL = os.environ.get("UI_URL", "http://localhost:4173/")
CHROME = os.environ.get("CHROME_PATH")
WIB = ZoneInfo("Asia/Jakarta")
results: list[tuple[str, bool, str]] = []


def check(name: str, fn) -> None:
    try:
        fn()
        results.append((name, True, ""))
    except Exception as e:  # noqa: BLE001 - laporkan semua kegagalan, lanjut ke cek berikutnya
        results.append((name, False, str(e).splitlines()[0][:200]))


def tab(page: Page, label: str):
    return page.locator("main nav button").filter(has_text=re.compile(rf"^{label}\s*\d+$"))


def tab_count(page: Page, label: str) -> int:
    return int(re.search(r"(\d+)$", tab(page, label).inner_text().strip()).group(1))


def row(page: Page, name: str):
    return page.locator("tbody tr").filter(has_text=name)


def main() -> int:
    errors: list[str] = []
    with sync_playwright() as p:
        browser = p.chromium.launch(executable_path=CHROME) if CHROME else p.chromium.launch()
        page = browser.new_page(viewport={"width": 1280, "height": 800})
        page.on("pageerror", lambda e: errors.append(f"pageerror: {e}"))
        page.on("console", lambda m: m.type == "error" and errors.append(f"console: {m.text}"))
        page.goto(URL)

        # ---- Login ----
        def login():
            expect(page.locator("#pw")).to_be_visible()
            expect(page.get_by_role("button", name="Masuk")).to_be_disabled()
            page.fill("#pw", "contoh")
            page.get_by_role("button", name="Masuk").click()
            expect(page.get_by_role("heading", name="Follow up hari ini")).to_be_visible()

        check("login mode contoh", login)

        # ---- Leads: ubah status di panel ----
        def change_status():
            page.locator("aside nav").get_by_text("Leads", exact=True).click()
            expect(row(page, "Rumah Belajar Nusa")).to_have_count(1)
            belum, deal = tab_count(page, "Belum dichat"), tab_count(page, "Deal")
            row(page, "Rumah Belajar Nusa").click()
            expect(page.locator("aside").get_by_text("Rumah Belajar Nusa")).to_be_visible()
            page.select_option("#status", "deal")
            expect(row(page, "Rumah Belajar Nusa").locator("td").nth(2)).to_have_text("Deal")
            expect(tab(page, "Belum dichat")).to_have_text(re.compile(rf"{belum - 1}$"))
            expect(tab(page, "Deal")).to_have_text(re.compile(rf"{deal + 1}$"))

        check("ubah status: tabel dan angka tab ikut berubah", change_status)

        # ---- Catatan ----
        def save_note():
            today = datetime.now(WIB).strftime("%Y-%m-%d")
            save = page.get_by_role("button", name="Simpan catatan")
            expect(save).to_be_disabled()
            page.fill("#note", "minta demo hari Senin")
            save.click()
            notes = page.locator("aside ul li")
            expect(notes.first).to_contain_text(today)
            expect(notes.first).to_contain_text("minta demo hari Senin")
            expect(page.locator("#note")).to_have_value("")
            # Ctrl+Enter juga menyimpan; catatan terbaru tampil paling atas.
            page.fill("#note", "sudah kirim proposal")
            page.locator("#note").press("Control+Enter")
            expect(notes.first).to_contain_text("sudah kirim proposal")
            expect(notes).to_have_count(2)

        check("simpan catatan: muncul dengan tanggal, terbaru di atas", save_note)

        # ---- Jadwal follow up ----
        def followup_buttons():
            tomorrow = datetime.now(WIB) + timedelta(days=1)
            page.get_by_role("button", name="Besok").click()
            expect(page.locator("#fu")).to_have_value(tomorrow.strftime("%Y-%m-%d"))
            cell = row(page, "Rumah Belajar Nusa").locator("td").nth(3)
            expect(cell).to_contain_text(str(tomorrow.day))
            page.get_by_role("button", name="Hapus jadwal").click()
            expect(page.locator("#fu")).to_have_value("")
            expect(cell).to_have_text("–")
            page.get_by_role("button", name="Tutup").first.click()
            expect(page.locator("#status")).to_have_count(0)

        check("tombol Besok dan Hapus jadwal mengubah kolom follow up", followup_buttons)

        # ---- Pencarian ----
        def search():
            box = page.get_by_placeholder("Cari nama atau nomor")
            box.fill("Lentera")
            expect(page.locator("tbody tr")).to_have_count(1)
            expect(page.locator("tbody tr")).to_contain_text("Kursus Bahasa Lentera")
            box.fill("tidak-ada-yang-cocok")
            expect(page.get_by_text('Tidak ada leads yang cocok dengan "tidak-ada-yang-cocok".')).to_be_visible()
            box.fill("")
            expect(page.locator("tbody tr")).to_have_count(tab_count(page, "Semua"))

        check("pencarian memfilter tabel", search)

        # ---- Tab status ----
        def status_tab():
            n = tab_count(page, "Minat")
            tab(page, "Minat").click()
            rows = page.locator("tbody tr")
            expect(rows).to_have_count(n)
            for i in range(n):
                expect(rows.nth(i).locator("td").nth(2)).to_have_text("Minat")
            tab(page, "Semua").click()
            expect(rows).to_have_count(tab_count(page, "Semua"))

        check("tab status memfilter", status_tab)

        # ---- Follow up hari ini ----
        def followups():
            page.locator("aside nav").get_by_text("Follow up hari ini").click()
            expect(page.get_by_role("heading", name="Follow up hari ini")).to_be_visible()
            rows = page.locator("tbody tr")
            expect(rows.first).to_be_visible()
            badge = page.locator("aside nav button").filter(has_text="Follow up hari ini").locator("span")
            expect(badge).to_have_text(str(rows.count()))
            expect(page.get_by_text(re.compile(r"telat \d+ hari")).first).to_be_visible()

        check("follow up hari ini: jumlah di menu sama dengan isi tabel", followups)

        # ---- Nomor WhatsApp ----
        def accounts():
            page.locator("aside nav").get_by_text("Nomor WhatsApp").click()
            nomor1 = row(page, "nomor1")
            expect(nomor1).to_contain_text("Aktif")
            nomor1.get_by_role("button", name="Logout").click()
            dialog = page.get_by_role("dialog")
            expect(dialog).to_contain_text("scan QR ulang")
            dialog.get_by_role("button", name="Batal").click()
            expect(nomor1).to_contain_text("Aktif")
            nomor1.get_by_role("button", name="Matikan").click()
            page.get_by_role("dialog").get_by_role("button", name="Matikan").click()
            expect(nomor1).to_contain_text("Mati")
            nomor1.get_by_role("button", name="Nyalakan").click()
            expect(nomor1).to_contain_text("Aktif")
            page.get_by_role("button", name="Tambah nomor").click()
            page.fill("#sname", "Nomor Baru!")
            expect(page.get_by_role("button", name="Buat dan tampilkan QR")).to_be_disabled()
            page.fill("#sname", "nomor9")
            page.get_by_role("button", name="Buat dan tampilkan QR").click()
            expect(page.get_by_role("dialog")).to_contain_text("Scan QR · nomor9")
            expect(page.get_by_role("dialog").locator("img")).to_be_visible()
            page.keyboard.press("Escape")
            expect(row(page, "nomor9")).to_contain_text("Perlu scan QR")

        check("nomor: matikan, nyalakan, batal logout, tambah nomor + QR", accounts)

        # ---- Server WAHA ----
        def servers():
            page.locator("aside nav").get_by_text("Server WAHA").click()
            page.get_by_role("button", name="Tambah server").click()
            page.fill("#sv-name", "vps2")
            page.fill("#sv-url", "http://ip-salah:3000")
            page.get_by_role("button", name="Tes dan simpan").click()
            expect(page.get_by_role("dialog")).to_contain_text("tidak bisa dihubungi")
            page.get_by_role("button", name="Simpan tanpa tes").click()
            expect(page.get_by_text("tanpa tes koneksi")).to_be_visible()
            expect(row(page, "vps2")).to_have_count(1)
            row(page, "vps2").get_by_role("button", name="Hapus").click()
            page.get_by_role("button", name="Hapus server").click()
            expect(row(page, "vps2")).to_have_count(0)

        check("server: gagal tes, simpan tanpa tes, hapus", servers)

        # ---- Logout ----
        def logout():
            page.get_by_role("button", name="Keluar").click()
            expect(page.locator("#pw")).to_be_visible()
            expect(page.locator("#pw")).to_have_value("")

        check("keluar kembali ke halaman login", logout)

        check("tidak ada error di console", lambda: (_ for _ in ()).throw(AssertionError("; ".join(errors))) if errors else None)
        browser.close()

    failed = [r for r in results if not r[1]]
    for name, ok, msg in results:
        print(("LOLOS " if ok else "GAGAL ") + name + ("" if ok else f"\n      {msg}"))
    print(f"\n{len(results) - len(failed)}/{len(results)} lolos")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
