package api

import (
	"net/http"
	"os"
	"strings"
	"time"

	"kleos/internal/model"
)

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	// pid lets a second start find out that this studio already runs.
	res := map[string]any{"ok": true, "app": "Kleos Studio", "version": s.Version, "time": time.Now().UTC(), "pid": os.Getpid()}
	if s.PreviousVersion != "" {
		res["previous"] = s.PreviousVersion
	}
	ok(w, res)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	n, err := s.Store.CountUsers(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	mode := "open"
	if n > 0 {
		mode = "team"
	}
	var user *model.User
	if n == 0 {
		if (s.Exposed || proxied(r)) && !localRequest(r) {
			mode = "setup" // shared without accounts: only the studio computer can create the first admin
		} else {
			user = localUser
		}
	} else if c, err := r.Cookie(sessionCookie); err == nil {
		if u, err := s.Store.SessionUser(r.Context(), c.Value); err == nil {
			user = u
		}
	}
	ok(w, map[string]any{"user": user, "mode": mode, "authenticated": user != nil, "version": s.Version,
		"agency": s.Settings.Get().AgencyName})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	ttl := 30 * 24 * time.Hour
	tok, u, err := s.Store.Login(r.Context(), in.Email, in.Password, ttl)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "%v", err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(ttl), Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
	s.activityAs(u.Name, "auth.login", u.Name+" signed in", 0, "")
	ok(w, map[string]any{"user": u})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.Store.Logout(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	ok(w, map[string]any{"ok": true})
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, users)
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	n, _ := s.Store.CountUsers(r.Context())
	if n == 0 {
		in.Role = model.RoleAdmin // the first account is always an admin
	}
	u, err := s.Store.CreateUser(r.Context(), strings.TrimSpace(in.Name), in.Email, in.Password, in.Role)
	if err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "team.user", "Added team member "+u.Name+" ("+u.Role+")", 0, "")
	if n == 0 {
		// Sign the first admin in right away so the studio does not lock them out.
		tok, _, err := s.Store.Login(r.Context(), in.Email, in.Password, 30*24*time.Hour)
		if err == nil {
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true,
				SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(30 * 24 * time.Hour)})
		}
	}
	ok(w, u)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Name     string `json:"name"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if err := s.Store.UpdateUser(r.Context(), id, in.Name, in.Role, in.Password); err != nil {
		fail(w, err)
		return
	}
	u, err := s.Store.GetUser(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, u)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	users, _ := s.Store.ListUsers(r.Context())
	admins := 0
	for _, u := range users {
		if u.Role == model.RoleAdmin && u.ID != id {
			admins++
		}
	}
	if admins == 0 && len(users) > 1 {
		writeErr(w, http.StatusBadRequest, "keep at least one admin")
		return
	}
	if err := s.Store.DeleteUser(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	t, err := s.Store.ListAPITokens(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	ok(w, t)
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	tok, info, err := s.Store.CreateAPIToken(r.Context(), in.Name, userOf(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	s.activity(r, "team.token", "Created API token "+info.Name, 0, "")
	ok(w, map[string]any{"token": tok, "info": info})
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	if err := s.Store.DeleteAPIToken(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	ok(w, map[string]any{"ok": true})
}
