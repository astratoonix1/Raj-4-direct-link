package main

import (
	"strings"
	"sync"
	"time"
)

// /ad wizard ka state aur step-machine (bot se alag, testable).

type adWiz struct {
	step            int // 1 image, 2 text, 3 link
	img, text, link string
	exp             time.Time
}

var adWizards = struct {
	sync.Mutex
	m map[int64]*adWiz
}{m: map[int64]*adWiz{}}

var adPrompts = map[int]string{
	1: "📢 AD BANAO — step 1/3\n\n🖼 Image ka https:// link bhejo (ya seedha photo bhejo).\nBina image ke chalana ho to ⏭ Skip dabao.",
	2: "📢 step 2/3\n\n📝 Ab ad ka text bhejo (kai line bhi chalegi, emoji bhi).\nBina text ke chalana ho to ⏭ Skip.",
	3: "📢 step 3/3\n\n🔗 Button ka link bhejo (https:// — WhatsApp / Telegram / koi bhi).\nButton nahi chahiye to ⏭ Skip.",
}

// adStep: ek input ko wizard par lagata hai. reply = bot ko kya bolna hai; done = ad taiyar; cancelled = sab band.
func adStep(w *adWiz, in, photo string) (reply string, done, cancelled bool) {
	t := strings.TrimSpace(in)
	low := strings.ToLower(t)
	switch low {
	case "cancel", "/cancel":
		return "❌ Ad cancel. Kuch nahi badla.", false, true
	}
	skip := low == "skip" || low == "/skip"
	if !skip {
		switch w.step {
		case 1:
			switch {
			case photo != "":
				w.img = "tg:" + photo
			case isHTTPSURL(t):
				w.img = t
			default:
				return "❌ Image ka link https:// se shuru hona chahiye (ya photo bhejo). Dobara bhejo, ya ⏭ Skip / ❌ Cancel.", false, false
			}
		case 2:
			if t == "" {
				return "❌ Text khaali hai. Text bhejo, ya ⏭ Skip / ❌ Cancel.", false, false
			}
			w.text = clipAdText(t)
		case 3:
			if !isHTTPSURL(t) {
				return "❌ Link https:// se shuru hona chahiye. Dobara bhejo, ya ⏭ Skip / ❌ Cancel.", false, false
			}
			w.link = t
		}
	}
	w.step++
	if w.step <= 3 {
		return adPrompts[w.step], false, false
	}
	if w.img == "" && w.text == "" {
		return "❌ Image aur text dono skip kar diye — ad ke liye kam se kam ek chahiye. Ad cancel.", false, true
	}
	return "", true, false
}
