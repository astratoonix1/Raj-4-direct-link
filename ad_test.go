package main

import "testing"

func TestAdFreeForm(t *testing.T) {
	arg := "https://i.ibb.co/9mTcTfTB/file.png 🎁🔥 MEGA FREE PREMIUM GIVEAWAY! 🔥🎁\n\n🚀 Bahut saare REDEEM CODES WhatsApp par available hain!\n\n🎄 MERRY CHRISTMAS & GOOD LUCK! 🎅 https://chat.whatsapp.com/FUTWiabdHXrAM1tWMvL0CG?s=cl&p=a&iam=2"
	img, text, link, ok := ParseAdCommand(arg)
	if !ok || img != "https://i.ibb.co/9mTcTfTB/file.png" || link != "https://chat.whatsapp.com/FUTWiabdHXrAM1tWMvL0CG?s=cl&p=a&iam=2" {
		t.Fatalf("%v %q %q", ok, img, link)
	}
	if text[:2] == "" || len([]rune(text)) < 60 || text[len(text)-len("🎅"):] != "🎅" {
		t.Fatalf("text: %q", text)
	}
	// purana | tarika
	img, text, link, ok = ParseAdCommand("https://x.com/a.png | Naya course | https://t.me/abc")
	if !ok || img != "https://x.com/a.png" || text != "Naya course" || link != "https://t.me/abc" {
		t.Fatalf("old: %q %q %q", img, text, link)
	}
	// sirf image + text, link nahi
	_, text, link, ok = ParseAdCommand("https://x.com/a.png sirf text")
	if !ok || text != "sirf text" || link != "" {
		t.Fatalf("nolink: %q %q", text, link)
	}
	// image link galat
	if _, _, _, ok = ParseAdCommand("http://x.com/a.png hi"); ok {
		t.Fatal("http image nahi chalni chahiye")
	}
	// photo caption: text ke beech ka link button nahi banta, aakhri banta hai
	text, link, ok = ParseAdBody("Dekho https://a.com/x aur phir join https://chat.whatsapp.com/ABC")
	if !ok || link != "https://chat.whatsapp.com/ABC" || text != "Dekho https://a.com/x aur phir join" {
		t.Fatalf("caption: %q %q", text, link)
	}
}

func TestAdWizardSteps(t *testing.T) {
	run := func(ins ...string) (*adWiz, bool, bool) {
		w := &adWiz{step: 1}
		var done, canc bool
		for _, in := range ins {
			_, done, canc = adStep(w, in, "")
			if done || canc {
				break
			}
		}
		return w, done, canc
	}
	w, d, c := run("https://x.com/a.jpg", "Hello", "https://wa.me/1")
	if !d || c || w.img == "" || w.text != "Hello" || w.link == "" {
		t.Fatal("full", w, d, c)
	}
	w, d, _ = run("skip", "Sirf text", "skip")
	if !d || w.img != "" || w.text != "Sirf text" || w.link != "" {
		t.Fatal("text only", w)
	}
	w, d, _ = run("https://x.com/a.jpg", "skip", "skip")
	if !d || w.img == "" || w.text != "" {
		t.Fatal("img only", w)
	}
	if _, _, c = run("https://x.com/a.jpg", "cancel"); !c {
		t.Fatal("cancel")
	}
	if _, d, c = run("skip", "skip", "skip"); d || !c {
		t.Fatal("all skip")
	}
	w = &adWiz{step: 1}
	if _, d, c = adStep(w, "garbage", ""); d || c || w.step != 1 {
		t.Fatal("bad url should stay")
	}
	w = &adWiz{step: 1}
	adStep(w, "", "FILEID")
	if w.img != "tg:FILEID" || w.step != 2 {
		t.Fatal("photo", w)
	}
}
