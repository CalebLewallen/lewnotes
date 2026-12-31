package api

import (
	"net/http"
	"time"

	"github.com/caleblewallen/lewnotes/server/internal/auth"
	"github.com/caleblewallen/lewnotes/server/internal/prefs"
)

type prefsResponse struct {
	Theme string `json:"theme"`
}

func handleGetPrefs(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := auth.FromContext(r.Context())
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in or provide a valid device token.")
			return
		}
		if opts.Prefs == nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "prefs_unavailable", "Preferences are not configured.")
			return
		}
		values, err := opts.Prefs.All(r.Context(), principal.UserID)
		if err != nil {
			opts.Logger.Error("read preferences", "error", err)
			writeProblem(w, r, http.StatusInternalServerError, "prefs_failed", "Could not read preferences.")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, buildPrefsResponse(values))
	}
}

func handleUpdatePrefs(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := auth.FromContext(r.Context())
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Sign in or provide a valid device token.")
			return
		}
		if opts.Prefs == nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "prefs_unavailable", "Preferences are not configured.")
			return
		}
		var body struct {
			Theme *string `json:"theme"`
		}
		if err := decodeSmallJSON(r, &body); err != nil || body.Theme == nil {
			writeProblem(w, r, http.StatusBadRequest, "invalid_body", `Request body must be JSON like {"theme":"light"}.`)
			return
		}
		theme := *body.Theme
		if !prefs.ValidTheme(theme) {
			writeProblem(w, r, http.StatusBadRequest, "invalid_theme", "theme must be one of system, light, dark, solarized-light, solarized-dark, or paper.")
			return
		}
		if err := opts.Prefs.Set(r.Context(), principal.UserID, prefs.ThemeKey, theme, time.Now()); err != nil {
			opts.Logger.Error("save preference", "error", err)
			writeProblem(w, r, http.StatusInternalServerError, "prefs_failed", "Could not save the preference.")
			return
		}
		values, err := opts.Prefs.All(r.Context(), principal.UserID)
		if err != nil {
			opts.Logger.Error("read preferences", "error", err)
			writeProblem(w, r, http.StatusInternalServerError, "prefs_failed", "Could not read preferences.")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, buildPrefsResponse(values))
	}
}

func buildPrefsResponse(values map[string]string) prefsResponse {
	theme := values[prefs.ThemeKey]
	if !prefs.ValidTheme(theme) {
		theme = prefs.DefaultTheme
	}
	return prefsResponse{Theme: theme}
}
