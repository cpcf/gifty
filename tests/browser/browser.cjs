const { createAccount } = require("../support/browser.cjs");
const {
  launchBrowser,
  createContext,
  audit,
} = require("../support/browser.cjs");

const assert = require("node:assert/strict");

const fs = require("node:fs");
const output =
  process.env.GIFTY_SCREENSHOTS ||
  require("node:path").join(require("node:os").tmpdir(), "gifty-browser");
fs.mkdirSync(output, { recursive: true });
const base = process.env.GIFTY_TEST_URL || "http://127.0.0.1:8088";

(async () => {
  const browser = await launchBrowser();
  const email = "alex" + Date.now() + "@example.com";
  const errors = [];
  const context = await createContext(browser, {
    viewport: { width: 1440, height: 1000 },
  });
  const page = await context.newPage();
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(base);
  await page
    .getByRole("heading", { name: "Organise a gift exchange" })
    .waitFor();
  await audit(page);
  await page.screenshot({ path: output + "/home-desktop.png", fullPage: true });
  await page
    .locator("header")
    .getByRole("link", { name: "Create an account" })
    .click();
  await createAccount(page, {
    name: "Alex Morgan",
    email: email,
    password: "a sufficiently long password",
  });
  await page.getByRole("heading", { name: "Exchanges", exact: true }).waitFor();
  await page
    .getByRole("link", { name: "New exchange", exact: true })
    .first()
    .click();
  await page
    .getByRole("button", { name: "Create exchange", exact: true })
    .click();
  await page.getByText("Enter a name for the exchange.").waitFor();
  assert.equal(
    await page.evaluate(() => document.activeElement.id),
    "name",
    "focus not on the empty field",
  );
  await page.getByLabel("Exchange name").fill("The December get-together");
  await page.getByLabel("Exchange date").fill("2099-12-20");
  await page
    .getByLabel("Note for everyone")
    .fill("Bring your gift wrapped. We’ll meet at Alex’s for dinner.");
  await page
    .getByRole("button", { name: "Create exchange", exact: true })
    .click();
  await page
    .getByRole("heading", { name: "The December get-together" })
    .waitFor();
  const exchangeURL = page.url();
  const invitation = await page.getByLabel("Invitation link").inputValue();
  await audit(page);
  await page.screenshot({
    path: output + "/exchange-desktop.png",
    fullPage: true,
  });
  const guests = [];
  const png = Buffer.from(
    "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==",
    "base64",
  );
  for (const name of ["Bea", "Charlie"]) {
    const ctx = await createContext(browser, {});
    const p = await ctx.newPage();
    await p.goto(invitation);
    await p.getByText(/^Alex Morgan has invited you/).waitFor();
    await p.getByRole("link", { name: "Create an account to join" }).click();
    await createAccount(p, {
      name: name,
      email: name + Date.now() + "@example.com",
      password: "another long password here",
    });
    await p
      .getByRole("heading", { name: "The December get-together" })
      .waitFor();
    await p.getByRole("link", { name: "Wish list", exact: true }).click();
    await p.getByRole("button", { name: "Add idea" }).click();
    await p.getByLabel("What is it?").fill(name + "’s favourite book");
    await p.getByLabel("Link (optional)").fill("https://example.com/book");
    await p.getByLabel("Details").fill("A paperback would be lovely.");
    await p.setInputFiles("#photo", {
      name: "book.png",
      mimeType: "image/png",
      buffer: png,
    });
    await p.locator(".photo-item img").waitFor(); // it moves Save down as it appears
    await p.getByRole("button", { name: "Save", exact: true }).click();
    await p
      .getByRole("heading", { name: name + "’s favourite book" })
      .waitFor();
    guests.push({ p, ctx });
  }
  await page.reload();
  await page
    .getByRole("button", { name: "Close entries", exact: true })
    .click();
  const dlg = page.getByRole("dialog");
  assert.deepEqual(await dlg.locator(".draw-list li").allTextContents(), [
    "Alex Morgan",
    "Bea",
    "Charlie",
  ]);
  assert.equal(
    await page.evaluate(() => document.activeElement.textContent),
    "Cancel",
    "dialog focus not on Cancel",
  );
  await dlg
    .getByRole("button", { name: "Close entries for 3 people", exact: true })
    .click();
  await page.getByRole("button", { name: "Draw a name" }).click();
  await page.locator(".my-ticket #to-name:not(:empty)").waitFor();
  assert(
    await page.evaluate(() => !!document.activeElement.closest(".my-ticket")),
    "ticket not focused on first draw",
  );
  assert.equal(
    await page.getByRole("heading", { name: /^You’re buying for / }).count(),
    1,
  );
  assert.equal(
    await page.locator("#toast").textContent(),
    "",
    "toast competes with the reveal",
  );
  assert(await page.getByRole("heading", { name: /favourite book/ }).count());
  const giverPhoto = page.getByRole("button", {
    name: /^See a larger photo of .*’s favourite book$/,
  });
  await giverPhoto.waitFor();
  await giverPhoto.click();
  await page.getByRole("dialog").locator("img.photo-full").waitFor();
  assert(
    (
      await page
        .getByRole("dialog")
        .locator("img.photo-full")
        .getAttribute("src")
    ).startsWith("/image/"),
    "giver cannot see the recipient’s photo",
  );
  await page.getByRole("dialog").getByRole("button", { name: "Close" }).click();
  await page.waitForTimeout(1800);
  await audit(page);
  await page.screenshot({
    path: output + "/drawn-desktop.png",
    fullPage: true,
  });
  await page.reload();
  await page.locator(".my-ticket").waitFor();
  assert.equal(
    await page.locator("#to-name").textContent(),
    "",
    "recipient name is in the page while the ticket is covered",
  );
  await page.getByRole("button", { name: /^Hold to see/ }).focus();
  await page.keyboard.press("Enter");
  assert(
    (await page.locator("#to-name").textContent()).length > 0,
    "ticket did not open",
  );
  await page.keyboard.press("Enter");
  assert.equal(
    await page.locator("#to-name").textContent(),
    "",
    "ticket did not cover again",
  );
  await page.screenshot({
    path: output + "/covered-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await audit(page);
  await page.screenshot({ path: output + "/drawn-mobile.png", fullPage: true });
  assert(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    "mobile horizontal overflow",
  );
  await page.getByRole("link", { name: "Wish list", exact: true }).click();
  await page.getByRole("button", { name: "Add idea" }).click();
  await audit(page);
  await page.getByLabel("What is it?").fill("A handmade mug");
  await page.getByLabel("Rough price (optional)").fill("about £12");
  await page.getByLabel("Details").fill("Dark green, if possible.");
  await page.setInputFiles("#photo", {
    name: "mug.png",
    mimeType: "image/png",
    buffer: png,
  });
  await page.locator(".photo-item img").waitFor();
  await page.setInputFiles("#photo", [
    { name: "mug2.png", mimeType: "image/png", buffer: png },
    { name: "notes.txt", mimeType: "text/plain", buffer: Buffer.from("hi") },
  ]);
  await page.waitForFunction(
    () => document.querySelectorAll(".photo-item img").length === 2,
  );
  await page.getByText(/isn’t a photo/).waitFor();
  await page.getByRole("button", { name: "Remove photo 2" }).click();
  assert.equal(
    await page.locator(".photo-item img").count(),
    1,
    "remove gave no feedback",
  );
  await page.setInputFiles("#photo", {
    name: "mug3.png",
    mimeType: "image/png",
    buffer: png,
  });
  await page.waitForFunction(
    () => document.querySelectorAll(".photo-item img").length === 2,
  );
  await page.waitForFunction(
    () =>
      [...document.querySelectorAll(".photo-item img")].every(
        (i) => i.complete && i.naturalWidth > 0,
      ),
    null,
    { timeout: 3000 },
  );
  const firstSrc = await page
    .locator(".photo-item img")
    .first()
    .getAttribute("src");
  await page.getByRole("button", { name: "Make photo 2 the cover" }).click();
  assert.notEqual(
    await page.locator(".photo-item img").first().getAttribute("src"),
    firstSrc,
    "make cover did not reorder",
  );
  await page.getByText("Moved to the front").waitFor();
  await audit(page);
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("heading", { name: "A handmade mug" }).waitFor();
  const thumb = page.getByRole("button", {
    name: "See all 2 photos of A handmade mug",
  });
  await thumb.waitFor();
  assert.equal(await page.getByText("about £12").count(), 1, "price not shown");
  await thumb.click();
  const photoDlg = page.getByRole("dialog");
  await photoDlg.locator("img.photo-full").first().waitFor();
  await page.waitForFunction(
    () =>
      [...document.querySelectorAll("img.photo-full")].every(
        (i) => i.complete && i.naturalWidth > 0,
      ),
    null,
    { timeout: 3000 },
  );
  assert.equal(await photoDlg.locator("img.photo-full").count(), 1);
  assert.equal(await photoDlg.locator(".photo-thumb").count(), 2);
  const before = await photoDlg.locator("img.photo-full").getAttribute("src");
  await photoDlg.getByRole("button", { name: "Show photo 2 of 2" }).click();
  assert.notEqual(
    await photoDlg.locator("img.photo-full").getAttribute("src"),
    before,
    "gallery did not switch",
  );
  await page.keyboard.press("ArrowLeft");
  assert.equal(
    await photoDlg.locator("img.photo-full").getAttribute("src"),
    before,
    "arrow key did not step back",
  );
  assert(
    (
      await photoDlg.locator("img.photo-full").first().getAttribute("src")
    ).startsWith("/image/"),
    "lightbox does not show the stored photo",
  );
  await photoDlg.getByRole("button", { name: "Close" }).click();
  await audit(page);
  await page
    .getByRole("button", { name: "Edit A handmade mug", exact: true })
    .click();
  await page.getByLabel("What is it?").fill("A green handmade mug");
  assert(
    (
      await page.locator(".photo-item img").first().getAttribute("src")
    ).startsWith("/image/"),
    "edit dialog does not show the current photo",
  );
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("heading", { name: "A green handmade mug" }).waitFor();
  await page
    .getByRole("button", { name: "See all 2 photos of A green handmade mug" })
    .waitFor();
  await audit(page);
  await page.screenshot({
    path: output + "/wishes-mobile.png",
    fullPage: true,
  });
  await page
    .getByRole("button", { name: "Edit A green handmade mug", exact: true })
    .click();
  await page.getByRole("button", { name: "Remove photo 1" }).click();
  await page.getByRole("button", { name: "Remove photo 1" }).click();
  assert.equal(
    await page.locator(".photo-item").count(),
    0,
    "photos still shown after removing",
  );
  await page.getByText("Photo removed.").waitFor();
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page
    .getByRole("button", { name: "See all 2 photos of A green handmade mug" })
    .waitFor({ state: "detached" });
  assert.equal(
    await page
      .getByRole("button", { name: /^See (all \d+ photos|a larger photo)/ })
      .count(),
    0,
    "removed photo still shown",
  );
  await page
    .getByRole("button", { name: "Remove A green handmade mug" })
    .click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Remove A green handmade mug", exact: true })
    .click();
  await page.getByRole("heading", { name: "No ideas yet" }).waitFor();
  for (const { p } of guests) {
    await p.goto(exchangeURL);
    await p.getByRole("button", { name: "Draw a name" }).click();
    await p.locator(".my-ticket #to-name:not(:empty)").waitFor();
    await p.reload();
    await p.locator(".my-ticket #to-name").waitFor({ state: "attached" });
    assert.equal(await p.locator("#to-name").textContent(), "");
    assert.equal(
      await p
        .getByRole("button", { name: "Close entries", exact: true })
        .count(),
      0,
    );
  }
  await page.getByRole("link", { name: "Account", exact: true }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await page
    .getByRole("heading", { name: "Organise a gift exchange" })
    .waitFor();
  await page.setViewportSize({ width: 375, height: 812 });
  await audit(page);
  await page.screenshot({ path: output + "/home-mobile.png", fullPage: true });
  assert(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    "home overflow",
  );
  await page
    .locator("header")
    .getByRole("link", { name: "Sign in", exact: true })
    .click();
  await page.getByLabel("Email address").fill(email);
  await page
    .getByLabel("Password", { exact: true })
    .fill("a sufficiently long password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByRole("heading", { name: "Exchanges", exact: true }).waitFor();
  await page.setViewportSize({ width: 320, height: 740 });
  await audit(page);
  assert(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    "320px overflow",
  );
  assert.deepEqual(errors, []);
  console.log(
    "PASS: signup, invitations, three participants, private draw, wish create/edit/remove with photo and price, giver sees the recipient’s photo, logout/sign-in, desktop/mobile, accessibility, no JS errors",
  );
  await browser.close();
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
