const { createAccount, openPage, markFor } = require("../support/browser.cjs");
const {
  launchBrowser,
  createContext,
  audit,
} = require("../support/browser.cjs");
// Friends, birthdays, the calendar, shared wish lists with marked ideas, white elephant and group gifts, driven in Chrome
// with four people. Needs a server with a fresh data file and no mail; see docs/testing.md.

const assert = require("node:assert/strict");

const base = process.env.GIFTY_TEST_URL || "http://127.0.0.1:8093";

const stamp = Date.now();
const shots = process.env.GIFTY_SCREENSHOTS,
  shot = async (p, n) => {
    if (shots)
      await p.screenshot({ path: `${shots}/${n}.png`, fullPage: true });
  };
const future = (days) => {
  const d = new Date(Date.now() + days * 864e5);
  return new Date(d.getTime() - d.getTimezoneOffset() * 6e4)
    .toISOString()
    .slice(0, 10);
};
(async () => {
  const browser = await launchBrowser();
  const errors = [];
  const open = async (width = 1280) => {
    const p = await openPage(browser, errors, {
      viewport: { width, height: 1000 },
      reducedMotion: "reduce",
    });
    return p;
  };
  const signup = async (name) => {
    const p = await open();
    await p.goto(base);
    await p
      .locator("header")
      .getByRole("link", { name: "Create an account" })
      .click();
    await createAccount(p, {
      name: name,
      email: `${name.toLowerCase()}${stamp}@example.com`,
      password: "a sufficiently long password",
    });
    await p.getByRole("heading", { name: "Exchanges", exact: true }).waitFor();
    return p;
  };
  const noOverflow = async (p, what) =>
    assert.equal(
      await p.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
      true,
      `${what} overflows horizontally`,
    );
  const nav = async (p, name) => {
    await p
      .locator("header nav")
      .getByRole("link", { name, exact: true })
      .click();
  };

  const ana = await signup("Ana"),
    ben = await signup("Ben"),
    cy = await signup("Cy"),
    dee = await signup("Dee");

  // 1. Ana sets her birthday to today, with a year, and shows it to friends.
  const now = new Date();
  await nav(ana, "Account");
  await ana.getByRole("heading", { name: "Birthday", exact: true }).waitFor();
  await ana.getByLabel("Month").selectOption(String(now.getMonth() + 1));
  await ana.getByLabel("Day", { exact: true }).fill(String(now.getDate()));
  await ana.getByLabel("Year").fill("1990");
  await audit(ana);
  await ana.getByRole("button", { name: "Save birthday" }).click();
  await ana.getByText("Saved. Your friends can see it.").waitFor();

  // 2. Becoming friends: Ben opens Ana's link and asks, Ana accepts.
  await nav(ana, "Friends");
  await ana.getByRole("heading", { name: "Friends", exact: true }).waitFor();
  await ana.getByRole("link", { name: "People" }).click();
  const link = async (p) => {
    await nav(p, "Friends");
    await p.getByRole("link", { name: "People" }).click();
    return p.getByLabel("Friend link").inputValue();
  };
  const anaLink = await link(ana);
  await audit(ana);
  await shot(ana, "friends-people-empty");
  await ben.goto(anaLink);
  await ben.getByRole("heading", { name: "Ask Ana to be friends?" }).waitFor();
  await audit(ben);
  await ben.getByRole("button", { name: "Ask to be friends" }).click();
  await ben.getByText("You asked").waitFor();
  await ana.reload();
  await ana.getByText("asked to be friends").waitFor();
  await audit(ana);
  await shot(ana, "friends-request");
  // A request alone opens nothing.
  const benId = await ben.evaluate(
    async () => (await (await fetch("/api/friends")).json()).sent[0].id,
  );
  assert.equal(
    await ben.evaluate(
      async (id) => (await fetch("/api/friends/" + id)).status,
      benId,
    ),
    404,
  );
  await ana.getByRole("button", { name: "Accept" }).click();
  await ana.getByRole("heading", { name: "Your friends" }).waitFor();
  await ana.getByRole("link", { name: "Ben", exact: true }).waitFor();
  // Cy and Dee also ask; Ana accepts both. Everyone friends Ana, and Dee and Ben friend each other later.
  for (const p of [cy, dee]) {
    await p.goto(anaLink);
    await p.getByRole("button", { name: "Ask to be friends" }).click();
    await p.getByText("You asked").waitFor();
  }
  await ana.reload();
  await ana.getByRole("button", { name: "Accept" }).first().click();
  await ana
    .getByRole("link", { name: "Cy", exact: true })
    .or(ana.getByRole("link", { name: "Dee", exact: true }))
    .first()
    .waitFor();
  await ana.getByRole("button", { name: "Accept" }).click();
  await ana.getByRole("link", { name: "Dee", exact: true }).waitFor();
  await ana.getByRole("link", { name: "Cy", exact: true }).waitFor();
  await ana.getByLabel("Friend link").waitFor();
  await shot(ana, "friends-people");
  await audit(ana);
  // Someone with no account opens the link, signs up, and lands on the request.
  const eve = await open();
  await eve.goto(anaLink);
  await eve
    .getByRole("heading", { name: "Ana sent you a friend link" })
    .waitFor();
  await audit(eve);
  await eve
    .locator("main")
    .getByRole("link", { name: "Create an account" })
    .click();
  await eve.getByText("You need an account to ask to be friends").waitFor();
  await createAccount(eve, {
    name: "Eve",
    email: `eve${stamp}@example.com`,
    password: "a sufficiently long password",
  });
  await eve.getByRole("heading", { name: "Ask Ana to be friends?" }).waitFor();
  // Eve changes her mind: Ana never sees a request she didn't get.
  await eve.close();
  // The link can't be used on yourself.
  await ana.goto(anaLink);
  await ana.getByText("This is your own link").waitFor();

  // 3. The calendar shows Ana's birthday to Ben, today, and the coming-up list says so.
  await nav(ben, "Friends");
  await ben.getByRole("heading", { name: "Friends", exact: true }).waitFor();
  const chip = ben.locator(".day.today .bd", { hasText: "Ana" });
  await chip.waitFor();
  await ben.locator(".soon a", { hasText: "Ana" }).getByText("Today").waitFor();
  await ben
    .locator("#day-panel")
    .getByText("Turns " + (now.getFullYear() - 1990))
    .waitFor();
  await audit(ben);
  await shot(ben, "friends-calendar");
  const tabStops = await ben.locator('.day[tabindex="0"]').count();
  assert.equal(tabStops, 1, `the calendar has ${tabStops} tab stops`);
  await ben.locator(".day.today").focus();
  await ben.keyboard.press("ArrowRight");
  assert.equal(
    await ben.evaluate(
      () =>
        document.activeElement.dataset.ts -
        document.querySelector(".day.today").dataset.ts,
    ),
    864e5,
    "ArrowRight did not move to the next day",
  );
  await ben.keyboard.press("ArrowLeft");
  await ben.keyboard.press("ArrowDown");
  await ben.keyboard.press("ArrowUp");
  assert.equal(
    await ben.evaluate(() =>
      document.activeElement.classList.contains("today"),
    ),
    true,
    "arrow keys did not return to today",
  );
  await ben
    .getByRole("button", { name: "Back to this month" })
    .count()
    .then((n) =>
      assert.equal(n, 0, '"Back to this month" shows on this month'),
    );
  const nextMonth = ben.locator(".cal-bar .next");
  await nextMonth.click();
  await ben.getByRole("button", { name: "Back to this month" }).waitFor();
  assert.equal(
    await ben.evaluate(() => document.activeElement.classList.contains("next")),
    true,
    "focus lost after changing month",
  );
  await ben.getByRole("button", { name: "Back to this month" }).click();
  await chip.waitFor();
  // The birthday notice on the exchanges page.
  await nav(ben, "Exchanges");
  await ben
    .locator(".notice", { hasText: "Birthdays soon" })
    .getByRole("link", { name: "Ana" })
    .waitFor();
  // The calendar file.
  const ics = await ben.evaluate(async () => {
    const r = await fetch("/calendar/birthdays");
    return {
      status: r.status,
      type: r.headers.get("content-type"),
      text: await r.text(),
    };
  });
  assert.equal(ics.status, 200);
  assert.match(ics.type, /text\/calendar/);
  assert.match(ics.text, /SUMMARY:Ana’s birthday/);
  assert.match(ics.text, /RRULE:FREQ=YEARLY/);

  // 4. Ana's wish list: ideas for friends, for givers, for both and for nobody.
  const idea = async (
    p,
    title,
    { friends = true, givers = true, repeat = false } = {},
  ) => {
    await nav(p, "Wish list");
    await p.getByRole("button", { name: "Add idea" }).click();
    await p.getByLabel("What is it?").fill(title);
    const f = p.getByRole("checkbox", { name: /^Friends/ }),
      g = p.getByRole("checkbox", { name: /^Whoever buys for me/ });
    if (friends !== (await f.isChecked())) await f.click();
    if (givers !== (await g.isChecked())) await g.click();
    if (repeat)
      await p
        .getByRole("checkbox", { name: /^Happy to get more than one/ })
        .check();
    await p.getByRole("button", { name: "Save", exact: true }).click();
    await p.getByRole("heading", { name: title }).waitFor();
  };
  await idea(ana, "Cast-iron pan");
  await idea(ana, "Wool socks", { friends: false });
  await idea(ana, "Secret hat", { givers: false });
  await idea(ana, "Private diary", { friends: false, givers: false });
  await ana
    .getByRole("heading", { name: "Friends and whoever buys for you" })
    .waitFor();
  await ana.getByRole("heading", { name: "Friends only" }).waitFor();
  await ana
    .getByRole("heading", { name: "Whoever buys for you", exact: true })
    .waitFor();
  await ana.getByRole("heading", { name: "Only you" }).waitFor();
  await ana.getByText("Seen by friends only").waitFor();
  await ana.getByText("Only you can see this").waitFor();
  await ana.getByText("Seen by friends and by whoever buys for you").waitFor();
  await idea(ana, "Book tokens", { repeat: true });
  await ana
    .locator(".wishes li", { hasText: "Book tokens" })
    .getByText("Happy to get more than one")
    .waitFor();
  await audit(ana);
  await shot(ana, "wishes-own");
  await ana.getByRole("button", { name: "Add idea" }).click();
  await audit(ana);
  await shot(ana, "wish-dialog");
  await ana.getByRole("button", { name: "Close" }).click();

  // 5. Ben sees only the ideas shown to friends, and marks one. Cy sees it taken. Ana sees nothing about it.
  await nav(ben, "Friends");
  await ben.getByRole("link", { name: "People" }).click();
  await ben.getByRole("link", { name: "Ana", exact: true }).click();
  await ben.getByRole("heading", { name: "Ana", exact: true }).waitFor();
  assert.equal(
    await ben.getByRole("heading", { name: "Cast-iron pan" }).count(),
    1,
  );
  assert.equal(
    await ben.getByRole("heading", { name: "Secret hat" }).count(),
    1,
  );
  assert.equal(
    await ben.getByRole("heading", { name: "Wool socks" }).count(),
    0,
    "a friend sees an idea meant for givers only",
  );
  assert.equal(
    await ben.getByRole("heading", { name: "Private diary" }).count(),
    0,
  );
  await ben.getByText("Ana is never told").waitFor();
  // An idea Ana is happy to get more than one of can't be marked, so nobody else is put off it.
  const tokens = ben.locator(".wishes li", { hasText: "Book tokens" });
  await tokens.getByText("Happy to get more than one").waitFor();
  await tokens.getByText("No need to mark this one.").waitFor();
  assert.equal(await tokens.getByRole("button").count(), 0);
  await audit(ben);
  await shot(ben, "friend-page");
  // It has to be for something, with a date. Nothing is chosen to begin with, and nothing is marked without a choice.
  const ask = ben.getByRole("dialog"),
    markPan = ben.getByRole("button", {
      name: "I’m getting this: Cast-iron pan",
    }),
    confirm = ask.getByRole("button", { name: "I’m getting this" }),
    longDate = (iso) =>
      new Date(iso + "T12:00:00Z").toLocaleDateString(
        process.env.GIFTY_LOCALE || "en-GB",
        { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" },
      ),
    today = future(0),
    christmas = `${today.slice(0, 4) - (today.slice(5) > "12-25" ? -1 : 0)}-12-25`;
  await markPan.click();
  await ask.getByRole("heading", { name: "What’s it for?" }).waitFor();
  assert.equal(await ask.getByRole("radio").count(), 3);
  assert.equal(await ask.getByRole("radio", { checked: true }).count(), 0);
  await ask.getByRole("radio", { name: longDate(christmas) }).waitFor();
  await ask
    .getByRole("radio", { name: `Ana’s birthday ${longDate(today)}` })
    .waitFor();
  assert.equal(await ask.getByLabel("Date", { exact: true }).isVisible(), false);
  await audit(ben);
  await shot(ben, "occasion-dialog");
  await confirm.click();
  await ask.getByText("Choose what it’s for.").waitFor();
  await ask.getByRole("radio", { name: "Another occasion" }).check();
  await confirm.click();
  await ask.getByText("Name the occasion.").waitFor();
  await ask.getByText("Choose the date it’s for.").waitFor();
  await audit(ben);
  await ask.getByLabel("What’s the occasion?").fill("Moving in");
  await ask.getByLabel("Date", { exact: true }).fill(future(-3));
  await confirm.click();
  await ask.getByText("Choose today or a later date.").waitFor();
  await ask.getByRole("button", { name: "Cancel" }).click();
  assert.equal(await markPan.count(), 1, "marked without an occasion");
  // A page from before this sends none, and is told what to do. (The server is asked directly.)
  const old = await ben.evaluate(async () => {
    const id = location.hash.split("/")[1],
      post = async (path, body) => {
        const r = await fetch("/api/friends/" + path, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        });
        return [r.status, (await r.json()).error];
      },
      f = await (await fetch("/api/friends/" + id)).json();
    return post(id + "/claim", { wish: f.wishes[0].id, claim: true });
  });
  assert.equal(old[0], 400);
  assert.match(old[1], /reload the page/);
  await markFor(ben, "Cast-iron pan", "Christmas");
  await ben.getByText("You’re getting this.").waitFor();
  await ben.getByText(`For Christmas, ${longDate(christmas)}`).waitFor();
  assert.equal(
    await ben.evaluate(() => document.activeElement.textContent.trim()),
    "Undo",
    "focus not on Undo",
  );
  await audit(ben);
  await nav(cy, "Friends");
  await cy.getByRole("link", { name: "People" }).click();
  await cy.getByRole("link", { name: "Ana", exact: true }).click();
  const taken = cy.locator(".wishes li", { hasText: "Cast-iron pan" });
  await taken.getByText("Someone else is getting this one.").waitFor();
  assert.doesNotMatch(
    await taken.innerText(),
    /Christmas/,
    "another friend can see what a mark is for",
  );
  assert.equal(await taken.getByRole("button").count(), 0);
  await nav(ana, "Wish list");
  await ana.getByRole("heading", { name: "Cast-iron pan" }).waitFor();
  const page = await ana.locator("main").innerText();
  assert.doesNotMatch(
    page,
    /getting this|Someone else|Ben|Christmas/,
    "the owner can see a claim",
  );
  // Ben changes his mind; the idea is free again for Cy.
  await ben
    .getByRole("button", { name: "Undo: you’re getting cast-iron pan" })
    .click();
  await ben
    .getByRole("button", { name: "I’m getting this: Cast-iron pan" })
    .waitFor();

  // 5b. Ben suggests an idea for Ana. Cy sees it in its own list, with Ben's name, and marks it. Ana never sees it.
  await ben.getByRole("button", { name: "Suggest an idea" }).click();
  await ben.getByRole("heading", { name: "Suggest an idea for Ana" }).waitFor();
  await audit(ben);
  await ben.getByLabel("What is it?").fill("Pottery class");
  await ben.getByLabel(/Rough price/).fill("about £40");
  await ben.getByRole("button", { name: "Save" }).click();
  await ben
    .getByText("Suggested. Ana’s other friends can see it now.")
    .waitFor();
  const ownSuggestion = ben.locator("#friend-suggestions li", {
    hasText: "Pottery class",
  });
  await ownSuggestion.getByText("You suggested this").waitFor();
  assert.equal(
    await ben
      .locator("#friend-wishes")
      .getByRole("heading", { name: "Pottery class" })
      .count(),
    0,
    "a suggestion shows in the person's own list",
  );
  await audit(ben);
  await shot(ben, "friend-suggestions");
  await nav(cy, "Friends");
  await cy.getByRole("link", { name: "People" }).click();
  await cy.getByRole("link", { name: "Ana", exact: true }).click();
  const suggested = cy.locator("#friend-suggestions li", {
    hasText: "Pottery class",
  });
  await suggested.getByText("Suggested by Ben").waitFor();
  assert.equal(
    await suggested.getByRole("button", { name: /Edit|Remove/ }).count(),
    0,
    "a friend can change someone else's suggestion",
  );
  await markFor(cy, "Pottery class", "Another occasion", {
    name: "New job",
    date: future(12),
  });
  await suggested.getByText("You’re getting this.").waitFor();
  await suggested.getByText(`For New job, ${longDate(future(12))}`).waitFor();
  assert.equal(
    await cy.evaluate(() => document.activeElement.textContent.trim()),
    "Undo",
    "focus not on Undo after marking a suggestion",
  );
  await ben.reload();
  await ben
    .locator("#friend-suggestions li", { hasText: "Pottery class" })
    .getByText("Someone else is getting this one.")
    .waitFor();
  for (const hash of ["#wishes", "#friends/people", "#"]) {
    await ana.goto(base + "/" + hash);
    await ana.locator("main h1").first().waitFor();
    assert.doesNotMatch(
      await ana.locator("main").innerText(),
      /Pottery|Suggested/,
      "the person a suggestion is for can see it",
    );
  }

  // 5c. The birthday list: Ana adds straight to it, with no exchange, and it stands apart on her page. Ben opens it from
  // the calendar and marks an idea; Ana sees no trace, and her exchanges leave it out.
  const birthdayList = ana.locator("#wishes-birthday");
  await nav(ana, "Wish list");
  await birthdayList
    .getByRole("heading", { name: "My birthday list" })
    .waitFor();
  await birthdayList.getByText("Nothing on it yet").waitFor();
  await birthdayList.getByRole("button", { name: "Add birthday idea" }).click();
  const form = ana.getByRole("dialog");
  await form.getByRole("heading", { name: "Add birthday idea" }).waitFor();
  assert.equal(await form.getByLabel(/^On my birthday list/).isChecked(), true);
  assert.equal(
    await form.getByText("Who can see this idea").isVisible(),
    false,
    "a birthday idea asks who can see it",
  );
  await audit(ana);
  await shot(ana, "birthday-dialog");
  await form.getByLabel("What is it?").fill("Reading lamp");
  await form.getByRole("button", { name: "Save", exact: true }).click();
  await birthdayList.getByRole("heading", { name: "Reading lamp" }).waitFor();
  // Editing keeps it there, and an idea already on the wish list can be moved across and back.
  await ana.getByRole("button", { name: "Edit Reading lamp" }).click();
  await form.getByLabel(/Rough price/).fill("about £30");
  await form.getByRole("button", { name: "Save", exact: true }).click();
  await birthdayList.getByText("about £30").waitFor();
  await ana.getByRole("button", { name: "Edit Wool socks" }).click();
  await form.getByLabel(/^On my birthday list/).check();
  assert.equal(
    await form.getByText("Who can see this idea").isVisible(),
    false,
  );
  await form.getByRole("button", { name: "Save", exact: true }).click();
  await birthdayList.getByRole("heading", { name: "Wool socks" }).waitFor();
  await audit(ana);
  await shot(ana, "wishes-birthday");
  await ana.getByRole("button", { name: "Edit Wool socks" }).click();
  await form.getByLabel(/^On my birthday list/).uncheck();
  assert.deepEqual(
    [
      await form.getByRole("checkbox", { name: /^Friends/ }).isChecked(),
      await form
        .getByRole("checkbox", { name: /^Whoever buys for me/ })
        .isChecked(),
    ],
    [true, false],
    "moving an idea off the birthday list offers it to more people",
  );
  await form.getByRole("button", { name: "Save", exact: true }).click();
  await ana
    .locator("#wg-friends")
    .getByRole("heading", { name: "Wool socks" })
    .waitFor();
  assert.equal(await birthdayList.locator("li").count(), 1);
  // Ben gets there from Ana's birthday on the calendar.
  await nav(ben, "Friends");
  await ben.locator(".day.today").click();
  await ben
    .locator("#day-panel")
    .getByRole("link", { name: "Ana’s list" })
    .click();
  const theirs = ben.locator("#friend-birthday");
  await theirs.getByRole("heading", { name: "Ana’s birthday list" }).waitFor();
  assert.equal(await theirs.locator("li").count(), 1);
  // The list is the occasion, so it says the date and doesn't ask.
  await theirs
    .getByText(
      `Ideas you mark here are for Ana’s birthday, ${longDate(future(0))}.`,
    )
    .waitFor();
  assert.equal(
    await ben
      .locator("#friend-ideas")
      .getByRole("heading", { name: "Reading lamp" })
      .count(),
    0,
    "a birthday idea is mixed in with the others",
  );
  await theirs
    .getByRole("button", { name: "I’m getting this: Reading lamp" })
    .click();
  await theirs.getByText("You’re getting this.").waitFor();
  await theirs
    .getByText(`For Ana’s birthday, ${longDate(future(0))}`, { exact: true })
    .waitFor();
  assert.equal(
    await ben.evaluate(() => document.activeElement.textContent.trim()),
    "Undo",
    "focus not on Undo after marking a birthday idea",
  );
  await audit(ben);
  await shot(ben, "friend-birthday");
  await cy.reload();
  await cy
    .locator("#friend-birthday")
    .getByText("Someone else is getting this one.")
    .waitFor();
  await ana.reload();
  await birthdayList.getByRole("heading", { name: "Reading lamp" }).waitFor();
  assert.doesNotMatch(
    await ana.locator("main").innerText(),
    /getting this|Someone else|Ben/,
    "the owner can see a mark on a birthday idea",
  );
  // An exchange counts only the ideas its giver will see: the pan and the book tokens.
  await nav(ben, "Exchanges");
  await ben.getByRole("link", { name: "New exchange" }).first().click();
  await ben.getByLabel("Exchange name").fill("Name draw");
  await ben.getByLabel("Exchange date").fill(future(30));
  await ben
    .getByRole("button", { name: "Create exchange", exact: true })
    .click();
  await ana.goto(await ben.getByLabel("Invitation link").inputValue());
  await ana.getByRole("button", { name: /Join as/ }).click();
  await ana.getByText(/Whoever draws your name sees 2 ideas/).waitFor();

  // 6. Phone width: nothing overflows on the new pages.
  for (const w of [390, 320]) {
    const p = await open(w);
    await p.goto(base);
    await p.locator("header").getByRole("link", { name: "Sign in" }).click();
    await p.getByLabel("Email address").fill(`ben${stamp}@example.com`);
    await p
      .getByLabel("Password", { exact: true })
      .fill("a sufficiently long password");
    await p.getByRole("button", { name: "Sign in", exact: true }).click();
    await p.getByRole("heading", { name: "Exchanges", exact: true }).waitFor();
    await nav(p, "Friends");
    await p.locator(".day.today").waitFor();
    await noOverflow(p, `calendar at ${w}`);
    await audit(p);
    await shot(p, `calendar-${w}`);
    const box = await p
      .locator(".day")
      .first()
      .evaluate((e) => {
        const r = e.getBoundingClientRect();
        return { w: r.width, h: r.height };
      });
    assert.ok(
      box.h >= 44 && box.w >= 44,
      `calendar day is ${box.w}x${box.h}px`,
    );
    await p.locator(".day-line").getByText(/Ana/).waitFor();
    await p.locator(".day:not(.out)").nth(0).click();
    await p
      .locator(".day-line")
      .getByText("October")
      .or(p.locator(".day-line"))
      .first()
      .waitFor();
    await p.getByRole("link", { name: "People" }).click();
    await p.getByRole("heading", { name: "Your friends" }).waitFor();
    await noOverflow(p, `people at ${w}`);
    await audit(p);
    await shot(p, `people-${w}`);
    await p.getByRole("link", { name: "Ana", exact: true }).click();
    await p.getByRole("heading", { name: "Ana", exact: true }).waitFor();
    await p.getByRole("heading", { name: "Ana’s birthday list" }).waitFor();
    await noOverflow(p, `friend page at ${w}`);
    await audit(p);
    await shot(p, `friend-birthday-${w}`);
    // The longest form of the question, on a phone.
    await p
      .getByRole("button", { name: "I’m getting this: Secret hat" })
      .click();
    const sheet = p.getByRole("dialog");
    for (const r of await sheet.locator("label.check").all()) {
      const b = await r.boundingBox();
      assert.ok(b.height >= 44, `an occasion is ${b.height}px high at ${w}`);
    }
    await sheet.getByRole("radio", { name: "Another occasion" }).check();
    await sheet.getByLabel("What’s the occasion?").fill("Moving in together");
    await sheet.getByLabel("Date", { exact: true }).fill(future(40));
    await noOverflow(p, `occasion form at ${w}`);
    assert.equal(
      await sheet.evaluate((d) => d.scrollWidth <= d.clientWidth),
      true,
      `the occasion form scrolls sideways at ${w}`,
    );
    await audit(p);
    await shot(p, `occasion-dialog-${w}`);
    await sheet.getByRole("button", { name: "I’m getting this" }).click();
    await p.getByText(`For Moving in together`).waitFor();
    await noOverflow(p, `marked idea at ${w}`);
    await shot(p, `occasion-marked-${w}`);
    await p
      .getByRole("button", { name: "Undo: you’re getting secret hat" })
      .click();
    await p
      .getByRole("button", { name: "I’m getting this: Secret hat" })
      .waitFor();
    await nav(p, "Wish list");
    const add = p.getByRole("button", { name: "Add birthday idea" });
    await p.getByText("Add your birthday").waitFor();
    await noOverflow(p, `wish list at ${w}`);
    const addBox = await add.boundingBox();
    assert.ok(addBox.height >= 44, `Add birthday idea is ${addBox.height}px`);
    await audit(p);
    await shot(p, `wishes-birthday-${w}`);
    await add.click();
    await p.getByLabel("What is it?").fill(`Kite ${w}`);
    await noOverflow(p, `birthday idea form at ${w}`);
    await audit(p);
    await shot(p, `birthday-dialog-${w}`);
    await p.getByRole("button", { name: "Save", exact: true }).click();
    await p
      .locator("#wishes-birthday")
      .getByRole("heading", { name: `Kite ${w}` })
      .waitFor();
    await shot(p, `wishes-birthday-saved-${w}`);
    await nav(p, "Account");
    await p.getByRole("heading", { name: "Birthday", exact: true }).waitFor();
    await noOverflow(p, `account at ${w}`);
    await p.close();
  }

  // 6b. Ben has a birthday list but no birthday, so whoever marks something on it is asked for the date.
  await nav(ana, "Friends");
  await ana.getByRole("link", { name: "People" }).click();
  await ana.getByRole("link", { name: "Ben", exact: true }).click();
  await ana.getByText("You’ll be asked for the date").waitFor();
  await markFor(ana, "Kite 390", "Ben’s birthday", { date: future(60) });
  await ana.getByText(`For Ben’s birthday, ${longDate(future(60))}`).waitFor();
  // A mark from before occasions were asked for says so, and can be undone.
  await ana.route("**/api/friends/*", async (r) => {
    const res = await r.fetch(),
      f = await res.json();
    for (const w of f.wishes || []) delete w.occasion;
    await r.fulfill({ response: res, json: f });
  });
  await ana.reload();
  await ana.getByText("No occasion given").waitFor();
  await audit(ana);
  await ana.unroute("**/api/friends/*");
  await ana
    .getByRole("button", { name: "Undo: you’re getting kite 390" })
    .click();
  await ana
    .getByRole("button", { name: "I’m getting this: Kite 390" })
    .waitFor();

  // 7. White elephant: Ana organises, three join and close entries; each draws a number.
  await nav(ana, "Exchanges");
  await ana.getByRole("link", { name: "New exchange" }).first().click();
  await ana.getByLabel("Exchange name").fill("Office swap");
  await ana.getByLabel("Exchange date").fill(future(30));
  await ana.getByRole("radio", { name: /White elephant/ }).check();
  await ana.getByLabel("Limit per gift").waitFor();
  await ana.getByLabel("Steals per gift").fill("2");
  await audit(ana);
  await shot(ana, "new-exchange-elephant");
  await ana
    .getByRole("button", { name: "Create exchange", exact: true })
    .click();
  await ana.getByRole("heading", { name: "Office swap" }).waitFor();
  await ana.locator(".status", { hasText: "White elephant" }).waitFor();
  await ana.getByText("Steals per gift").waitFor();
  const invite = await ana.getByLabel("Invitation link").inputValue();
  assert.equal(
    await ana.getByRole("heading", { name: "Keep apart" }).count(),
    0,
    "a white elephant offers keep apart",
  );
  for (const p of [ben, cy]) {
    await p.goto(invite);
    await p.getByText("Bring one wrapped gift").waitFor();
    await p.getByRole("button", { name: /Join as/ }).click();
    await p.getByRole("heading", { name: "Office swap" }).waitFor();
  }
  await ana.reload();
  await ana.getByRole("button", { name: "Close entries" }).click();
  await ana
    .getByRole("dialog")
    .getByText("Pick numbers are given out")
    .waitFor();
  await audit(ana);
  await ana
    .getByRole("dialog")
    .getByRole("button", { name: /Close entries for 3 people/ })
    .click();
  await ana.getByRole("button", { name: "Draw a number" }).waitFor();
  for (const p of [ana, ben, cy]) {
    await p.reload();
    await p.getByRole("button", { name: "Draw a number" }).click();
    await p.locator(".my-ticket").waitFor();
    await p.getByText("You pick").first().waitFor();
  }
  await ana.getByRole("heading", { name: "Pick order" }).waitFor();
  const order = await ana.locator("#people .tk .name").allInnerTexts();
  assert.equal(order.length, 3);
  const mine = await ana.locator(".my-ticket .stub").innerText();
  assert.equal(
    Number(mine) - 1,
    order.indexOf("Ana"),
    "the ticket and the list disagree about the order",
  );
  await audit(ana);
  await shot(ana, "white-elephant");
  await ana.getByRole("button", { name: "Mark gift as ready" }).click();
  await ana.getByText("Gift ready · Undo").waitFor();
  await nav(ana, "Exchanges");
  await ana
    .getByRole("row", { name: /Office swap/ })
    .getByText("White elephant")
    .waitFor();

  // 8. Group gift for Dee: Ana is Dee's friend, Ben is Dee's friend, Cy is not.
  const deeLink = await link(dee);
  await ben.goto(deeLink);
  await ben.getByRole("button", { name: "Ask to be friends" }).click();
  await ben.getByText("You asked").waitFor();
  await dee.reload();
  await dee.getByRole("button", { name: "Accept" }).click();
  await dee.getByRole("heading", { name: "Your friends" }).waitFor();
  await ana.goto(deeLink);
  await ana.getByText("You and Dee are friends").waitFor();
  await idea(dee, "Climbing chalk bag");
  await idea(dee, "Hidden bookmark", { friends: false });
  await nav(ana, "Exchanges");
  await ana.getByRole("link", { name: "New exchange" }).first().click();
  await ana.getByLabel("Exchange name").fill("Climbing gift");
  await ana.getByLabel("Exchange date").fill(future(20));
  await ana.getByRole("radio", { name: /Group gift/ }).check();
  await ana.getByLabel("Who is it for?").selectOption({ label: "Dee" });
  await audit(ana);
  await ana
    .getByRole("button", { name: "Create exchange", exact: true })
    .click();
  await ana.getByRole("heading", { name: "Climbing gift" }).waitFor();
  await ana.getByRole("heading", { name: "Dee’s ideas" }).waitFor();
  await ana.getByRole("heading", { name: "Climbing chalk bag" }).waitFor();
  assert.equal(
    await ana.getByRole("heading", { name: "Hidden bookmark" }).count(),
    0,
  );
  assert.equal(
    await ana.getByRole("button", { name: "Close entries" }).count(),
    0,
    "a group gift offers a draw",
  );
  await ana.getByText("can’t see this exchange").waitFor();
  await audit(ana);
  await shot(ana, "group-gift");
  const groupInvite = await ana.getByLabel("Invitation link").inputValue();
  // Cy isn't Dee's friend: refused with a plain reason. Dee can't join, and never sees it listed.
  await cy.goto(groupInvite);
  await cy.getByRole("button", { name: /Join as/ }).click();
  await cy.getByText("Add the person it’s for as a friend first").waitFor();
  await dee.goto(groupInvite);
  await dee.getByRole("button", { name: /Join as/ }).click();
  await dee.getByText("closed or no longer exists").waitFor();
  await nav(dee, "Exchanges");
  await dee.getByRole("heading", { name: "Exchanges", exact: true }).waitFor();
  assert.equal(
    await dee.getByText("Climbing gift").count(),
    0,
    "the person a group gift is for can see it listed",
  );
  // Ben joins, and marks the chalk bag from the exchange page; Ana sees it taken.
  await ben.goto(groupInvite);
  await ben.getByRole("button", { name: /Join as/ }).click();
  await ben.getByRole("heading", { name: "Climbing gift" }).waitFor();
  await ben
    .getByRole("button", { name: "I’m getting this: Climbing chalk bag" })
    .click();
  await ben.getByText("You’re getting this.").waitFor();
  await ben
    .getByText(`For Climbing gift, ${longDate(future(20))}`, { exact: true })
    .waitFor();
  await audit(ben);
  await shot(ben, "group-gift-marked");
  await ana.reload();
  await ana
    .locator(".wishes li", { hasText: "Climbing chalk bag" })
    .getByText("Someone else is getting this one.")
    .waitFor();
  await nav(dee, "Wish list");
  await dee.getByRole("heading", { name: "Wish list", exact: true }).waitFor();
  const deeText = await dee.locator("main").innerText();
  assert.doesNotMatch(
    deeText,
    /getting this|Someone else|Climbing gift/,
    "Dee can see a mark or the exchange",
  );

  // 9. Search: nobody is found until they turn it on. Fay does, Gil finds her by name and by email address and
  // asks from the result, and Fay accepts.
  const fay = await signup("Fay"),
    gil = await signup("Gil");
  const find = async (p, q) => {
    await p.getByLabel("Name or email address").fill(q);
    await p.getByRole("button", { name: "Search", exact: true }).click();
  };
  await nav(gil, "Friends");
  await gil.getByRole("link", { name: "People" }).click();
  await gil.getByRole("heading", { name: "Find someone" }).waitFor();
  await gil.getByText("You can’t be found this way yourself.").waitFor();
  await find(gil, "f");
  await gil.getByText("Use at least 2 characters.").waitFor();
  await find(gil, "fay");
  await gil.getByText("Nobody found for “fay”.").waitFor();
  await audit(gil);
  await nav(fay, "Account");
  await fay.getByRole("heading", { name: "Friend search" }).waitFor();
  assert.equal(
    await fay.getByLabel("Let people find me in search").isChecked(),
    false,
    "search is on before anyone chose it",
  );
  await fay.getByLabel("Let people find me in search").check();
  await fay.getByText("People can find you in search now.").waitFor();
  await audit(fay);
  await shot(fay, "account-searchable");
  await find(gil, `fay${stamp}@example.com`);
  await gil.locator("#find-results li", { hasText: "Fay" }).waitFor();
  assert.doesNotMatch(
    await gil.locator("#find-results").innerText(),
    /@/,
    "a result shows an email address",
  );
  await find(gil, "fa");
  await gil.getByRole("button", { name: "Ask Fay to be friends" }).waitFor();
  await audit(gil);
  await shot(gil, "friends-search");
  await gil.getByRole("button", { name: "Ask Fay to be friends" }).click();
  await gil.getByText("Asked. You’ll be friends once they accept.").waitFor();
  await gil
    .locator("#find-results")
    .getByText("Asked. Waiting for them.")
    .waitFor();
  await audit(gil);
  await nav(fay, "Friends");
  await fay.getByRole("link", { name: "People" }).click();
  await fay.getByText("asked to be friends").waitFor();
  await fay.getByRole("button", { name: "Accept" }).click();
  await fay.getByRole("link", { name: "Gil", exact: true }).waitFor();
  await gil.reload();
  await gil.getByRole("link", { name: "Fay", exact: true }).waitFor();
  {
    const p = await open(360);
    await p.goto(base);
    await p.locator("header").getByRole("link", { name: "Sign in" }).click();
    await p.getByLabel("Email address").fill(`gil${stamp}@example.com`);
    await p
      .getByLabel("Password", { exact: true })
      .fill("a sufficiently long password");
    await p.getByRole("button", { name: "Sign in", exact: true }).click();
    await p.getByRole("heading", { name: "Exchanges", exact: true }).waitFor();
    await p.goto(base + "/#friends/people");
    await find(p, "fay");
    await p.locator("#find-results").getByText("Already friends").waitFor();
    await noOverflow(p, "search results at 360");
    await audit(p);
    await shot(p, "friends-search-360");
    await p.close();
  }

  assert.deepEqual(errors, [], "uncaught script errors");
  await browser.close();
  console.log(
    "PASS: friends, search, birthdays, calendar, wish list audiences, marking ideas, the birthday list, white elephant, group gift, accessibility, phone layouts, no JS errors",
  );
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
