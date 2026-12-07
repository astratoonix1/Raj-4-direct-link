package main

// Team admins: owner up to 10 site admins add kar sakta hai (naam, Gmail, phone, age, photo URL,
// Telegram / WhatsApp). Contact page par ye list sab ko dikhti hai (sirf naam, photo, Telegram/WhatsApp);
// Gmail / phone / age sirf owner ko. User kisi admin ko message kare to message us admin ke naam se
// jaata hai aur AI usi ke taraf se jawab deta hai.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	cTeamKey  = "team"
	cTeamApps = "teamapps"
	maxApps   = 30
	maxTeam   = 10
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

func (h *Hub) loadTeamApps(b []byte) {
	var s struct {
		L []*TeamAdmin `json:"l"`
	}
	if json.Unmarshal(b, &s) == nil {
		h.vip.teamApps = s.L
	}
}

func (h *Hub) saveAppsLocked() {
	h.put(cSettings, cTeamApps, struct {
		L []*TeamAdmin `json:"l"`
	}{h.vip.teamApps})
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

func validateTeam(in TeamAdmin) (TeamAdmin, error) {
	in.Name = oneLine(in.Name, 40)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if utf8.RuneCountInString(in.Name) < 2 {
		return in, herr(400, "Enter the admin's name.")
	}
	if !reTeamEmail.MatchString(in.Email) || len(in.Email) > 120 {
		return in, herr(400, "Enter a valid Gmail / email address.")
	}
	ph := digitsOnly(in.Phone)
	if len(ph) < 8 || len(ph) > 15 {
		return in, herr(400, "Enter a valid phone number (8-15 digits).")
	}
	in.Phone = ph
	if in.Age < 15 || in.Age > 99 {
		return in, herr(400, "Enter a valid age (15-99).")
	}
	in.Photo = strings.TrimSpace(in.Photo)
	if in.Photo != "" {
		u, err := url.Parse(in.Photo)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(in.Photo) > 400 {
			return in, herr(400, "Photo must be a full image URL starting with https://")
		}
	}
	tg := strings.TrimSpace(in.Telegram)
	tg = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(tg, "https://"), "http://"), "t.me/")
	tg = strings.TrimPrefix(tg, "@")
	if tg != "" && !reTeamTG.MatchString(tg) {
		return in, herr(400, "Telegram username looks wrong (letters, digits, underscore).")
	}
	in.Telegram = tg
	wa := digitsOnly(in.WhatsApp)
	if wa != "" && (len(wa) < 8 || len(wa) > 15) {
		return in, herr(400, "WhatsApp number must be 8-15 digits with country code.")
	}
	in.WhatsApp = wa
	return in, nil
}

func (h *Hub) TeamAdd(in TeamAdmin) (*TeamAdmin, error) {
	in, err := validateTeam(in)
	if err != nil {
		return nil, err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.teamAddLocked(in)
}

func (h *Hub) teamAddLocked(in TeamAdmin) (*TeamAdmin, error) {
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
	mux.HandleFunc("/api/team/apply", func(w http.ResponseWriter, r *http.Request) {
		var b TeamAdmin
		if !post(w, r, 4096, &b) {
			return
		}
		b.ID, b.T = "", time.Time{}
		if _, err := h.TeamApply(b, clientIP(r)); err != nil {
			fail(w, err)
			return
		}
		okJSON(w, nil)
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

const teamUsage = "👥 TEAM ADMINS\n\n" +
	"Add:\n/addadmin Naam | Gmail | Phone | Age | Photo URL | Telegram | WhatsApp\n" +
	"(pehle 4 zaroori; baaki optional — chhodna ho to - likho)\n\n" +
	"Jaise:\n/addadmin Amit Kumar | amit@gmail.com | 9876543210 | 24\n" +
	"/addadmin Priya | priya@gmail.com | 9876500000 | 22 | https://site.com/p.jpg | priya_tg | 919876500000\n\n" +
	"/admins — list (Gmail, phone, age ke saath)\n/rmadmin 2 — list ka number (ya ID) daalke hatao\n\nMax %d admins."

func (a *App) teamCommand(m *tgbotapi.Message, arg string) bool {
	cmd := m.Command()
	if cmd == "approve" || cmd == "reject" || cmd == "applications" {
		return a.teamAppCommand(m, arg)
	}
	if cmd != "addadmin" && cmd != "admins" && cmd != "rmadmin" {
		return false
	}
	chat := m.Chat.ID
	switch cmd {
	case "addadmin":
		parts := strings.Split(arg, "|")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
			if parts[i] == "-" {
				parts[i] = ""
			}
		}
		if len(parts) < 4 {
			a.send(chat, fmt.Sprintf(teamUsage, maxTeam))
			return true
		}
		for len(parts) < 7 {
			parts = append(parts, "")
		}
		age, _ := strconv.Atoi(digitsOnly(parts[3]))
		t, err := a.hub.TeamAdd(TeamAdmin{Name: parts[0], Email: parts[1], Phone: parts[2], Age: age, Photo: parts[4], Telegram: parts[5], WhatsApp: parts[6]})
		if err != nil {
			msg := "error"
			if he, ok := err.(*HubErr); ok {
				msg = he.Msg
			}
			a.send(chat, "❌ "+msg+"\n\n"+fmt.Sprintf(teamUsage, maxTeam))
			return true
		}
		a.send(chat, fmt.Sprintf("✅ Admin add ho gaya: %s (%d/%d)\nContact Owner page par sabko dikhega.", t.Name, len(a.hub.TeamList(false)), maxTeam))
	case "rmadmin":
		arg = strings.TrimSpace(arg)
		l := a.hub.TeamList(true)
		id := arg
		if n, err := strconv.Atoi(arg); err == nil && n >= 1 && n <= len(l) {
			id = l[n-1].ID
		}
		if arg == "" || !a.hub.TeamRemove(id) {
			a.send(chat, "❌ Aisa admin nahi mila. /admins se number dekho, phir /rmadmin <number>")
			return true
		}
		a.send(chat, "🗑 Admin hata diya.")
	default:
		l := a.hub.TeamList(true)
		if len(l) == 0 {
			a.send(chat, fmt.Sprintf(teamUsage, maxTeam))
			return true
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "👥 Team admins (%d/%d)\n", len(l), maxTeam)
		for i, t := range l {
			fmt.Fprintf(&sb, "\n%d. %s\n   %s · %s · %d yrs", i+1, t.Name, t.Email, t.Phone, t.Age)
			if t.Telegram != "" {
				sb.WriteString("\n   ✈️ @" + t.Telegram)
			}
			if t.WhatsApp != "" {
				sb.WriteString("\n   💬 +" + t.WhatsApp)
			}
		}
		sb.WriteString("\n\nHatane ke liye: /rmadmin <number>")
		a.send(chat, sb.String())
	}
	return true
}

// ---------- applications: koi bhi form bhare -> owner bot mein approve/reject ----------

func (h *Hub) TeamApps() []*TeamAdmin {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*TeamAdmin, len(h.vip.teamApps))
	for i, t := range h.vip.teamApps {
		c := *t
		out[i] = &c
	}
	return out
}

func (h *Hub) TeamApply(in TeamAdmin, ip string) (*TeamAdmin, error) {
	in, err := validateTeam(in)
	if err != nil {
		return nil, err
	}
	if !h.rl.allow("tapply:"+ip, 3, time.Hour) {
		return nil, herr(429, "Too many applications. Please try again later.")
	}
	h.mu.Lock()
	for _, t := range h.vip.team {
		if t.Email == in.Email {
			h.mu.Unlock()
			return nil, herr(409, "This email is already an admin.")
		}
	}
	for _, t := range h.vip.teamApps {
		if t.Email == in.Email {
			h.mu.Unlock()
			return nil, herr(409, "An application with this email is already waiting for approval.")
		}
	}
	if len(h.vip.teamApps) >= maxApps {
		h.mu.Unlock()
		return nil, herr(429, "Too many pending applications right now. Please try again later.")
	}
	in.ID = randHex(3)
	in.T = time.Now()
	t := in
	h.vip.teamApps = append(h.vip.teamApps, &t)
	h.saveAppsLocked()
	c := t
	cb := h.OnTeamApply
	h.mu.Unlock()
	if cb != nil {
		go cb(&c)
	}
	return &c, nil
}

func (h *Hub) TeamApprove(id string) (*TeamAdmin, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, t := range h.vip.teamApps {
		if t.ID != id {
			continue
		}
		in := *t
		in.ID = ""
		ad, err := h.teamAddLocked(in)
		if err != nil {
			return nil, err
		}
		h.vip.teamApps = append(h.vip.teamApps[:i:i], h.vip.teamApps[i+1:]...)
		h.saveAppsLocked()
		return ad, nil
	}
	return nil, herr(404, "Ye application nahi mili (shayad pehle hi approve/reject ho chuki).")
}

func (h *Hub) TeamReject(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, t := range h.vip.teamApps {
		if t.ID == id {
			h.vip.teamApps = append(h.vip.teamApps[:i:i], h.vip.teamApps[i+1:]...)
			h.saveAppsLocked()
			return true
		}
	}
	return false
}

func appText(t *TeamAdmin) string {
	s := fmt.Sprintf("🙋 Naya ADMIN application\n\n👤 %s\n📧 %s (verify nahi hua)\n📞 %s\n🎂 %d saal", t.Name, t.Email, t.Phone, t.Age)
	if t.Telegram != "" {
		s += "\n✈️ @" + t.Telegram
	}
	if t.WhatsApp != "" {
		s += "\n💬 +" + t.WhatsApp
	}
	if t.Photo != "" {
		s += "\n🖼 " + t.Photo
	}
	return s + "\n\n🆔 " + t.ID
}

func (a *App) notifyTeamApply(t *TeamAdmin) {
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("✅ Approve", "ta:"+t.ID),
		tgbotapi.NewInlineKeyboardButtonData("❌ Reject", "tr:"+t.ID),
	))
	a.toAdmins(appText(t)+"\n\n(Ya: /approve "+t.ID+" · /reject "+t.ID+")", &kb)
}

// teamCallback: Approve / Reject buttons
func (a *App) teamCallback(cq *tgbotapi.CallbackQuery) bool {
	p := strings.SplitN(cq.Data, ":", 2)
	if len(p) != 2 || (p[0] != "ta" && p[0] != "tr") {
		return false
	}
	res := ""
	if p[0] == "ta" {
		ad, err := a.hub.TeamApprove(p[1])
		if err != nil {
			res = "❌ "
			if he, ok := err.(*HubErr); ok {
				res += he.Msg
			}
		} else {
			res = "✅ Approved — " + ad.Name + " ab admin hai"
		}
	} else if a.hub.TeamReject(p[1]) {
		res = "❌ Reject kar diya"
	} else {
		res = "Ye application pehle hi nipat chuki hai."
	}
	a.bot.Request(tgbotapi.NewCallback(cq.ID, res))
	if cq.Message != nil {
		txt := cq.Message.Text
		if i := strings.Index(txt, "\n\n(Ya:"); i > 0 {
			txt = txt[:i]
		}
		a.bot.Request(tgbotapi.NewEditMessageText(cq.Message.Chat.ID, cq.Message.MessageID, txt+"\n\n"+res))
	}
	return true
}

func (a *App) teamAppCommand(m *tgbotapi.Message, arg string) bool {
	chat := m.Chat.ID
	arg = strings.TrimSpace(arg)
	apps := a.hub.TeamApps()
	pick := func() string {
		if n, err := strconv.Atoi(arg); err == nil && n >= 1 && n <= len(apps) {
			return apps[n-1].ID
		}
		return arg
	}
	switch m.Command() {
	case "approve":
		ad, err := a.hub.TeamApprove(pick())
		if err != nil || arg == "" {
			msg := "/approve <number ya ID> — /applications se dekho"
			if he, ok := err.(*HubErr); ok && arg != "" {
				msg = he.Msg
			}
			a.send(chat, "❌ "+msg)
			return true
		}
		a.send(chat, "✅ Approved — "+ad.Name+" ab admin hai.")
	case "reject":
		if arg == "" || !a.hub.TeamReject(pick()) {
			a.send(chat, "❌ /reject <number ya ID> — /applications se dekho")
			return true
		}
		a.send(chat, "❌ Application reject kar di.")
	default:
		if len(apps) == 0 {
			a.send(chat, "Abhi koi pending application nahi hai.")
			return true
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "🙋 Pending applications (%d)\n", len(apps))
		for i, t := range apps {
			fmt.Fprintf(&sb, "\n%d. %s · %s · %s · %d yrs · 🆔 %s", i+1, t.Name, t.Email, t.Phone, t.Age, t.ID)
		}
		sb.WriteString("\n\n/approve <number> · /reject <number>")
		a.send(chat, sb.String())
	}
	return true
}
