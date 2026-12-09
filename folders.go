package main

// folders.go — "Other" files ko naam ke hisaab se FOLDER mein dikhana + TMDB se match karna.
//
// /others  -> folders ki list (har alag naam ka alag folder; andar quality / language / part alag files)
// folder kholo -> 🔎 Search: naam likho (ya folder ka naam auto) -> TMDB ke options poster ke saath
// ✅ Accept dabao -> folder ki saari files us TMDB title par shift (site par normal title ban jaata hai)
//
// Alag-alag movies kabhi mix nahi hoti: folder = pipeline ka "other:<naam>" title (naam match se bana).

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const foldersPerPage = 6

type Folder struct {
	Key   string
	Title string
	IDs   []int // file ids, naye pehle
}

// OtherFolders: Other title (TMDB match nahi) ke hisaab se folders, sabse naya folder pehle.
func (c *Catalog) OtherFolders() []Folder {
	c.mu.RLock()
	defer c.mu.RUnlock()
	m := map[string]*Folder{}
	for _, f := range c.files {
		t := c.titles[f.TitleKey]
		if t == nil || t.Kind != "other" {
			continue
		}
		fo := m[t.Key]
		if fo == nil {
			fo = &Folder{Key: t.Key, Title: t.Title}
			m[t.Key] = fo
		}
		fo.IDs = append(fo.IDs, f.ID)
	}
	out := make([]Folder, 0, len(m))
	for _, fo := range m {
		sort.Sort(sort.Reverse(sort.IntSlice(fo.IDs)))
		out = append(out, *fo)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IDs[0] > out[j].IDs[0] })
	return out
}

// folderOf: kisi bhi file id se uska Other folder.
func (c *Catalog) folderOf(fid int) (Folder, bool) {
	f := c.File(fid)
	if f == nil {
		return Folder{}, false
	}
	t := c.Title(f.TitleKey)
	if t == nil || t.Kind != "other" {
		return Folder{}, false
	}
	ids := c.FilesOfTitle(t.Key)
	sort.Sort(sort.Reverse(sort.IntSlice(ids)))
	return Folder{Key: t.Key, Title: t.Title, IDs: ids}, len(ids) > 0
}

// ---------- TMDB candidates (poster + overview ke saath) ----------

type TMDBCand struct {
	Kind     string // movie | tv
	ID       int
	Title    string
	Year     int
	Rating   float64
	Overview string
	Poster   string
}

func (t *TMDB) Candidates(ctx context.Context, q string) ([]TMDBCand, error) {
	var resp struct {
		Results []struct {
			ID        int     `json:"id"`
			MediaType string  `json:"media_type"`
			Title     string  `json:"title"`
			Name      string  `json:"name"`
			Release   string  `json:"release_date"`
			First     string  `json:"first_air_date"`
			Poster    string  `json:"poster_path"`
			Overview  string  `json:"overview"`
			Vote      float64 `json:"vote_average"`
		} `json:"results"`
	}
	if err := t.get(ctx, "/search/multi", url.Values{"query": {q}, "include_adult": {"false"}}, &resp); err != nil {
		return nil, err
	}
	var out []TMDBCand
	for _, r := range resp.Results {
		if (r.MediaType != "movie" && r.MediaType != "tv") || r.ID <= 0 {
			continue
		}
		c := TMDBCand{Kind: r.MediaType, ID: r.ID, Title: r.Title, Rating: r.Vote, Overview: r.Overview}
		d := r.Release
		if r.MediaType == "tv" {
			c.Title, d = r.Name, r.First
		}
		if c.Title == "" {
			continue
		}
		if len(d) >= 4 {
			c.Year = atoi(d[:4])
		}
		if r.Poster != "" {
			c.Poster = imgPoster + r.Poster
		}
		out = append(out, c)
		if len(out) == 5 {
			break
		}
	}
	return out, nil
}

// ---------- bot UI ----------

func (a *App) renderFolders(page int) (string, *tgbotapi.InlineKeyboardMarkup) {
	all := a.cat.OtherFolders()
	if len(all) == 0 {
		return "✅ Other mein koi folder nahi hai.", nil
	}
	pages := (len(all) + foldersPerPage - 1) / foldersPerPage
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}
	st := page * foldersPerPage
	en := st + foldersPerPage
	if en > len(all) {
		en = len(all)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "📁 Other folders: %d — page %d/%d\n(TMDB match nahi mila. Folder kholo → 🔎 Search → Accept)\n", len(all), page+1, pages)
	var rows [][]tgbotapi.InlineKeyboardButton
	for i, fo := range all[st:en] {
		fmt.Fprintf(&sb, "\n%d. %s — %d file\n", st+i+1, fo.Title, len(fo.IDs))
		rows = append(rows, tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(fmt.Sprintf("📁 %s (%d)", cut(fo.Title, 26), len(fo.IDs)), fmt.Sprintf("fo:%d:%d", fo.IDs[0], page))))
	}
	var nav []tgbotapi.InlineKeyboardButton
	if page > 0 {
		nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("◀️ Pehle", fmt.Sprintf("fl:%d", page-1)))
	}
	nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("🔄 Refresh", fmt.Sprintf("fl:%d", page)))
	if page < pages-1 {
		nav = append(nav, tgbotapi.NewInlineKeyboardButtonData("Agle ▶️", fmt.Sprintf("fl:%d", page+1)))
	}
	rows = append(rows, nav)
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return strings.ToValidUTF8(sb.String(), ""), &kb
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (a *App) renderFolder(fid, page int) (string, *tgbotapi.InlineKeyboardMarkup) {
	fo, ok := a.cat.folderOf(fid)
	if !ok {
		return "✅ Ye folder ab nahi hai (shayad match ho gaya).", nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "📁 %s\n%d file\n", fo.Title, len(fo.IDs))
	for i, id := range fo.IDs {
		if i == 15 {
			fmt.Fprintf(&sb, "\n… aur %d file", len(fo.IDs)-15)
			break
		}
		if f := a.cat.File(id); f != nil {
			fmt.Fprintf(&sb, "\n• %s · %s · 🆔 %d\n  %s", f.Quality, fmtSizeShort(f.Size), f.ID, cut(f.Name, 50))
		}
	}
	rows := [][]tgbotapi.InlineKeyboardButton{
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🔎 Auto search", fmt.Sprintf("fq:%d", fid)),
			tgbotapi.NewInlineKeyboardButtonData("✍️ Naam likh ke search", fmt.Sprintf("fs:%d", fid))),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🗑 Folder hatao", fmt.Sprintf("fd:%d:%d", fid, page)),
			tgbotapi.NewInlineKeyboardButtonData("◀️ Folders", fmt.Sprintf("fl:%d", page))),
	}
	kb := tgbotapi.NewInlineKeyboardMarkup(rows...)
	return strings.ToValidUTF8(sb.String(), ""), &kb
}

// ---------- "naam likho" ka intezaar ----------

var folderWait = struct {
	sync.Mutex
	m map[int64]folderPending
}{m: map[int64]folderPending{}}

type folderPending struct {
	fid int
	exp time.Time
}

func setFolderWait(chat int64, fid int) {
	folderWait.Lock()
	folderWait.m[chat] = folderPending{fid, time.Now().Add(5 * time.Minute)}
	folderWait.Unlock()
}

func takeFolderWait(chat int64) (int, bool) {
	folderWait.Lock()
	defer folderWait.Unlock()
	p, ok := folderWait.m[chat]
	if ok {
		delete(folderWait.m, chat)
	}
	if !ok || time.Now().After(p.exp) {
		return 0, false
	}
	return p.fid, true
}

// folderTextInput: admin ne "naam likho" ke baad naam bheja. true = sambhal liya.
func (a *App) folderTextInput(m *tgbotapi.Message) bool {
	if m.Text == "" || m.IsCommand() {
		return false
	}
	fid, ok := takeFolderWait(m.Chat.ID)
	if !ok {
		return false
	}
	q := strings.TrimSpace(m.Text)
	// TMDB link seedha bhi chalega
	if kind, id, ok := ParseTMDBLink(q); ok {
		a.folderAccept(context.Background(), m.Chat.ID, fid, kind, id)
		return true
	}
	a.folderSearch(context.Background(), m.Chat.ID, fid, q)
	return true
}

func kindCode(kind string) string {
	if kind == "tv" || kind == "series" {
		return "t"
	}
	return "m"
}

// folderSearch: TMDB ke options poster ke saath bhejta hai, har ek ke neeche ✅ Accept.
func (a *App) folderSearch(ctx context.Context, chat int64, fid int, q string) {
	fo, ok := a.cat.folderOf(fid)
	if !ok {
		a.send(chat, "✅ Ye folder ab nahi hai.")
		return
	}
	if !a.pipe.tmdb.Enabled() {
		a.send(chat, "❌ TMDB_API_KEY set nahi hai.")
		return
	}
	if strings.TrimSpace(q) == "" {
		q = fo.Title
	}
	sctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cands, err := a.pipe.tmdb.Candidates(sctx, q)
	if err == nil && len(cands) == 0 {
		// aakhri shabd hata ke ek aur koshish
		if w := strings.Fields(q); len(w) > 2 {
			cands, err = a.pipe.tmdb.Candidates(sctx, strings.Join(w[:len(w)-1], " "))
		}
	}
	if err != nil {
		a.send(chat, "❌ TMDB error: "+err.Error())
		return
	}
	if len(cands) == 0 {
		a.send(chat, fmt.Sprintf("😕 \"%s\" ke liye TMDB par kuch nahi mila.\nDusra naam try karo:", q))
		kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("✍️ Naam likh ke search", fmt.Sprintf("fs:%d", fid))))
		msg := tgbotapi.NewMessage(chat, "👇")
		msg.ReplyMarkup = kb
		a.bot.Send(msg)
		return
	}
	a.send(chat, fmt.Sprintf("🔎 \"%s\" — %d option. Sahi wale ke neeche ✅ Accept dabao (folder: %s, %d file).", q, len(cands), fo.Title, len(fo.IDs)))
	for _, c := range cands {
		kindTxt := "Movie"
		if c.Kind == "tv" {
			kindTxt = "Series"
		}
		cap := fmt.Sprintf("%s (%d) · %s", c.Title, c.Year, kindTxt)
		if c.Rating > 0 {
			cap += fmt.Sprintf(" · ⭐ %.1f", c.Rating)
		}
		if o := []rune(c.Overview); len(o) > 0 {
			if len(o) > 220 {
				o = append(o[:217], '.', '.', '.')
			}
			cap += "\n\n" + string(o)
		}
		kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("✅ Accept", fmt.Sprintf("fa:%d:%s%d", fid, kindCode(c.Kind), c.ID))))
		if c.Poster != "" {
			ph := tgbotapi.NewPhoto(chat, tgbotapi.FileURL(c.Poster))
			ph.Caption = cap
			ph.ReplyMarkup = kb
			if _, err := a.bot.Send(ph); err == nil {
				continue
			}
		}
		msg := tgbotapi.NewMessage(chat, cap)
		msg.ReplyMarkup = kb
		a.bot.Send(msg)
	}
	kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("✍️ Dusra naam search", fmt.Sprintf("fs:%d", fid))))
	msg := tgbotapi.NewMessage(chat, "Inme se koi sahi nahi? 👇")
	msg.ReplyMarkup = kb
	a.bot.Send(msg)
}

// folderAccept: folder ki saari files TMDB title par shift.
func (a *App) folderAccept(ctx context.Context, chat int64, fid int, kind string, tid int) {
	fo, ok := a.cat.folderOf(fid)
	if !ok {
		a.send(chat, "✅ Ye folder pehle hi match ho chuka hai.")
		return
	}
	res, moved, err := a.pipe.Fix(ctx, fid, kind, tid)
	if err != nil {
		a.send(chat, "❌ "+err.Error())
		return
	}
	a.send(chat, fmt.Sprintf("✅ %s (%d) — %s\n📁 \"%s\" ki %d file site par add ho gayi (poster + details ke saath).", res.Title, res.Year, res.Category, fo.Title, moved))
}

// folderCallback: fl / fo / fs / fq / fa / fd / fdy
func (a *App) folderCallback(cq *tgbotapi.CallbackQuery) bool {
	p := strings.Split(cq.Data, ":")
	switch p[0] {
	case "fl", "fo", "fs", "fq", "fa", "fd", "fdy":
	default:
		return false
	}
	ctx := context.Background()
	chat, mid := int64(0), 0
	if cq.Message != nil {
		chat, mid = cq.Message.Chat.ID, cq.Message.MessageID
	}
	num := func(i int) int {
		if len(p) > i {
			n, _ := strconv.Atoi(p[i])
			return n
		}
		return 0
	}
	edit := func(txt string, kb *tgbotapi.InlineKeyboardMarkup) {
		if cq.Message == nil {
			return
		}
		var em tgbotapi.EditMessageTextConfig
		if kb != nil {
			em = tgbotapi.NewEditMessageTextAndMarkup(chat, mid, txt, *kb)
		} else {
			em = tgbotapi.NewEditMessageText(chat, mid, txt)
		}
		em.DisableWebPagePreview = true
		a.bot.Request(em)
	}
	ack := func(s string) { a.bot.Request(tgbotapi.NewCallback(cq.ID, s)) }
	switch p[0] {
	case "fl":
		ack("")
		t, kb := a.renderFolders(num(1))
		edit(t, kb)
	case "fo":
		ack("")
		t, kb := a.renderFolder(num(1), num(2))
		edit(t, kb)
	case "fs":
		ack("Naam likho")
		setFolderWait(chat, num(1))
		a.send(chat, "✍️ Ab movie / series ka naam likh ke bhejo (ya TMDB link). 5 minute tak chalega.")
	case "fq":
		ack("Dhundh raha hu…")
		if fo, ok := a.cat.folderOf(num(1)); ok {
			a.folderSearch(ctx, chat, num(1), fo.Title)
		}
	case "fa":
		fid := num(1)
		code := ""
		if len(p) > 2 {
			code = p[2]
		}
		if len(code) < 2 || (code[0] != 'm' && code[0] != 't') {
			ack("Galat button")
			return true
		}
		tid := atoi(code[1:])
		kind := "movie"
		if code[0] == 't' {
			kind = "tv"
		}
		ack("Accept ho raha hai…")
		a.folderAccept(ctx, chat, fid, kind, tid)
		if cq.Message != nil {
			a.bot.Request(tgbotapi.NewEditMessageReplyMarkup(chat, mid, tgbotapi.InlineKeyboardMarkup{InlineKeyboard: [][]tgbotapi.InlineKeyboardButton{}}))
		}
	case "fd":
		ack("")
		kb := tgbotapi.NewInlineKeyboardMarkup(tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🗑 Haan, hatao", fmt.Sprintf("fdy:%d:%d", num(1), num(2))),
			tgbotapi.NewInlineKeyboardButtonData("❌ Nahi", fmt.Sprintf("fo:%d:%d", num(1), num(2)))))
		edit("⚠️ Pura folder (saari files) site + storage se hat jaayega. Pakka?", &kb)
	case "fdy":
		fo, ok := a.cat.folderOf(num(1))
		n := 0
		if ok {
			for _, id := range fo.IDs {
				if a.deleteFile(ctx, id) {
					n++
				}
			}
		}
		ack(fmt.Sprintf("🗑 %d file hata di", n))
		t, kb := a.renderFolders(num(2))
		edit(t, kb)
	}
	return true
}
