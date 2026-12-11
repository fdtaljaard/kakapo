package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"sqlmonitor/internal/domain"
	"sqlmonitor/internal/service"
)

// aiRoutes are the AI settings, the skills and the SQL agent (docs/phase5y-contract.md). The API key
// comes in on PUT /api/ai/key and never goes out: the settings carry only whether a key is saved and
// its hint. The skills are case-file data and come from the service; the key, the model and the agent
// are the AI's.
func aiRoutes(mux *http.ServeMux, svc *service.Service, assistant *service.AI) {
	mux.HandleFunc("GET /api/ai", func(w http.ResponseWriter, r *http.Request) {
		settings, err := assistant.AISettings(r.Context())
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	})

	// Checks the key with Anthropic first (free); stores it only when it is accepted.
	mux.HandleFunc("PUT /api/ai/key", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Key string `json:"key"`
		}
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		settings, err := assistant.SaveAIKey(r.Context(), in.Key)
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	})

	mux.HandleFunc("DELETE /api/ai/key", func(w http.ResponseWriter, r *http.Request) {
		settings, err := assistant.RemoveAIKey(r.Context())
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	})

	mux.HandleFunc("PUT /api/ai/model", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Model string `json:"model"`
		}
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		settings, err := assistant.SetAIModel(r.Context(), in.Model)
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	})

	// How far the AI may reach on one server. A level that is not built yet is refused (409).
	mux.HandleFunc("PUT /api/ai/access", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Server int64  `json:"server"`
			Access string `json:"access"`
		}
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		settings, err := assistant.SetAIAccess(r.Context(), in.Server, in.Access)
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, settings)
	})

	// One short message with the saved key. It costs a little on the user's key.
	mux.HandleFunc("POST /api/ai/test-message", func(w http.ResponseWriter, r *http.Request) {
		reply, err := assistant.AITestMessage(r.Context())
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, reply)
	})

	// The skills an ask about ?server=&database= would see; neither for global only.
	mux.HandleFunc("GET /api/skills", func(w http.ResponseWriter, r *http.Request) {
		id, db, err := skillPlace(r.URL.Query().Get("server"), r.URL.Query().Get("database"))
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		list, err := svc.Skills(r.Context(), id, db)
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	})

	mux.HandleFunc("POST /api/skills", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text     string            `json:"text"`
			Scope    domain.SkillScope `json:"scope"`
			Server   int64             `json:"server"`
			Database string            `json:"database"`
		}
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		k, err := svc.UploadSkill(r.Context(), in.Text, in.Scope, in.Server, in.Database)
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, k)
	})

	mux.HandleFunc("GET /api/skills/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := skillID(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		k, err := svc.Skill(r.Context(), id)
		if err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		writeJSON(w, http.StatusOK, k)
	})

	mux.HandleFunc("DELETE /api/skills/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := skillID(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := svc.RemoveSkill(r.Context(), id); err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// One question to the SQL agent: on its own, or the next one of a conversation kakapo keeps
	// (service.AgentAsk says what the body holds).
	mux.HandleFunc("POST /api/agent/ask", func(w http.ResponseWriter, r *http.Request) {
		var in service.AgentAsk
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		res, err := assistant.Ask(r.Context(), in, nil)
		if err != nil {
			// What the agent did before it failed (a skill saved) still matters to the screen.
			writeJSON(w, statusFor(err), map[string]any{"error": err.Error(), "partial": res})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	// The person's no to a statement the agent proposed (service.AI.DeclineStatement). Their yes is an
	// ask with "run" set.
	mux.HandleFunc("POST /api/agent/decline", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Conversation string `json:"conversation"`
			Statement    string `json:"statement"`
		}
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := assistant.DeclineStatement(r.Context(), in.Conversation, in.Statement); err != nil {
			writeError(w, statusFor(err), err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// The same ask, answered as a stream of server-sent events so the page shows the answer while it
	// is written. Each event is one "data:" line of JSON with a type: "text", "reset" and "step" as
	// service.AgentEvent says, then one last event, "done" with the answer or "error" with the words
	// and what was done before it failed. An ask refused before anything was written (no key, a page
	// too long, a conversation kakapo no longer has) is answered as the route above answers it, with
	// its status and no stream. Closing the request stops the ask.
	mux.HandleFunc("POST /api/agent/ask/stream", func(w http.ResponseWriter, r *http.Request) {
		var in service.AgentAsk
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}
		started := false
		send := func(event any) {
			if !started {
				started = true
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("X-Accel-Buffering", "no")
				w.WriteHeader(http.StatusOK)
			}
			body, _ := json.Marshal(event)
			fmt.Fprintf(w, "data: %s\n\n", body)
			flusher.Flush()
		}
		res, err := assistant.Ask(r.Context(), in, func(e service.AgentEvent) { send(e) })
		switch {
		case err == nil:
			send(map[string]any{"type": "done", "answer": res})
		case started:
			send(map[string]any{"type": "error", "error": err.Error(), "answer": res})
		default:
			writeJSON(w, statusFor(err), map[string]any{"error": err.Error(), "partial": res})
		}
	})
}

func skillID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("skill id must be a positive number, not %q", r.PathValue("id"))
	}
	return id, nil
}

func skillPlace(server, database string) (int64, string, error) {
	if server == "" {
		if database != "" {
			return 0, "", fmt.Errorf("a database needs its server")
		}
		return 0, "", nil
	}
	id, err := strconv.ParseInt(server, 10, 64)
	if err != nil || id <= 0 {
		return 0, "", fmt.Errorf("server must be a positive number, not %q", server)
	}
	return id, database, nil
}
