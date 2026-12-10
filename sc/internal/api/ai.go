package api

import (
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

	mux.HandleFunc("POST /api/agent/ask", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Question string `json:"question"`
			Server   int64  `json:"server"`
			Database string `json:"database"`
		}
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		res, err := assistant.AskAgent(r.Context(), in.Question, in.Server, in.Database)
		if err != nil {
			// What the agent did before it failed (a skill saved) still matters to the screen.
			writeJSON(w, statusFor(err), map[string]any{"error": err.Error(), "partial": res})
			return
		}
		writeJSON(w, http.StatusOK, res)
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
