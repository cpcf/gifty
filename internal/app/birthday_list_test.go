package app

import (
	"strings"
	"testing"
	"time"
)

// titled is the ideas in list by title.
func titled(list any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, w := range list.([]any) {
		out[w.(map[string]any)["title"].(string)] = w.(map[string]any)
	}
	return out
}

// A birthday idea needs no exchange. Friends see it, apart from the other ideas, and nobody else does: not whoever is
// buying for its owner, not the members of a group gift for them, not a stranger. Whatever audience is sent with it
// is ignored.
func TestBirthdayListIsForFriendsOnly(t *testing.T) {
	p := drawnParty(t) // Alex buys for Bea
	bea := &person{p.c["Bea"], p.ids["Bea"]}
	fay := people(t, p.a, "Fay")["Fay"]
	makeFriends(t, fay, bea)
	before := len(p.a.state.Exchanges)
	idea(bea, "Teapot", map[string]any{"friends": true})
	lamp := idea(bea, "Lamp", map[string]any{"birthday": true, "friends": false, "noExchanges": false, "exchanges": []string{p.ex}, "photos": []string{dataURI("image/png", testPNG)}})
	if len(p.a.state.Exchanges) != before {
		t.Fatal("a birthday idea made an exchange")
	}
	own := titled(bea.c.req("GET", "me", nil, 200)["wishes"])
	if own["Lamp"]["birthday"] != true || own["Teapot"]["birthday"] != nil {
		t.Fatalf("the owner can't tell the lists apart: %v", own)
	}
	seen := titled(fay.c.req("GET", "friends/"+bea.id, nil, 200)["wishes"])
	if seen["Lamp"]["birthday"] != true || seen["Teapot"] == nil || seen["Teapot"]["birthday"] != nil {
		t.Fatalf("a friend can't tell the lists apart: %v", seen)
	}
	fay.c.get("/image/"+lamp+"/0", 200)

	// Alex buys for Bea and isn't her friend.
	alex := p.c["Alex"]
	if got := wishTitles(alex.req("GET", p.path(""), nil, 200)["recipient"].(map[string]any)); len(got) != 1 {
		t.Fatalf("a giver sees %v", got)
	}
	alex.req("POST", p.path("claim"), map[string]any{"Wish": lamp, "Claim": true}, 404)
	alex.req("POST", "friends/"+bea.id+"/claim", map[string]any{"Wish": lamp, "Claim": true, "Occasion": housewarming(30)}, 404)
	alex.get("/image/"+lamp+"/0", 404)

	// A group gift is an exchange, so it leaves the birthday list on the friend's page.
	g := fay.c.req("POST", "exchanges", map[string]string{"Name": "For Bea", "Date": "2099-12-20", "Budget": "30", "Currency": "GBP", "Kind": "group", "For": bea.id}, 200)
	if got := wishTitles(g["for"].(map[string]any)); len(got) != 1 {
		t.Fatalf("a group gift shows %v", got)
	}

	// Friends mark it as usual, and the owner is told nothing.
	fay.c.req("POST", "friends/"+bea.id+"/claim", map[string]any{"Wish": lamp, "Claim": true, "Occasion": housewarming(30)}, 200)
	if me := bea.c.get("/api/me", 200).Body.String(); strings.Contains(me, "claim") || strings.Contains(me, fay.id) {
		t.Fatalf("the owner can see a mark: %s", me)
	}
}

// birthdayPair is Ana, whose birthday is 10 June, and her friend Ben. Nothing here depends on today's date.
func birthdayPair(t *testing.T) (*application, *person, *person) {
	t.Helper()
	a := setup(t)
	ps := people(t, a, "Ana", "Ben")
	makeFriends(t, ps["Ben"], ps["Ana"])
	a.state.Users[ps["Ana"].id].Birthday = &birthday{Month: 6, Day: 10}
	return a, ps["Ana"], ps["Ben"]
}

// markedAt has ben mark one of ana's ideas as a friend, as if at the time given and before marks said what they were for.
func markedAt(a *application, ana, ben *person, id, at string) {
	ana.c.t.Helper()
	ben.c.req("POST", "friends/"+ana.id+"/claim", map[string]any{"Wish": id, "Claim": true, "Occasion": housewarming(30)}, 200)
	w := stored(a, ana, id)
	w.ClaimedAt, w.ClaimedFor = day(at), occasion{}
}

func stored(a *application, p *person, id string) *wish {
	u := a.state.Users[p.id]
	for i := range u.Wishes {
		if u.Wishes[i].ID == id {
			return &u.Wishes[i]
		}
	}
	p.c.t.Fatalf("no idea %s", id)
	return nil
}

// Three days after the birthday, when friends' marks end, a marked idea on the birthday list moves to "Done with". It
// happens with email off, whichever loop gets there first, and not a moment sooner. Nothing else moves.
func TestMarkedBirthdayIdeasSettleWhenMarksEnd(t *testing.T) {
	for name, run := range map[string]func(*application, time.Time) bool{
		"settling": (*application).settleClaims,
		"birthday": (*application).birthdays,
	} {
		t.Run(name, func(t *testing.T) {
			a, ana, ben := birthdayPair(t)
			list := map[string]any{"birthday": true}
			lamp := idea(ana, "Lamp", list)
			idea(ana, "Unmarked", list)
			coffee := idea(ana, "Coffee", map[string]any{"birthday": true, "repeat": true})
			pan := idea(ana, "Pan", map[string]any{"friends": true})
			late := idea(ana, "Marked for next year", list)
			markedAt(a, ana, ben, lamp, "2026-05-01T12:00:00Z")
			markedAt(a, ana, ben, pan, "2026-05-01T12:00:00Z")
			markedAt(a, ana, ben, late, "2026-06-13T00:00:00Z")
			owner := func() string { return ana.c.get("/api/me", 200).Body.String() }
			before := owner()
			for _, at := range []string{"2026-06-09T12:00:00Z", "2026-06-10T12:00:00Z", "2026-06-12T23:59:59Z"} {
				if run(a, day(at)) || owner() != before || stored(a, ana, lamp).ClaimedBy != ben.id {
					t.Fatalf("something changed early, at %s", at)
				}
			}
			if !run(a, day("2026-06-13T00:00:00Z")) {
				t.Fatal("nothing changed when marks ended")
			}
			if w := stored(a, ana, lamp); w.Status != "got" || w.ClaimedBy != "" || w.ClaimedIn != "" || !w.ClaimedAt.IsZero() || !w.Birthday {
				t.Fatalf("the marked idea = %+v", w)
			}
			if w := stored(a, ana, late); w.Status != "" || w.ClaimedBy != ben.id {
				t.Fatalf("an idea marked after that = %+v", w)
			}
			if w := stored(a, ana, coffee); w.Status != "" {
				t.Fatalf("a repeat idea = %+v", w)
			}
			for title, w := range titled(ana.c.req("GET", "me", nil, 200)["wishes"]) {
				if (w["status"] == "got") != (title == "Lamp") {
					t.Fatalf("%s has status %v", title, w["status"])
				}
			}
			if strings.Contains(owner(), ben.id) || strings.Contains(owner(), `"Ben"`) {
				t.Fatal("the owner can see who marked an idea")
			}
			if seen := titled(ben.c.req("GET", "friends/"+ana.id, nil, 200)["wishes"]); seen["Lamp"] != nil || len(seen) != 4 {
				t.Fatalf("friends see %v", seen)
			}
			// Put back, it stays for next year and can be marked again.
			ana.c.req("POST", "wishes/"+lamp+"/status", map[string]string{"Status": ""}, 200)
			if run(a, day("2026-06-13T00:01:00Z")) || stored(a, ana, lamp).Status != "" {
				t.Fatal("putting it back did not last")
			}
			markedAt(a, ana, ben, lamp, "2027-05-01T12:00:00Z")
			run(a, day("2027-06-13T00:00:00Z"))
			if stored(a, ana, lamp).Status != "got" {
				t.Fatal("the list did not work a second year")
			}
		})
	}
}

// Changing a birthday to a day already gone by must not show its owner what has been marked. The marks end, as they do
// on other ideas for friends, and everything stays on the list.
func TestChangingBirthdayDoesNotShowMarks(t *testing.T) {
	a, ana, ben := birthdayPair(t)
	lamp := idea(ana, "Lamp", map[string]any{"birthday": true})
	markedAt(a, ana, ben, lamp, time.Now().UTC().AddDate(0, 0, -40).Format(time.RFC3339))
	past := time.Now().UTC().AddDate(0, 0, -5)
	set := map[string]any{"Month": int(past.Month()), "Day": past.Day(), "Show": true}
	for _, body := range []map[string]any{{"Month": 0, "Day": 0}, set, set} { // removed, set again, saved with no change
		ana.c.req("POST", "birthday", body, 200)
		a.settleClaims(time.Now())
		if w := stored(a, ana, lamp); w.Status != "" {
			t.Fatalf("after %v the owner can see it was marked: %+v", body, w)
		}
	}
	// By the next birthday the date has stood for a while, so the list works as usual.
	next := time.Date(past.Year()+1, past.Month(), past.Day(), 0, 0, 0, 0, time.UTC)
	markedAt(a, ana, ben, lamp, next.AddDate(0, 0, -9).Format(time.RFC3339))
	ana.c.req("POST", "birthday", map[string]any{"Month": int(past.Month()), "Day": past.Day(), "Year": 1990, "Show": false}, 200) // the same day
	a.settleClaims(next.Add(claimLapse))
	if stored(a, ana, lamp).Status != "got" {
		t.Fatal("not moved after the next birthday")
	}
}

// A mark that should already have ended doesn't move an idea when it is put on the birthday list, or put back.
func TestLapsedMarksDoNotMoveIdeas(t *testing.T) {
	a, ana, ben := birthdayPair(t)
	long := time.Now().UTC().AddDate(0, 0, -20)
	a.state.Users[ana.id].Birthday = &birthday{Month: int(long.Month()), Day: long.Day()}
	pan := idea(ana, "Pan", map[string]any{"friends": true})
	lamp := idea(ana, "Lamp", map[string]any{"birthday": true})
	old := long.AddDate(0, 0, -20).Format(time.RFC3339)
	markedAt(a, ana, ben, pan, old) // still there with email off, when nothing ends marks on other ideas
	markedAt(a, ana, ben, lamp, old)
	stored(a, ana, lamp).Status = "dropped" // sorted by Ana just before the marks ended
	ana.c.req("POST", "wishes", map[string]any{"id": pan, "title": "Pan", "birthday": true}, 200)
	ana.c.req("POST", "wishes/"+lamp+"/status", map[string]string{"Status": ""}, 200)
	a.settleClaims(time.Now())
	for _, id := range []string{pan, lamp} {
		if w := stored(a, ana, id); w.Status != "" || w.ClaimedBy != "" {
			t.Fatalf("moved by an old mark: %+v", w)
		}
	}
}

// An idea keeps a friend's mark when it moves between the lists, and loses a giver's when it leaves the exchanges.
// Moving one off the birthday list doesn't show it to anyone new.
func TestMovingIdeasBetweenLists(t *testing.T) {
	a, ana, ben := birthdayPair(t)
	pan := idea(ana, "Pan", map[string]any{"friends": true})
	markedAt(a, ana, ben, pan, time.Now().UTC().Format(time.RFC3339))
	save := func(extra map[string]any) *wish {
		body := map[string]any{"id": pan, "title": "Pan"}
		for k, v := range extra {
			body[k] = v
		}
		ana.c.req("POST", "wishes", body, 200)
		return stored(a, ana, pan)
	}
	if w := save(map[string]any{"birthday": true}); !w.Birthday || w.ClaimedBy != ben.id || w.forExchange("any") {
		t.Fatalf("moved to the birthday list: %+v", w)
	}
	// What the page sends for a birthday idea if it was loaded before there was a birthday list.
	if w := save(map[string]any{"friends": true, "noExchanges": true}); w.Birthday || !w.Friends || w.forExchange("any") || w.ClaimedBy != ben.id {
		t.Fatalf("moved off the birthday list: %+v", w)
	}
	w := save(map[string]any{"friends": true})
	w.ClaimedIn = "an-exchange"
	if w = save(map[string]any{"birthday": true}); w.ClaimedBy != "" {
		t.Fatalf("a giver kept a mark on an idea they can't see: %+v", w)
	}
}
