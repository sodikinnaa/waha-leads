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
            belum, closing = tab_count(page, "Belum dichat"), tab_count(page, "Closing")
            row(page, "Rumah Belajar Nusa").click()
            expect(page.locator("aside").get_by_text("Rumah Belajar Nusa")).to_be_visible()
            page.select_option("#status", "deal")
            expect(row(page, "Rumah Belajar Nusa").locator("td").nth(8)).to_have_text("Closing")
            expect(tab(page, "Belum dichat")).to_have_text(re.compile(rf"{belum - 1}$"))
            expect(tab(page, "Closing")).to_have_text(re.compile(rf"{closing + 1}$"))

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
            cell = row(page, "Rumah Belajar Nusa").locator("td").nth(9)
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
                expect(rows.nth(i).locator("td").nth(8)).to_have_text("Minat")
            tab(page, "Semua").click()
            expect(rows).to_have_count(tab_count(page, "Semua"))

        check("tab status memfilter", status_tab)

        # ---- Hapus leads dan chat ----
        def delete_leads():
            page.locator("aside nav").get_by_text("Leads", exact=True).click()
            tab(page, "Semua").click()
            total = tab_count(page, "Semua")
            name = "Kursus Komputer Delta"
            row(page, name).click()
            page.get_by_role("button", name="Hapus leads").click()
            page.get_by_role("dialog").get_by_role("button", name="Batal").click()
            expect(row(page, name)).to_have_count(1)
            page.get_by_role("button", name="Hapus leads").click()
            page.get_by_role("dialog").get_by_role("button", name="Hapus leads").click()
            expect(row(page, name)).to_have_count(0)
            expect(tab(page, "Semua")).to_have_text(re.compile(rf"{total - 1}$"))
            for i in range(2):
                page.locator("tbody tr").nth(i).locator("input[type=checkbox]").check()
            page.get_by_role("button", name="Hapus", exact=True).click()
            page.get_by_role("dialog").get_by_role("button", name="Hapus 2 leads").click()
            expect(page.get_by_text("2 leads dihapus.")).to_be_visible()
            expect(tab(page, "Semua")).to_have_text(re.compile(rf"{total - 3}$"))

        check("hapus leads: dari panel dan massal", delete_leads)

        def delete_by_filter():
            page.locator("aside nav").get_by_text("Leads", exact=True).click()
            tab(page, "Semua").click()
            hapus, dlg = page.get_by_role("button", name="Hapus sesuai filter"), page.get_by_role("dialog")
            wa = page.get_by_label("Filter status nomor WA")
            expect(hapus).to_be_disabled()
            total = tab_count(page, "Semua")
            # Nomor valid tidak pernah ikut.
            wa.select_option("ok")
            hapus.click()
            expect(dlg.get_by_text("Tidak ada yang bisa dihapus")).to_be_visible()
            expect(dlg.get_by_text("nomornya valid")).to_be_visible()
            dlg.get_by_role("button", name="Tutup").click()
            wa.select_option("invalid")
            tab(page, "Belum dichat").click()
            hapus.click()
            n = len(dlg.locator("[data-delete-ids]").inner_text().split(","))
            expect(dlg.get_by_text("Filter: Belum dichat, WA tidak valid.")).to_be_visible()
            dlg.get_by_role("button", name="Batal").click()
            expect(tab(page, "Semua")).to_have_text(re.compile(rf"{total}$"))
            hapus.click()
            dlg.get_by_role("button", name=f"Hapus {n} leads").click()
            expect(page.get_by_text(f"{n} leads dihapus.")).to_be_visible()
            expect(tab(page, "Semua")).to_have_text(re.compile(rf"{total - n}$"))
            wa.select_option("")
            tab(page, "Semua").click()

        check("hapus leads sesuai filter: pratinjau, yang dilindungi, konfirmasi", delete_by_filter)

        def delete_chat():
            page.locator("aside nav").get_by_text("Chat", exact=True).click()
            items = page.get_by_role("tab", name=re.compile("^Semua"))
            expect(items).to_have_text(re.compile(r"[1-9]\d*$"))
            n = int(re.search(r"(\d+)$", items.inner_text().strip()).group(1))
            page.locator("section").first.locator("div.overflow-y-auto button").first.click()
            page.get_by_role("button", name="Hapus chat").click()
            page.get_by_role("dialog").get_by_role("button", name="Hapus chat").click()
            expect(items).to_have_text(re.compile(rf"{n - 1}$"))
            expect(page.get_by_role("button", name="Hapus chat")).to_have_count(0)

        check("hapus chat dari dashboard", delete_chat)

        # ---- Grup di Chat (hanya baca) ----
        def groups():
            t = lambda label: page.get_by_role("tab", name=re.compile(rf"^{label}"))
            before = [t(x).inner_text() for x in ("Semua", "Belum dibalas", "Leads", "Bukan leads")]
            items = page.locator("section").first.locator("div.overflow-y-auto button")
            expect(items.filter(has_text="Orang Tua Kelas 6")).to_have_count(0)
            t("Grup").click()
            expect(t("Grup")).to_have_text(re.compile(r"2$"))
            expect(items).to_have_count(2)
            expect(items.filter(has_text="Grup tanpa nama")).to_have_count(1)
            assert [t(x).inner_text() for x in ("Semua", "Belum dibalas", "Leads", "Bukan leads")] == before
            items.filter(has_text="Orang Tua Kelas 6").click()
            # Satu label per rangkaian pesan, tidak di pesan kita sendiri.
            expect(page.locator("[data-sender]")).to_have_text(["Bu Sari", "+62 813-9999-0012", "Anggota grup", "Bu Sari"])
            expect(page.locator("[data-from=me] [data-sender]")).to_have_count(0)
            expect(page.get_by_text("Grup hanya bisa dibaca di sini.")).to_be_visible()
            room = page.locator("section").nth(1)
            expect(room.locator("textarea, input")).to_have_count(0)
            expect(room.locator("button:not([data-media] button)")).to_have_count(2)  # hanya "Salin chat" dan "Muat ulang", selain media
            expect(page.get_by_role("button", name="Hapus chat")).to_have_count(0)
            page.get_by_label("Cari chat").fill("tidak ada")
            expect(page.get_by_text("Tidak ada grup yang cocok.")).to_be_visible()
            page.get_by_label("Cari chat").fill("")
            t("Semua").click()
            items.first.click()
            expect(room.locator("textarea")).to_be_visible()
            expect(page.locator("[data-sender]")).to_have_count(0)

        check("grup: tab sendiri, nama pengirim, hanya baca", groups)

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
            page.get_by_role("button", name="Aktifkan penyimpanan chat nomor2").click()
            page.get_by_role("dialog").get_by_role("button", name="Nyalakan").click()
            expect(page.get_by_text("Penyimpanan chat nomor2 dan full sync dinyalakan")).to_be_visible()
            expect(page.get_by_role("button", name="Aktifkan penyimpanan chat nomor2")).to_have_count(0)
            page.get_by_role("button", name="Aktifkan full sync nomor3").click()
            page.get_by_role("dialog").get_by_role("button", name="Nyalakan").click()
            expect(page.get_by_role("button", name="Aktifkan full sync nomor3")).to_have_count(0)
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

        check("server: aktifkan NOWEB store, gagal tes, simpan tanpa tes, hapus", servers)

        # ---- ChatGPT ----
        def chatgpt():
            page.locator("aside nav").get_by_text("ChatGPT", exact=True).click()
            expect(page.get_by_text("https://leads.contoh.id/mcp/chatgpt")).to_be_visible()
            expect(row(page, "ChatGPT")).to_have_count(1)
            row(page, "ChatGPT").get_by_role("button", name="Putuskan").click()
            page.get_by_role("dialog").get_by_role("button", name="Batal").click()
            expect(row(page, "ChatGPT")).to_have_count(1)
            row(page, "ChatGPT").get_by_role("button", name="Putuskan").click()
            page.get_by_role("dialog").get_by_role("button", name="Putuskan").click()
            expect(page.get_by_text("Belum ada sambungan.")).to_be_visible()

        check("chatgpt: URL tampil, putuskan sambungan", chatgpt)

        # ---- Kutipan ----
        def chat_quote():
            page.locator("aside nav").get_by_text("Chat", exact=True).click()
            page.get_by_role("tab", name=re.compile("^Leads")).click()
            page.locator("[data-chat]").filter(has_text="Kursus Akuntansi Teliti").click()
            theirs = page.locator("[data-from=contact] [data-quote]").first
            ours = page.locator("[data-from=me] [data-quote]").first
            expect(theirs).to_contain_text("Kamu")
            expect(ours).to_contain_text("Iya kak, boleh.")
            for q in (theirs, ours):
                box = q.bounding_box()
                outer = q.locator("xpath=..").bounding_box()
                assert box["x"] >= outer["x"] and box["x"] + box["width"] <= outer["x"] + outer["width"], (box, outer)

        check("chat: kutipan tampil di kedua arah", chat_quote)

        # ---- Media di chat ----
        def chat_media():
            page.locator("aside nav").get_by_text("Chat", exact=True).click()
            page.get_by_role("tab", name=re.compile("^Bukan leads")).click()
            page.locator("[data-chat]").first.click()
            img = page.get_by_alt_text("Gambar di chat", exact=True)
            expect(img.first).to_be_visible()
            img.first.click()
            dlg = page.get_by_role("dialog")
            expect(dlg.get_by_alt_text("diperbesar")).to_be_visible()
            dlg.get_by_role("button", name="Tutup").click()
            expect(page.get_by_text("buka di HP")).to_have_count(0)

        check("chat: gambar tampil dan bisa diperbesar", chat_media)

        # ---- Penyedia AI, persona, auto follow up ----
        def ai_providers():
            page.locator("aside nav").get_by_text("Penyedia AI", exact=True).click()
            expect(row(page, "Gemini kantor")).to_contain_text("Utama")
            row(page, "OpenRouter cadangan").get_by_role("button", name="Jadikan utama").click()
            expect(page.get_by_text("tes penyedia AI gagal")).to_be_visible()
            page.get_by_role("button", name="Tambah penyedia").click()
            dlg = page.get_by_role("dialog")
            dlg.get_by_text("OpenAI", exact=True).click()
            dlg.get_by_role("button", name="Lanjut").click()
            page.fill("#ai-name", "OpenAI tes")
            page.fill("#ai-key", "sk-salah")
            dlg.get_by_role("button", name="Cek key dan ambil model").click()
            expect(dlg.get_by_text("API key ditolak")).to_be_visible()
            page.fill("#ai-key", "sk-contoh-9876")
            dlg.get_by_role("button", name="Cek key dan ambil model").click()
            dlg.get_by_text("model-contoh-c", exact=True).click()
            dlg.get_by_role("button", name="Tes dan simpan").click()
            expect(row(page, "OpenAI tes")).to_contain_text("model-contoh-c")
            row(page, "OpenAI tes").get_by_role("button", name="Jadikan utama").click()
            expect(row(page, "OpenAI tes")).to_contain_text("Utama")

        check("penyedia AI: tambah 3 langkah, key salah, jadikan utama", ai_providers)

        def personas():
            page.locator("aside nav").get_by_text("Persona", exact=True).click()
            page.get_by_role("button", name="Buat contoh").click()
            expect(page.get_by_text("Halo Bu Rina, bagaimana hasil diskusinya")).to_be_visible()
            page.fill("#ps-facts", "Biaya 100")
            page.get_by_role("button", name="Simpan persona").click()
            expect(page.get_by_text("Tersimpan.")).to_be_visible()

        check("persona: coba dan simpan", personas)

        def auto_follow_up():
            page.locator("aside nav").get_by_text("Auto follow up", exact=True).click()
            expect(page.get_by_role("heading", name="Menunggu ditinjau (3)")).to_be_visible()
            expect(page.locator("#fu-ai option:checked")).to_have_text("OpenAI tes")
            page.get_by_role("button", name="Setujui").first.click()
            expect(page.get_by_role("heading", name="Menunggu giliran kirim (1)")).to_be_visible()
            page.get_by_role("button", name="Ubah").first.click()
            page.get_by_label("Isi pesan").fill("Hai Dimas, apa kabar?")
            page.get_by_role("button", name="Simpan dan setujui").click()
            expect(page.get_by_text("Hai Dimas, apa kabar?")).to_be_visible()
            page.get_by_role("button", name="Buang").first.click()
            expect(page.get_by_text("Tidak ada draft yang menunggu.")).to_be_visible()
            page.fill("#fu-days", "3, 6")
            page.get_by_role("button", name="Simpan aturan").click()
            expect(page.get_by_role("button", name="Simpan aturan")).to_have_count(0)
            page.get_by_role("button", name="Nyalakan").click()
            page.get_by_role("dialog").get_by_role("button", name="Nyalakan").click()
            expect(page.get_by_text("● Berjalan")).to_be_visible()
            page.get_by_role("button", name="Matikan").click()
            expect(page.get_by_role("button", name="Nyalakan")).to_be_visible()

        check("auto follow up: tinjau draft, ubah aturan, nyalakan, matikan", auto_follow_up)

        # ---- Auto balas ----
        def auto_reply():
            page.locator("aside nav").get_by_text("Auto balas", exact=True).click()
            expect(page.get_by_role("heading", name="Perlu dijawab CS (2)")).to_be_visible()
            expect(page.get_by_text("Menawar harga.").first).to_be_visible()
            page.get_by_role("button", name="Tandai selesai").last.click()
            expect(page.get_by_role("heading", name="Perlu dijawab CS (1)")).to_be_visible()
            page.get_by_role("button", name="Pakai teks AI").click()
            page.get_by_label("Isi balasan").fill("Halo Dimas, bisa ya.")
            page.get_by_role("dialog").get_by_role("button", name="Kirim").click()
            expect(page.get_by_role("heading", name=re.compile("Perlu dijawab CS"))).to_have_count(0)
            expect(page.locator("tbody tr").filter(has_text="Halo Dimas, bisa ya.")).to_contain_text("Terkirim")
            page.get_by_role("button", name="Buang").click()
            expect(page.get_by_role("heading", name=re.compile("Draft menunggu"))).to_have_count(0)

            # Menyalakan mode tinjau langsung; mode otomatis minta persetujuan dulu.
            page.locator("header").get_by_role("button", name="Nyalakan").click()
            expect(page.get_by_text("● Berjalan")).to_be_visible()
            nomor1, dlg = page.locator("tr[data-number=nomor1]"), page.get_by_role("dialog")
            nomor1.get_by_role("button", name="Atur").click()
            page.select_option("#ar-audience", "semua")
            expect(dlg.get_by_text("Chat pribadi keluarga")).to_be_visible()
            page.select_option("#ar-mode", "auto")
            dlg.get_by_role("button", name="Simpan").click()
            expect(dlg.get_by_text("SEMUA orang yang chat")).to_be_visible()
            dlg.get_by_role("button", name="Batal").click()
            expect(nomor1).to_contain_text("Tinjau dulu")
            nomor1.get_by_role("button", name="Atur").click()
            page.select_option("#ar-mode", "auto")
            page.fill("#ar-delay", "30")
            dlg.get_by_role("button", name="Simpan").click()
            dlg.get_by_role("button", name="Aktifkan").click()
            expect(nomor1).to_contain_text("Kirim otomatis")
            expect(nomor1).to_contain_text("30 dtk")
            # Nomor tanpa persona: diminta memilih dulu.
            page.locator("tr[data-number=nomor2]").get_by_role("button", name="Nyalakan").click()
            expect(dlg.locator("#ar-persona")).to_be_visible()
            dlg.get_by_role("button", name="Batal").click()

            page.fill("#ar-hour", "5")
            page.get_by_role("button", name="Simpan pengaman").click()
            expect(page.get_by_role("button", name="Simpan pengaman")).to_have_count(0)
            expect(page.get_by_role("heading", name="Dijeda (1)")).to_be_visible()
            page.get_by_role("button", name="Lanjutkan").click()
            expect(page.get_by_role("heading", name=re.compile("Dijeda"))).to_have_count(0)
            page.fill("#ar-try", "ada diskon?")
            page.get_by_role("button", name="Coba", exact=True).click()
            expect(page.locator("[data-try-result]")).to_contain_text("diserahkan ke CS")

            # Mode testing: menambah nomor saat otomatis menyala minta persetujuan.
            tes = page.get_by_role("button", name="Nyalakan mode testing")
            expect(tes).to_be_disabled()
            page.fill("#ar-test", "6281200000099")
            tes.click()
            dlg.get_by_role("button", name="Batal").click()
            expect(tes).to_be_visible()
            tes.click()
            dlg.get_by_role("button", name="Aktifkan").click()
            expect(page.get_by_text("Menyala, pelanggan lain tidak dibalas")).to_be_visible()
            # Coba lagi: teksnya ditunjukkan dulu, baru dikirim.
            page.locator("tbody tr").filter(has_text="gurunya siapa saja?").get_by_role("button", name="Coba lagi").click()
            expect(dlg.get_by_text("Belum dikirim")).to_be_visible()
            dlg.get_by_role("button", name="Kirim").click()
            expect(page.locator("tbody tr").filter(has_text="gurunya siapa saja?")).to_contain_text("Terkirim")

        check("auto balas: daftar CS, draft, konfirmasi otomatis, jeda, coba, mode testing, coba lagi", auto_reply)

        def answer_now():
            page.locator("aside nav").get_by_text("Chat", exact=True).click()
            page.get_by_role("tab", name=re.compile("^Leads")).click()
            ai = page.locator("[data-chat]").filter(has_text="English Corner Way Halim")
            ai.click()
            page.get_by_role("radiogroup", name="Dipegang").get_by_role("radio", name="CS").click()
            expect(page.get_by_role("radio", name="CS")).to_be_checked()
            # Dipegang CS: draft tetap ada, AI tidak bisa mengirimnya, CS bisa memakainya.
            page.get_by_role("button", name="Balas dengan AI").click()
            dlg = page.get_by_role("dialog")
            expect(dlg.get_by_text("Draft AI berhasil dibuat. Periksa sebelum dikirim.")).to_be_visible()
            expect(dlg.get_by_text("sedang dipegang CS")).to_be_visible()
            expect(dlg.get_by_role("button", name="Kirim")).to_have_count(0)
            dlg.get_by_role("button", name="Gunakan draft").click()
            expect(page.get_by_placeholder("Ketik pesan")).to_have_value("Terima kasih, Kak. Kami bantu cek dulu ya.")
            page.get_by_placeholder("Ketik pesan").fill("")
            page.get_by_role("radio", name="AI").click()
            expect(page.get_by_role("radio", name="AI")).to_be_checked()
            # AI tidak tahu jawabannya: tidak ada tombol Kirim.
            page.get_by_role("button", name="Balas dengan AI").click()
            expect(dlg.get_by_text("AI tidak tahu jawabannya.")).to_be_visible()
            expect(dlg.get_by_role("button", name="Kirim")).to_have_count(0)
            dlg.get_by_role("button", name="Tutup").click()
            page.get_by_role("button", name="Balas dengan AI").click()
            expect(dlg.get_by_text("Iya kak, boleh")).to_be_visible()
            dlg.get_by_role("button", name="Tutup").click()
            expect(page.get_by_text("paling butuh bantuan")).to_have_count(0)
            page.get_by_role("button", name="Balas dengan AI").click()
            dlg.get_by_role("button", name="Generate ulang").click()
            expect(dlg.get_by_role("button", name="Generate ulang")).to_be_enabled()
            expect(dlg.get_by_label("Isi balasan")).not_to_be_editable()
            dlg.get_by_role("button", name="Edit draft").click()
            dlg.get_by_label("Isi balasan").fill("Teks yang diubah CS")
            dlg.get_by_role("button", name="Kirim").click()
            expect(page.locator("section").get_by_text("Teks yang diubah CS")).not_to_have_count(0)
            expect(page.get_by_role("button", name="Balas dengan AI")).to_have_count(0)
            # Formulir otomatis: draft tetap ada, dengan keterangannya.
            page.locator("[data-chat]").filter(has_text="Bimbel Mitra Prestasi").click()
            page.get_by_role("radio", name="AI").click()
            expect(page.get_by_role("radio", name="AI")).to_be_checked()
            page.get_by_role("button", name="Balas dengan AI").click()
            expect(dlg.get_by_text("Formulir pendaftaran otomatis.")).to_be_visible()
            expect(dlg.get_by_label("Isi balasan")).to_have_value(re.compile("paling butuh bantuan"))
            dlg.get_by_role("button", name="Tutup").click()
            # Teks dengan lampiran: status yang akurat, bukan "AI tidak bisa menjawab".
            page.locator("[data-chat]").filter(has_text="Akademi Musik Nada").click()
            page.get_by_role("radio", name="AI").click()
            expect(page.get_by_role("radio", name="AI")).to_be_checked()
            page.get_by_role("button", name="Balas dengan AI").click()
            expect(dlg.get_by_text("Lampiran membutuhkan pemeriksaan CS sebelum pesan dikirim.")).to_be_visible()
            expect(dlg.get_by_text("AI tidak membuka lampirannya (gambar)")).to_be_visible()
            for b in ("Salin draft", "Edit draft", "Gunakan draft", "Generate ulang", "Tutup"):
                expect(dlg.get_by_role("button", name=b)).to_be_visible()
            dlg.get_by_role("button", name="Tutup").click()

        check("chat: balas dengan AI, pratinjau, alasan ditolak", answer_now)

        def copy_chat():
            page.locator("aside nav").get_by_text("Chat", exact=True).click()
            page.context.grant_permissions(["clipboard-read", "clipboard-write"])
            page.locator("[data-chat]").filter(has_text="Akademi Musik Nada").click()
            page.get_by_role("button", name="Salin chat").click()
            text = page.evaluate("navigator.clipboard.readText()")
            for want in ("# Chat WhatsApp: Akademi Musik Nada", "- ID leads: 15", "**Kami** (", "**Kontak** (", "> [gambar]\n> udah pake system barcode"):
                assert want in text, f"{want!r} tidak ada di: {text[:600]}"
            assert "81271" not in text, "nomor HP ikut tersalin"

        check("chat: salin sebagai Markdown untuk AI", copy_chat)

        def chat_reply_toggle():
            page.locator("aside nav").get_by_text("Chat", exact=True).click()
            page.get_by_role("tab", name=re.compile("^Leads")).click()
            page.locator("[data-chat]").first.click()
            room = page.get_by_role("radiogroup", name="Dipegang")
            expect(room.get_by_role("radio", name="AI")).to_be_checked()
            expect(page.locator("[data-chat]").first).to_contain_text("AI")
            room.get_by_role("radio", name="CS").click()
            expect(room.get_by_role("radio", name="CS")).to_be_checked()
            expect(page.locator("[data-chat]").first).to_contain_text("CS")
            room.get_by_role("radio", name="AI").click()
            expect(room.get_by_role("radio", name="AI")).to_be_checked()
            # Leads: kolom, tindakan massal, dan panel memakai keadaan yang sama.
            page.locator("aside nav").get_by_text("Leads", exact=True).click()
            held = page.locator("tbody tr").filter(has=page.get_by_text("AI", exact=True)).first
            r = row(page, held.locator("td").nth(1).inner_text().strip())
            expect(r).to_have_count(1)
            r.get_by_role("checkbox").check()
            page.get_by_role("button", name="Pegang CS").click()
            expect(page.get_by_text("1 percakapan dipegang CS")).to_be_visible()
            expect(r.locator("td").nth(2)).to_have_text("CS")
            r.click()
            panel = page.get_by_role("radiogroup", name="Dipegang")
            expect(panel.get_by_role("radio", name="CS")).to_be_checked()
            panel.get_by_role("radio", name="AI").click()
            expect(r.locator("td").nth(2)).to_have_text("AI")
            page.locator("aside nav").get_by_text("Auto balas", exact=True).click()
            page.get_by_role("button", name="Matikan semua").click()
            expect(page.locator("header").get_by_role("button", name="Nyalakan")).to_be_visible()

        check("chat dan leads: siapa yang memegang, serahkan ke AI atau CS", chat_reply_toggle)

        # ---- Intelijen leads, biaya AI, audit ----
        def insights():
            page.locator("aside nav").get_by_text("Intelijen leads", exact=True).click()
            expect(row(page, "Ibu Rina")).to_contain_text("Perlu ditangani")
            row(page, "Ibu Rina").get_by_role("button", name="Alasan").click()
            dlg = page.get_by_role("dialog")
            expect(dlg.get_by_text("Pernah membalas")).to_be_visible()
            pts = [int(t) for t in dlg.locator("li span.tabular").all_inner_texts()]
            assert sum(pts) == 78, pts
            dlg.get_by_role("button", name="Ubah").click()
            page.fill("#mem-facts", "Anak kelas 6\nPunya dua anak")
            dlg.get_by_role("button", name="Simpan ingatan").click()
            expect(dlg.get_by_text("Punya dua anak")).to_be_visible()
            dlg.get_by_role("button", name="Sudah ditangani").click()
            expect(dlg.get_by_text("Perlu ditangani orang")).to_have_count(0)
            page.keyboard.press("Escape")
            page.select_option("#in-filter", "human")
            expect(page.get_by_text("Tidak ada yang cocok.")).to_be_visible()
            page.get_by_role("button", name="Nyalakan").click()
            expect(page.get_by_text("● Analisis menyala")).to_be_visible()

        check("intelijen leads: alasan skor, ingatan, handover, nyalakan", insights)

        def audit():
            page.locator("aside nav").get_by_text("Biaya AI & audit", exact=True).click()
            expect(page.get_by_text("14 permintaan belum terhitung")).to_be_visible()
            expect(row(page, "send_message")).to_contain_text("ChatGPT")

        check("biaya AI dan audit log", audit)

        # ---- Kontak STOP: putuskan dan batalkan ----
        def opt_outs():
            menu = page.locator("aside nav button").filter(has_text="Kontak STOP")
            expect(menu).to_have_text(re.compile(r"1$"))
            menu.click()
            expect(page.get_by_role("heading", name="Perlu diputuskan (1)")).to_be_visible()
            page.get_by_role("button", name="Bukan, boleh dihubungi").click()
            expect(page.get_by_role("heading", name="Perlu diputuskan (0)")).to_be_visible()
            page.get_by_role("button", name="Batalkan STOP").click()
            page.get_by_role("button", name="Ya, batalkan STOP").click()
            expect(page.get_by_role("heading", name="Sudah berhenti (0)")).to_be_visible()
            expect(menu).to_have_text("Kontak STOP")
            page.locator("aside nav").get_by_text("Leads", exact=True).click()

        check("kontak STOP: putuskan dan batalkan", opt_outs)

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
