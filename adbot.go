package main

// adbot.go — /ad ke Telegram wale hisse (photo bhej kar ad lagana + photo ke bytes laana).

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// fetchTGFile: Telegram photo ke bytes (server side; bot token kabhi bahar nahi jata).
func (a *App) fetchTGFile(fileID string) ([]byte, string, error) {
	u, err := a.bot.GetFileDirectURL(fileID)
	if err != nil {
		return nil, "", err
	}
	c := http.Client{Timeout: 20 * time.Second}
	resp, err := c.Get(u)
	if err != nil {
		return nil, "", fmt.Errorf("fetch failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, "", fmt.Errorf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return data, resp.Header.Get("Content-Type"), err
}

// adPhoto: photo bhejo, caption: /ad text | link
func (a *App) adPhoto(m *tgbotapi.Message) {
	chat := m.Chat.ID
	cap := strings.TrimSpace(m.Caption)
	if i := strings.IndexAny(cap, " \n"); i >= 0 {
		cap = strings.TrimSpace(cap[i:])
	} else {
		cap = ""
	}
	text, link, ok := ParseAdBody(cap)
	if !ok {
		a.send(chat, "❌ Link https:// se shuru hona chahiye.\nAise: photo bhejo, caption mein:\n/ad Naya course aa gaya! | https://link")
		return
	}
	fid := m.Photo[len(m.Photo)-1].FileID
	a.hub.SetAd(Ad{On: true, Img: "tg:" + fid, Text: text, URL: link})
	a.send(chat, "✅ Ad lag gaya. Home page par gol popup 5 sec dikhega, 10 sec gayab, phir se.\n/adoff se band, /adon se chalu, /addel se hata do.")
}

// ---------- /ad wizard: bot ek ek karke poochta hai (image -> text -> link), har step skip / cancel ho sakta hai ----------

func adWizSummary(w *adWiz) string {
	yn := func(s string) string {
		if s == "" {
			return "— (skip)"
		}
		return "✅"
	}
	txt := w.text
	if txt == "" {
		txt = "— (skip)"
	} else {
		txt = cut(strings.ReplaceAll(txt, "\n", " "), 60)
	}
	link := w.link
	if link == "" {
		link = "— (skip)"
	}
	return fmt.Sprintf("✅ Ad uploaded!\n\n🖼 Image: %s\n📝 Text: %s\n🔗 Link: %s\n\nHome page par gol popup 5 sec dikhega, 10 sec gayab, phir se.\n/adoff band · /adon chalu · /addel hatao", yn(w.img), txt, link)
}

func adWizKB() *tgbotapi.InlineKeyboardMarkup {
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("⏭ Skip", "adw:skip"),
		tgbotapi.NewInlineKeyboardButtonData("❌ Cancel", "adw:cancel")))
	return &kb
}

func (a *App) adWizardStart(chat int64) {
	adWizards.Lock()
	adWizards.m[chat] = &adWiz{step: 1, exp: time.Now().Add(10 * time.Minute)}
	adWizards.Unlock()
	a.sendKB(chat, adPrompts[1], adWizKB())
}

// adWizardFeed: input wizard ko do. true = is message ko wizard ne le liya.
func (a *App) adWizardFeed(chat int64, in, photo string) bool {
	adWizards.Lock()
	w := adWizards.m[chat]
	if w != nil && time.Now().After(w.exp) {
		delete(adWizards.m, chat)
		w = nil
	}
	if w == nil {
		adWizards.Unlock()
		return false
	}
	w.exp = time.Now().Add(10 * time.Minute)
	reply, done, cancelled := adStep(w, in, photo)
	if done || cancelled {
		delete(adWizards.m, chat)
	}
	adWizards.Unlock()
	switch {
	case cancelled:
		a.send(chat, reply)
	case done:
		a.hub.SetAd(Ad{On: true, Img: w.img, Text: w.text, URL: w.link})
		a.send(chat, adWizSummary(w))
	case strings.HasPrefix(reply, "❌"):
		a.sendKB(chat, reply, adWizKB())
	default:
		a.sendKB(chat, reply, adWizKB())
	}
	return true
}

// adWizardMessage: onMessage ke shuru mein. Commands (/ad ke alawa) wizard ko band kar dete hain.
func (a *App) adWizardMessage(m *tgbotapi.Message) bool {
	chat := m.Chat.ID
	adWizards.Lock()
	_, active := adWizards.m[chat]
	adWizards.Unlock()
	if !active {
		return false
	}
	if m.IsCommand() {
		switch m.Command() {
		case "skip", "cancel":
			return a.adWizardFeed(chat, "/"+m.Command(), "")
		}
		adWizards.Lock()
		delete(adWizards.m, chat)
		adWizards.Unlock()
		return false
	}
	photo := ""
	if len(m.Photo) > 0 {
		photo = m.Photo[len(m.Photo)-1].FileID
	}
	return a.adWizardFeed(chat, m.Text, photo)
}

func (a *App) adWizardCallback(cq *tgbotapi.CallbackQuery) bool {
	if !strings.HasPrefix(cq.Data, "adw:") || cq.Message == nil {
		return false
	}
	a.bot.Request(tgbotapi.NewCallback(cq.ID, ""))
	in := strings.TrimPrefix(cq.Data, "adw:")
	if !a.adWizardFeed(cq.Message.Chat.ID, in, "") {
		a.send(cq.Message.Chat.ID, "Ye ad wizard khatam ho chuka hai. /ad se dobara shuru karo.")
	}
	return true
}
