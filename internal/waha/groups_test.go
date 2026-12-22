package waha

import "testing"

func TestParseGroups(t *testing.T) {
	for engine, raw := range map[string]string{
		"noweb": `{"1@g.us":{"id":"1@g.us","subject":"Tim"}}`,
		"webjs": `[{"id":{"_serialized":"1@g.us"},"name":"Tim"},{"id":{"_serialized":"62@c.us"},"name":"orang"}]`,
		"gows":  `[{"JID":"1@g.us","Name":"Tim"}]`,
	} {
		got, err := parseGroups([]byte(raw))
		if err != nil || len(got) != 1 || got[0] != (Group{ID: "1@g.us", Name: "Tim"}) {
			t.Errorf("%s: %+v %v", engine, got, err)
		}
	}
	if _, err := parseGroups([]byte(`"rusak"`)); err == nil {
		t.Error("respons rusak harus error")
	}
}
