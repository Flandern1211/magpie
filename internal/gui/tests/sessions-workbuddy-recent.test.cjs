// Run with Node's test runner and Playwright on the module path; see README.md.
// WorkBuddy's own sidebar is a flat list of its conversations' titles, no
// folders, and its CLI makes a timestamped workspace under ~/WorkBuddy for
// a chat with no project — one folder each, so folder groups would only
// repeat timestamps. WorkBuddy's sessions are one "Recent sessions" group;
// a row's tooltip keeps its working folder, and Delete all names no folder.
// A lookalike timestamped path from another agent is grouped as its own
// folder still. In every language, Chromium and WebKit, wide and narrow;
// the API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const at = (min) => new Date(Date.now() - min * 60e3).toISOString();
const sess = (id, cwd, title, min) => ({
  agent: "workbuddy", id, cwd, title, start: at(min + 5), last: at(min), models: [],
  path: `~/.workbuddy/projects/x/${id}.jsonl`, size: 1024, messages: 4, files: 1, deletable: true,
});

function serve(lang, calls) {
  let sessions = [
    sess("wb_1", "/home/me/WorkBuddy/2026-12-20-09-30-00", "创建新会议", 10),
    sess("wb_2", "/home/me/WorkBuddy/2026-12-21-17-04-12", "看看这个报错", 30),
    // a real WorkBuddy project is not a per-chat workspace: it stays a
    // folder group of its own, after the recent list
    sess("wb_3", "/home/me/work/app", "真正的项目", 40),
  ];
  return async (route) => {
    const req = route.request(), url = new URL(req.url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/sessions/manage") {
      return json({ agents: [{ agent: "workbuddy", count: sessions.length, deletable: true, name: "WorkBuddy", icon: "workbuddy-color" }],
        agent: "workbuddy", home: "/home/me", sessions, terminal: false, trash: [], trashDir: "~/.local/share/magpie/trash/sessions" });
    }
    if (url.pathname === "/api/sessions/delete") {
      const body = req.postDataJSON();
      calls.push(body);
      sessions = sessions.filter((s) => !body.ids.includes(s.id));
      return json({ deleted: body.ids, refused: [] });
    }
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of ["en", "zh", "zh-TW", "ja", "de"]) {
    for (const width of [1000, 420]) {
      test(`${engine} ${lang} ${width}px: WorkBuddy's chats are one Recent sessions group`, async (t) => {
        const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
        const page = await (await browser.newContext({ viewport: { width, height: 700 }, reducedMotion: "reduce" })).newPage();
        t.after(async () => {
          if (process.env.ARTIFACT_DIR) {
            await fs.mkdir(process.env.ARTIFACT_DIR, { recursive: true });
            await page.screenshot({ path: path.join(process.env.ARTIFACT_DIR, `${engine}-${lang}-${width}-sessions-workbuddy-recent.png`) });
          }
          await browser.close();
        });
        page.setDefaultTimeout(5000);
        page.setDefaultNavigationTimeout(60000);
        const errors = [];
        page.on("pageerror", (e) => errors.push(e.message));
        page.on("dialog", (d) => { errors.push("a browser dialog: " + d.message()); d.dismiss(); });
        const calls = [];
        await page.route("**/*", serve(lang, calls));
        await page.goto("http://magpie.test/?view=providers");
        await page.evaluate(() => show("sessions"));
        const view = page.locator("#view-sessions");
        const tr = (k, vars) => page.evaluate(([k, vars]) => t(k, vars), [k, vars]);
        const folders = view.locator(".sm-folders .row.sm-folder");
        await folders.first().waitFor();

        if (lang !== "en") {
          assert.ok(await page.evaluate((lang) => I18N[lang]["Recent sessions"], lang), `${lang} says Recent sessions`);
        }

        // the recent list first, its title the latest conversation's, then
        // WorkBuddy's real project folder. The recent list starts open:
        // the newest conversation is the one the reader came for.
        assert.deepEqual(await folders.locator(".fold .name").allTextContents(), [await tr("Recent sessions"), "app"]);
        const recent = folders.nth(0);
        assert.equal(await recent.locator(".sm-path").count(), 0, "the group names no folder");
        assert.equal(await recent.locator(".fold").getAttribute("aria-expanded"), "true");
        const wb1 = view.locator('.row.sm-sess[data-id="wb_1"]');
        await wb1.waitFor();
        assert.equal(await wb1.getAttribute("title"), "/home/me/WorkBuddy/2026-12-20-09-30-00", "a recent chat's tooltip keeps its working folder");

        // folded, then Delete all: it asks without a folder's path, and
        // deletes the chats
        await recent.locator(".fold").click();
        assert.equal(await wb1.isVisible(), false);
        await recent.locator(".fold").click();
        await wb1.waitFor();

        // Delete all asks without a folder's path, and deletes the chats
        await recent.hover();
        await recent.locator(".sm-folder-more").click();
        await page.locator(".row-menu").getByRole("menuitem", { name: await tr("Delete all sessions"), exact: true }).click();
        const ask = page.locator("#modal .sm-ask");
        await ask.waitFor();
        assert.equal(await ask.locator(".sm-ask-path").count(), 0);
        await ask.getByRole("button", { name: await tr("Delete"), exact: true }).click();
        await ask.waitFor({ state: "detached" });
        await page.waitForFunction(() => !document.querySelector('#view-sessions .row.sm-sess[data-id="wb_1"]'));
        assert.deepEqual(calls.map((c) => [...c.ids].sort()), [["wb_1", "wb_2"]]);

        const wide = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth);
        assert.equal(wide, false, "nothing runs past the window");
        assert.deepEqual(errors, []);
      });
    }
  }
}
