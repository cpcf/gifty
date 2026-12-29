package app

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// occasion is what a friend's claim is for, and the day it falls on. Whoever claims says so (or the birthday list or
// group gift they claim from does), and the date is kept as it was then. The claim ends once the day has passed. Claims
// made as someone's giver have none, since their exchange is the occasion, nor do friends' claims from before Gifty
// asked, which still end after the owner's birthday (see lapsed).
type occasion struct {
	Kind string `json:"kind"`
	Name string `json:"name,omitempty"` // for other and group
	Date string `json:"date"`
	// Exchange is the group gift it was claimed for, so that changing the gift's name or date changes this too.
	Exchange string `json:"exchange,omitempty"`
}

const (
	forChristmas = "christmas"
	forBirthday  = "birthday"
	forGroup     = "group"
	forOther     = "other"

	maxOccasionName = 60
)

// needOccasion also reaches people whose page was loaded before it could ask.
const needOccasion = "Choose what it’s for, with a date. If you can’t see where, reload the page."

// claimFor checks what u says a claim on one of owner's ideas is for. Only a birthday list whose owner shows their
// birthday can go without saying, because it is the occasion.
func (a *application) claimFor(u, owner *user, birthdayList bool, in *occasion, now time.Time) (occasion, error) {
	due := owner.birthdayDate(now)
	if in == nil {
		if birthdayList && due != "" {
			return occasion{Kind: forBirthday, Date: due}, nil
		}
		return occasion{}, bad(needOccasion)
	}
	o := occasion{Kind: in.Kind, Date: in.Date}
	switch in.Kind {
	case forGroup:
		e := a.state.Exchanges[in.Exchange]
		if e == nil || e.Kind != kindGroup || e.For != owner.ID || !slices.Contains(e.Members, u.ID) {
			return o, problem{404, "Exchange not found."}
		}
		if e.Archived || e.over(now) {
			return o, bad("This group gift is finished. Mark it from their page instead.")
		}
		return occasion{Kind: forGroup, Name: e.Name, Date: e.Date, Exchange: e.ID}, nil
	case forBirthday:
		if due != "" {
			if in.Date != due {
				return o, problem{409, "Their birthday isn’t on that date. Check it and try again."}
			}
			return o, nil
		}
	case forChristmas:
		if in.Date != "" && !strings.HasSuffix(in.Date, "-12-25") {
			return o, bad("Christmas is on 25 December. For another day, choose another occasion.")
		}
	case forOther:
		o.Name = strings.Join(strings.Fields(in.Name), " ")
		if o.Name == "" || utf8.RuneCountInString(o.Name) > maxOccasionName {
			return o, bad("Name the occasion, in up to 60 characters.")
		}
	default:
		return o, bad(needOccasion)
	}
	d, err := time.Parse(time.DateOnly, in.Date)
	if err != nil {
		return o, bad("Choose the date it’s for.")
	}
	// As for exchanges, a day of leeway: "today" for someone west of UTC can be yesterday here.
	if today := midnight(now); d.Before(today.AddDate(0, 0, -1)) {
		return o, bad("Choose today or a later date.")
	} else if d.After(today.AddDate(2, 0, 0)) {
		return o, bad("Choose a date in the next two years.")
	}
	return o, nil
}

// due is the birthday that claims made now are for: the next one, or the last until claims for it end.
func (b *birthday) due(now time.Time) time.Time {
	if d := b.last(now); midnight(now).Before(d.Add(claimLapse)) {
		return d
	}
	return b.next(now)
}

// over is whether claims for the occasion have ended: the day after it, in UTC like exchanges, or claimLapse after a
// birthday, when birthday lists settle. A claim with no occasion never is.
func (o occasion) over(now time.Time) bool {
	d, err := time.Parse(time.DateOnly, o.Date)
	if err != nil {
		return false
	}
	if o.Kind == forBirthday {
		return !midnight(now).Before(d.Add(claimLapse))
	}
	return midnight(now).After(d)
}

// settleOccasions takes what friends marked for u as given once its occasion is over. An idea moves to "Done with", where
// u can put it back; one already sorted, or a repeat, only loses the claim. A suggestion goes, since u must never see it.
// It reports whether anything changed.
func (u *user) settleOccasions(now time.Time) bool {
	changed := false
	for i := range u.Wishes {
		w := &u.Wishes[i]
		if !w.ClaimedFor.over(now) {
			continue
		}
		if w.Status == "" && !w.Repeat {
			w.Status = "got"
		}
		w.release()
		changed = true
	}
	n := len(u.Suggested)
	u.Suggested = slices.DeleteFunc(u.Suggested, func(s suggestion) bool { return s.ClaimedFor.over(now) })
	if len(u.Suggested) == 0 {
		u.Suggested = nil
	}
	return changed || len(u.Suggested) != n
}

// birthdayDate is the date of the birthday that claims made now are for, or empty if friends aren't shown it.
func (u *user) birthdayDate(now time.Time) string {
	if b := u.shown(); b != nil {
		return b.due(now).Format(time.DateOnly)
	}
	return ""
}

// updateOccasion carries a change to a group gift's name or date over to what its members marked for it.
func (a *application) updateOccasion(e *exchange) {
	f := a.state.Users[e.For]
	if e.Kind != kindGroup || f == nil {
		return
	}
	change := func(o *occasion) {
		if o.Exchange == e.ID {
			o.Name, o.Date = e.Name, e.Date
		}
	}
	for i := range f.Wishes {
		change(&f.Wishes[i].ClaimedFor)
	}
	for i := range f.Suggested {
		change(&f.Suggested[i].ClaimedFor)
	}
}

// occasionOut is what a claim is for as the person who made it sees it. Nobody else is sent it.
type occasionOut struct {
	Name string `json:"name"`
	Date string `json:"date,omitempty"`
}

// shown is the occasion for a claim on something for owner, or nil if none was given.
func (o occasion) shown(owner *user) *occasionOut {
	switch o.Kind {
	case "":
		return nil
	case forChristmas:
		return &occasionOut{"Christmas", o.Date}
	case forBirthday:
		return &occasionOut{owner.Name + "’s birthday", o.Date}
	}
	return &occasionOut{o.Name, o.Date}
}

// occasionFor is what the holder of w, on owner's list, sees that it is for, on the page of exchange e or, if e is nil,
// on owner's own page. Only its own page names an exchange, so no other page says who was drawn in it.
func (w *wish) occasionFor(owner *user, e *exchange) *occasionOut {
	switch {
	case w.ClaimedIn == friendClaim:
		return w.ClaimedFor.shown(owner)
	case e != nil && e.ID == w.ClaimedIn:
		return &occasionOut{e.Name, e.Date}
	}
	return &occasionOut{Name: "an exchange"}
}
