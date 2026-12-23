package main

import (
	"net/http"
	"strconv"
)

// ---- Balasan cepat ("/shortcut" di kolom chat) ----

func (a *App) QuickReplies() (any, error) {
	var out any
	return out, a.call(http.MethodGet, "/api/quick-replies", nil, &out)
}

func (a *App) SaveQuickReply(q map[string]any) (any, error) {
	var out any
	if id, _ := q["id"].(float64); id > 0 {
		return out, a.call(http.MethodPut, "/api/quick-replies/"+strconv.FormatInt(int64(id), 10), q, &out)
	}
	return out, a.call(http.MethodPost, "/api/quick-replies", q, &out)
}

func (a *App) DeleteQuickReply(id int64) error {
	return a.call(http.MethodDelete, "/api/quick-replies/"+strconv.FormatInt(id, 10), nil, nil)
}
