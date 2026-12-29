package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// housewarming is an occasion a friend might name, days from now.
func housewarming(days int) map[string]any {
	return map[string]any{"Kind": "other", "Name": "Housewarming", "Date": future(days)}
}

// claimPaths are the two ways a friend can mark something for owner: an idea on their list, and a friend's suggestion.
// Each returns the path to post to and the rest of the body.
func claimPaths(t *testing.T, owner, friend *person) map[string]func(occasion any) (string, map[string]any) {
	pan := idea(owner, "Pan", map[string]any{"friends": true})
	kite := suggest(t, friend, owner, "Kite")
	body := func(b map[string]any, occasion any) map[string]any {
		b["Claim"] = true
		if occasion != nil {
			b["Occasion"] = occasion
		}
		return b
	}
	return map[string]func(any) (string, map[string]any){
		"idea": func(o any) (string, map[string]any) {
			return "friends/" + owner.id + "/claim", body(map[string]any{"Wish": pan}, o)
		},
		"suggestion": func(o any) (string, map[string]any) {
			return "friends/" + owner.id + "/suggestions/" + kite + "/claim", body(map[string]any{}, o)
		},
	}
}

func dated(t *testing.T, kind string, at time.Time) map[string]any {
	t.Helper()
	return map[string]any{"Kind": kind, "Date": at.Format("2006-01-02")}
}

func nextChristmas() time.Time { return (&birthday{Month: 12, Day: 25}).next(time.Now()) }

// Nothing on a friend's page can be marked without saying what it is for and when: not by a page loaded before Gifty
// asked, which sends no occasion, and not with one that makes no sense.
func TestFriendClaimsNeedADatedOccasion(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben")
	ana, ben := p["Ana"], p["Ben"]
	makeFriends(t, ben, ana)
	other := func(name, date string) map[string]any {
		return map[string]any{"Kind": "other", "Name": name, "Date": date}
	}
	for path, post := range claimPaths(t, ana, ben) {
		for what, o := range map[string]any{
			"nothing, as an old page sends": nil,
			"an empty occasion":             map[string]any{},
			"an unknown kind":               map[string]any{"Kind": "easter", "Name": "Easter", "Date": future(30)},
			"Christmas with no date":        map[string]any{"Kind": "christmas"},
			"Christmas on another day":      map[string]any{"Kind": "christmas", "Date": fmt.Sprint(nextChristmas().Year()) + "-12-24"},
			"a Christmas gone by":           dated(t, "christmas", nextChristmas().AddDate(-1, 0, 0)),
			"a birthday with no date":       map[string]any{"Kind": "birthday"},
			"no name":                       other("  ", future(30)),
			"a long name":                   other(strings.Repeat("x", 61), future(30)),
			"no date":                       other("Wedding", ""),
			"not a date":                    other("Wedding", "soon"),
			"a day that doesn't exist":      other("Wedding", fmt.Sprint(time.Now().Year()+1)+"-02-30"),
			"a date gone by":                other("Wedding", future(-2)),
			"a date far off":                other("Wedding", future(800)),
			"someone else's group gift":     map[string]any{"Kind": "group", "Exchange": "missing"},
		} {
			at, body := post(o)
			w := struct{ status int }{400}
			if what == "someone else's group gift" {
				w.status = 404
			}
			r := ben.c.req("POST", at, body, w.status)
			if o == nil && !strings.Contains(r["error"].(string), "reload") {
				t.Errorf("%s: an old page isn't told what to do: %v", path, r)
			}
		}
	}
	u := a.state.Users[ana.id]
	if u.Wishes[0].ClaimedBy != "" || u.Suggested[0].ClaimedBy != "" {
		t.Fatal("a refused claim was kept")
	}
}

// The person who marked it sees what they said it was for. Others see only that someone has it, and the owner nothing.
func TestOnlyTheClaimerSeesTheOccasion(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben", "Cy")
	ana, ben, cy := p["Ana"], p["Ben"], p["Cy"]
	makeFriends(t, ben, ana)
	makeFriends(t, cy, ana)
	birthdayAt := time.Now().UTC().AddDate(0, 0, 40)
	ana.c.req("POST", "birthday", map[string]any{"Month": int(birthdayAt.Month()), "Day": birthdayAt.Day(), "Show": true}, 200)
	xmas := nextChristmas().Format("2006-01-02")
	for path, post := range claimPaths(t, ana, ben) {
		list := map[string]string{"idea": "wishes", "suggestion": "suggestions"}[path]
		for _, c := range []struct {
			in         any
			name, date string
		}{
			{dated(t, "christmas", nextChristmas()), "Christmas", xmas},
			{dated(t, "birthday", birthdayAt), "Ana’s birthday", birthdayAt.Format("2006-01-02")},
			{map[string]any{"Kind": "other", "Name": "  New   job ", "Date": future(0)}, "New job", future(0)},
		} {
			at, body := post(c.in) // each replaces the last, as Ben still holds it
			r := ben.c.req("POST", at, body, 200)
			got := r[list].([]any)[0].(map[string]any)
			o, _ := got["occasion"].(map[string]any)
			if got["claim"] != "mine" || o["name"] != c.name || o["date"] != c.date {
				t.Errorf("%s: Ben sees %v, want %s %s", path, got, c.name, c.date)
			}
		}
		if got := cy.c.req("GET", "friends/"+ana.id, nil, 200)[list].([]any)[0].(map[string]any); got["claim"] != "other" || got["occasion"] != nil {
			t.Errorf("%s: another friend sees %v", path, got)
		}
	}
	for _, path := range []string{"me", "friends", "friends/" + ben.id} {
		if body := ana.c.get("/api/"+path, 200).Body.String(); strings.Contains(body, "New job") || strings.Contains(strings.ToLower(body), "occasion") || strings.Contains(body, "claimedFor") {
			t.Fatalf("%s tells the owner: %s", path, body)
		}
	}
}

// markedFor has ben mark one of ana's ideas, then puts the occasion at a fixed date.
func markedFor(a *application, ana, ben *person, id, kind, date string) {
	ana.c.t.Helper()
	ben.c.req("POST", "friends/"+ana.id+"/claim", map[string]any{"Wish": id, "Claim": true, "Occasion": housewarming(30)}, 200)
	stored(a, ana, id).ClaimedFor = occasion{Kind: kind, Name: "Named", Date: date}
}

// A marked one-off moves to "Done with" once what it is for has passed: the day after, or three days after a birthday,
// which is when birthday lists settle. The owner's birthday coming round first changes nothing, email is off throughout, and
// nothing shows until then.
func TestMarkedIdeasSettleAfterTheirOccasion(t *testing.T) {
	for _, c := range []struct{ kind, date, still, moved string }{
		{"christmas", "2026-12-25", "2026-12-25T23:59:59Z", "2026-12-26T00:00:00Z"},
		{"other", "2026-08-01", "2026-08-01T23:59:59Z", "2026-08-02T00:00:00Z"},
		{"group", "2026-06-10", "2026-06-10T23:59:59Z", "2026-06-11T00:00:00Z"},
		{"birthday", "2026-06-10", "2026-06-12T23:59:59Z", "2026-06-13T00:00:00Z"},
		{"birthday", "2027-06-10", "2027-06-12T23:59:59Z", "2027-06-13T00:00:00Z"}, // marked a year ahead
	} {
		t.Run(c.kind+c.date, func(t *testing.T) {
			a, ana, ben := birthdayPair(t) // Ana's birthday is 10 June
			pan := idea(ana, "Pan", map[string]any{"friends": true})
			lamp := idea(ana, "Lamp", map[string]any{"birthday": true})
			sorted := idea(ana, "Sorted", map[string]any{"friends": true})
			coffee := idea(ana, "Coffee", map[string]any{"friends": true})
			idea(ana, "Unmarked", map[string]any{"friends": true})
			for _, id := range []string{pan, lamp, sorted, coffee} {
				markedFor(a, ana, ben, id, c.kind, c.date)
				stored(a, ana, id).ClaimedAt = day("2026-01-05T12:00:00Z")
			}
			ana.c.req("POST", "wishes/"+sorted+"/status", map[string]string{"Status": "dropped"}, 200)
			stored(a, ana, coffee).Repeat = true // saving it as repeat would release the mark; an odd data file could still have one
			owner := func() string { return ana.c.get("/api/me", 200).Body.String() }
			before := owner()
			for _, run := range []func(time.Time) bool{a.settleClaims, a.birthdays} {
				if run(day(c.still)) || owner() != before || stored(a, ana, pan).ClaimedBy != ben.id {
					t.Fatal("something changed early")
				}
			}
			if !a.settleClaims(day(c.moved)) || a.settleClaims(day(c.moved)) {
				t.Fatal("didn't settle exactly once")
			}
			for id, want := range map[string]string{pan: "got", lamp: "got", sorted: "dropped", coffee: ""} {
				if w := stored(a, ana, id); w.Status != want || w.ClaimedBy != "" || w.ClaimedIn != "" || !w.ClaimedAt.IsZero() || w.ClaimedFor != (occasion{}) {
					t.Errorf("settled to %+v, want status %q and no mark", w, want)
				}
			}
			if got := titled(ana.c.req("GET", "me", nil, 200)["wishes"])["Unmarked"]["status"]; got != nil {
				t.Errorf("an unmarked idea moved: %v", got)
			}
			if body := owner(); strings.Contains(body, ben.id) || strings.Contains(body, `"Ben"`) || strings.Contains(body, "Named") {
				t.Error("the owner can see who marked it, or what for")
			}
			// Put back lasts, across a restart too, and it can be marked again.
			ana.c.req("POST", "wishes/"+pan+"/status", map[string]string{"Status": ""}, 200)
			reopened, err := openApp(a.path)
			if err != nil {
				t.Fatal(err)
			}
			if reopened.settleClaims(day("2030-01-01T00:00:00Z")) || stored(reopened, ana, pan).Status != "" {
				t.Error("putting it back did not last")
			}
			ben.c.req("POST", "friends/"+ana.id+"/claim", map[string]any{"Wish": pan, "Claim": true, "Occasion": housewarming(3)}, 200)
		})
	}
}

// An idea its owner had sorted while it was marked, and puts back after the day but before the loop gets to it, stays.
func TestPutBackBeatsAnEndedOccasion(t *testing.T) {
	a, ana, ben := birthdayPair(t)
	pan := idea(ana, "Pan", map[string]any{"friends": true})
	markedFor(a, ana, ben, pan, "christmas", "2025-12-25")
	stored(a, ana, pan).Status = "dropped"
	ana.c.req("POST", "wishes/"+pan+"/status", map[string]string{"Status": ""}, 200)
	if a.settleClaims(time.Now()) || stored(a, ana, pan).Status != "" {
		t.Fatalf("moved again: %+v", stored(a, ana, pan))
	}
}

// A marked suggestion goes when its occasion has passed, with email off. It can't move to "Done with": the person it is
// for never learns of it.
func TestMarkedSuggestionsEndAfterTheirOccasion(t *testing.T) {
	a, ana, ben := birthdayPair(t)
	kite := suggest(t, ben, ana, "Kite")
	suggest(t, ben, ana, "Unmarked")
	ben.c.req("POST", "friends/"+ana.id+"/suggestions/"+kite+"/claim", map[string]any{"Claim": true, "Occasion": housewarming(30)}, 200)
	s := &a.state.Users[ana.id].Suggested[0]
	s.ClaimedAt, s.ClaimedFor = day("2026-01-05T12:00:00Z"), occasion{Kind: "christmas", Date: "2026-12-25"}
	for _, run := range []func(time.Time) bool{a.settleClaims, a.birthdays} {
		if run(day("2026-12-25T23:59:59Z")) || len(suggestionsSeen(ben, ana)) != 2 {
			t.Fatal("went early")
		}
	}
	if !a.settleClaims(day("2026-12-26T00:00:00Z")) || a.settleClaims(day("2026-12-26T00:00:00Z")) {
		t.Fatal("didn't settle exactly once")
	}
	if got := suggestionsSeen(ben, ana); len(got) != 1 || got[0]["title"] != "Unmarked" {
		t.Fatalf("left with %v", got)
	}
	if me := ana.c.get("/api/me", 200).Body.String(); strings.Contains(me, "Kite") {
		t.Fatal("the person it was for can see it")
	}
}

// The birthday list is its own occasion while friends can see the date, even for an old page that sends none. When they
// can't, whoever marks one gives the date, and whether a date is hidden or missing isn't said.
func TestBirthdayListIsAnOccasion(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben")
	ana, ben := p["Ana"], p["Ben"]
	makeFriends(t, ben, ana)
	lamp := idea(ana, "Lamp", map[string]any{"birthday": true})
	at := time.Now().UTC().AddDate(0, 0, 40)
	claim := func(o any, status int) map[string]any {
		body := map[string]any{"Wish": lamp, "Claim": true}
		if o != nil {
			body["Occasion"] = o
		}
		return ben.c.req("POST", "friends/"+ana.id+"/claim", body, status)
	}
	due := func() any { return ben.c.req("GET", "friends/"+ana.id, nil, 200)["birthdayDate"] }
	setBirthday := func(day time.Time, show bool) {
		ana.c.req("POST", "birthday", map[string]any{"Month": int(day.Month()), "Day": day.Day(), "Show": show}, 200)
	}

	missing := claim(nil, 400)["error"]
	setBirthday(at, false)
	if due() != "" || claim(nil, 400)["error"] != missing {
		t.Fatal("a friend can tell there is a hidden birthday")
	}
	claim(dated(t, "birthday", at.AddDate(0, 0, 1)), 200) // whatever date they know, as with no birthday at all
	if o := stored(a, ana, lamp).ClaimedFor; o.Kind != "birthday" || o.Date != future(41) {
		t.Fatalf("claimed for %+v", o)
	}

	setBirthday(at, true)
	if due() != future(40) {
		t.Fatalf("friends are told the birthday is %v", due())
	}
	claim(dated(t, "birthday", at.AddDate(0, 0, 1)), 409) // the page was showing another date
	claim(nil, 200)
	want := occasion{Kind: "birthday", Date: future(40)}
	if o := stored(a, ana, lamp).ClaimedFor; o != want {
		t.Fatalf("claimed for %+v, want %+v", o, want)
	}
	// It keeps the date it was marked for, so changing the birthday can't bring forward what the owner finds out.
	past := time.Now().UTC().AddDate(0, 0, -5)
	setBirthday(past, true)
	if a.settleClaims(time.Now()) || stored(a, ana, lamp).ClaimedFor != want {
		t.Fatal("changing the birthday changed a mark")
	}

	// For three days after, a mark is for the birthday just gone, then for the next.
	for at, want := range map[string]string{"2026-06-09T12:00:00Z": "2026-06-10", "2026-06-10T00:00:00Z": "2026-06-10", "2026-06-12T23:59:59Z": "2026-06-10", "2026-06-13T00:00:00Z": "2027-06-10"} {
		if got := (&birthday{Month: 6, Day: 10}).due(day(at)).Format(time.DateOnly); got != want {
			t.Errorf("at %s a mark is for %s, want %s", at, got, want)
		}
	}
}

// A group gift is an occasion for its members, and only while it is under way. Marks follow its name and date.
func TestGroupGiftIsAnOccasion(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben", "Cy", "Fay")
	ana, ben, cy, fay := p["Ana"], p["Ben"], p["Cy"], p["Fay"]
	for _, x := range []*person{ana, ben, cy} {
		makeFriends(t, x, fay)
	}
	makeFriends(t, ana, ben)
	details := map[string]string{"Name": "New home", "Date": future(20), "Budget": "30", "Currency": "GBP", "Kind": "group", "For": fay.id}
	e := ana.c.req("POST", "exchanges", details, 200)
	id := e["id"].(string)
	gift := map[string]any{"Kind": "group", "Exchange": id}
	ben.c.req("POST", "join", map[string]string{"Code": e["invite"].(string)}, 200)
	pan := idea(fay, "Pan", map[string]any{"friends": true})
	kite := suggest(t, ana, fay, "Kite")
	bens := idea(ben, "Hat", map[string]any{"friends": true})

	claim := map[string]any{"Wish": pan, "Claim": true, "Occasion": gift}
	cy.c.req("POST", "friends/"+fay.id+"/claim", claim, 404)                                                          // not in the group
	ana.c.req("POST", "friends/"+ben.id+"/claim", map[string]any{"Wish": bens, "Claim": true, "Occasion": gift}, 404) // not for Ben
	ben.c.req("POST", "friends/"+fay.id+"/claim", claim, 200)
	ben.c.req("POST", "friends/"+fay.id+"/suggestions/"+kite+"/claim", map[string]any{"Claim": true, "Occasion": gift}, 200)
	shown := func() string {
		f := ben.c.req("GET", "exchanges/"+id, nil, 200)["for"].(map[string]any)
		return fmt.Sprint(f["wishes"].([]any)[0].(map[string]any)["occasion"], f["suggestions"].([]any)[0].(map[string]any)["occasion"])
	}
	want := func(name, date string) string {
		o := map[string]any{"name": name, "date": date}
		return fmt.Sprint(o, o)
	}
	if got := shown(); got != want("New home", future(20)) {
		t.Fatalf("Ben sees %s", got)
	}
	details["Name"], details["Date"] = "New flat", future(25)
	ana.c.req("POST", "exchanges/"+id+"/edit", details, 200)
	if got := shown(); got != want("New flat", future(25)) {
		t.Fatalf("after the gift was changed Ben sees %s", got)
	}
	for _, path := range []string{"me", "friends", "exchanges"} {
		if body := fay.c.get("/api/"+path, 200).Body.String(); strings.Contains(body, "New flat") || strings.Contains(body, id) {
			t.Fatalf("%s tells the person it is for: %s", path, body)
		}
	}
	a.state.Exchanges[id].Date = future(-1)
	ben.c.req("POST", "friends/"+fay.id+"/claim", claim, 400)
	a.state.Exchanges[id].Date = future(25)
	ana.c.req("POST", "exchanges/"+id+"/archive", nil, 200)
	ben.c.req("POST", "friends/"+fay.id+"/claim", claim, 400)
	// The mark was for that day whatever becomes of the group, so it still settles after it.
	ana.c.req("POST", "exchanges/"+id+"/delete", nil, 200)
	if w := stored(a, fay, pan); w.ClaimedBy != ben.id || w.Status != "" {
		t.Fatalf("deleting the group gift left %+v", w)
	}
	a.settleClaims(time.Now().AddDate(0, 0, 26))
	if stored(a, fay, pan).Status != "got" || len(a.state.Users[fay.id].Suggested) != 0 {
		t.Fatal("not settled after the group gift's date")
	}
}

// In a Secret Santa the exchange is the occasion, so nothing is asked. Its name shows on its own page only: on the
// friend's page it would say whose name was drawn.
func TestExchangeClaimsShowTheExchange(t *testing.T) {
	p := drawnParty(t) // Alex buys for Bea
	alex, bea := &person{p.c["Alex"], p.ids["Alex"]}, &person{p.c["Bea"], p.ids["Bea"]}
	makeFriends(t, alex, bea)
	id := p.claimed("Teapot", map[string]any{"friends": true})
	got := titled(alex.c.req("GET", p.path(""), nil, 200)["recipient"].(map[string]any)["wishes"])["Teapot"]["occasion"]
	if fmt.Sprint(got) != fmt.Sprint(map[string]any{"name": "Winter, gifts", "date": "2099-12-20"}) {
		t.Fatalf("on the exchange page: %v", got)
	}
	r := alex.c.req("GET", "friends/"+bea.id, nil, 200)
	if o := titled(r["wishes"])["Teapot"]["occasion"].(map[string]any); o["name"] != "an exchange" || o["date"] != nil {
		t.Fatalf("on the friend's page: %v", o)
	}
	// Marking it again as a friend leaves it with the exchange.
	alex.c.req("POST", "friends/"+bea.id+"/claim", map[string]any{"Wish": id, "Claim": true, "Occasion": housewarming(5)}, 200)
	if w := p.wish("Bea", id); w.ClaimedIn != p.ex || w.ClaimedFor != (occasion{}) {
		t.Fatalf("moved from its exchange: %+v", w)
	}
}

// Marks from before occasions stay as they are, show that nothing was said, and can always be let go. Nothing guesses
// what they were for, and marking again needs an occasion like any other.
func TestMarksFromBeforeOccasions(t *testing.T) {
	a, ana, ben := birthdayPair(t)
	a.state.Users[ana.id].Birthday = nil
	pan, kite := idea(ana, "Pan", map[string]any{"friends": true}), suggest(t, ben, ana, "Kite")
	now := time.Now().UTC().AddDate(0, 0, -9)
	*stored(a, ana, pan) = wish{ID: pan, Title: "Pan", Friends: true, ClaimedBy: ben.id, ClaimedIn: friendClaim, ClaimedAt: now}
	s := &a.state.Users[ana.id].Suggested[0]
	s.ClaimedBy, s.ClaimedAt = ben.id, now
	if a.settleClaims(time.Now().AddDate(5, 0, 0)) {
		t.Fatal("a mark with no occasion was settled")
	}
	r := ben.c.req("GET", "friends/"+ana.id, nil, 200)
	for _, list := range []string{"wishes", "suggestions"} {
		if w := r[list].([]any)[0].(map[string]any); w["claim"] != "mine" || w["occasion"] != nil {
			t.Fatalf("an old mark shows as %v", w)
		}
	}
	for path, wish := range map[string]string{"friends/" + ana.id + "/claim": pan, "friends/" + ana.id + "/suggestions/" + kite + "/claim": ""} {
		body := map[string]any{"Claim": true}
		if wish != "" {
			body["Wish"] = wish
		}
		ben.c.req("POST", path, body, 400)
		body["Claim"] = false // as an old page sends it
		ben.c.req("POST", path, body, 200)
	}
	if w := stored(a, ana, pan); w.ClaimedBy != "" || a.state.Users[ana.id].Suggested[0].ClaimedBy != "" || w.Status != "" {
		t.Fatal("an old mark could not be let go")
	}
}
