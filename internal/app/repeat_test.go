package app

import "testing"

// Repeat ideas are for things the owner is glad to get from more than one person, so nobody claims them and
// they never show as taken.
func TestRepeatIdeas(t *testing.T) {
	a := setup(t)
	ps := people(t, a, "Ana", "Ben", "Cat")
	ana, ben, cat := ps["Ana"], ps["Ben"], ps["Cat"]
	makeFriends(t, ana, ben)
	makeFriends(t, ana, cat)
	tea := idea(ana, "Tea vouchers", map[string]any{"friends": true, "repeat": true})
	pan := idea(ana, "Frying pan", map[string]any{"friends": true})
	seen := func(p *person) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, w := range p.c.req("GET", "friends/"+ana.id, nil, 200)["wishes"].([]any) {
			out[w.(map[string]any)["title"].(string)] = w.(map[string]any)
		}
		return out
	}
	if w := seen(ben)["Tea vouchers"]; w["repeat"] != true || w["claim"] != nil {
		t.Fatalf("friends don't see a repeat idea as open: %v", w)
	}
	for _, p := range []*person{ben, cat} {
		p.c.req("POST", "friends/"+ana.id+"/claim", map[string]any{"Wish": tea, "Claim": true, "Occasion": housewarming(30)}, 400)
	}
	if seen(cat)["Tea vouchers"]["claim"] != nil {
		t.Fatal("a repeat idea shows as taken")
	}
	// Making an idea repeat releases a claim already on it, and letting go still works.
	ben.c.req("POST", "friends/"+ana.id+"/claim", map[string]any{"Wish": pan, "Claim": true, "Occasion": housewarming(30)}, 200)
	ana.c.req("POST", "wishes", map[string]any{"id": pan, "title": "Frying pan", "friends": true, "exchanges": []string{}, "repeat": true}, 200)
	if w := seen(cat)["Frying pan"]; w["claim"] != nil || w["repeat"] != true {
		t.Fatalf("the claim survived the idea becoming repeat: %v", w)
	}
	ben.c.req("POST", "friends/"+ana.id+"/claim", map[string]any{"Wish": pan, "Claim": false}, 200)
	// Turning it off makes it claimable again; edits without repeat clear it.
	ana.c.req("POST", "wishes", map[string]any{"id": pan, "title": "Frying pan", "friends": true, "exchanges": []string{}}, 200)
	if seen(ben)["Frying pan"]["repeat"] != nil {
		t.Fatal("repeat stayed after it was turned off")
	}
	ben.c.req("POST", "friends/"+ana.id+"/claim", map[string]any{"Wish": pan, "Claim": true, "Occasion": housewarming(30)}, 200)
	// The owner sees their own setting.
	for _, w := range ana.c.req("GET", "me", nil, 200)["wishes"].([]any) {
		if m := w.(map[string]any); m["title"] == "Tea vouchers" && m["repeat"] != true {
			t.Fatal("the owner can't see the idea is repeat")
		}
	}
}

func TestRepeatIdeasInExchanges(t *testing.T) {
	p := newParty(t, "Alex", "Bea", "Cara")
	p.c["Alex"].req("POST", p.path("draw"), map[string]string{}, 200)
	p.assign(map[string]string{"Alex": "Bea", "Bea": "Cara", "Cara": "Alex"})
	bea := p.c["Bea"]
	bea.req("POST", "wishes", map[string]any{"title": "Coffee beans", "repeat": true}, 200)
	var id string
	for _, w := range p.c["Alex"].req("GET", "exchanges/"+p.ex, nil, 200)["recipient"].(map[string]any)["wishes"].([]any) {
		if m := w.(map[string]any); m["title"] == "Coffee beans" {
			if m["repeat"] != true {
				t.Fatal("the giver isn't told the idea is repeat")
			}
			id = m["id"].(string)
		}
	}
	p.c["Alex"].req("POST", p.path("claim"), map[string]any{"Wish": id, "Claim": true}, 400)
	if p.a.state.Users[p.ids["Bea"]].Wishes[0].ClaimedBy != "" {
		t.Fatal("a repeat idea was claimed")
	}
}
