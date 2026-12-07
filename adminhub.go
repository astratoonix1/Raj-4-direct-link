package main

// adminhub.go — Telegram admin side: requests, user messages, replies, users, broadcast.

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

var istZone = time.FixedZone("IST", 5*3600+1800)

func fmtIST(t time.Time) string { return t.In(istZone).Format("02 Jan, 03:04 PM") }

func humanLeft(d time.Duration) string {
	if d < time.Minute {
		return "1 min se kam"
	}
	days, hrs, mins := int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hrs)
	case hrs > 0:
		return fmt.Sprintf("%dh %dm", hrs, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

func untilLabel(until time.Time) string {
	if until.IsZero() {
		return "hamesha (jab tak tum unblock na karo)"
	}
	return fmtIST(until) + " (" + humanLeft(time.Until(until)) + " baaki)"
}

var reDur = regexp.MustCompile(`^(\d{1,3})([mhdw])$`)

// splitDur: "x@gmail.com 7d" -> ("x@gmail.com", 7 din). m=minute h=ghanta d=din w=hafta
func splitDur(arg string) (string, time.Duration) {
	var rest []string
	var d time.Duration
	for _, f := range strings.Fields(arg) {
		if g := reDur.FindStringSubmatch(strings.ToLower(f)); g != nil && d == 0 {
			n, _ := strconv.Atoi(g[1])
			unit := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour, "w": 7 * 24 * time.Hour}[g[2]]
			d = time.Duration(n) * unit
			continue
		}
		rest = append(rest, f)
	}
	return strings.Join(rest, " "), d
}

func untilOf(d time.Duration) time.Time {
	if d <= 0 {
		return time.Time{}
	}
	return time.Now().Add(d)
}

var reThread = regexp.MustCompile(`🧵 (T[0-9a-f]{8})`)

func (a *App) toAdmins(text string, kb *tgbotapi.InlineKeyboardMarkup) {
	text = strings.ToValidUTF8(text, "")
	if r := []rune(text); len(r) > 3800 {
		text = string(r[:3800]) + "..."
	}
	for id := range a.cfg.Admins {
		msg := tgbotapi.NewMessage(id, text)
		if kb != nil {
			msg.ReplyMarkup = *kb
		}
		if _, err := a.bot.Send(msg); err != nil {
			a.logger.Warn("admin notify failed")
		}
	}
}

func reqKeyboard(id string) *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("✅ Add ho gayi", "rq:"+id+":a"),
		tgbotapi.NewInlineKeyboardButtonData("⏳ Kaam chal raha", "rq:"+id+":w"),
		tgbotapi.NewInlineKeyboardButtonData("❌ Nahi mili", "rq:"+id+":r"),
	))
	return &kb
}

func reqText(r *Request) string {
	icon := map[string]string{"pending": "🆕", "working": "⏳", "added": "✅", "rejected": "❌"}[r.Status]
	t := fmt.Sprintf("%s Request #%s — %s\n🎬 %s", icon, r.ID, r.Kind, r.Name)
	if r.Year > 0 {
		t += fmt.Sprintf(" (%d)", r.Year)
	}
	if r.Note != "" {
		t += "\n📝 " + r.Note
	}
	who := r.UserName
	if r.Email != "" {
		who += " (" + r.Email + ")"
	}
	t += "\n👤 " + who + "\n📌 Status: " + r.Status + "\n🧵 " + ThreadCode(r.Who)
	return t
}

func (a *App) notifyRequest(r *Request) {
	a.toAdmins(reqText(r)+"\n\n↩️ Is message ko Reply karo toh user ko site par jawab dikhega.", reqKeyboard(r.ID))
}

func (a *App) notifyUserMsg(m *Msg, code, email string) {
	who := m.Name
	if email != "" {
		who += " (" + email + ")"
	}
	if m.To != "" {
		if t := a.hub.TeamByID(m.To); t != nil {
			who += " → 👥 Admin " + t.Name
		}
	}
	a.toAdmins(fmt.Sprintf("📩 Naya message — %s\n\n%s\n\n%s🧵 %s\n↩️ Reply karo, jawab site par dikhega.", who, m.Text, a.idLine(code), code), a.msgKB(code))
	// AI assistant jawab de (agar on hai aur tum 20 min se chup ho)
	if a.acc != nil {
		if r := a.acc.SupportAI(m); r != nil {
			a.toAdmins("🤖 AI ne jawab diya — "+m.Name+"\n\n"+r.Text+"\n\n🧵 "+code+"\n↩️ Tum Reply karoge to AI 20 minute chup rahega.", nil)
		}
	}
}

// idLine: "🆔 NX123456 · 📱 D1a2b3c4d" (user ID aur device code)
func (a *App) idLine(code string) string {
	var parts []string
	if u := a.hub.UserByThread(code); u != nil && u.Pub != "" {
		parts = append(parts, "🆔 "+u.Pub)
	}
	if d := a.hub.DeviceByThread(code); d != "" {
		parts = append(parts, "📱 "+d)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " · ") + "\n"
}

// msgKB: message ke neeche Block buttons (user aur/ya device), abhi ki haalat ke hisaab se.
func (a *App) msgKB(code string) *tgbotapi.InlineKeyboardMarkup {
	var row []tgbotapi.InlineKeyboardButton
	if u := a.hub.UserByThread(code); u != nil {
		if u.Blocked {
			row = append(row, tgbotapi.NewInlineKeyboardButtonData("✅ Unblock user", "bu:"+code))
		} else {
			row = append(row, tgbotapi.NewInlineKeyboardButtonData("🚫 Block user", "bt:"+code))
		}
	}
	if d := a.hub.DeviceByThread(code); d != "" {
		if a.hub.DeviceBlocked(d) {
			row = append(row, tgbotapi.NewInlineKeyboardButtonData("✅ Unblock device", "bw:"+code))
		} else {
			row = append(row, tgbotapi.NewInlineKeyboardButtonData("📵 Block device", "bv:"+code))
		}
	}
	if len(row) == 0 {
		return nil
	}
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(row...))
	return &kb
}

// threadUser: admin ne kisi 🧵 wale message ko Reply karke command bheja ho toh us user ko dhoondho.
func (a *App) threadUser(m *tgbotapi.Message) *User {
	if m.ReplyToMessage == nil {
		return nil
	}
	g := reThread.FindStringSubmatch(m.ReplyToMessage.Text + " " + m.ReplyToMessage.Caption)
	if g == nil {
		return nil
	}
	return a.hub.UserByThread(g[1])
}

// adminReply: admin ne bot ke kisi 🧵 wale message ko reply kiya.
func (a *App) adminReply(m *tgbotapi.Message) bool {
	rm := m.ReplyToMessage
	if rm == nil {
		return false
	}
	g := reThread.FindStringSubmatch(rm.Text + " " + rm.Caption)
	if g == nil {
		return false
	}
	if strings.TrimSpace(m.Text) == "" {
		a.send(m.Chat.ID, "Reply sirf text mein chalega.")
		return true
	}
	if _, err := a.hub.AdminReply(g[1], m.Text); err != nil {
		a.send(m.Chat.ID, "❌ "+err.Error())
		return true
	}
	a.send(m.Chat.ID, "✅ Jawab site par bhej diya.")
	return true
}

// ---------- premium ----------

func payKeyboard(id string) *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("✅ Approve", "pp:"+id+":ok"),
		tgbotapi.NewInlineKeyboardButtonData("❌ Reject", "pp:"+id+":no"),
	))
	return &kb
}

func payText(p *PayReq) string {
	st := map[string]string{"pending": "⏳ check karna baaki", "approved": "✅ Approved", "rejected": "❌ Rejected"}[p.Status]
	return fmt.Sprintf("💳 Premium payment #%s\n👤 %s (%s)\n📦 %s — ₹%d\n🔢 UTR: %s\n🕒 %s\nStatus: %s",
		p.ID, p.Name, p.Email, durHI(p.Months), p.Amount, p.UTR, p.Created.Format("02 Jan 15:04"), st)
}

func (a *App) notifyPayment(p *PayReq) {
	a.toAdmins(payText(p)+"\n\n⚠️ Pehle apne bank / UPI app mein dekho ki ₹"+fmt.Sprint(p.Amount)+" is UTR se aaye hain, tabhi Approve dabao.", payKeyboard(p.ID))
}

func (a *App) premiumCommand(m *tgbotapi.Message, arg string) bool {
	chat := m.Chat.ID
	findUser := func(q string) *User {
		f := strings.Fields(q)
		if len(f) == 0 {
			return nil
		}
		return a.hub.FindUser(f[0])
	}
	switch m.Command() {
	case "code":
		f := strings.Fields(arg)
		months, n := 0, 1
		if len(f) > 0 {
			months, _ = parseDur(f[0])
		}
		if len(f) > 1 {
			n, _ = strconv.Atoi(f[1])
		}
		if months == 0 {
			a.send(chat, "Aise likho: /code <mahine ya din> [kitne code]\nJaise: /code 1 5  ya  /code 15d 5 (15 din ka)")
			return true
		}
		codes, err := a.hub.GenCodes(months, n)
		if err != nil {
			a.send(chat, "❌ "+err.Error())
			return true
		}
		a.send(chat, fmt.Sprintf("🎟 %d code (%s ka har ek, ek hi baar chalega):\n\n%s", len(codes), durHI(months), strings.Join(codes, "\n")))
	case "codes":
		cs := a.hub.UnusedCodes()
		if len(cs) == 0 {
			a.send(chat, "Koi unused code nahi hai. /code 1 5 se banao.")
			return true
		}
		var b strings.Builder
		fmt.Fprintf(&b, "🎟 Unused codes: %d\n\n", len(cs))
		for _, c := range cs {
			fmt.Fprintf(&b, "%s — %s\n", c.Code, durHI(c.Months))
		}
		a.send(chat, b.String())
	case "subs":
		us := a.hub.ActiveSubs()
		if len(us) == 0 {
			a.send(chat, "Abhi koi premium subscriber nahi hai.")
			return true
		}
		var b strings.Builder
		fmt.Fprintf(&b, "👑 Premium subscribers: %d\n\n", len(us))
		for i, u := range us {
			fmt.Fprintf(&b, "%d. %s — %s\n   %s tak\n", i+1, u.Name, u.Email, u.PremiumUntil.Format("02 Jan 2006"))
		}
		a.send(chat, b.String())
	case "grant":
		f := strings.Fields(arg)
		if len(f) != 2 {
			a.send(chat, "Aise likho: /grant <email ya id> <mahine ya din>\nJaise: /grant a@gmail.com 2  ya  /grant a@gmail.com 15d")
			return true
		}
		u := findUser(f[0])
		months, _ := parseDur(f[1])
		if u == nil {
			a.send(chat, "❌ Aisa user nahi mila.")
			return true
		}
		until, err := a.hub.Grant(u.ID, months)
		if err != nil {
			a.send(chat, "❌ "+err.Error())
			return true
		}
		a.send(chat, fmt.Sprintf("👑 %s ko premium mila, %s tak.", u.Email, until.Format("02 Jan 2006")))
	case "revoke":
		u := findUser(arg)
		if u == nil {
			a.send(chat, "Aise likho: /revoke <email ya id>")
			return true
		}
		a.hub.Revoke(u.ID)
		a.send(chat, "Premium hata diya: "+u.Email)
	case "payments":
		ps := a.hub.PendingPayments()
		if len(ps) == 0 {
			a.send(chat, "Koi pending payment nahi hai 🎉")
			return true
		}
		if len(ps) > 15 {
			ps = ps[:15]
		}
		for _, p := range ps {
			a.sendKB(chat, payText(p), payKeyboard(p.ID))
		}
	case "premiumon", "premiumoff":
		on := m.Command() == "premiumon"
		a.hub.SetPremiumEnabled(on)
		if on {
			a.send(chat, "👑 Premium system CHALU. Ab premium titles lock rahenge. (Gmail login chalu hona zaroori hai.)")
		} else {
			a.send(chat, "🆓 Premium system BAND. Ab saare users sab kuch free mein dekh sakte hain. Premium button bhi site se hat gaya. Data (users, payments, codes) safe hai.")
		}
	case "premium":
		f := strings.Fields(arg)
		if len(f) == 0 {
			from := a.cat.PremiumFrom()
			rule := "saal ka rule band (env PREMIUM_FROM_YEAR nahi hai)"
			if from > 0 {
				rule = fmt.Sprintf("%d aur uske baad ke saare titles premium", from)
			}
			state := "🆓 BAND (sab free)"
			if a.hub.PremiumEnabled() {
				state = "👑 CHALU"
			}
			a.send(chat, "Premium system: "+state+"\n/premiumon, /premiumoff se badlo.\n\n👑 Premium rule: "+rule+"\n\nEk title ke liye: /premium <file id> on | off | auto\non = hamesha premium, off = hamesha free, auto = saal ka rule.\n/premiumlist = abhi premium titles.")
			return true
		}
		id, err := strconv.Atoi(f[0])
		if err != nil || len(f) < 2 {
			a.send(chat, "Aise likho: /premium <file id> on|off|auto")
			return true
		}
		access := map[string]string{"on": "premium", "off": "free", "auto": ""}
		ac, ok := access[strings.ToLower(f[1])]
		if !ok {
			a.send(chat, "on, off ya auto likho.")
			return true
		}
		title, ok := a.cat.SetAccess(context.Background(), id, ac)
		if !ok {
			a.send(chat, "❌ Ye file id nahi mila.")
			return true
		}
		a.send(chat, map[string]string{"on": "👑 Premium kiya: ", "off": "🆓 Free kiya: ", "auto": "↩️ Auto rule par: "}[strings.ToLower(f[1])]+title)
	case "premiumlist":
		ts := a.cat.PremiumTitles()
		if len(ts) == 0 {
			a.send(chat, "Abhi koi premium title nahi hai.")
			return true
		}
		a.send(chat, fmt.Sprintf("👑 Premium titles (%d):\n\n%s", len(ts), strings.Join(ts, "\n")))
	default:
		return false
	}
	return true
}

// ---------- users list ----------

const usersPerPage = 6

// renderBlocked: block kiye users aur devices — kab block hua, kab khulega, ✅ Unblock aur 💬 Message.
func (a *App) renderBlocked() (string, *tgbotapi.InlineKeyboardMarkup) {
	var bl []*User
	for _, u := range a.hub.ListUsers() {
		if u.Blocked {
			bl = append(bl, u)
		}
	}
	devs := a.hub.BlockedDevices()
	if len(bl) == 0 && len(devs) == 0 {
		return "🚫 Abhi koi user ya device block nahi hai.", nil
	}
	const maxRows = 8
	var b strings.Builder
	var rows [][]tgbotapi.InlineKeyboardButton
	n := 0
	if len(bl) > 0 {
		fmt.Fprintf(&b, "🚫 Blocked users: %d\n\n", len(bl))
		for _, u := range bl {
			if n >= maxRows {
				break
			}
			n++
			blockedAt := "pata nahi"
			if !u.BlockedAt.IsZero() {
				blockedAt = fmtIST(u.BlockedAt)
			}
			fmt.Fprintf(&b, "%d. %s — %s · %s\n   🕒 Block hua: %s\n   🔓 Unblock: %s\n\n", n, u.Name, u.Email, u.Pub, blockedAt, untilLabel(u.BlockedUntil))
			rows = append(rows, tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("✅ Unblock %d", n), "bl:"+u.ID),
				tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("💬 Message %d", n), "mu:"+u.ID)))
		}
	}
	if len(devs) > 0 {
		fmt.Fprintf(&b, "📵 Blocked devices: %d\n\n", len(devs))
		for _, d := range devs {
			if n >= maxRows {
				break
			}
			n++
			fmt.Fprintf(&b, "%d. %s · %s\n   🕒 Block hua: %s\n   🔓 Unblock: %s\n\n", n, d.Code, d.Note, fmtIST(d.T), untilLabel(d.Until))
			rows = append(rows, tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("✅ Unblock %d", n), "bx:"+d.Code),
				tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("💬 Message %d", n), "md:"+d.Code)))
		}
	}
	if total := len(bl) + len(devs); total > n {
		fmt.Fprintf(&b, "…aur %d. Pehle kuch unblock karo, phir /blocked dobara.", total-n)
	}
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return b.String(), &kb
}

// renderVisitors: kitne log abhi / aaj / is hafte aaye (login wale aur bina login ke).
func (a *App) renderVisitors() (string, *tgbotapi.InlineKeyboardMarkup) {
	s := a.hub.VisitStats()
	bu := 0
	for _, u := range a.hub.ListUsers() {
		if u.Blocked {
			bu++
		}
	}
	txt := fmt.Sprintf("📊 Visitors\n\n🟢 Abhi site par (5 min): %d\n📅 Aaj: %d\n🗓 Pichhle 7 din: %d\n\n📱 Kul devices dekhe: %d\n   • Bina login (guest): %d\n   • Account wale: %d\n👤 Signed-up users: %d\n\n🚫 Blocked: %d users, %d devices\n\n(Ginti is version ke deploy hone ke baad se shuru hui hai, purana record nahi hota.)",
		s.Online, s.Today, s.Week, s.Total, s.Guests, s.Total-s.Guests, s.Users, bu, len(a.hub.BlockedDevices()))
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("👥 Guests dekho", "gp:0"),
		tgbotapi.NewInlineKeyboardButtonData("🚫 Blocked list", "bk:0")))
	return txt, &kb
}

// renderGuests: bina login wale devices (5-5 karke), har ek ke saath Block / Message.
func (a *App) renderGuests(page int) (string, *tgbotapi.InlineKeyboardMarkup) {
	gs := a.hub.Guests()
	if len(gs) == 0 {
		return "👥 Abhi tak koi guest device nahi aaya.", nil
	}
	const per = 5
	pages := (len(gs) + per - 1) / per
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "👥 Guests (bina login): %d · page %d/%d\n\n", len(gs), page+1, pages)
	var rows [][]tgbotapi.InlineKeyboardButton
	for i, d := range gs[page*per : min(len(gs), page*per+per)] {
		n := page*per + i + 1
		st := ""
		blocked := a.hub.DeviceBlocked(d.Code)
		if blocked {
			st = " 🚫"
		}
		fmt.Fprintf(&b, "%d. %s · %s%s\n   Pehli baar: %s\n   Aakhri baar: %s · %d visit\n\n", n, d.Code, d.UA, st, fmtIST(d.First), fmtIST(d.Last), d.Visits)
		var first tgbotapi.InlineKeyboardButton
		if blocked {
			first = tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("✅ Unblock %d", n), fmt.Sprintf("gu:%d:%s", page, d.Code))
		} else {
			first = tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("🚫 Block %d", n), fmt.Sprintf("gb:%d:%s", page, d.Code))
		}
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(first,
			tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("💬 Message %d", n), "md:"+d.Code)))
	}
	var nav []tgbotapi.InlineKeyboardButton
	if page > 0 {
		nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("◀️", fmt.Sprintf("gp:%d", page-1)))
	}
	if page < pages-1 {
		nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("▶️", fmt.Sprintf("gp:%d", page+1)))
	}
	if len(nav) > 0 {
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(nav...))
	}
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return b.String(), &kb
}

func (a *App) renderUsers(page int) (string, *tgbotapi.InlineKeyboardMarkup) {
	us := a.hub.ListUsers()
	total, blocked := a.hub.UserCount()
	if len(us) == 0 {
		return "Abhi koi user nahi hai.", nil
	}
	pages := (len(us) + usersPerPage - 1) / usersPerPage
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}
	chunk := us[page*usersPerPage:]
	if len(chunk) > usersPerPage {
		chunk = chunk[:usersPerPage]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "👥 Users: %d (🚫 blocked %d) — page %d/%d\n\n", total, blocked, page+1, pages)
	var rows [][]tgbotapi.InlineKeyboardButton
	for i, u := range chunk {
		n := page*usersPerPage + i + 1
		flag := ""
		if u.Blocked {
			flag = " 🚫"
		}
		fmt.Fprintf(&b, "%d. %s%s\n   %s · %s · %s\n", n, u.Name, flag, u.Email, u.Pub, u.Created.Format("02 Jan 06"))
		tog := tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("🚫 Block %d", n), fmt.Sprintf("ub:%s:%d", u.ID, page))
		if u.Blocked {
			tog = tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("✅ Unblock %d", n), fmt.Sprintf("uu:%s:%d", u.ID, page))
		}
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(tog,
			tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("🗑 Delete %d", n), fmt.Sprintf("ud:%s:%d", u.ID, page))))
	}
	var nav []tgbotapi.InlineKeyboardButton
	if page > 0 {
		nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("◀️ Peeche", fmt.Sprintf("up:%d", page-1)))
	}
	if page < pages-1 {
		nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("Aage ▶️", fmt.Sprintf("up:%d", page+1)))
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return b.String(), &kb
}

func userInfo(u *User) string {
	st := "✅ active"
	if u.Blocked {
		st = "🚫 blocked"
	}
	last := "—"
	if !u.LastLogin.IsZero() {
		last = u.LastLogin.Format("02 Jan 06 15:04")
	}
	dev := "—"
	if len(u.Dev) > 0 {
		dev = strings.Join(u.Dev, ", ")
	}
	return fmt.Sprintf("👤 %s\n📧 %s\n🆔 %s (internal %s)\n📱 Devices: %s\nStatus: %s\nJoined: %s\nLast login: %s",
		u.Name, u.Email, u.Pub, u.ID, dev, st, u.Created.Format("02 Jan 06"), last)
}

func (a *App) renderUpdates() (string, *tgbotapi.InlineKeyboardMarkup) {
	ups := a.hub.Updates(10)
	if len(ups) == 0 {
		return "Koi update nahi hai. /broadcast <text> se bhejo.", nil
	}
	var b strings.Builder
	var rows [][]tgbotapi.InlineKeyboardButton
	b.WriteString("📢 Updates (site par dikh rahe):\n\n")
	for i, u := range ups {
		t := []rune(u.Text)
		s := string(t)
		if len(t) > 90 {
			s = string(t[:90]) + "…"
		}
		fmt.Fprintf(&b, "%d. %s — %s\n", i+1, u.T.Format("02 Jan 15:04"), s)
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("🗑 Delete %d", i+1), "xd:"+u.ID)))
	}
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return b.String(), &kb
}

func (a *App) sendKB(chat int64, txt string, kb *tgbotapi.InlineKeyboardMarkup) {
	msg := tgbotapi.NewMessage(chat, strings.ToValidUTF8(txt, ""))
	if kb != nil {
		msg.ReplyMarkup = *kb
	}
	a.bot.Send(msg)
}

// ---------- commands ----------

func (a *App) hubCommand(m *tgbotapi.Message) bool {
	chat := m.Chat.ID
	arg := strings.TrimSpace(m.CommandArguments())
	need := func(what string) (*User, bool) {
		if arg == "" {
			if u := a.threadUser(m); u != nil {
				return u, true
			}
			a.send(chat, "Aise likho: /"+m.Command()+" "+what+"\n(ya user ke 🧵 message ko Reply karke sirf /"+m.Command()+" bhejo)")
			return nil, false
		}
		first := strings.Fields(arg)[0]
		u := a.hub.FindUser(first)
		if u == nil {
			a.send(chat, "❌ Aisa user nahi mila.")
			return nil, false
		}
		return u, true
	}
	if a.premiumCommand(m, arg) || a.vipCommand(m, arg) || a.idxCommand(m, arg) || a.trialCommand(m, arg) || a.devLimitCommand(m, arg) || a.seasonsCommand(m, arg) || a.festivalCommand(m, arg) || a.mediaCommand(m, arg) || a.teamCommand(m, arg) {
		return true
	}
	switch m.Command() {
	case "testmail":
		if arg == "" {
			a.send(chat, "Aise likho: /testmail tumhara@gmail.com")
			return true
		}
		if a.hub.mail == nil || !a.hub.mail.Enabled() {
			a.send(chat, "❌ GMAIL_USER / GMAIL_APP_PASSWORD abhi server ko mile nahi. Koyeb env check karo aur Redeploy karo.")
			return true
		}
		to := strings.Fields(arg)[0]
		a.send(chat, "📧 Test mail bhej raha hoon, 30 second tak ruko…")
		go func() {
			err := a.hub.mail.Send(to, "AstraToonix test mail", "Ye ek test mail hai. Ye mil gayi toh OTP bhi aayega.", "<p>Ye ek test mail hai. Ye mil gayi toh OTP bhi aayega.</p>")
			if err != nil {
				a.send(chat, "❌ Mail fail hui. Wajah:\n"+err.Error())
				return
			}
			a.send(chat, "✅ Gmail ne mail le li. "+to+" ka Inbox / Spam dekho. Bhejne wale Gmail ke Sent folder mein bhi dikhni chahiye.")
		}()
	case "clearbell":
		kb := tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData("🧹 Sirf auto status (\"add ho gayi\" wale)", "cb:auto")),
			tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData("🗑 Sab 🔔 messages (updates + jawab + status)", "cb:all")),
			tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData("💥 Poori chat (user ke messages bhi)", "cb:chat")),
			tgbotapi.NewInlineKeyboardRow(tgbotapi.NewInlineKeyboardButtonData("↩️ Rehne do", "cb:no")))
		a.sendKB(chat, "🔔 Bell ke messages hatane hain?\n\nUsers, requests aur movies/files nahi chhute jaate. User ke apne bheje messages sirf \"Poori chat\" wale option se hatte hain.", &kb)
	case "ad":
		if arg == "" {
			ad := a.hub.Ad()
			st := "koi ad set nahi hai"
			if ad.Img != "" {
				st = "band hai"
				if ad.On {
					st = "CHALU hai"
				}
				st += "\nText: " + ad.Text + "\nLink: " + ad.URL
			}
			a.send(chat, "📢 Ad: "+st+"\n\nSet karne ke 2 tarike:\n1) /ad <image https link> | text | link\n2) Photo bhejo, caption mein: /ad text | link\n\n/adon /adoff /addel")
			return true
		}
		parts := strings.SplitN(arg, "|", 2)
		img := strings.TrimSpace(parts[0])
		if !isHTTPSURL(img) {
			a.send(chat, "❌ Pehla hissa image ka https:// link hona chahiye.\nYa seedha photo bhejo, caption: /ad text | link")
			return true
		}
		rest := ""
		if len(parts) > 1 {
			rest = parts[1]
		}
		text, link, ok := ParseAdTextLink(rest)
		if !ok {
			a.send(chat, "❌ Link https:// se shuru hona chahiye.")
			return true
		}
		a.hub.SetAd(Ad{On: true, Img: img, Text: text, URL: link})
		a.send(chat, "✅ Ad lag gaya. Home par gol popup 5 sec dikhega, 10 sec gayab, phir se.")
	case "adon", "adoff":
		on := m.Command() == "adon"
		if !a.hub.SetAdOn(on) {
			a.send(chat, "Pehle /ad se koi ad set karo.")
		} else if on {
			a.send(chat, "📢 Ad CHALU.")
		} else {
			a.send(chat, "📢 Ad BAND.")
		}
	case "addel":
		a.hub.DeleteAd()
		a.send(chat, "🗑 Ad hata diya.")
	case "blockdev", "unblockdev":
		var dur time.Duration
		if m.Command() == "blockdev" {
			arg, dur = splitDur(arg)
		}
		code := strings.TrimSpace(arg)
		if code == "" && m.ReplyToMessage != nil {
			if g := reThread.FindStringSubmatch(m.ReplyToMessage.Text + " " + m.ReplyToMessage.Caption); g != nil {
				code = a.hub.DeviceByThread(g[1])
			}
		}
		code = strings.Fields(code + " x")[0]
		if m.Command() == "blockdev" {
			until := untilOf(dur)
			if !a.hub.BlockDeviceUntil(code, "by admin", until) {
				a.send(chat, "Aise likho: /blockdev D1a2b3c4d [7d]\n(ya message ko Reply karke sirf /blockdev). Time: 30m, 12h, 7d, 2w. Time nahi diya toh hamesha ke liye.\nDevice code message ke neeche 📱 ke aage ya /guests mein milta hai.")
			} else {
				a.send(chat, "📵 Device block: "+code+" — ab us device par site par kuch nahi dikhega.\n🔓 Unblock: "+untilLabel(until))
			}
		} else if a.hub.UnblockDevice(code) {
			a.send(chat, "✅ Device unblock: "+code)
		} else {
			a.send(chat, "❌ Ye device block list mein nahi hai. /blocked se dekho.")
		}
	case "blocked":
		txt, kb := a.renderBlocked()
		a.sendKB(chat, txt, kb)
	case "visitors", "guests":
		if m.Command() == "visitors" {
			txt, kb := a.renderVisitors()
			a.sendKB(chat, txt, kb)
		} else {
			txt, kb := a.renderGuests(0)
			a.sendKB(chat, txt, kb)
		}
	case "users":
		txt, kb := a.renderUsers(0)
		a.sendKB(chat, txt, kb)
	case "user":
		if u, ok := need("<email ya id>"); ok {
			a.send(chat, userInfo(u))
		}
	case "block", "unblock":
		var dur time.Duration
		if m.Command() == "block" {
			arg, dur = splitDur(arg)
		}
		if u, ok := need("<email ya NX ID> [7d]"); ok {
			b := m.Command() == "block"
			if b {
				until := untilOf(dur)
				a.hub.BlockUser(u.ID, until)
				a.send(chat, "🚫 Block kiya: "+u.Email+"\n🔓 Unblock: "+untilLabel(until))
			} else {
				a.hub.SetBlocked(u.ID, false)
				a.send(chat, "✅ Unblock kiya: "+u.Email)
			}
		}
	case "deluser":
		if u, ok := need("<email ya id>"); ok {
			a.hub.DeleteUser(u.ID)
			a.send(chat, "🗑 User delete: "+u.Email+" (ab ye email naya account bana sakta hai)")
		}
	case "setemail":
		f := strings.Fields(arg)
		if len(f) != 2 {
			a.send(chat, "Aise likho: /setemail <purana email ya id> <naya email>")
			return true
		}
		u := a.hub.FindUser(f[0])
		if u == nil {
			a.send(chat, "❌ Aisa user nahi mila.")
			return true
		}
		if err := a.hub.AdminSetEmail(u.ID, f[1]); err != nil {
			a.send(chat, "❌ "+err.Error())
			return true
		}
		a.send(chat, "✅ Email badal diya: "+f[1])
	case "requests":
		rs := a.hub.PendingRequests()
		if len(rs) == 0 {
			a.send(chat, "Koi pending request nahi hai 🎉")
			return true
		}
		if len(rs) > 15 {
			rs = rs[:15]
		}
		for _, r := range rs {
			a.sendKB(chat, reqText(r), reqKeyboard(r.ID))
		}
	case "broadcast":
		if arg == "" {
			a.send(chat, "Aise likho: /broadcast Naya season aa gaya!")
			return true
		}
		u, err := a.hub.AddUpdate(arg)
		if err != nil {
			a.send(chat, "❌ "+err.Error())
			return true
		}
		a.send(chat, "📢 Site par update lag gaya (id "+u.ID+"). Sabko 🔔 mein dikhega. Hatane ke liye /updates.")
	case "updates":
		txt, kb := a.renderUpdates()
		a.sendKB(chat, txt, kb)
	default:
		return false
	}
	return true
}

// ---------- callbacks ----------

func (a *App) hubCallback(cq *tgbotapi.CallbackQuery) bool {
	p := strings.Split(cq.Data, ":")
	switch p[0] {
	case "rq", "ub", "uu", "ud", "udc", "up", "xd", "cb", "pp", "bt", "bu", "bl", "bv", "bw", "bx", "gp", "gb", "gu", "mu", "md", "bk":
	default:
		return false
	}
	if cq.From == nil || !a.cfg.Admins[cq.From.ID] {
		a.bot.Request(tgbotapi.NewCallback(cq.ID, "Sirf admin"))
		return true
	}
	ans := func(t string) { a.bot.Request(tgbotapi.NewCallback(cq.ID, t)) }
	var chat int64
	var mid int
	if cq.Message != nil {
		chat, mid = cq.Message.Chat.ID, cq.Message.MessageID
	}
	edit := func(txt string, kb *tgbotapi.InlineKeyboardMarkup) {
		if mid == 0 {
			return
		}
		var em tgbotapi.EditMessageTextConfig
		if kb != nil {
			em = tgbotapi.NewEditMessageTextAndMarkup(chat, mid, strings.ToValidUTF8(txt, ""), *kb)
		} else {
			em = tgbotapi.NewEditMessageText(chat, mid, strings.ToValidUTF8(txt, ""))
		}
		a.bot.Send(em)
	}
	page := func(i int) int { n, _ := strconv.Atoi(p[i]); return n }
	switch p[0] {
	case "rq":
		if len(p) < 3 {
			return true
		}
		st := map[string]string{"a": "added", "w": "working", "r": "rejected"}[p[2]]
		r, ok := a.hub.SetRequestStatus(p[1], st)
		if !ok {
			ans("Request nahi mili")
			return true
		}
		ans("Status: " + st + " — user ko site par dikh jayega")
		edit(reqText(r), reqKeyboard(r.ID))
	case "bl":
		if len(p) < 2 {
			return true
		}
		a.hub.SetBlocked(p[1], false)
		ans("✅ Unblock ho gaya")
		txt, kb := a.renderBlocked()
		edit(txt, kb)
	case "bt", "bu", "bv", "bw":
		if len(p) < 2 {
			return true
		}
		switch p[0] {
		case "bt", "bu":
			u := a.hub.UserByThread(p[1])
			if u == nil {
				ans("User nahi mila")
				return true
			}
			a.hub.SetBlocked(u.ID, p[0] == "bt")
			if p[0] == "bt" {
				ans("🚫 User + uske devices block: " + u.Email)
			} else {
				ans("✅ User unblock: " + u.Email)
			}
		default:
			d := a.hub.DeviceByThread(p[1])
			if d == "" {
				ans("Device nahi mila")
				return true
			}
			if p[0] == "bv" {
				a.hub.BlockDevice(d, "by admin")
				ans("📵 Device block: " + d)
			} else {
				a.hub.UnblockDevice(d)
				ans("✅ Device unblock: " + d)
			}
		}
		if cq.Message != nil {
			edit(cq.Message.Text, a.msgKB(p[1]))
		}
	case "gp", "bk":
		if p[0] == "gp" {
			pg := 0
			if len(p) > 1 {
				pg, _ = strconv.Atoi(p[1])
			}
			txt, kb := a.renderGuests(pg)
			edit(txt, kb)
		} else {
			txt, kb := a.renderBlocked()
			edit(txt, kb)
		}
		ans("")
	case "gb", "gu":
		if len(p) < 3 {
			return true
		}
		pg, _ := strconv.Atoi(p[1])
		if p[0] == "gb" {
			a.hub.BlockDevice(p[2], "guest — by admin")
			ans("📵 Block: " + p[2])
		} else {
			a.hub.UnblockDevice(p[2])
			ans("✅ Unblock: " + p[2])
		}
		txt, kb := a.renderGuests(pg)
		edit(txt, kb)
	case "mu", "md":
		if len(p) < 2 {
			return true
		}
		var code, label string
		var ok, blocked bool
		if p[0] == "mu" {
			code, ok = a.hub.ThreadForUser(p[1])
			if u := a.hub.UserByID(p[1]); u != nil {
				label, blocked = u.Email, u.Blocked
			}
		} else {
			code, ok = a.hub.ThreadForDevice(p[1])
			label, blocked = p[1], a.hub.DeviceBlocked(p[1])
		}
		if !ok {
			ans("Is device ka message-thread nahi ban sakta")
			return true
		}
		ans("Is message ko Reply karo")
		warn := ""
		if blocked {
			warn = "\n⚠️ Ye abhi blocked hai — message tab dikhega jab tum ise unblock karoge."
		}
		a.send(chat, fmt.Sprintf("✉️ %s ko message bhejna hai.\n\nIs message ko REPLY karke apna message likho — jawab uske 🔔 bell mein jayega.%s\n\n🧵 %s", label, warn, code))
	case "bx":
		if len(p) < 2 {
			return true
		}
		a.hub.UnblockDevice(p[1])
		ans("✅ Device unblock ho gaya")
		txt, kb := a.renderBlocked()
		edit(txt, kb)
	case "up":
		if len(p) > 1 {
			txt, kb := a.renderUsers(page(1))
			edit(txt, kb)
		}
		ans("")
	case "ub", "uu":
		if len(p) < 3 {
			return true
		}
		a.hub.SetBlocked(p[1], p[0] == "ub")
		if p[0] == "ub" {
			ans("🚫 Block ho gaya")
		} else {
			ans("✅ Unblock ho gaya")
		}
		txt, kb := a.renderUsers(page(2))
		edit(txt, kb)
	case "ud":
		if len(p) < 3 {
			return true
		}
		u := a.hub.UserByID(p[1])
		if u == nil {
			ans("User nahi mila")
			return true
		}
		ans("")
		kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🗑 Haan, delete", "udc:"+u.ID+":"+p[2]),
			tgbotapi.NewInlineKeyboardButtonData("↩️ Nahi", "up:"+p[2])))
		edit("Pakka delete karna hai?\n\n"+userInfo(u)+"\n\nUska My List / history bhi hat jayega aur ye email naya account bana sakega.", &kb)
	case "udc":
		if len(p) < 3 {
			return true
		}
		a.hub.DeleteUser(p[1])
		ans("🗑 Delete ho gaya")
		txt, kb := a.renderUsers(page(2))
		edit(txt, kb)
	case "pp":
		if len(p) < 3 {
			return true
		}
		if p[2] == "ok" {
			pr, until, err := a.hub.ApprovePayment(p[1])
			if err != nil {
				ans(err.Error())
				if pr != nil {
					edit(payText(pr), nil)
				}
				return true
			}
			ans("👑 Premium chalu, " + until.Format("02 Jan 2006") + " tak")
			edit(payText(pr)+"\nTak: "+until.Format("02 Jan 2006"), nil)
		} else {
			pr, err := a.hub.RejectPayment(p[1])
			if err != nil {
				ans(err.Error())
				if pr != nil {
					edit(payText(pr), nil)
				}
				return true
			}
			ans("❌ Reject ho gaya")
			edit(payText(pr), nil)
		}
	case "cb":
		if len(p) < 2 || p[1] == "no" {
			ans("Theek hai")
			edit("Rehne diya, kuch nahi hata.", nil)
			return true
		}
		u, m := a.hub.ClearBell(p[1])
		ans("🗑 Ho gaya")
		edit(fmt.Sprintf("✅ Bell saaf: %d updates aur %d messages hata diye.", u, m), nil)
	case "xd":
		if len(p) > 1 {
			a.hub.DeleteUpdate(p[1])
		}
		ans("🗑 Hata diya")
		txt, kb := a.renderUpdates()
		edit(txt, kb)
	}
	return true
}
