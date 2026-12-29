# Gifty

A gift-exchange app for friends and family: Secret Santa, white elephant and group gifts, plus friends' birthdays and wish lists. A Go standard-library server with a buildless HTML/CSS/JavaScript interface, one process and one data file.

## Run

Requires Go 1.26.2 or newer.

```sh
go run .
```

Open http://127.0.0.1:8080. Create an account, create an exchange, and send the invitation link to your participants. Three people must join before the organiser can close entries. Closing entries assigns each person exactly one recipient, never themselves. Each person then opens the exchange and draws a name (a short animation; the assignment is already made), and their ticket stays covered until they press and hold it.

For a standalone binary with embedded web assets:

```sh
go build -o gifty .
./gifty
```

## Features

- Accounts with sign-in, sign-out and persistent 30-day sessions.
- Exchanges with a date, budget, currency and shared note.
- Shareable invitation links, with replacement links, joining, leaving and organiser removal until entries close.
- A private, cryptographically random draw when the organiser closes entries. Membership and details are fixed at that point and there is no redraw. Nobody is assigned themselves.
- A cosmetic "Draw a name" step: each person opens the exchange and watches the raffle machine land on a name, although the assignment was already made. Their ticket stays covered, with no name in the page, until they press and hold it (by keyboard or screen reader, activate to show and again to hide).
- Gift ideas with up to five optional photos, link, note and rough price. An idea can be shown in every exchange or only in chosen ones, and the person buying for you only sees ideas meant for their exchange. Photos are resized in the browser, stored as files beside the data file and served from the app's own origin, so no image is ever fetched from elsewhere. The recipient's list stays visible under the covered ticket for shopping, so an idea that mentions a name can give it away.
- Optional email: address confirmation, password reset, a notice when it is time to draw, and reminders before the exchange (see [Email](#email)).
- Account deletion from the account page, and an admin page for the addresses in `GIFTY_ADMINS` to remove accounts and exchanges without touching the data file.
- Archiving, and deletion of archived exchanges by their organiser. Responsive layouts, keyboard-accessible dialogs and inline form errors.

- Keep apart: before closing entries the organiser can list pairs (couples, housemates) who must not draw each other. Each person can be in only one pair, because stacked pairs would let the organiser work out or force who buys for whom. The draw respects them, or refuses with a plain message if no arrangement exists. Only the organiser sees the list, and only until entries close.
- Anonymous messages: the person buying for you can ask you a question and you answer, and neither learns who the other is. Each side can send up to 40 messages of up to 500 characters. With email on, a message sends one email when the conversation changes hands, never naming anyone.
- "I'm getting this": a giver can mark an idea as theirs, so a giver in another exchange for the same person sees that someone has it. The recipient is never told, and a claim goes away with the exchange or account it came from, and its holder can always let it go. The day after the exchange date (in UTC), an idea still marked in that exchange moves to the recipient's "Done with" as got and the mark is cleared, whether or not the exchange is archived. That shows the recipient it had been marked, never by whom, and they can put it back. Ideas nobody marked and repeat ideas are left alone.
- Sorted ideas: mark an idea as "got it" or "don't want it any more" to hide it from whoever is buying for you, and put it back later. A giver who had marked it as theirs is told to check before buying.
- Reveal day: from the day before the exchange date, the organiser can show everyone who bought for whom. It can't be undone, and works on archived exchanges.
- Add to calendar: each exchange offers an all-day calendar file (`.ics`) for its date. The invitation link has a Share button on phones.
- Friends: people become friends with a link shared by hand, or by search if the other person has turned that on. Opening someone's friend link, or asking from a search result, sends a request and they accept; either side can end it. Search is off for every account until its owner ticks "Let people find me in search" on the account page; it then matches the start of a word in their name or their whole email address, and shows only their name. There is no directory. Friends see each other's birthday and the ideas shown to friends, and nothing else. A friend link can be replaced to stop the old one working.
- Birthdays and a calendar: a birthday (day and month, year optional, hideable) on the account page, and a month calendar of friends' birthdays with a day panel and the next 30 days. A file of friends' birthdays (`.ics`, repeating yearly) can be downloaded. With email on, an email a week before and on the day, switchable on the account page. A 29 February birthday is kept on 28 February in years without one.
- One wish list, three audiences: each idea can be shown to friends, to whoever is buying for you in an exchange (every exchange or chosen ones), to both, or to neither. Existing ideas stay as they were.
- My birthday list: a list of its own on the wish-list page, kept from year to year, with no exchange to set up. "Add birthday idea" adds straight to it, and an existing idea can be moved on or off it when editing. Friends see it apart from the other ideas on that person's page, which their birthday on the calendar links to, and marking one is for that birthday, with its date shown, so nothing is asked unless the birthday isn't shared. It is never shown in an exchange, including a group gift.
- Marking off ideas: friends can mark an idea as theirs, and say what it is for: Christmas, the owner's birthday if they share it, or another occasion they name, always with a date. Nothing is chosen for them, and the server refuses a mark without one. A birthday list with a known date, and a group gift, already say what a mark is for. Only the person who marked it sees the occasion; other friends and anyone buying for the same person in an exchange see that someone has it. The day after the occasion (three days after a birthday, in UTC), a marked idea moves to the owner's "Done with" as got: they can tell then that it had been marked, never by whom, and can put it back. Unmarked and repeat ideas stay. Marks also end when the friendship does. Marks made before occasions were asked for keep the old rule, ending three days after the owner's birthday, and can be undone as usual. The owner gets a note after their birthday to sort their list.
- Happy to get more than one: an idea can be marked as something the owner is glad to get again and from several people (vouchers, coffee). Nobody can mark it as theirs, so it never shows as taken, and turning it on releases any mark already on it.
- Suggestions from friends: a friend can suggest an idea for someone on that person's page. It appears to that person's other friends (and in group gifts for them) under "Suggested by friends", apart from their own list and with the suggester's name, and anyone who can see it can mark it as theirs, for an occasion as above. The person it is for is never sent it or told it exists. Only whoever suggested an idea can change or remove it. Suggestions go when the friendship or either account ends, and one someone had marked goes when its occasion has passed, taken as given.
- Exchange kinds: Secret Santa (the default), white elephant and group gift. A white elephant gives everyone a random pick number instead of a recipient, with a steals-per-gift rule shown to the room. A group gift is for one friend, who is not a member and never sees it: friends of that person join by link and share their friend-shown ideas and marks.

Not included: invitations by email (links are shared by hand), finding people who haven't turned search on, seeing who marked an idea, money tracking for group gifts, a subscribable calendar feed, and exchange dates on the birthday calendar. The server operator can read stored assignments, though the admin page never shows them: privacy is enforced between app users, not against whoever runs the server.

## Configuration

| Setting | Default | Purpose |
| --- | --- | --- |
| `GIFTY_ADDR` | `127.0.0.1:8080` | Listening address. Use `0.0.0.0:8080` when a container or remote proxy needs access |
| `GIFTY_DATA` | `data/gifty.json` | Data file. The server secret is kept beside it in `gifty.key` |
| `GIFTY_BASE_URL` | unset | Public address used in email links, e.g. `https://gifty.example.com` |
| `GIFTY_SECURE_COOKIES` | `true` when `GIFTY_BASE_URL` is https, else `false` | Overrides the cookie `Secure` flag |
| `GIFTY_TRUST_PROXY` | `false` | Take the client address from `X-Forwarded-For` on loopback connections, for a local reverse proxy that appends it (Caddy does). Without it every caller behind the proxy shares one rate limit |
| `GIFTY_ACCESS_CODE` | unset | Makes the instance invite-only: signing up needs this code or an open invitation link, and so does signing in. Invited guests are let past it when they join, and a password reset also lets someone back in |
| `GIFTY_ADMINS` | unset | Comma-separated administrator emails (a confirmed address is required) |
| `GIFTY_SMTP_HOST` | unset | SMTP server; email is off when unset. `log` prints emails to the log instead |
| `GIFTY_SMTP_PORT` | `587` | SMTP port; the server must offer STARTTLS |
| `GIFTY_SMTP_USER`, `GIFTY_SMTP_PASSWORD` | unset | SMTP credentials |
| `GIFTY_MAIL_FROM` | unset | Sender, e.g. `Gifty <noreply@gifty.example.com>` |
| `GIFTY_ALERT_EMAIL` | unset | Address that gets a warning when failed sign-ins and similar events spike, and a daily summary. Needs email on |

## Hosting

Run one server process per data file. The file is written to a synced temporary file and atomically renamed under a process mutex, and a failed save rolls memory back. It holds account details, password hashes, wish lists and assignments, so keep it on a persistent local volume, back it up securely and never serve it. `gifty.key` holds the secret behind access-gate cookies and unsubscribe links. It is kept out of the data file so a copy or backup of the data doesn't include it. Losing it only means people re-enter the access code and old unsubscribe links stop working. Scaling beyond one process needs a shared transactional database first.

For other people to use invitations, deploy behind an HTTPS reverse proxy that preserves the original Host header, set secure cookies, and open Gifty at its public hostname before copying links. A loopback invitation only works on your own computer. [deploy/README.md](deploy/README.md) describes one way to do this.

## Email

Email addresses identify accounts. With email on, Gifty sends a confirmation link at signup, password-reset links, a notice when it is time to draw a name and reminders before the exchange.

- Reminders are any number of days, weeks or calendar months before the date, up to 8. The organiser sets each exchange's default (a week and a day before unless changed). Each person can set their own for every exchange on their account page, or for one exchange on its page, and ticking "I've got my gift" stops reminders for that exchange.
- Exchange emails go only to confirmed addresses, never name a recipient and carry a one-click unsubscribe link.
- Messages are queued in the data file in the same save as the change that caused them, sent in the background and retried with backoff.

Try it locally with `GIFTY_SMTP_HOST=log go run .`, which prints each email, including its links, to the log.

## Security

Passwords use salted PBKDF2-HMAC-SHA256 with 600,000 iterations. Session tokens are random and stored as SHA-256 digests; cookies are HttpOnly and SameSite=Lax. Writes must come from the app's own origin, request bodies are bounded, rendered user content is escaped and a restrictive content security policy is sent. Sign-in, signup and token endpoints are rate limited per client and per account. [docs/security.md](docs/security.md) describes the model and its known limits.

## Verify

```sh
go test -race ./...
go vet ./...
tests/check-syntax.sh
```

The Go tests cover access control, draws over 3–100 participants, invitations, wish ownership and scoping, validation, cross-origin rejection, persistence, storage-failure rollback, email, reminders, the access gate and abuse limits. Browser suites in `tests/browser/` drive Chrome with Playwright and axe; [docs/testing.md](docs/testing.md) says how to run them.

The responsibility boundaries and locking rules are described in [docs/architecture.md](docs/architecture.md).

## Licence

MIT; see [LICENSE](LICENSE). Public Sans keeps its own licence (`web/public/assets/public-sans-OFL.txt`).
