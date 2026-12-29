package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// suggest has x suggest an idea for y and returns its id.
func suggest(t *testing.T, x, y *person, title string) string {
	t.Helper()
	r := x.c.req("POST", "friends/"+y.id+"/suggestions", map[string]string{"Title": title, "Price": "about £20"}, 200)
	for _, s := range r["suggestions"].([]any) {
		if m := s.(map[string]any); m["title"] == title {
			return m["id"].(string)
		}
	}
	t.Fatalf("suggestion %q not saved", title)
	return ""
}

func suggestionsSeen(x, y *person) []map[string]any {
	out := []map[string]any{}
	for _, s := range x.c.req("GET", "friends/"+y.id, nil, 200)["suggestions"].([]any) {
		out = append(out, s.(map[string]any))
	}
	return out
}

func TestSuggestionsAreSeenByFriendsAndNeverByThePersonTheyAreFor(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben", "Cy", "Dee")
	ana, ben, cy, dee := p["Ana"], p["Ben"], p["Cy"], p["Dee"]
	makeFriends(t, ben, ana)
	makeFriends(t, cy, ana)
	makeFriends(t, ben, dee) // Dee knows Ben but not Ana
	id := suggest(t, ben, ana, "Secret telescope")

	got := suggestionsSeen(cy, ana)
	if len(got) != 1 || got[0]["by"] != "Ben" || got[0]["own"] == true || got[0]["claim"] != nil {
		t.Fatalf("Cy sees %v", got)
	}
	if got := suggestionsSeen(ben, ana); got[0]["own"] != true {
		t.Fatalf("Ben should see his own suggestion as his: %v", got)
	}
	// Ana is never sent it, by any route she has.
	for _, path := range []string{"me", "friends", "friends/" + ben.id, "friends/" + cy.id, "exchanges"} {
		if body := ana.c.get("/api/"+path, 200).Body.String(); strings.Contains(body, "telescope") || strings.Contains(body, id) {
			t.Fatalf("%s leaks the suggestion to Ana: %s", path, body)
		}
	}
	// Ana can't reach her own suggestions through the API, and someone who isn't her friend can't either.
	ana.c.req("GET", "friends/"+ana.id, nil, 404)
	ana.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"Title": "Self"}, 404)
	dee.c.req("GET", "friends/"+ana.id, nil, 404)
	dee.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"Title": "Stranger"}, 404)
	dee.c.req("POST", "friends/"+ana.id+"/suggestions/"+id+"/claim", map[string]any{"Claim": true, "Occasion": housewarming(30)}, 404)
}

func TestSuggestionClaimsAndEditing(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben", "Cy")
	ana, ben, cy := p["Ana"], p["Ben"], p["Cy"]
	makeFriends(t, ben, ana)
	makeFriends(t, cy, ana)
	id := suggest(t, ben, ana, "Kite")
	claim := func(x *person, on bool, status int) {
		x.c.req("POST", "friends/"+ana.id+"/suggestions/"+id+"/claim", map[string]any{"Claim": on, "Occasion": housewarming(30)}, status)
	}
	claim(cy, true, 200)
	if s := suggestionsSeen(cy, ana)[0]; s["claim"] != "mine" {
		t.Fatalf("Cy should hold it: %v", s)
	}
	if s := suggestionsSeen(ben, ana)[0]; s["claim"] != "other" {
		t.Fatalf("Ben should see someone has it, not who: %v", s)
	}
	claim(ben, true, 409)
	claim(ben, false, 200) // releasing someone else's claim does nothing
	if s := suggestionsSeen(cy, ana)[0]; s["claim"] != "mine" {
		t.Fatal("Ben released Cy's claim")
	}
	claim(cy, false, 200)
	claim(ben, true, 200) // the person who suggested it can get it too

	// Only the person who suggested it can change or remove it.
	cy.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"ID": id, "Title": "Hijacked"}, 404)
	cy.c.req("POST", "friends/"+ana.id+"/suggestions/"+id+"/delete", nil, 404)
	ben.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"ID": id, "Title": "Box kite", "URL": "https://example.com/kite"}, 200)
	if s := suggestionsSeen(cy, ana)[0]; s["title"] != "Box kite" || s["claim"] != "other" {
		t.Fatalf("edit should keep the claim: %v", s)
	}
	ben.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"Title": "Bad link", "URL": "javascript:alert(1)"}, 400)
	ben.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"Title": ""}, 400)
	ben.c.req("POST", "friends/"+ana.id+"/suggestions/"+id+"/delete", nil, 200)
	if len(suggestionsSeen(cy, ana)) != 0 {
		t.Fatal("suggestion not removed")
	}
	// One friend can't fill someone's suggestions on their own.
	for i := 0; i < maxSuggestionsByOne; i++ {
		ben.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"Title": "Idea"}, 200)
	}
	ben.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"Title": "One too many"}, 400)
	cy.c.req("POST", "friends/"+ana.id+"/suggestions", map[string]string{"Title": "Cy's idea"}, 200)
}

func TestSuggestionsEndWithTheFriendship(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben", "Cy")
	ana, ben, cy := p["Ana"], p["Ben"], p["Cy"]
	makeFriends(t, ben, ana)
	makeFriends(t, cy, ana)
	suggest(t, ben, ana, "From Ben")
	cyIdea := suggest(t, cy, ana, "From Cy")
	ben.c.req("POST", "friends/"+ana.id+"/suggestions/"+cyIdea+"/claim", map[string]any{"Claim": true, "Occasion": housewarming(30)}, 200)
	// Ana ends the friendship with Ben: what he suggested goes, and so does his claim.
	ana.c.req("POST", "friends/remove", map[string]string{"ID": ben.id}, 200)
	got := suggestionsSeen(cy, ana)
	if len(got) != 1 || got[0]["title"] != "From Cy" || got[0]["claim"] != nil {
		t.Fatalf("after unfriending Cy sees %v", got)
	}
}

func TestSuggestionsGoWithTheAccountThatMadeThem(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben", "Cy")
	ana, ben, cy := p["Ana"], p["Ben"], p["Cy"]
	makeFriends(t, ben, ana)
	makeFriends(t, cy, ana)
	suggest(t, ben, ana, "From Ben")
	cyIdea := suggest(t, cy, ana, "From Cy")
	ben.c.req("POST", "friends/"+ana.id+"/suggestions/"+cyIdea+"/claim", map[string]any{"Claim": true, "Occasion": housewarming(30)}, 200)
	if err := a.removeUser(a.state.Users[ben.id]); err != nil {
		t.Fatal(err)
	}
	got := suggestionsSeen(cy, ana)
	if len(got) != 1 || got[0]["title"] != "From Cy" || got[0]["claim"] != nil {
		t.Fatalf("after Ben's account went Cy sees %v", got)
	}
	// And the person they were for deleting their account takes them too.
	if err := a.removeUser(a.state.Users[ana.id]); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(a.state)
	if strings.Contains(string(b), "From Cy") {
		t.Fatal("suggestions outlived the person they were for")
	}
}

func TestClaimedSuggestionsLapseAfterTheBirthday(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben")
	ana, ben := p["Ana"], p["Ben"]
	makeFriends(t, ben, ana)
	now := time.Now().UTC()
	given := suggest(t, ben, ana, "Given")
	suggest(t, ben, ana, "Still an idea")
	ben.c.req("POST", "friends/"+ana.id+"/suggestions/"+given+"/claim", map[string]any{"Claim": true, "Occasion": housewarming(30)}, 200)
	// Ana's birthday was ten days ago, after Ben marked it.
	past := now.AddDate(0, 0, -10)
	a.state.Users[ana.id].Birthday = &birthday{Month: int(past.Month()), Day: past.Day()}
	s := &a.state.Users[ana.id].Suggested[0]
	s.ClaimedAt, s.ClaimedFor = past.AddDate(0, 0, -5), occasion{} // from before occasions
	if !a.birthdays(now) {
		t.Fatal("lapse should report a change")
	}
	got := suggestionsSeen(ben, ana)
	if len(got) != 1 || got[0]["title"] != "Still an idea" {
		t.Fatalf("after the birthday Ben sees %v", got)
	}
}

func TestGroupGiftShowsSuggestions(t *testing.T) {
	a := setup(t)
	p := people(t, a, "Ana", "Ben", "Cy")
	ana, ben, cy := p["Ana"], p["Ben"], p["Cy"]
	makeFriends(t, ben, ana)
	makeFriends(t, cy, ana)
	suggest(t, cy, ana, "Group idea")
	e := ben.c.req("POST", "exchanges", map[string]string{"Name": "For Ana", "Date": "2099-12-20", "Budget": "30", "Currency": "GBP", "Kind": "group", "For": ana.id}, 200)
	got := ben.c.req("GET", "exchanges/"+e["id"].(string), nil, 200)["for"].(map[string]any)["suggestions"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["title"] != "Group idea" {
		t.Fatalf("group gift shows %v", got)
	}
}
