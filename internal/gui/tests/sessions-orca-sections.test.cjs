// Run with Node's test runner and Playwright on the module path; see README.md.
// Claude Code and Codex sessions whose working folder is inside Orca's own
// trees (~/.orca or ~/orca) are Orca's dispatched workers: they sit in their
// own section with their own cwd project groups, after the agent's own
// sessions, never merged into the agent's folders (and Codex's .orca tree is
// not mistaken for a draft folder). Both agents, every language, Chromium
// and WebKit, wide and narrow; the API is faked.
const assert = require("node:assert/strict");
const fs = require("node:fs/promises");
const path = require("node:path");
const { test } = require("node:test");
const { chromium, webkit } = require("playwright");

const assets = path.resolve(__dirname, "../assets");
const at = (min) => new Date(Date.now() - min * 60e3).toISOString();
const sess = (agent, id, cwd, title, min) => ({
  agent, id, cwd, title, start: at(min + 5), last: at(min), models: [],
  path: `/x/${id}.jsonl`, size: 1024, messages: 4, files: 1, deletable: true,
});
const CLAUDE = [
  sess("claude", "c-native", "/work/app", "Native Claude chat", 5),
  sess("claude", "c-orca", "/home/me/orca/workspaces/ai-meeting/pompano", "Orca worker chat", 6),
  sess("claude", "c-bot", "/home/me/.orca/bots/ai-meeting", "Orca bot chat", 7),
];
const CODEX = [
  sess("codex", "x-native", "/work/codex-app", "Native Codex chat", 5),
  sess("codex", "x-orca", "/home/me/orca/workspaces/ai-meeting/flatworm", "Orca Codex worker", 6),
  sess("codex", "x-bot", "/home/me/.orca/bots/codexbot", "Orca Codex bot", 7),
];

function serve(lang) {
  const store = { claude: CLAUDE, codex: CODEX };
  return async (route) => {
    const url = new URL(route.request().url());
    const json = (data) => route.fulfill({ json: data });
    if (url.pathname === "/boot.js") return route.fulfill({ contentType: "text/javascript", body: `window.bootPrefs = {lang:"${lang}",theme:"light",web:true};` });
    if (url.pathname === "/wails/runtime.js") return route.fulfill({ contentType: "text/javascript", body: "export const Window = {};" });
    if (url.pathname === "/api/state") return json({ agents: [], profiles: [], settings: { lang, theme: "light" } });
    if (url.pathname === "/api/plugins") return json({ plugins: [] });
    if (url.pathname === "/api/groups") return json({ groups: [] });
    if (url.pathname === "/api/providers") return json({ providers: [], presets: [], excluded: [], gateway: { running: true, window: true } });
    if (url.pathname === "/api/sessions/manage") {
      const agent = url.searchParams.get("agent") === "codex" ? "codex" : "claude";
      return json({
        agents: [
          { agent: "claude", count: CLAUDE.length, deletable: true, name: "Claude Code", icon: "claudecode-color" },
          { agent: "codex", count: CODEX.length, deletable: true, name: "Codex", icon: "codex" },
        ],
        agent, home: "/home/me", sessions: store[agent], terminal: false, trash: [], trashDir: "~/trash",
      });
    }
    if (url.pathname.startsWith("/api/")) return json({});
    const file = path.join(assets, url.pathname === "/" ? "index.html" : url.pathname);
    const contentType = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml", ".png": "image/png" }[path.extname(file)];
    try { await route.fulfill({ body: await fs.readFile(file), contentType }); } catch { await route.fulfill({ status: 404, body: "" }); }
  };
}

const LANGS = process.env.LANGS ? process.env.LANGS.split(",") : ["en", "zh", "zh-TW", "ja", "de"];
const WIDTHS = process.env.WIDTHS ? process.env.WIDTHS.split(",").map(Number) : [1100, 420];
for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  for (const lang of LANGS) {
    for (const width of WIDTHS) {
      for (const [agent, own, orcaIDs] of [
        ["claude", "c-native", ["c-orca", "c-bot"]],
        ["codex", "x-native", ["x-orca", "x-bot"]],
      ]) {
        test(`${engine} ${lang} ${width}px ${agent}: Orca workers sit in their own section`, async (t) => {
          const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
          const page = await (await browser.newContext({ viewport: { width, height: 760 }, reducedMotion: "reduce" })).newPage();
          t.after(() => browser.close());
          page.setDefaultTimeout(5000);
          page.setDefaultNavigationTimeout(60000);
          const errors = [];
          page.on("pageerror", (e) => errors.push(e.message));
          page.on("dialog", (d) => { errors.push("a browser dialog: " + d.message()); d.dismiss(); });
          await page.addInitScript((a) => { localStorage.setItem("magpie.sessionsAgent", a); }, agent);
          await page.route("**/*", serve(lang));
          await page.goto("http://magpie.test/?view=providers");
          const view = page.locator("#view-sessions");
          await page.evaluate(() => show("sessions"));
          await view.locator(".sm-folders .row.sm-folder").first().waitFor();
          const tr = (k, vars) => page.evaluate(([k, vars]) => t(k, vars), [k, vars]);

          if (lang !== "en") assert.ok(await page.evaluate((lang) => I18N[lang]["Created by Orca"], lang), `${lang} says Created by Orca`);

          // The agent's own section comes first, its project folder and row stay there.
          const ownSection = view.locator(".sm-source-agent");
          assert.equal(await ownSection.count(), 1, "one native section");
          assert.equal((await ownSection.locator(".sm-source-title").textContent()).trim(), agent === "claude" ? "Claude Code" : "Codex");
          const orca = view.locator(".sm-source-orca");
          assert.equal(await orca.count(), 1, "one Orca section");
          assert.equal((await orca.locator(".sm-source-title").textContent()).trim(), await tr("Created by Orca"));
          const ownRow = view.locator(`.row.sm-sess[data-id="${own}"]`);
          await ownRow.waitFor();
          assert.equal(await ownRow.locator("xpath=ancestor::section[contains(@class,'sm-source-orca')]").count(), 0);
          const ownText = await view.locator(".sm-tree").textContent();
          const orcaTitle = await tr("Created by Orca");
          assert.ok(ownText.indexOf(orcaTitle) > 0, "the Orca title is in the tree");
          const ownTop = await ownRow.evaluate((e) => e.getBoundingClientRect().top);
          const orcaTop = await orca.evaluate((e) => e.getBoundingClientRect().top);
          assert.ok(ownTop < orcaTop, "the agent's own sessions come before the Orca section");

          // Each Orca worker sits in the Orca section, under its own cwd folder, with its title first.
          for (let guard = 0; guard < 10; guard++) {
            const closed = orca.locator('.sm-folder .fold[aria-expanded="false"]');
            if (await closed.count() === 0) break;
            await closed.first().click();
          }
          for (const id of orcaIDs) {
            const r = view.locator(`.row.sm-sess[data-id="${id}"]`);
            await r.waitFor();
            assert.equal(await r.locator("xpath=ancestor::section[contains(@class,'sm-source-orca')]").count(), 1, `${id} is in the Orca section`);
          }
          assert.equal(await orca.locator(".sm-folder").count(), 2, "two Orca cwd folders");
          const heads = await orca.locator(".sm-folder .sm-fline").evaluateAll((es) => es.map((e) => ({
            name: e.querySelector(".name")?.textContent.trim(),
            path: e.querySelector(".sm-path")?.textContent.trim(),
          })));
          const want = agent === "claude" ? [
            { name: "Orca bot chat", path: "/home/me/.orca/bots/ai-meeting" },
            { name: "Orca worker chat", path: "/home/me/orca/workspaces/ai-meeting/pompano" },
          ] : [
            { name: "Orca Codex bot", path: "/home/me/.orca/bots/codexbot" },
            { name: "Orca Codex worker", path: "/home/me/orca/workspaces/ai-meeting/flatworm" },
          ];
          const byPath = (a, b) => a.path.localeCompare(b.path);
          assert.deepEqual(heads.sort(byPath), want.sort(byPath), "each Orca folder is titled by its latest worker");

          const fit = await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
          assert.equal(fit, true, "nothing runs past the window");
          assert.deepEqual(errors, []);
        });
      }
    }
  }
}
