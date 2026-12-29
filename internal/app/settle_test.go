package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// drawnParty is a drawn exchange in which Alex buys for Bea, Bea for Cara and Cara for Alex.
func drawnParty(t *testing.T) *party {
	t.Helper()
	p := newParty(t, "Alex", "Bea", "Cara")
	p.c["Alex"].req("POST", p.path("draw"), map[string]string{}, 200)
	p.assign(map[string]string{"Alex": "Bea", "Bea": "Cara", "Cara": "Alex"})
	return p
}

// idea adds an idea to name's list, and claimed also has Alex mark it (so it must be Bea's).
func (p *party) idea(name, title string, extra map[string]any) string {
	p.c[name].t.Helper()
	return idea(&person{p.c[name], p.ids[name]}, title, extra)
}

func (p *party) claimed(title string, extra map[string]any) string {
	id := p.idea("Bea", title, extra)
	p.c["Alex"].req("POST", p.path("claim"), map[string]any{"Wish": id, "Claim": true}, 200)
	return id
}

func (p *party) wish(name, id string) wish {
	for _, w := range p.a.state.Users[p.ids[name]].Wishes {
		if w.ID == id {
			return w
		}
	}
	p.c[name].t.Fatalf("%s has no idea %s", name, id)
	return wish{}
}

// An exchange that finished before this existed is caught up when the server starts, with email off, and the change
// is in the data file.
func TestPastClaimsSettleOnStartWithoutMail(t *testing.T) {
	for _, archived := range []bool{false, true} {
		t.Run(fmt.Sprintf("archived=%v", archived), func(t *testing.T) {
			p := drawnParty(t)
			id := p.claimed("Teapot", nil)
			e := p.a.state.Exchanges[p.ex]
			e.Date, e.Archived = "2025-12-20", archived
			if err := p.a.save(); err != nil {
				t.Fatal(err)
			}
			started, err := New(Config{DataPath: p.a.path})
			if err != nil {
				t.Fatal(err)
			}
			if started.mailOn() {
				t.Fatal("email is on")
			}
			started.StartBackground()
			for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				// Read the file as a restart would, not the running server's memory.
				p.a, err = openApp(started.path)
				if err != nil {
					t.Fatal(err)
				}
				if w := p.wish("Bea", id); w.Status == "got" && w.ClaimedBy == "" && w.ClaimedIn == "" && w.ClaimedAt.IsZero() {
					break
				} else if time.Now().After(end) {
					t.Fatalf("a claimed idea from a past exchange was not moved and saved: %+v", w)
				}
			}
			if strings.Contains(fmt.Sprint(p.wish("Bea", id)), p.ids["Alex"]) {
				t.Fatal("the moved idea still says who was getting it")
			}
		})
	}
}

func day(s string) time.Time {
	d, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return d
}

// Putting an idea back lasts, both for one that was moved and for one its owner had sorted while it was still claimed.
func TestPutBackAfterExchangeLasts(t *testing.T) {
	p := drawnParty(t)
	moved, sorted := p.claimed("Teapot", nil), p.claimed("Scarf", nil)
	p.c["Bea"].req("POST", "wishes/"+sorted+"/status", map[string]string{"Status": "dropped"}, 200)
	p.a.state.Exchanges[p.ex].Date = "2025-12-20"
	if !p.a.settleClaims(time.Now()) {
		t.Fatal("nothing settled")
	}
	if w := p.wish("Bea", sorted); w.Status != "dropped" || w.ClaimedBy != p.ids["Alex"] {
		t.Fatalf("an idea its owner had already sorted was changed: %+v", w)
	}
	for _, id := range []string{moved, sorted} {
		p.c["Bea"].req("POST", "wishes/"+id+"/status", map[string]string{"Status": ""}, 200)
	}
	reopened, err := openApp(p.a.path)
	if err != nil {
		t.Fatal(err)
	}
	p.a = reopened
	if p.a.settleClaims(time.Now().AddDate(1, 0, 0)) {
		t.Fatal("an idea that was put back was moved again")
	}
	for _, id := range []string{moved, sorted} {
		if w := p.wish("Bea", id); w.Status != "" || w.ClaimedBy != "" {
			t.Fatalf("put back did not last: %+v", w)
		}
	}
}

// Nothing moves until the day after the date, in UTC, whatever else has happened to the exchange. Until then the
// owner sees no difference between an idea that is claimed and one that isn't.
func TestClaimsSettleOnlyAfterTheDate(t *testing.T) {
	p := drawnParty(t)
	id := p.claimed("Teapot", nil)
	owner := func() map[string]any {
		return p.c["Bea"].req("GET", "me", nil, 200)["wishes"].([]any)[0].(map[string]any)
	}
	before := fmt.Sprint(owner())
	p.a.state.Exchanges[p.ex].Date = future(0) // from the day before, names can be revealed
	p.c["Alex"].req("POST", p.path("ready"), map[string]any{"Ready": true}, 200)
	p.c["Alex"].req("POST", p.path("reveal"), map[string]string{}, 200)
	p.c["Alex"].req("POST", p.path("archive"), map[string]string{}, 200)
	p.a.state.Exchanges[p.ex].Date = "2026-12-25"
	for _, at := range []string{"2026-12-01T12:00:00Z", "2026-12-25T00:00:00Z", "2026-12-25T23:59:59Z", "2026-12-26T12:59:59+13:00"} {
		if p.a.settleClaims(day(at)) || p.wish("Bea", id).ClaimedBy != p.ids["Alex"] || fmt.Sprint(owner()) != before {
			t.Fatalf("moved early, at %s: %v", at, owner())
		}
	}
	p.a.state.Exchanges[p.ex].Date = "someday"
	if p.a.settleClaims(day("2099-01-01T00:00:00Z")) {
		t.Fatal("moved with a date that can't be read")
	}
	p.a.state.Exchanges[p.ex].Date = "2026-12-25"
	if !p.a.settleClaims(day("2026-12-26T00:00:00Z")) || owner()["status"] != "got" {
		t.Fatalf("not moved the day after: %v", owner())
	}
	if p.a.settleClaims(day("2026-12-26T00:01:00Z")) {
		t.Fatal("settling twice changed something")
	}
}

// Only active ideas claimed in the finished exchange move. The owner isn't told who had claimed one, nobody is
// emailed, and other givers stop seeing it.
func TestSettlingLeavesEverythingElse(t *testing.T) {
	p := drawnParty(t)
	p.a.mailer = (&outbox{}).send
	other := p.c["Cara"].req("POST", "exchanges", map[string]string{"Name": "Next", "Date": "2099-12-20", "Budget": "10", "Currency": "GBP"}, 200)
	next := other["id"].(string)
	for _, n := range []string{"Alex", "Bea"} {
		p.c[n].req("POST", "join", map[string]string{"Code": other["invite"].(string)}, 200)
	}
	p.c["Cara"].req("POST", "exchanges/"+next+"/draw", map[string]string{}, 200)
	p.a.state.Exchanges[next].Assignments = map[string]string{p.ids["Cara"]: p.ids["Bea"], p.ids["Bea"]: p.ids["Alex"], p.ids["Alex"]: p.ids["Cara"]}
	makeFriends(t, &person{p.c["Alex"], p.ids["Alex"]}, &person{p.c["Bea"], p.ids["Bea"]})

	given := p.claimed("Teapot", map[string]any{"friends": true})
	p.idea("Bea", "Unclaimed", nil)
	got := p.claimed("Already got", nil)
	p.c["Bea"].req("POST", "wishes/"+got+"/status", map[string]string{"Status": "got"}, 200)
	friend := p.idea("Bea", "Friend marked", map[string]any{"friends": true})
	p.c["Alex"].req("POST", "friends/"+p.ids["Bea"]+"/claim", map[string]any{"Wish": friend, "Claim": true, "Occasion": housewarming(30)}, 200)
	later := p.idea("Bea", "Claimed for next time", nil)
	p.c["Cara"].req("POST", "exchanges/"+next+"/claim", map[string]any{"Wish": later, "Claim": true}, 200)
	repeat := p.claimed("Coffee", nil)
	list := p.a.state.Users[p.ids["Bea"]].Wishes
	before := map[string]string{}
	for i := range list {
		if list[i].ID == repeat {
			list[i].Repeat = true // saving it as repeat would release the claim; an odd data file could still have one
		}
		before[list[i].ID] = fmt.Sprintf("%+v", list[i])
	}

	p.a.state.Exchanges[p.ex].Date = "2025-12-20"
	mails := len(p.a.state.Outbox)
	if !p.a.settleClaims(time.Now()) {
		t.Fatal("nothing settled")
	}
	after := p.a.state.Users[p.ids["Bea"]].Wishes
	if len(after) != len(before) {
		t.Fatal("an idea was added or removed")
	}
	for _, w := range after {
		if w.ID != given && fmt.Sprintf("%+v", w) != before[w.ID] {
			t.Fatalf("changed an idea it shouldn't have:\n%s\n%+v", before[w.ID], w)
		}
	}
	if len(p.a.state.Outbox) != mails {
		t.Fatal("settling sent an email")
	}
	for _, v := range p.c["Bea"].req("GET", "me", nil, 200)["wishes"].([]any) {
		w := v.(map[string]any)
		if _, ok := w["claim"]; ok || strings.Contains(fmt.Sprint(w), p.ids["Alex"]) || strings.Contains(fmt.Sprint(w), "Alex") {
			t.Fatalf("the owner can see a claim: %v", w)
		}
		if w["id"] == given && w["status"] != "got" {
			t.Fatalf("the claimed idea isn't in Done with: %v", w)
		}
	}
	for who, view := range map[string]map[string]any{
		"the old giver": p.c["Alex"].req("GET", p.path(""), nil, 200)["recipient"].(map[string]any),
		"the new giver": p.c["Cara"].req("GET", "exchanges/"+next, nil, 200)["recipient"].(map[string]any),
		"a friend":      p.c["Alex"].req("GET", "friends/"+p.ids["Bea"], nil, 200),
	} {
		if _, ok := wishTitles(view)["Teapot"]; ok {
			t.Fatalf("%s still sees the settled idea", who)
		}
	}
	// Back on the list, it can be given in the next exchange.
	p.c["Bea"].req("POST", "wishes/"+given+"/status", map[string]string{"Status": ""}, 200)
	p.c["Cara"].req("POST", "exchanges/"+next+"/claim", map[string]any{"Wish": given, "Claim": true}, 200)
}

// Deleting a finished exchange, even before the loop has caught up, doesn't offer a given gift again.
func TestDeletingPastExchangeKeepsIdeasSettled(t *testing.T) {
	p := drawnParty(t)
	id := p.claimed("Teapot", nil)
	p.a.state.Exchanges[p.ex].Date = "2025-12-20"
	p.c["Alex"].req("POST", p.path("archive"), map[string]string{}, 200)
	p.c["Alex"].req("POST", p.path("delete"), map[string]string{}, 200)
	if w := p.wish("Bea", id); w.Status != "got" || w.ClaimedBy != "" {
		t.Fatalf("a given gift came back when its exchange was deleted: %+v", w)
	}
}
