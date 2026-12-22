package waha

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type Group struct {
	ID   string
	Name string
}

// Groups: grup WhatsApp yang diikuti satu sesi.
// GET /api/{session}/groups. Bentuk responsnya tergantung engine WAHA: NOWEB
// objek {id: grup}, WEBJS dan GOWS array; nama field-nya juga berbeda.
func (c *Client) Groups(ctx context.Context, session string) ([]Group, error) {
	var raw json.RawMessage
	err := c.do(ctx, http.MethodGet, "/api/"+url.PathEscape(session)+"/groups",
		url.Values{"exclude": {"participants"}}, nil, &raw)
	if err != nil {
		return nil, err
	}
	return parseGroups(raw)
}

type rawGroup struct {
	ID            json.RawMessage `json:"id"`
	JID           string          `json:"JID"`
	Subject       string          `json:"subject"`
	Name          string          `json:"name"` // juga cocok dengan "Name" (GOWS)
	GroupMetadata struct {
		Subject string `json:"subject"`
	} `json:"groupMetadata"`
}

func parseGroups(raw json.RawMessage) ([]Group, error) {
	var list []rawGroup
	if err := json.Unmarshal(raw, &list); err != nil {
		var byID map[string]rawGroup
		if err := json.Unmarshal(raw, &byID); err != nil {
			return nil, fmt.Errorf("daftar grup dari WAHA tidak terbaca: %w", err)
		}
		for key, g := range byID {
			if len(g.ID) == 0 {
				g.ID, _ = json.Marshal(key)
			}
			list = append(list, g)
		}
	}
	out := []Group{}
	for _, g := range list {
		id := g.JID
		var s string
		var obj struct {
			Serialized string `json:"_serialized"`
		}
		if json.Unmarshal(g.ID, &s) == nil && s != "" {
			id = s
		} else if json.Unmarshal(g.ID, &obj) == nil && obj.Serialized != "" {
			id = obj.Serialized
		}
		if !strings.HasSuffix(id, "@g.us") {
			continue
		}
		name := g.Subject
		for _, n := range []string{g.GroupMetadata.Subject, g.Name} {
			if name == "" {
				name = n
			}
		}
		out = append(out, Group{ID: id, Name: name})
	}
	return out, nil
}
