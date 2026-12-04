package main

// media.go — player ke extras (admin bot se set hote hain):
//   • Skip Intro / Skip Recap: /intro /recap
//   • Chapters (timestamps):   /chapters
//   • Subtitle upload (.srt/.vtt file bhejke) aur Gemini se translate: /subup /subtr
//   • /marks <file id> — ek file ka sab kuch ek jagah
// Player ko data /api/media/<file id> se milta hai.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	cMarksKey = "marks"
	cChapsKey = "chaps"
	stxPrefix = "stx:"
)

type Mark struct {
	S float64 `json:"s"`
	E float64 `json:"e"`
}

type Chapter struct {
	T    float64 `json:"t"`
	Name string  `json:"name"`
}

type mediaState struct {
	marks map[string]Mark
	chaps map[int][]Chapter
	stx   map[string]string // uploaded subtitle text (VTT), key = "stx:<file>:<slug>"
}

func markKeyFile(kind string, id int) string { return kind + ":f:" + strconv.Itoa(id) }
func markKeySeason(kind string, f *FileDoc) string {
	return kind + ":s:" + f.TitleKey + "|" + strconv.Itoa(f.Season)
}

func (h *Hub) loadMedia(id string, b []byte) bool {
	switch {
	case id == cMarksKey:
		var s struct {
			M map[string]Mark `json:"m"`
		}
		if json.Unmarshal(b, &s) == nil {
			h.vip.media.marks = s.M
		}
	case id == cChapsKey:
		var s struct {
			M map[string][]Chapter `json:"m"`
		}
		if json.Unmarshal(b, &s) == nil {
			h.vip.media.chaps = map[int][]Chapter{}
			for k, v := range s.M {
				if n, err := strconv.Atoi(k); err == nil {
					h.vip.media.chaps[n] = v
				}
			}
		}
	case strings.HasPrefix(id, stxPrefix):
		var s struct {
			T string `json:"t"`
		}
		if json.Unmarshal(b, &s) == nil {
			if h.vip.media.stx == nil {
				h.vip.media.stx = map[string]string{}
			}
			h.vip.media.stx[id] = s.T
		}
	default:
		return false
	}
	return true
}

// SetMark: on=false → hata do
func (h *Hub) SetMark(key string, m Mark, on bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.vip.media.marks == nil {
		h.vip.media.marks = map[string]Mark{}
	}
	if on {
		h.vip.media.marks[key] = m
	} else {
		delete(h.vip.media.marks, key)
	}
	h.put(cSettings, cMarksKey, map[string]any{"m": h.vip.media.marks})
}

// MarkFor: pehle file ka apna mark, nahi toh poore season ka
func (h *Hub) MarkFor(kind string, f *FileDoc) (Mark, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m, ok := h.vip.media.marks[markKeyFile(kind, f.ID)]; ok {
		return m, true
	}
	if f.TitleKey != "" {
		if m, ok := h.vip.media.marks[markKeySeason(kind, f)]; ok {
			return m, true
		}
	}
	return Mark{}, false
}

func (h *Hub) SetChapters(id int, list []Chapter) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.vip.media.chaps == nil {
		h.vip.media.chaps = map[int][]Chapter{}
	}
	if len(list) == 0 {
		delete(h.vip.media.chaps, id)
	} else {
		sort.Slice(list, func(i, j int) bool { return list[i].T < list[j].T })
		h.vip.media.chaps[id] = list
	}
	m := map[string][]Chapter{}
	for k, v := range h.vip.media.chaps {
		m[strconv.Itoa(k)] = v
	}
	h.put(cSettings, cChapsKey, map[string]any{"m": m})
}

func (h *Hub) ChaptersOf(id int) []Chapter {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Chapter(nil), h.vip.media.chaps[id]...)
}

func slugLang(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if r < 128 && (r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// AddSubText: upload hui subtitle (SRT/VTT text) ko track bana do
func (h *Hub) AddSubText(id int, lang, text string) error {
	lang = strings.TrimSpace(lang)
	if r := []rune(lang); len(r) == 0 || len(r) > 24 {
		return herr(400, "Language ka naam 1-24 characters ka likho (jaise English).")
	}
	vtt := SRTtoVTT(text)
	if len(vtt) > 600<<10 || !strings.Contains(vtt, "-->") {
		return herr(400, "Ye valid .srt/.vtt nahi lagti (ya 600KB se badi hai).")
	}
	key := stxPrefix + strconv.Itoa(id) + ":" + slugLang(lang)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.vip.media.stx == nil {
		h.vip.media.stx = map[string]string{}
	}
	if h.vip.subs == nil {
		h.vip.subs = map[int][]SubTrack{}
	}
	list := h.vip.subs[id]
	found := false
	for i := range list {
		if strings.EqualFold(list[i].Lang, lang) {
			list[i].URL = key
			found = true
		}
	}
	if !found {
		if len(list) >= 12 {
			return herr(400, "Ek file par max 12 subtitles.")
		}
		h.vip.subs[id] = append(list, SubTrack{Lang: lang, URL: key})
	}
	h.vip.media.stx[key] = vtt
	h.put(cSettings, key, map[string]string{"t": vtt})
	h.saveSubsLocked()
	return nil
}

func (h *Hub) SubText(key string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s, ok := h.vip.media.stx[key]
	return s, ok
}

// dropSubText: DelSub ke baad bachi hui text hata do (h.mu pakda hua ho)
func (h *Hub) dropOrphanTextLocked(removed []SubTrack) {
	for _, s := range removed {
		if strings.HasPrefix(s.URL, stxPrefix) {
			delete(h.vip.media.stx, s.URL)
			h.del(cSettings, s.URL)
		}
	}
}

// ---------- time helpers ----------

var reClock = regexp.MustCompile(`^(?:(\d+):)?(\d{1,2}):(\d{2})$`)

func parseClock(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if n, err := strconv.ParseFloat(s, 64); err == nil && n >= 0 {
		return n, true
	}
	if m := reClock.FindStringSubmatch(s); m != nil {
		hh, _ := strconv.Atoi(m[1])
		mm, _ := strconv.Atoi(m[2])
		ss, _ := strconv.Atoi(m[3])
		return float64(hh*3600 + mm*60 + ss), true
	}
	return 0, false
}

func fmtClock(t float64) string {
	n := int(t + 0.5)
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n%3600/60, n%60)
	}
	return fmt.Sprintf("%d:%02d", n/60, n%60)
}

var reChapLine = regexp.MustCompile(`^\s*(\d{1,2}(?::\d{2}){1,2})\s*[-–—:.)]*\s*(.+?)\s*$`)

func parseChapters(s string) []Chapter {
	s = strings.ReplaceAll(s, ";", "\n")
	var out []Chapter
	for _, ln := range strings.Split(s, "\n") {
		if m := reChapLine.FindStringSubmatch(ln); m != nil {
			if t, ok := parseClock(m[1]); ok {
				name := []rune(m[2])
				if len(name) > 60 {
					name = name[:60]
				}
				out = append(out, Chapter{T: t, Name: string(name)})
			}
		}
	}
	return out
}

// ---------- API: /api/media/<file id> ----------

func (a *Accounts) mediaHandler(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/media/"), "/"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	f := a.cat.File(id)
	if f == nil {
		http.NotFound(w, r)
		return
	}
	out := map[string]any{"chapters": a.hub.ChaptersOf(id)}
	if m, ok := a.hub.MarkFor("intro", f); ok {
		out["intro"] = m
	}
	if m, ok := a.hub.MarkFor("recap", f); ok {
		out["recap"] = m
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, out)
}

// ---------- subtitle translate (Gemini) ----------

type vttCue struct{ head, text string }

func splitCues(vtt string) (string, []vttCue) {
	vtt = strings.ReplaceAll(strings.ReplaceAll(vtt, "\r\n", "\n"), "\r", "\n")
	blocks := strings.Split(vtt, "\n\n")
	header := "WEBVTT"
	var cues []vttCue
	for _, b := range blocks {
		b = strings.Trim(b, "\n")
		if b == "" || strings.HasPrefix(b, "WEBVTT") {
			continue
		}
		lines := strings.Split(b, "\n")
		ti := -1
		for i, l := range lines {
			if strings.Contains(l, "-->") {
				ti = i
				break
			}
		}
		if ti < 0 || ti == len(lines)-1 {
			continue
		}
		cues = append(cues, vttCue{head: strings.Join(lines[:ti+1], "\n"), text: strings.Join(lines[ti+1:], "\n")})
	}
	return header, cues
}

func stripFence(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

func (g *Gemini) translateBatch(ctx context.Context, texts []string, to string) ([]string, error) {
	in, _ := json.Marshal(texts)
	prompt := fmt.Sprintf("Translate each subtitle line in this JSON array into %s. Keep meaning, tone and any line breaks (\\n). Do not merge or split items. Reply with ONLY a JSON array of exactly %d strings, same order.\n\n%s", to, len(texts), in)
	parts, err := g.Generate(ctx, "You are a professional subtitle translator.", []gContent{{Role: "user", Parts: []map[string]any{{"text": prompt}}}}, nil, 8192)
	if err != nil {
		return nil, err
	}
	var sb strings.Builder
	for _, p := range parts {
		if t, ok := p["text"].(string); ok {
			sb.WriteString(t)
		}
	}
	var out []string
	if err := json.Unmarshal([]byte(stripFence(sb.String())), &out); err != nil {
		return nil, err
	}
	if len(out) != len(texts) {
		return nil, fmt.Errorf("count mismatch %d != %d", len(out), len(texts))
	}
	return out, nil
}

// TranslateVTT: poori subtitle ko 40-40 line ke batch mein translate karta hai
func (g *Gemini) TranslateVTT(ctx context.Context, vtt, to string, progress func(done, total int)) (string, int, error) {
	header, cues := splitCues(vtt)
	if len(cues) == 0 {
		return "", 0, fmt.Errorf("subtitle mein koi line nahi mili")
	}
	const batch = 40
	failed := 0
	for i := 0; i < len(cues); i += batch {
		j := i + batch
		if j > len(cues) {
			j = len(cues)
		}
		texts := make([]string, 0, j-i)
		for _, c := range cues[i:j] {
			texts = append(texts, c.text)
		}
		out, err := g.translateBatch(ctx, texts, to)
		if err != nil {
			out, err = g.translateBatch(ctx, texts, to) // ek aur koshish
		}
		if err != nil {
			failed++
			continue // is batch ki original lines rehne do
		}
		for k, t := range out {
			cues[i+k].text = strings.TrimSpace(t)
		}
		if progress != nil {
			progress(j, len(cues))
		}
	}
	if failed*batch >= len(cues) {
		return "", failed, fmt.Errorf("Gemini se translate nahi ho paya")
	}
	var sb strings.Builder
	sb.WriteString(header + "\n\n")
	for _, c := range cues {
		sb.WriteString(c.head + "\n" + c.text + "\n\n")
	}
	return sb.String(), failed, nil
}

// ---------- admin bot commands ----------

func (a *App) subDoc(m *tgbotapi.Message) *tgbotapi.Document {
	if m.Document != nil {
		return m.Document
	}
	if m.ReplyToMessage != nil {
		return m.ReplyToMessage.Document
	}
	return nil
}

func (a *App) mediaCommand(m *tgbotapi.Message, arg string) bool {
	chat := m.Chat.ID
	cmd := m.Command()
	switch cmd {
	case "intro", "recap":
		label := map[string]string{"intro": "Skip Intro", "recap": "Skip Recap"}[cmd]
		f := strings.Fields(arg)
		if len(f) < 2 {
			a.send(chat, "Aise likho:\n/"+cmd+" <file id> <start> <end> [all]\nJaise: /"+cmd+" 1234 0:20 1:35\n'all' lagao to us season ke saare episodes par lagega.\nHatane ke liye: /"+cmd+" 1234 off [all]\n\n(file id = site ke /w/1234 wala number)")
			return true
		}
		id, _ := strconv.Atoi(f[0])
		fd := a.cat.File(id)
		if fd == nil {
			a.send(chat, "❌ Ye file id nahi mili.")
			return true
		}
		all := f[len(f)-1] == "all"
		key := markKeyFile(cmd, id)
		scope := "sirf file " + f[0]
		if all && fd.TitleKey != "" {
			key = markKeySeason(cmd, fd)
			scope = fmt.Sprintf("poora season %d", fd.Season)
		}
		if strings.EqualFold(f[1], "off") {
			a.hub.SetMark(key, Mark{}, false)
			a.send(chat, "🗑 "+label+" hata diya ("+scope+").")
			return true
		}
		if len(f) < 3 {
			a.send(chat, "❌ Start aur end dono do. Jaise: /"+cmd+" "+f[0]+" 0:20 1:35")
			return true
		}
		s, ok1 := parseClock(f[1])
		e, ok2 := parseClock(f[2])
		if !ok1 || !ok2 || e <= s {
			a.send(chat, "❌ Time galat hai. Format: 1:35 ya 95 (seconds). End, start se bada hona chahiye.")
			return true
		}
		a.hub.SetMark(key, Mark{S: s, E: e}, true)
		a.send(chat, fmt.Sprintf("✅ %s set: %s → %s (%s)", label, fmtClock(s), fmtClock(e), scope))
	case "chapters":
		first, rest := arg, ""
		if i := strings.IndexAny(arg, " \n;"); i >= 0 {
			first, rest = arg[:i], arg[i+1:]
		}
		id, err := strconv.Atoi(strings.TrimSpace(first))
		if err != nil || a.cat.File(id) == nil {
			a.send(chat, "Aise likho (har chapter nayi line mein):\n/chapters 1234\n0:00 Introduction\n2:10 Topic 1\n15:40 Questions\n\nHatane ke liye: /chapters 1234 off")
			return true
		}
		if strings.EqualFold(strings.TrimSpace(rest), "off") {
			a.hub.SetChapters(id, nil)
			a.send(chat, "🗑 Chapters hata diye.")
			return true
		}
		list := parseChapters(rest)
		if len(list) == 0 {
			a.send(chat, "❌ Koi chapter samajh nahi aaya. Har line: 2:10 Topic ka naam")
			return true
		}
		a.hub.SetChapters(id, list)
		var sb strings.Builder
		fmt.Fprintf(&sb, "✅ %d chapters set (file %d):\n", len(list), id)
		for _, c := range list {
			fmt.Fprintf(&sb, "%s  %s\n", fmtClock(c.T), c.Name)
		}
		a.send(chat, sb.String())
	case "marks":
		id, _ := strconv.Atoi(strings.TrimSpace(arg))
		fd := a.cat.File(id)
		if fd == nil {
			a.send(chat, "Aise likho: /marks <file id>")
			return true
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, "🎬 File %d — %s\n\n", id, fd.Name)
		for _, k := range []string{"intro", "recap"} {
			if mk, ok := a.hub.MarkFor(k, fd); ok {
				fmt.Fprintf(&sb, "%s: %s → %s\n", k, fmtClock(mk.S), fmtClock(mk.E))
			} else {
				fmt.Fprintf(&sb, "%s: —\n", k)
			}
		}
		ch := a.hub.ChaptersOf(id)
		fmt.Fprintf(&sb, "chapters: %d\n", len(ch))
		subs := a.hub.SubsOf(id)
		fmt.Fprintf(&sb, "subtitles: %d", len(subs))
		for _, s := range subs {
			sb.WriteString(" · " + s.Lang)
		}
		a.send(chat, sb.String())
	case "subup":
		f := strings.Fields(arg)
		doc := a.subDoc(m)
		if len(f) < 2 || doc == nil {
			a.send(chat, "Subtitle upload:\n1) .srt ya .vtt file bhejo\n2) us file ko Reply karke likho:\n/subup <file id> <language>\nJaise: /subup 1234 Hindi\n\n(ya file bhejte waqt caption mein hi /subup 1234 Hindi likh do)")
			return true
		}
		id, _ := strconv.Atoi(f[0])
		if a.cat.File(id) == nil {
			a.send(chat, "❌ Ye file id nahi mili.")
			return true
		}
		if doc.FileSize > 2<<20 {
			a.send(chat, "❌ File 2MB se badi hai.")
			return true
		}
		data, _, err := a.fetchTGFile(doc.FileID)
		if err != nil {
			a.send(chat, "❌ File download nahi hui: "+err.Error())
			return true
		}
		lang := strings.Join(f[1:], " ")
		if err := a.hub.AddSubText(id, lang, string(data)); err != nil {
			a.send(chat, "❌ "+err.Error())
			return true
		}
		a.send(chat, fmt.Sprintf("✅ %s subtitle upload ho gayi (file %d). Player ke CC menu mein dikhegi.\nAuto translate: /subtr %d <number> <naya language>", lang, id, id))
	case "subtr":
		f := strings.Fields(arg)
		if len(f) < 3 {
			a.send(chat, "Gemini se subtitle translate:\n/subtr <file id> <track number> <naya language>\nJaise: /subtr 1234 1 Hinglish\n(track number /sublist 1234 se milta hai)")
			return true
		}
		if a.acc == nil || a.acc.Gemini == nil {
			a.send(chat, "❌ GEMINI_API_KEY nahi laga hai.")
			return true
		}
		id, _ := strconv.Atoi(f[0])
		n, _ := strconv.Atoi(f[1])
		list := a.hub.SubsOf(id)
		if n < 1 || n > len(list) {
			a.send(chat, "❌ Track nahi mila. /sublist "+f[0]+" dekho.")
			return true
		}
		to := strings.Join(f[2:], " ")
		src := list[n-1]
		var vtt string
		if strings.HasPrefix(src.URL, stxPrefix) {
			vtt, _ = a.hub.SubText(src.URL)
		} else if v, err := fetchVTT(src.URL); err == nil {
			vtt = v
		}
		if vtt == "" {
			a.send(chat, "❌ Source subtitle padh nahi paya.")
			return true
		}
		a.send(chat, fmt.Sprintf("⏳ %s → %s translate shuru. Badi file mein kuch minute lagte hain, ruko...", src.Lang, to))
		g := a.acc.Gemini
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
			defer cancel()
			last := 0
			out, failed, err := g.TranslateVTT(ctx, vtt, to, func(d, t int) {
				if d*4/t > last {
					last = d * 4 / t
					a.send(chat, fmt.Sprintf("⏳ %d%% ho gaya...", d*100/t))
				}
			})
			if err != nil {
				a.send(chat, "❌ Translate fail: "+err.Error())
				return
			}
			if err := a.hub.AddSubText(id, to, out); err != nil {
				a.send(chat, "❌ "+err.Error())
				return
			}
			note := ""
			if failed > 0 {
				note = fmt.Sprintf("\n⚠️ %d batch translate nahi hue, un lines mein original rahi.", failed)
			}
			a.send(chat, fmt.Sprintf("✅ %s subtitle ban gayi (file %d). Player ke CC menu mein dikhegi.%s", to, id, note))
		}()
	default:
		return false
	}
	return true
}
