package main

import (
	"net/http"
	"net/url"
	"strconv"
)

// ---- Auto balas ----

func (a *App) AutoReplyStatus() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/autoreply", nil, &out)
}

func (a *App) SetAutoReply(change map[string]any, confirm bool) (any, error) {
	body := map[string]any{"confirm_auto": confirm}
	for k, v := range change {
		if k != "confirm_auto" {
			body[k] = v
		}
	}
	var out any
	return out, a.call(http.MethodPut, "/api/autoreply", body, &out)
}

func (a *App) PauseAutoReply(in map[string]any) error {
	return a.call(http.MethodPost, "/api/autoreply/pause", in, nil)
}

func (a *App) ApproveReply(id int64, body string) error {
	return a.call(http.MethodPost, idPath("/api/autoreply/drafts/", id, "/approve"), map[string]string{"body": body}, nil)
}

func (a *App) DiscardReply(id int64) error {
	return a.call(http.MethodPost, idPath("/api/autoreply/drafts/", id, "/discard"), nil, nil)
}

func (a *App) RetryAutoReply(id int64, code, text string) (any, error) {
	var out any
	return out, a.slow(http.MethodPost, idPath("/api/autoreply/", id, "/retry"), map[string]string{"confirm_code": code, "text": text}, &out)
}

func (a *App) AutoReplyHistory(before int64) (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/autoreply/history?before="+strconv.FormatInt(before, 10), nil, &out)
}

func (a *App) TestAutoReply(in map[string]any) (any, error) {
	var out any
	return out, a.slow(http.MethodPost, "/api/autoreply/test", in, &out)
}

func (a *App) ChatReplyState(server, session string, leadID int64) (any, error) {
	q := url.Values{"server": {server}, "session": {session}, "lead_id": {strconv.FormatInt(leadID, 10)}}
	var out any
	return out, a.call(http.MethodGet, "/api/autoreply/chat?"+q.Encode(), nil, &out)
}

// Handlers: siapa yang memegang tiap percakapan, AI atau CS.
func (a *App) Handlers(items []map[string]any) (any, error) {
	var out any
	return out, a.call(http.MethodPost, "/api/handlers", map[string]any{"items": items}, &out)
}

func (a *App) AssignHandler(items []map[string]any, to string) (any, error) {
	var out any
	return out, a.call(http.MethodPost, "/api/handlers/assign", map[string]any{"items": items, "to": to}, &out)
}

// AnswerWithAI: AI menjawab pesan leads yang belum dijawab. code kosong = pratinjau.
func (a *App) AnswerWithAI(target map[string]any, code, text string) (any, error) {
	body := map[string]any{"confirm_code": code, "text": text}
	for _, k := range []string{"server", "session", "lead_id"} {
		body[k] = target[k]
	}
	var out any
	return out, a.slow(http.MethodPost, "/api/autoreply/answer", body, &out)
}
