package app

import (
	"regexp"
	"strings"

	"github.com/sodikinnaa/waha-leads/internal/store"
)

// Jenis pesan yang perlu dijawab, dinilai AI dari seluruh percakapan. Jenisnya
// hanya menentukan boleh tidaknya dikirim OTOMATIS; draft untuk CS tetap ditulis.
const (
	ClassHuman    = "human_message"
	ClassGreeting = "automated_greeting"
	ClassForm     = "automated_registration_form"
	ClassMenu     = "automated_menu"
	ClassAway     = "automated_away_message"
	ClassRedirect = "business_redirect"
	ClassMixed    = "mixed_conversation"
	ClassOptOut   = "opt_out"
	ClassUnknown  = "unknown"
)

var classLabels = map[string]string{
	ClassHuman:    "pesan orang",
	ClassGreeting: "sapaan otomatis",
	ClassForm:     "formulir pendaftaran otomatis",
	ClassMenu:     "menu chatbot",
	ClassAway:     "pesan di luar jam kerja",
	ClassRedirect: "pengalihan ke kontak lain",
	ClassMixed:    "pesan otomatis lalu pesan orang",
	ClassOptOut:   "minta berhenti dihubungi",
	ClassUnknown:  "tidak diketahui",
}

// Sumber penghalang.
const (
	BlockPersona = "persona"           // aturan atau kekurangan fakta di persona
	BlockSystem  = "system_prompt"     // aturan tetap yang diberikan ke AI
	BlockClass   = "classifier"        // jenis pesan menurut AI, dengan aturan autoGate
	BlockOutput  = "output_validation" // isi jawaban AI: di luar fakta, mengaku membaca lampiran
	BlockBackend = "backend"           // STOP, jeda, batas, lampiran tanpa teks, error penyedia
)

// autoGate: yang dilakukan auto balas untuk satu jenis pesan. status kosong =
// boleh dikirim otomatis.
func autoGate(class string) (status, reason string) {
	switch class {
	case ClassHuman, ClassMixed:
		return "", ""
	case ClassGreeting, ClassForm, ClassMenu, ClassAway:
		return store.ReplyDiscarded, "Terdeteksi " + classLabels[class] + "; tidak dibalas otomatis supaya tidak saling membalas dengan bot."
	case ClassRedirect:
		return store.ReplyHandover, "Kontak mengarahkan ke orang atau nomor lain."
	case ClassOptOut:
		return store.ReplyHandover, "AI menilai kontak minta berhenti dihubungi. Baca chatnya."
	default:
		return store.ReplyReview, "Jenis pesannya tidak pasti, bisa jadi mesin. Tinjau dulu."
	}
}

// claimsSeenRe: balasan yang mengaku sudah membuka lampiran. AI hanya menerima teks.
var claimsSeenRe = regexp.MustCompile(`(?i)\b(?:lihat|melihat|baca|membaca|dengar|mendengar|buka|membuka|cek|mengecek|periksa|memeriksa|pelajari|mempelajari)\b(?: \S+){0,3} (?:gambar|foto|dokumen|file|berkas|lampiran|video|pdf|screenshot|tangkapan|suara|voice)(?:nya)?\b|` +
	`\b(?:dari|di|pada|berdasarkan|sesuai) (?:isi )?(?:gambar|foto|dokumen|file|berkas|lampiran|video|pdf|screenshot|pesan suara)(?:nya)?\b(?: \S+){0,3} (?:terlihat|tertulis|kelihatan|tampak|tertera|disebut\S*)\b`)

// willLook: rencana memeriksa nanti bukan pengakuan sudah membaca.
var willLookRe = regexp.MustCompile(`(?i)\b(?:akan|nanti|segera|izin|mau|coba|biar|kami bantu|tim)\b`)

func claimsSeen(text string) bool {
	for _, s := range regexp.MustCompile(`[.!?\n]+`).Split(text, -1) {
		if claimsSeenRe.MatchString(s) && !willLookRe.MatchString(s) {
			return true
		}
	}
	return false
}

// Kalimat yang dengan jelas menyatakan dirinya otomatis.
var autoSureRe = regexp.MustCompile(`(?i)\b(?:pesan|balasan|jawaban) (?:ini )?(?:di(?:kirim|buat) )?(?:secara )?otomatis\b|\bauto[- ]?(?:reply|respon|response)\b|\bautomat(?:ed|ic) (?:message|reply|response)\b|\bkode (?:otp|verifikasi)\b`)

// Kalimat yang lazim di balasan otomatis, tapi juga ditulis orang. Satu saja
// belum cukup; AI yang menilai.
var autoHintRes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:terima ?kasih|makasih|thank you|thanks)\b.{0,30}\b(?:telah|sudah|for) (?:menghubungi|contacting|reaching)\b`),
	regexp.MustCompile(`(?i)\bkami akan (?:segera )?(?:membalas|merespons?|menghubungi)\b|\bwe(?:'ll| will) (?:get back|respond|reply)\b`),
	regexp.MustCompile(`(?i)\bdi ?luar jam (?:kerja|operasional|layanan)\b|\bkami sedang tidak (?:tersedia|di tempat|aktif)\b`),
}

// surelyAutomated: semua pesannya pasti ditulis mesin, jadi auto balas tidak
// perlu bertanya ke AI.
func surelyAutomated(bodies []string) bool {
	n := 0
	for _, b := range bodies {
		if b = strings.TrimSpace(b); b == "" {
			continue
		}
		hints := 0
		for _, re := range autoHintRes {
			if re.MatchString(b) {
				hints++
			}
		}
		if hints < 2 && !autoSureRe.MatchString(b) {
			return false
		}
		n++
	}
	return n > 0
}
