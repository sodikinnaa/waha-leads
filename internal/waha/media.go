package waha

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// sendFileTimeout: unggah file besar ke WhatsApp jauh lebih lama dari teks.
const sendFileTimeout = 2 * time.Minute

// File adalah lampiran yang dikirim ke WAHA. Data dikirim sebagai base64
// (encoding/json melakukannya otomatis untuk []byte).
type File struct {
	Mimetype string `json:"mimetype"`
	Filename string `json:"filename"`
	Data     []byte `json:"data"`
}

// SendImage mengirim gambar (tampil sebagai foto di WhatsApp).
// POST /api/sendImage
func (c *Client) SendImage(ctx context.Context, session, chatID, caption string, f File) (*Message, error) {
	return c.sendMedia(ctx, "/api/sendImage", session, chatID, caption, f)
}

// SendFile mengirim file sebagai dokumen. POST /api/sendFile
func (c *Client) SendFile(ctx context.Context, session, chatID, caption string, f File) (*Message, error) {
	return c.sendMedia(ctx, "/api/sendFile", session, chatID, caption, f)
}

func (c *Client) sendMedia(ctx context.Context, path, session, chatID, caption string, f File) (*Message, error) {
	body := map[string]any{"session": session, "chatId": chatID, "file": f}
	if caption != "" {
		body["caption"] = caption
	}
	slow := *c
	hc := *c.HTTP
	hc.Timeout = sendFileTimeout
	slow.HTTP = &hc

	var raw json.RawMessage
	if err := slow.do(ctx, http.MethodPost, path, nil, body, &raw); err != nil {
		return nil, err
	}
	// WAHA sudah menerima: isi respons yang tidak dikenal tidak boleh dianggap
	// gagal, supaya file tidak dikirim dua kali.
	m := parseSent(raw, chatID)
	return &m, nil
}

// parseSent membaca respons kirim. Bentuknya berbeda antar engine: "id"
// berupa string atau objek, atau (NOWEB) "key" seperti pesan mentah.
func parseSent(raw []byte, chatID string) Message {
	var r struct {
		ID  json.RawMessage `json:"id"`
		Key struct {
			ID        string `json:"id"`
			RemoteJID string `json:"remoteJid"`
		} `json:"key"`
		Timestamp        json.RawMessage `json:"timestamp"`
		MessageTimestamp json.RawMessage `json:"messageTimestamp"`
	}
	var m Message
	if json.Unmarshal(raw, &r) != nil {
		return m
	}
	var s string
	var o struct {
		Serialized string `json:"_serialized"`
	}
	switch {
	case json.Unmarshal(r.ID, &s) == nil && s != "":
		m.ID = s
	case json.Unmarshal(r.ID, &o) == nil && o.Serialized != "":
		m.ID = o.Serialized
	case r.Key.ID != "":
		jid := strings.Replace(r.Key.RemoteJID, "@s.whatsapp.net", "@c.us", 1)
		if jid == "" {
			jid = chatID
		}
		m.ID = "true_" + jid + "_" + r.Key.ID
	}
	for _, t := range []json.RawMessage{r.Timestamp, r.MessageTimestamp} {
		if n, err := strconv.ParseInt(strings.Trim(string(t), `"`), 10, 64); err == nil && n > 0 {
			m.Timestamp = n
			break
		}
	}
	m.FromMe, m.Body, m.HasMedia = true, "", true
	return m
}

// MessageKey mengambil bagian unik dari ID pesan WAHA
// ("true_628xx@c.us_3EB0ABC" -> "3EB0ABC"), yang sama walau chatId-nya
// ditulis berbeda (@c.us atau @lid). Format lain dikembalikan apa adanya.
func MessageKey(id string) string {
	p := strings.Split(id, "_")
	if len(p) >= 3 && (p[0] == "true" || p[0] == "false") {
		return p[2]
	}
	return id
}
