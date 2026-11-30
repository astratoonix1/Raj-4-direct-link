package main

// Festival theme: admin ek command se site par halka festival mahaul laga sakta hai.
// Admin: /festival (haal), /festival <naam>, /festival off.

import (
	"encoding/json"
	"fmt"
	"strings"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const cFestivalKey = "festival"

var festivals = []string{
	"diwali", "holi", "durgapuja", "navratri", "dussehra", "ganesh", "janmashtami", "ramnavami",
	"shivratri", "rakhi", "saraswati", "kalipuja", "lakshmi", "rathyatra", "chhath", "sankranti",
	"bohagbihu", "maghbihu", "katibihu", "boishakh", "hanuman", "guru", "newyear", "christmas",
}

func validFestival(n string) bool {
	for _, f := range festivals {
		if f == n {
			return true
		}
	}
	return false
}

func (h *Hub) loadFestival(b []byte) {
	var s struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(b, &s) == nil && (s.Name == "" || validFestival(s.Name)) {
		h.vip.festival = s.Name
	}
}

func (h *Hub) Festival() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.vip.festival
}

func (h *Hub) SetFestival(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.vip.festival = name
	h.put(cSettings, cFestivalKey, struct {
		Name string `json:"name"`
	}{name})
}

func (a *App) festivalCommand(m *tgbotapi.Message, arg string) bool {
	if m.Command() != "festival" {
		return false
	}
	chat := m.Chat.ID
	arg = strings.ToLower(strings.TrimSpace(arg))
	switch {
	case arg == "off":
		a.hub.SetFestival("")
	case arg != "" && validFestival(arg):
		a.hub.SetFestival(arg)
	case arg != "":
		a.send(chat, "Aise likho: /festival "+strings.Join(festivals, " | ")+" | off")
		return true
	}
	cur := a.hub.Festival()
	if cur == "" {
		cur = "koi nahi (band)"
	}
	a.send(chat, fmt.Sprintf("🎉 Festival theme: %s\n\n/festival %s\n/festival off\n\nSite par halke emoji girte/tairte hain aur ek greeting aati hai. Data saver ya slow net par apne-aap band rehta hai.", cur, strings.Join(festivals, " | ")))
	return true
}
