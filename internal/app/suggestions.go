package app

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// suggestion is a gift idea one friend adds for another. It is kept on the record of the person it is for, but that
// person is never sent it, told about it or shown that it exists: only their friends see it, in a list of its own so
// it is clear the person didn't ask for it. Any of those friends can mark it as theirs, as with ideas on a list.
type suggestion struct {
	ID    string `json:"id"`
	By    string `json:"by"` // the friend who suggested it
	Title string `json:"title"`
	URL   string `json:"url"`
	Note  string `json:"note"`
	Price string `json:"price"`
	// ClaimedBy is the friend who said they are getting it, and ClaimedAt when.
	ClaimedBy string    `json:"claimedBy,omitempty"`
	ClaimedAt time.Time `json:"claimedAt,omitzero"`
	// ClaimedFor is what the claim is for, as on a list idea. The suggestion goes when that is over.
	ClaimedFor occasion  `json:"claimedFor,omitzero"`
	AddedAt    time.Time `json:"addedAt,omitzero"`
}

func (s *suggestion) release() {
	s.ClaimedBy, s.ClaimedAt, s.ClaimedFor = "", time.Time{}, occasion{}
}

const (
	maxSuggestions      = 50 // for one person, from all their friends
	maxSuggestionsByOne = 20 // for one person, from one friend
)

// suggestionOut is a suggestion as one of the person's friends sees it: who suggested it, whether it was them, and
// whether someone is getting it. Who is getting it is never sent.
type suggestionOut struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Note  string `json:"note"`
	Price string `json:"price"`
	By    string `json:"by"`
	Own   bool   `json:"own,omitempty"`   // the viewer suggested it, so can change or remove it
	Claim string `json:"claim,omitempty"` // "mine" or "other"
	// Occasion is what the viewer's own claim is for.
	Occasion *occasionOut `json:"occasion,omitempty"`
}

// suggestionsFor is what viewer sees of the suggestions for owner. Callers must already have checked that viewer is
// owner's friend, which also means viewer is not owner.
func (a *application) suggestionsFor(owner, viewer *user) []suggestionOut {
	out := []suggestionOut{}
	if !areFriends(owner, viewer) {
		return out
	}
	for _, s := range owner.Suggested {
		o := suggestionOut{ID: s.ID, Title: s.Title, URL: s.URL, Note: s.Note, Price: s.Price, Own: s.By == viewer.ID}
		if by := a.state.Users[s.By]; by != nil {
			o.By = by.Name
		}
		switch {
		case s.ClaimedBy == viewer.ID:
			o.Claim, o.Occasion = "mine", s.ClaimedFor.shown(owner)
		case s.ClaimedBy != "":
			o.Claim = "other"
		}
		out = append(out, o)
	}
	return out
}

// ideaFields tidies and checks the fields an idea and a suggestion share.
func ideaFields(title, link, note, price *string) error {
	*title, *link, *price = strings.TrimSpace(*title), strings.TrimSpace(*link), strings.TrimSpace(*price)
	if *title == "" || len(*title) > 120 || len(*note) > 1000 || len(*link) > 2000 || len(*price) > 60 {
		return bad("Add a title up to 120 characters, a note up to 1,000 characters and a price up to 60 characters.")
	}
	if *link != "" {
		p, err := url.Parse(*link)
		if err != nil || (p.Scheme != "https" && p.Scheme != "http") || p.Host == "" || p.User != nil {
			return bad("Use a full link starting with https:// or http://.")
		}
	}
	return nil
}

// saveSuggestion adds a suggestion from u for their friend owner, or changes one u made.
func (a *application) saveSuggestion(u, owner *user, r *http.Request) error {
	var in struct {
		ID, Title, URL, Note, Price string
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	if err := ideaFields(&in.Title, &in.URL, &in.Note, &in.Price); err != nil {
		return err
	}
	if in.ID != "" {
		i := slices.IndexFunc(owner.Suggested, func(s suggestion) bool { return s.ID == in.ID && s.By == u.ID })
		if i < 0 {
			return problem{404, "Suggestion not found."}
		}
		s := &owner.Suggested[i]
		s.Title, s.URL, s.Note, s.Price = in.Title, in.URL, in.Note, in.Price
		return nil
	}
	mine := 0
	for _, s := range owner.Suggested {
		if s.By == u.ID {
			mine++
		}
	}
	if len(owner.Suggested) >= maxSuggestions || mine >= maxSuggestionsByOne {
		return bad("There are already plenty of suggestions for " + owner.Name + ". Remove one first.")
	}
	owner.Suggested = append(owner.Suggested, suggestion{ID: token(), By: u.ID, Title: in.Title, URL: in.URL, Note: in.Note, Price: in.Price, AddedAt: time.Now().UTC()})
	return nil
}

// removeSuggestion deletes one of the suggestions u made for owner. Only whoever suggested it can remove it.
func (a *application) removeSuggestion(u, owner *user, id string) error {
	i := slices.IndexFunc(owner.Suggested, func(s suggestion) bool { return s.ID == id && s.By == u.ID })
	if i < 0 {
		return problem{404, "Suggestion not found."}
	}
	owner.Suggested = slices.Delete(owner.Suggested, i, i+1)
	return nil
}

// claimSuggestion records that u is getting a suggestion for owner and what for, or lets go of it.
func (a *application) claimSuggestion(u, owner *user, id string, r *http.Request) error {
	var in struct {
		Claim    bool
		Occasion *occasion
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	i := slices.IndexFunc(owner.Suggested, func(s suggestion) bool { return s.ID == id })
	if i < 0 {
		return problem{404, "Suggestion not found."}
	}
	s := &owner.Suggested[i]
	mine := s.ClaimedBy == u.ID
	switch {
	case !in.Claim:
		if mine {
			s.release()
		}
	case s.ClaimedBy != "" && !mine:
		return problem{409, "Someone else is already getting this one."}
	default:
		now := time.Now().UTC()
		o, err := a.claimFor(u, owner, false, in.Occasion, now)
		if err != nil {
			return err
		}
		s.ClaimedBy, s.ClaimedAt, s.ClaimedFor = u.ID, now, o
	}
	return nil
}

// dropSuggestions removes what by suggested for owner and releases by's claims on owner's suggestions, for when they
// stop being friends.
func dropSuggestions(owner *user, by string) {
	owner.Suggested = slices.DeleteFunc(owner.Suggested, func(s suggestion) bool { return s.By == by })
	for i := range owner.Suggested {
		if s := &owner.Suggested[i]; s.ClaimedBy == by {
			s.release()
		}
	}
	if len(owner.Suggested) == 0 {
		owner.Suggested = nil
	}
}

// lapseSuggestions runs once a birthday's claim window has passed: a suggestion someone had marked before cutoff, without
// saying what for, is taken to have been given and goes, and the rest stay for next time. It reports whether anything changed.
func lapseSuggestions(owner *user, cutoff time.Time) bool {
	n := len(owner.Suggested)
	owner.Suggested = slices.DeleteFunc(owner.Suggested, func(s suggestion) bool {
		return s.ClaimedBy != "" && s.ClaimedFor == (occasion{}) && s.ClaimedAt.Before(cutoff)
	})
	if len(owner.Suggested) == 0 {
		owner.Suggested = nil
	}
	return len(owner.Suggested) != n
}

// friendView is one friend's page as u sees it.
func (a *application) friendView(u, v *user) map[string]any {
	return map[string]any{"id": v.ID, "name": v.Name, "birthday": v.shown(), "birthdayDate": v.birthdayDate(time.Now()), "wishes": wishesForFriend(v, u), "suggestions": a.suggestionsFor(v, u)}
}

// suggestionsAPI serves /api/friends/{id}/suggestions and below, for u, who is v's friend.
func (a *application) suggestionsAPI(u, v *user, parts []string, r *http.Request) (any, error) {
	if r.Method != "POST" {
		return nil, problem{404, "Page not found."}
	}
	var err error
	switch {
	case len(parts) == 0:
		err = a.saveSuggestion(u, v, r)
	case len(parts) == 2 && parts[1] == "delete":
		err = a.removeSuggestion(u, v, parts[0])
	case len(parts) == 2 && parts[1] == "claim":
		err = a.claimSuggestion(u, v, parts[0], r)
	default:
		return nil, problem{404, "Page not found."}
	}
	if err != nil {
		return nil, err
	}
	return a.friendView(u, v), nil
}
