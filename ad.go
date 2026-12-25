package main

// ad.go — home page ka chhota gol "ad" popup: image + text + link.
// Bot se set hota hai: /ad <image url> | text | link   (ya photo bhejo, caption: /ad text | link)

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const cAdKey = "ad"

type Ad struct {
	On      bool      `json:"on"`
	Img     string    `json:"img"` // https://... ya tg:<file_id>
	Text    string    `json:"text"`
	URL     string    `json:"url"`
	Updated time.Time `json:"updated"`
}

func (h *Hub) Ad() Ad {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ad
}

func (h *Hub) SetAd(a Ad) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a.Updated = time.Now()
	h.ad = a
	h.put(cSettings, cAdKey, a)
}

func (h *Hub) SetAdOn(on bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ad.Img == "" && h.ad.Text == "" {
		return false
	}
	h.ad.On = on
	h.put(cSettings, cAdKey, h.ad)
	return true
}

func (h *Hub) DeleteAd() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ad = Ad{}
	h.put(cSettings, cAdKey, h.ad)
}

func isHTTPSURL(s string) bool {
	return strings.HasPrefix(s, "https://") && len(s) < 2000 && !strings.ContainsAny(s, " \r\n\"'<>")
}

// ParseAdArgs: "text | link" (photo wale form ke liye)
func ParseAdTextLink(s string) (text, link string, ok bool) {
	parts := strings.Split(s, "|")
	text = strings.TrimSpace(parts[0])
	if len(parts) > 1 {
		link = strings.TrimSpace(parts[1])
	}
	if link != "" && !isHTTPSURL(link) {
		return "", "", false
	}
	return clipAdText(text), link, true
}

func clipAdText(text string) string {
	if r := []rune(text); len(r) > 700 {
		text = string(r[:700])
	}
	return text
}

var reAdURL = regexp.MustCompile(`https?://[^\s"'<>]+`)

// ParseAdBody: "text | link" (purana tarika) YA seedha "poora text ... <link>" (| ke bina; aakhri https link = button).
func ParseAdBody(s string) (text, link string, ok bool) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "|") {
		return ParseAdTextLink(s)
	}
	locs := reAdURL.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return clipAdText(s), "", true
	}
	last := locs[len(locs)-1]
	// link text ke bilkul aakhir mein ho tabhi button banta hai (beech ka link text ka hissa hi rehta hai)
	if strings.TrimSpace(s[last[1]:]) != "" {
		return clipAdText(s), "", true
	}
	link = strings.TrimRight(s[last[0]:last[1]], ".,;)")
	if !isHTTPSURL(link) {
		return "", "", false
	}
	return clipAdText(strings.TrimSpace(s[:last[0]])), link, true
}

// ParseAdCommand: "/ad" ke baad ka poora hissa -> image, text, link.
// Chalte hain: "<img> | text | link"  ya  "<img> <text (kai line)> <link>".
func ParseAdCommand(arg string) (img, text, link string, ok bool) {
	arg = strings.TrimSpace(arg)
	i := strings.IndexAny(arg, " \t\r\n|")
	if i < 0 {
		i = len(arg)
	}
	img = strings.TrimSpace(arg[:i])
	if !isHTTPSURL(img) {
		return "", "", "", false
	}
	rest := strings.TrimLeft(strings.TrimSpace(arg[i:]), "|")
	text, link, ok = ParseAdBody(rest)
	return img, text, link, ok
}

// adPublic: site ke liye (sirf jab ad on ho)
func (a *Accounts) adPublic() map[string]any {
	ad := a.hub.Ad()
	if !ad.On || (ad.Img == "" && ad.Text == "") {
		return nil
	}
	img := ad.Img
	if img != "" && strings.HasPrefix(img, "tg:") {
		img = "/api/ad/img?v=" + strconv.FormatInt(ad.Updated.Unix(), 10)
	}
	return map[string]any{"img": img, "text": ad.Text, "url": ad.URL, "v": ad.Updated.Unix()}
}

type adCache struct {
	mu   sync.Mutex
	id   string
	data []byte
	ct   string
}

func (a *Accounts) adImage(w http.ResponseWriter, r *http.Request) {
	ad := a.hub.Ad()
	if !ad.On || !strings.HasPrefix(ad.Img, "tg:") || a.AdFetch == nil {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimPrefix(ad.Img, "tg:")
	c := &a.adc
	c.mu.Lock()
	if c.id != id {
		c.mu.Unlock()
		data, ct, err := a.AdFetch(id)
		if err != nil || len(data) == 0 {
			http.Error(w, "image not found", 502)
			return
		}
		c.mu.Lock()
		c.id, c.data, c.ct = id, data, ct
	}
	data, ct := c.data, c.ct
	c.mu.Unlock()
	if ct == "" || !strings.HasPrefix(ct, "image/") {
		ct = "image/jpeg"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(data)
}
