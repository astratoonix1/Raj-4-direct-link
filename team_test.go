package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type memDocs struct{}

func (memDocs) Put(ctx context.Context, c, id string, d []byte) error { return nil }
func (memDocs) Delete(ctx context.Context, c, id string) error        { return nil }
func (memDocs) All(ctx context.Context, c string) (map[string][]byte, error) {
	return map[string][]byte{}, nil
}

func teamEnv(t *testing.T) (*Hub, *Accounts, *http.ServeMux, string) {
	h, err := NewHub(context.Background(), memDocs{}, nil, HubConfig{SiteName: "T"})
	if err != nil {
		t.Fatal(err)
	}
	u := &User{ID: "u1", Name: "Owner", Email: "owner@x.com"}
	h.users["u1"] = u
	tok := strings.Repeat("a", 64)
	h.sessions[tokID(tok)] = session{UID: "u1", Exp: time.Now().Add(time.Hour)}
	a := &Accounts{hub: h, Admins: map[string]bool{"owner@x.com": true}}
	mux := http.NewServeMux()
	a.teamRoutes(mux)
	return h, a, mux, tok
}

func call(mux *http.ServeMux, method, path, body, tok string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if tok != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: tok})
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func TestTeamAddRemoveLimit(t *testing.T) {
	h, _, mux, tok := teamEnv(t)
	good := `{"name":"Amit","email":"Amit@Gmail.com","phone":"+91 98765 43210","age":24,"photo":"https://x.com/a.jpg","telegram":"@amit_dev","whatsapp":"+919876543210"}`
	if w := call(mux, "POST", "/api/team/add", good, ""); w.Code != 403 {
		t.Fatalf("guest must not add: %d", w.Code)
	}
	if w := call(mux, "POST", "/api/team/add", good, tok); w.Code != 200 {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	if w := call(mux, "POST", "/api/team/add", good, tok); w.Code != 409 {
		t.Fatalf("duplicate: %d", w.Code)
	}
	bad := []string{
		`{"name":"A","email":"a@b.com","phone":"9876543210","age":20}`,
		`{"name":"Bob","email":"nope","phone":"9876543210","age":20}`,
		`{"name":"Bob","email":"b@b.com","phone":"12","age":20}`,
		`{"name":"Bob","email":"b@b.com","phone":"9876543210","age":5}`,
		`{"name":"Bob","email":"b@b.com","phone":"9876543210","age":20,"photo":"javascript:alert(1)"}`,
		`{"name":"Bob","email":"b@b.com","phone":"9876543210","age":20,"telegram":"a b"}`,
	}
	for _, b := range bad {
		if w := call(mux, "POST", "/api/team/add", b, tok); w.Code != 400 {
			t.Fatalf("expected 400 for %s got %d", b, w.Code)
		}
	}
	// public list hides private data
	w := call(mux, "GET", "/api/team", "", "")
	var pub struct {
		Team []TeamAdmin `json:"team"`
		Full []TeamAdmin `json:"full"`
	}
	json.Unmarshal(w.Body.Bytes(), &pub)
	if len(pub.Team) != 1 || pub.Team[0].Email != "" || pub.Team[0].Phone != "" || pub.Team[0].Age != 0 || len(pub.Full) != 0 {
		t.Fatalf("public leaks: %s", w.Body)
	}
	if pub.Team[0].Telegram != "amit_dev" || pub.Team[0].WhatsApp != "919876543210" {
		t.Fatalf("contacts: %+v", pub.Team[0])
	}
	w = call(mux, "GET", "/api/team", "", tok)
	json.Unmarshal(w.Body.Bytes(), &pub)
	if len(pub.Full) != 1 || pub.Full[0].Email != "amit@gmail.com" || pub.Full[0].Age != 24 {
		t.Fatalf("owner full: %s", w.Body)
	}
	// limit 10
	for i := 1; i < 10; i++ {
		b := `{"name":"Adm` + string(rune('A'+i)) + `","email":"e` + string(rune('a'+i)) + `@x.com","phone":"9876543210","age":30}`
		if w := call(mux, "POST", "/api/team/add", b, tok); w.Code != 200 {
			t.Fatalf("add %d: %d %s", i, w.Code, w.Body)
		}
	}
	if w := call(mux, "POST", "/api/team/add", `{"name":"Extra","email":"z@x.com","phone":"9876543210","age":30}`, tok); w.Code != 400 {
		t.Fatalf("11th must fail: %d", w.Code)
	}
	id := h.TeamList(true)[0].ID
	if w := call(mux, "POST", "/api/team/remove", `{"id":"`+id+`"}`, ""); w.Code != 403 {
		t.Fatalf("guest remove: %d", w.Code)
	}
	if w := call(mux, "POST", "/api/team/remove", `{"id":"`+id+`"}`, tok); w.Code != 200 || len(h.TeamList(false)) != 9 {
		t.Fatalf("remove: %d", w.Code)
	}
}

func TestTeamThreads(t *testing.T) {
	h, _, _, _ := teamEnv(t)
	ad, err := h.TeamAdd(TeamAdmin{Name: "Amit", Email: "a@b.com", Phone: "9876543210", Age: 22})
	if err != nil {
		t.Fatal(err)
	}
	who := "g:" + strings.Repeat("c", 16)
	if _, err := h.UserMessageTo(who, "Raj", "", "hello owner", "1.1.1.1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.UserMessageTo(who, "Raj", "", "hello amit", "1.1.1.1", ad.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := h.UserMessageTo(who, "Raj", "", "hi ghost", "1.1.1.1", "nope"); err == nil {
		t.Fatal("unknown admin must fail")
	}
	h.AIReplyTo(who, "amit bot reply", ad.ID)
	if l := h.ThreadTo(who, ""); len(l) != 1 || l[0].Text != "hello owner" {
		t.Fatalf("owner thread: %+v", l)
	}
	l := h.ThreadTo(who, ad.ID)
	if len(l) != 2 || l[1].Text != "amit bot reply" || l[1].To != ad.ID {
		t.Fatalf("admin thread: %+v", l)
	}
	// owner (telegram) reply goes into the thread of the last user message
	code := ThreadCode(who)
	if _, err := h.AdminReply(code, "owner says hi"); err != nil {
		t.Fatal(err)
	}
	if l := h.ThreadTo(who, ad.ID); len(l) != 3 || l[2].Text != "owner says hi" {
		t.Fatalf("reply routing: %+v", l)
	}
	// removing the admin keeps owner thread intact
	h.TeamRemove(ad.ID)
	if l := h.ThreadTo(who, ""); len(l) != 1 {
		t.Fatalf("owner thread after remove: %d", len(l))
	}
	// persistence round trip
	h.TeamAdd(TeamAdmin{Name: "Zed", Email: "z@b.com", Phone: "9876543210", Age: 30})
	b, _ := json.Marshal(struct {
		L []*TeamAdmin `json:"l"`
	}{h.vip.team})
	h2 := &Hub{}
	h2.loadTeam(b)
	if len(h2.vip.team) != 1 || h2.vip.team[0].Name != "Zed" {
		t.Fatal("persist")
	}
}

func TestTeamApplyApproveReject(t *testing.T) {
	h, _, mux, tok := teamEnv(t)
	got := make(chan *TeamAdmin, 4)
	h.OnTeamApply = func(a *TeamAdmin) { got <- a }
	a := &Accounts{hub: h}
	mux2 := http.NewServeMux()
	a.teamRoutes(mux2)
	body := `{"name":"Rohit","email":"Rohit@Gmail.com","phone":"98765 43210","age":21,"id":"hack","telegram":"rohit_x"}`
	// anyone (guest) can apply
	if w := call(mux2, "POST", "/api/team/apply", body, ""); w.Code != 200 {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}
	select {
	case ap := <-got:
		if ap.ID == "hack" || ap.Email != "rohit@gmail.com" {
			t.Fatalf("app: %+v", ap)
		}
	case <-time.After(time.Second):
		t.Fatal("owner not notified")
	}
	// applying does NOT make an admin
	if len(h.TeamList(false)) != 0 || len(h.TeamApps()) != 1 {
		t.Fatal("must stay pending")
	}
	if w := call(mux2, "POST", "/api/team/apply", body, ""); w.Code != 409 {
		t.Fatalf("dup pending: %d", w.Code)
	}
	if w := call(mux2, "POST", "/api/team/apply", `{"name":"X","email":"bad","phone":"1","age":1}`, ""); w.Code != 400 {
		t.Fatalf("invalid: %d", w.Code)
	}
	id := h.TeamApps()[0].ID
	ad, err := h.TeamApprove(id)
	if err != nil || ad.Name != "Rohit" || len(h.TeamList(false)) != 1 || len(h.TeamApps()) != 0 {
		t.Fatalf("approve: %v %+v", err, ad)
	}
	if _, err := h.TeamApprove(id); err == nil {
		t.Fatal("double approve must fail")
	}
	if w := call(mux2, "POST", "/api/team/apply", body, ""); w.Code != 409 {
		t.Fatalf("already admin: %d", w.Code)
	}
	// reject
	h.rl = newLimiter()
	call(mux2, "POST", "/api/team/apply", `{"name":"Sam","email":"sam@x.com","phone":"9876543210","age":30}`, "")
	sid := h.TeamApps()[0].ID
	if !h.TeamReject(sid) || len(h.TeamApps()) != 0 || h.TeamReject(sid) {
		t.Fatal("reject")
	}
	// full team keeps application pending
	for i := 0; i < 9; i++ {
		h.TeamAdd(TeamAdmin{Name: "Adm" + string(rune('A'+i)), Email: "q" + string(rune('a'+i)) + "@x.com", Phone: "9876543210", Age: 30})
	}
	h.rl = newLimiter()
	call(mux2, "POST", "/api/team/apply", `{"name":"Late","email":"late@x.com","phone":"9876543210","age":30}`, "")
	if _, err := h.TeamApprove(h.TeamApps()[0].ID); err == nil || len(h.TeamApps()) != 1 {
		t.Fatal("full team: approve must fail and keep pending")
	}
	_ = mux
	_ = tok
}

func TestTeamApplyRateLimit(t *testing.T) {
	h, _, _, _ := teamEnv(t)
	for i := 0; i < 3; i++ {
		if _, err := h.TeamApply(TeamAdmin{Name: "N" + string(rune('A'+i)), Email: "r" + string(rune('a'+i)) + "@x.com", Phone: "9876543210", Age: 30}, "9.9.9.9"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.TeamApply(TeamAdmin{Name: "Nope", Email: "zz@x.com", Phone: "9876543210", Age: 30}, "9.9.9.9"); err == nil {
		t.Fatal("4th from same IP must be limited")
	}
}
