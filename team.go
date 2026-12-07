package main

// Team admins: owner up to 10 site admins add kar sakta hai (naam, Gmail, phone, age, photo URL,
// Telegram / WhatsApp). Contact page par ye list sab ko dikhti hai (sirf naam, photo, Telegram/WhatsApp);
// Gmail / phone / age sirf owner ko. User kisi admin ko message kare to message us admin ke naam se
// jaata hai aur AI usi ke taraf se jawab deta hai.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	cTeamKey = "team"
	maxTeam  = 10
)

type TeamAdmin struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Email    string    `json:"email,omitempty"`
	Phone    string    `json:"phone,omitempty"`
	Age      int       `json:"age,omitempty"`
	Photo    string    `json:"photo,omitempty"`
	Telegram string    `json:"telegram,omitempty"`
	WhatsApp string    `json:"whatsapp,omitempty"`
	T        time.Time `json:"t"`
}

var (
	reTeamEmail = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)
	reTeamTG    = regexp.MustCompile(`^[A-Za-z0-9_]{4,32}$`)
)

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (h *Hub) loadTeam(b []byte) {
	var s struct {
		L []*TeamAdmin `json:"l"`
	}
	if json.Unmarshal(b, &s) == nil {
		h.vip.team = s.L
	}
}

func (h *Hub) saveTeamLocked() {
	h.put(cSettings, cTeamKey, struct {
		L []*TeamAdmin `json:"l"`
	}{h.vip.team})
}

// TeamList: full=true to Gmail/phone/age bhi (sirf owner ke liye)
func (h *Hub) TeamList(full bool) []*TeamAdmin {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*TeamAdmin, 0, len(h.vip.team))
	for _, t := range h.vip.team {
		c := *t
		if !full {
			c.Email, c.Phone, c.Age = "", "", 0
		}
		out = append(out, &c)
	}
	return out
}

func (h *Hub) TeamByID(id string) *TeamAdmin {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, t := range h.vip.team {
		if t.ID == id {
			c := *t
			return &c
		}
	}
	return nil
}

func (h *Hub) TeamAdd(in TeamAdmin) (*TeamAdmin, error) {
	in.Name = oneLine(in.Name, 40)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if utf8.RuneCountInString(in.Name) < 2 {
		return nil, herr(400, "Enter the admin's name.")
	}
	if !reTeamEmail.MatchString(in.Email) || len(in.Email) > 120 {
		return nil, herr(400, "Enter a valid Gmail / email address.")
	}
	ph := digitsOnly(in.Phone)
	if len(ph) < 8 || len(ph) > 15 {
		return nil, herr(400, "Enter a valid phone number (8-15 digits).")
	}
	in.Phone = ph
	if in.Age < 15 || in.Age > 99 {
		return nil, herr(400, "Enter a valid age (15-99).")
	}
	in.Photo = strings.TrimSpace(in.Photo)
	if in.Photo != "" {
		u, err := url.Parse(in.Photo)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(in.Photo) > 400 {
			return nil, herr(400, "Photo must be a full image URL starting with https://")
		}
	}
	tg := strings.TrimSpace(in.Telegram)
	tg = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(tg, "https://"), "http://"), "t.me/")
	tg = strings.TrimPrefix(tg, "@")
	if tg != "" && !reTeamTG.MatchString(tg) {
		return nil, herr(400, "Telegram username looks wrong (letters, digits, underscore).")
	}
	in.Telegram = tg
	wa := digitsOnly(in.WhatsApp)
	if wa != "" && (len(wa) < 8 || len(wa) > 15) {
		return nil, herr(400, "WhatsApp number must be 8-15 digits with country code.")
	}
	in.WhatsApp = wa
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.vip.team) >= maxTeam {
		return nil, herr(400, "You already have %d admins. Remove one first.", maxTeam)
	}
	for _, t := range h.vip.team {
		if t.Email == in.Email {
			return nil, herr(409, "This email is already an admin.")
		}
	}
	in.ID = randHex(3)
	in.T = time.Now()
	t := in
	h.vip.team = append(h.vip.team, &t)
	h.saveTeamLocked()
	c := t
	return &c, nil
}

func (h *Hub) TeamRemove(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, t := range h.vip.team {
		if t.ID == id {
			h.vip.team = append(h.vip.team[:i:i], h.vip.team[i+1:]...)
			h.saveTeamLocked()
			return true
		}
	}
	return false
}

// teamPromptLine: AI ko batata hai ki wo kis admin ki taraf se jawab de raha hai
func (a *Accounts) teamPromptLine(t *TeamAdmin) string {
	if t == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\nTEAM ADMIN: this chat is addressed to " + strconv.Quote(t.Name) + ", an admin on the site team (not the owner). You are the automated assistant answering for them; never pretend to be a human or to be them. ")
	if t.Telegram != "" || t.WhatsApp != "" {
		sb.WriteString("If the user wants them personally, share these contacts:")
		if t.Telegram != "" {
			sb.WriteString(" Telegram @" + t.Telegram + ".")
		}
		if t.WhatsApp != "" {
			sb.WriteString(" WhatsApp +" + t.WhatsApp + ".")
		}
	} else {
		sb.WriteString("This admin has no public contact; say the message has been passed on and they will reply soon.")
	}
	sb.WriteString("\n")
	return sb.String()
}

func (a *Accounts) teamRoutes(mux *http.ServeMux) {
	h := a.hub
	mux.HandleFunc("/api/team", func(w http.ResponseWriter, r *http.Request) {
		out := map[string]any{"team": h.TeamList(false), "max": maxTeam}
		if a.isAdmin(a.user(r)) {
			out["full"] = h.TeamList(true)
		}
		writeJSON(w, out)
	})
	mux.HandleFunc("/api/team/add", func(w http.ResponseWriter, r *http.Request) {
		var b TeamAdmin
		if !post(w, r, 4096, &b) {
			return
		}
		if !a.isAdmin(a.user(r)) {
			fail(w, herr(403, "Only the owner can add admins."))
			return
		}
		t, err := h.TeamAdd(b)
		if err != nil {
			fail(w, err)
			return
		}
		okJSON(w, map[string]any{"admin": t})
	})
	mux.HandleFunc("/api/team/remove", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			ID string `json:"id"`
		}
		if !post(w, r, 512, &b) {
			return
		}
		if !a.isAdmin(a.user(r)) {
			fail(w, herr(403, "Only the owner can remove admins."))
			return
		}
		okJSON(w, map[string]any{"removed": h.TeamRemove(b.ID)})
	})
}
