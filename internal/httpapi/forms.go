package httpapi

import (
	"io"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/sodikinnaa/waha-leads/internal/app"
	"github.com/sodikinnaa/waha-leads/internal/forms"
	"github.com/sodikinnaa/waha-leads/internal/store"
)

const dashboardActor = "dashboard"

func intParam(r *http.Request, name string, def, low, high int) int {
	n, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	return max(low, min(n, high))
}

func idParam(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return n
}

func responseFilter(r *http.Request) store.ResponseFilter {
	q := r.URL.Query()
	return store.ResponseFilter{FormID: idParam(r, "form_id"), LeadID: idParam(r, "lead_id"), Q: q.Get("q"), Review: q.Get("review"), Tag: q.Get("tag"), From: idParam(r, "from"), To: idParam(r, "to"),
		Archived: q.Get("archived") == "true", Oldest: q.Get("sort") == "oldest", Version: int(idParam(r, "version")), AttentionOnly: q.Get("attention") == "true",
		Limit: intParam(r, "limit", 50, 1, 200), Offset: intParam(r, "offset", 0, 0, 1<<30)}
}

// sendFile mengirim file sebagai unduhan; tidak pernah ditampilkan langsung di
// domain dashboard.
func sendFile(w http.ResponseWriter, name, mimetype string) {
	h := w.Header()
	h.Set("Content-Type", mimetype)
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, no-store")
}

// registerForms: semua yang dipakai menu Formulir di dashboard.
func registerForms(mux *http.ServeMux, a *app.App, adminOnly func(http.HandlerFunc) http.Handler) {
	reply := func(w http.ResponseWriter, v any, err error) {
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	}
	withID := func(pattern string, h func(w http.ResponseWriter, r *http.Request, id int64)) {
		mux.Handle(pattern, adminOnly(func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil || id <= 0 {
				badRequest(w, "id tidak valid")
				return
			}
			h(w, r, id)
		}))
	}
	form := func(w http.ResponseWriter, r *http.Request, f *store.Form, err error) {
		v, err := a.FormView(r.Context(), f, err)
		reply(w, v, err)
	}

	// ---- Formulir ----

	mux.Handle("GET /api/forms", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		list, total, err := a.FormSummaries(r.Context(), store.FormFilter{Status: q.Get("status"), Q: q.Get("q"), Category: q.Get("category"), Product: q.Get("product"), Campaign: q.Get("campaign"),
			Limit: intParam(r, "limit", 50, 1, 200), Offset: intParam(r, "offset", 0, 0, 1<<30)})
		reply(w, map[string]any{"forms": list, "total": total}, err)
	}))
	mux.Handle("GET /api/forms/meta", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"types": forms.Types, "attrs": forms.LeadAttrs, "actions": forms.Actions, "templates": forms.Templates(), "defaults": forms.DefaultSettings(), "review_states": store.ReviewStates})
	}))
	mux.Handle("GET /api/forms/attention", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		n, err := a.Store.AttentionCount(r.Context())
		reply(w, map[string]int{"count": n}, err)
	}))
	mux.Handle("GET /api/forms/analytics", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		v, err := a.FormReport(r.Context(), 0, intParam(r, "days", 30, 1, 366))
		reply(w, v, err)
	}))
	mux.Handle("GET /api/forms/webhook-secret", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		s, err := a.HookSecret(r.Context())
		reply(w, map[string]string{"secret": s}, err)
	}))
	mux.Handle("POST /api/forms", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in app.FormInput
		if readJSON(w, r, 2<<20, &in) {
			f, err := a.CreateForm(r.Context(), in)
			form(w, r, f, err)
		}
	}))
	withID("GET /api/forms/{id}", func(w http.ResponseWriter, r *http.Request, id int64) {
		f, err := a.Store.GetForm(r.Context(), id)
		form(w, r, f, err)
	})
	withID("PUT /api/forms/{id}", func(w http.ResponseWriter, r *http.Request, id int64) {
		var in app.FormInput
		if readJSON(w, r, 2<<20, &in) {
			f, err := a.UpdateForm(r.Context(), id, in)
			form(w, r, f, err)
		}
	})
	withID("DELETE /api/forms/{id}", func(w http.ResponseWriter, r *http.Request, id int64) {
		reply(w, map[string]bool{"ok": true}, a.Store.DeleteForm(r.Context(), id, time.Now()))
	})
	withID("POST /api/forms/{id}/publish", func(w http.ResponseWriter, r *http.Request, id int64) {
		var in struct {
			Rev int64 `json:"rev"`
		}
		if readJSON(w, r, 4<<10, &in) {
			f, err := a.PublishForm(r.Context(), dashboardActor, id, in.Rev)
			form(w, r, f, err)
		}
	})
	for _, act := range []string{"close", "reopen", "archive", "unarchive"} {
		withID("POST /api/forms/{id}/"+act, func(w http.ResponseWriter, r *http.Request, id int64) {
			f, err := a.SetFormStatus(r.Context(), id, act)
			form(w, r, f, err)
		})
	}
	withID("POST /api/forms/{id}/duplicate", func(w http.ResponseWriter, r *http.Request, id int64) {
		f, err := a.DuplicateForm(r.Context(), id, "")
		form(w, r, f, err)
	})
	withID("POST /api/forms/{id}/preview", func(w http.ResponseWriter, r *http.Request, id int64) {
		path, err := a.PreviewForm(r.Context(), id)
		reply(w, map[string]string{"path": path}, err)
	})
	withID("GET /api/forms/{id}/versions", func(w http.ResponseWriter, r *http.Request, id int64) {
		v, err := a.Store.FormVersions(r.Context(), id)
		reply(w, v, err)
	})
	withID("POST /api/forms/{id}/restore", func(w http.ResponseWriter, r *http.Request, id int64) {
		var in struct {
			Version int `json:"version"`
		}
		if readJSON(w, r, 4<<10, &in) {
			f, err := a.RestoreForm(r.Context(), id, in.Version)
			form(w, r, f, err)
		}
	})
	withID("GET /api/forms/{id}/analytics", func(w http.ResponseWriter, r *http.Request, id int64) {
		v, err := a.FormReport(r.Context(), id, intParam(r, "days", 30, 1, 366))
		reply(w, v, err)
	})
	withID("GET /api/forms/{id}/export", func(w http.ResponseWriter, r *http.Request, id int64) {
		format := r.URL.Query().Get("format")
		name, data, n, err := a.ExportResponses(r.Context(), id, format, responseFilter(r))
		if err != nil {
			writeErr(w, err)
			return
		}
		a.Audit(r.Context(), dashboardActor, "ekspor_jawaban", "form_id="+strconv.FormatInt(id, 10), true, strconv.Itoa(n)+" jawaban, "+format)
		types := map[string]string{"csv": "text/csv; charset=utf-8", "xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}
		sendFile(w, name, types[format])
		_, _ = w.Write(data)
	})

	// ---- Workflow ----

	withID("POST /api/forms/{id}/test-workflow", func(w http.ResponseWriter, r *http.Request, id int64) {
		var in struct {
			Event      string         `json:"event"`
			ResponseID int64          `json:"response_id"`
			Answers    map[string]any `json:"answers"`
		}
		if readJSON(w, r, 256<<10, &in) {
			v, err := a.TestWorkflow(r.Context(), id, in.ResponseID, in.Event, in.Answers)
			reply(w, v, err)
		}
	})
	withID("GET /api/forms/{id}/runs", func(w http.ResponseWriter, r *http.Request, id int64) {
		v, err := a.Store.WorkflowRuns(r.Context(), id, 0, r.URL.Query().Get("status"), intParam(r, "limit", 50, 1, 200), intParam(r, "offset", 0, 0, 1<<30))
		reply(w, v, err)
	})
	withID("POST /api/form-runs/{id}/retry", func(w http.ResponseWriter, r *http.Request, id int64) {
		reply(w, map[string]bool{"ok": true}, a.RetryRun(r.Context(), id))
	})

	// ---- Link personal ----

	withID("GET /api/forms/{id}/links", func(w http.ResponseWriter, r *http.Request, id int64) {
		list, total, err := a.FormLinks(r.Context(), id, idParam(r, "lead_id"), intParam(r, "limit", 50, 1, 200), intParam(r, "offset", 0, 0, 1<<30))
		reply(w, map[string]any{"links": list, "total": total}, err)
	})
	withID("POST /api/forms/{id}/links", func(w http.ResponseWriter, r *http.Request, id int64) {
		var in struct {
			LeadID int64 `json:"lead_id"`
			Days   int   `json:"days"`
		}
		if readJSON(w, r, 4<<10, &in) {
			v, err := a.CreateFormLink(r.Context(), dashboardActor, id, in.LeadID, in.Days)
			reply(w, v, err)
		}
	})
	withID("POST /api/form-links/{id}/revoke", func(w http.ResponseWriter, r *http.Request, id int64) {
		v, err := a.RevokeFormLink(r.Context(), dashboardActor, id)
		reply(w, v, err)
	})
	withID("POST /api/form-links/{id}/prepare", func(w http.ResponseWriter, r *http.Request, id int64) {
		var in struct {
			Server  string `json:"server"`
			Session string `json:"session"`
			Text    string `json:"text"`
		}
		if readJSON(w, r, 64<<10, &in) {
			v, err := a.PrepareFormLink(r.Context(), dashboardActor, id, in.Server, in.Session, in.Text)
			reply(w, v, err)
		}
	})
	mux.Handle("POST /api/form-links/confirm", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Code string `json:"confirm_code"`
		}
		if readJSON(w, r, 4<<10, &in) {
			v, err := a.ConfirmFormLink(r.Context(), in.Code)
			reply(w, v, err)
		}
	}))
	withID("GET /api/leads/{id}/forms", func(w http.ResponseWriter, r *http.Request, id int64) {
		v, err := a.LeadForms(r.Context(), id)
		reply(w, v, err)
	})

	// ---- Jawaban ----

	mux.Handle("GET /api/form-responses", adminOnly(func(w http.ResponseWriter, r *http.Request) {
		list, total, err := a.Store.ListResponses(r.Context(), responseFilter(r))
		reply(w, map[string]any{"responses": list, "total": total}, err)
	}))
	withID("GET /api/form-responses/{id}", func(w http.ResponseWriter, r *http.Request, id int64) {
		v, err := a.ResponseDetail(r.Context(), id)
		reply(w, v, err)
	})
	withID("PATCH /api/form-responses/{id}", func(w http.ResponseWriter, r *http.Request, id int64) {
		var in app.ReviewInput
		if !readJSON(w, r, 64<<10, &in) {
			return
		}
		if _, err := a.ReviewResponse(r.Context(), dashboardActor, id, in); err != nil {
			writeErr(w, err)
			return
		}
		v, err := a.ResponseDetail(r.Context(), id)
		reply(w, v, err)
	})
	withID("DELETE /api/form-responses/{id}", func(w http.ResponseWriter, r *http.Request, id int64) {
		reply(w, map[string]bool{"ok": true}, a.DeleteResponse(r.Context(), id))
	})
	withID("POST /api/form-responses/{id}/analyze", func(w http.ResponseWriter, r *http.Request, id int64) {
		v, err := a.AnalyzeResponse(r.Context(), id)
		reply(w, v, err)
	})
	withID("GET /api/form-responses/{id}/files/{file}", func(w http.ResponseWriter, r *http.Request, id int64) {
		ref, path, err := a.ResponseFile(r.Context(), id, r.PathValue("file"))
		if err != nil {
			writeErr(w, err)
			return
		}
		f, err := os.Open(path)
		if err != nil {
			writeErr(w, store.ErrNotFound)
			return
		}
		defer f.Close()
		sendFile(w, ref.Name, ref.Mimetype)
		_, _ = io.Copy(w, f)
	})
}
