package waha

import (
	"encoding/json"
	"strings"
)

// Jenis lampiran. AttachOther = ada lampiran, jenisnya tidak diketahui.
const (
	AttachImage    = "gambar"
	AttachVideo    = "video"
	AttachVoice    = "pesan suara"
	AttachAudio    = "audio"
	AttachPDF      = "PDF"
	AttachDocument = "dokumen"
	AttachSticker  = "stiker"
	AttachOther    = "lampiran"
)

// rawKind: jenis lampiran dari pesan mentah NOWEB ("_data"), yang ada walau
// medianya tidak diunduh. Bentuk yang tidak dikenal diabaikan.
type rawKind string

func (k *rawKind) UnmarshalJSON(b []byte) error {
	var d struct {
		Message map[string]json.RawMessage `json:"message"`
	}
	_ = json.Unmarshal(b, &d)
	*k = rawKind(attachmentOf(d.Message, 0))
	return nil
}

func attachmentOf(m map[string]json.RawMessage, depth int) string {
	if depth > 4 {
		return ""
	}
	var info struct {
		PTT      bool                       `json:"ptt"`
		Mimetype string                     `json:"mimetype"`
		Message  map[string]json.RawMessage `json:"message"`
	}
	for key, kind := range map[string]string{"imageMessage": AttachImage, "videoMessage": AttachVideo, "ptvMessage": AttachVideo, "stickerMessage": AttachSticker, "audioMessage": AttachAudio, "documentMessage": AttachDocument} {
		raw, ok := m[key]
		if !ok || string(raw) == "null" {
			continue
		}
		_ = json.Unmarshal(raw, &info)
		switch {
		case kind == AttachAudio && info.PTT:
			return AttachVoice
		case kind == AttachDocument && strings.HasPrefix(info.Mimetype, "application/pdf"):
			return AttachPDF
		}
		return kind
	}
	// Pesan sementara, sekali lihat, dan dokumen berketerangan membungkus pesan aslinya.
	for _, key := range []string{"ephemeralMessage", "viewOnceMessage", "viewOnceMessageV2", "viewOnceMessageV2Extension", "documentWithCaptionMessage"} {
		if raw, ok := m[key]; ok {
			info.Message = nil
			_ = json.Unmarshal(raw, &info)
			if kind := attachmentOf(info.Message, depth+1); kind != "" {
				return kind
			}
		}
	}
	return ""
}

// Attachment: jenis lampiran pesan ini, kosong kalau tidak ada.
func (m Message) Attachment() string {
	if !m.HasMedia {
		return ""
	}
	if m.Data != "" {
		return string(m.Data)
	}
	switch t := m.MediaType(); {
	case t == "image/webp":
		return AttachSticker
	case strings.HasPrefix(t, "image/"):
		return AttachImage
	case strings.HasPrefix(t, "video/"):
		return AttachVideo
	case strings.HasPrefix(t, "audio/ogg"):
		return AttachVoice
	case strings.HasPrefix(t, "audio/"):
		return AttachAudio
	case strings.HasPrefix(t, "application/pdf"):
		return AttachPDF
	case t != "":
		return AttachDocument
	}
	return AttachOther
}

// Quoted: isi pesan yang dikutip, kosong kalau tidak mengutip.
func (m Message) Quoted() string {
	if m.ReplyTo == nil {
		return ""
	}
	q := strings.TrimSpace(m.ReplyTo.Body)
	if q == "" && m.ReplyTo.HasMedia {
		q = "(lampiran)"
	}
	if r := []rune(q); len(r) > 300 {
		q = string(r[:300]) + "…"
	}
	return q
}
