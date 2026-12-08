package controlplane

import (
	"net/http"

	"docker-paas/internal/store"
)

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	email, password, err := readLogin(w, r)
	if err != nil {
		s.writeErr(w, r, err, "/login")
		return
	}
	token, user, err := s.backend.CreateSession(r.Context(), email, password)
	if err != nil {
		s.writeErr(w, r, err, "/login")
		return
	}
	setSessionCookie(w, token)
	if isForm(r) {
		http.Redirect(w, r, "/apps", http.StatusSeeOther)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		_ = s.backend.DeleteSession(r.Context(), cookie.Value)
	}
	clearSessionCookie(w)
	if isForm(r) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	user, _ := r.Context().Value(userKey).(store.User)
	writeJSON(w, http.StatusOK, user)
}

func readLogin(w http.ResponseWriter, r *http.Request) (string, string, error) {
	if isForm(r) {
		if err := r.ParseForm(); err != nil {
			return "", "", err
		}
		return r.PostFormValue("email"), r.PostFormValue("password"), nil
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &body); err != nil {
		return "", "", err
	}
	return body.Email, body.Password, nil
}
