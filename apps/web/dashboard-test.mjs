import { chromium } from "playwright-core";
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "chrome", headless: true });
try {
  const page = await browser.newPage();
  page.setDefaultTimeout(5500);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const agents = ["Personal Interview Coach", "Senior Code Reviewer"].map(
    (name, i) => ({
      name,
      id: String(i + 1),
      model_config: { model: "qwen3:4b", provider: "ollama" },
      instructions: "Review the task",
      limits: { max_tool_calls: 0 },
    }),
  );
  const dashboard = {
    agents: 2,
    completed: 0,
    failed: 2,
    queued: 0,
    total: 2,
    active: 0,
    pending: 0,
    policies: {},
    days: [],
    runs: agents.map((a) => ({
      id: "12345678-" + a.id,
      agent: a.name,
      status: "failed",
      created_at: new Date().toISOString(),
      started_at: null,
      completed_at: null,
    })),
  };
  let remembered = false;
  await page.route("**/v1/**", (route) => {
    const path = new URL(route.request().url()).pathname.slice(4);
    if (route.request().headers().accept === "text/event-stream")
      return route.fulfill({
        contentType: "text/event-stream",
        body: ": ready\n\n",
      });
    if (path === "auth/login") remembered = route.request().postDataJSON().remember === true;
    if (path === "auth/logout") remembered = false;
    if (path === "auth/me") {
      assert.equal(route.request().headers().authorization, "Bearer dashboard");
      return route.fulfill({status: remembered ? 200 : 401, json: remembered ? {user_id:"fixture"} : {}});
    }
    if (path.endsWith("/chats")) return route.fulfill({json:{items:[],more:false}});
    const data = {
      "auth/login": { token: "test" },
      dashboard,
      agents: { agents },
      tools: { tools: [] },
      audit: { events: [] },
    };
    return route.fulfill({
      json: data[path] ?? {
        status: "failed",
        result: { error: "truncated" },
        steps: [],
        audit: [],
      },
    });
  });
  await page.goto("http://127.0.0.1:5173");
  await page.getByLabel("Operator password").fill("fixture");
  await page.getByRole("button", { name: "Sign in" }).click();
  await page.getByRole("button", {name: "Sign out"}).waitFor();
  await page.reload();
  await page.getByRole("button", {name: "Sign out"}).waitFor();
  assert.equal(await page.getByLabel("Operator password").count(), 0);
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 950 });
    const launch = page.getByRole("button", {
      name: "Run Senior Code Reviewer",
    });
    await launch.waitFor();
    const row = await page.locator("tbody tr").first().boundingBox();
    assert(
      row && row.height < 110 && row.width <= width,
      "Run rows must fit the screen",
    );
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    if (process.env.AGENTOS_PREVIEW)
      await page.screenshot({
        path: process.env.AGENTOS_PREVIEW + width + ".png",
        fullPage: true,
      });
    await launch.click();
    assert.equal(await page.locator("select").first().inputValue(), "2");
    await page.keyboard.press("Escape");
    if (await page.getByText("Submit run").isVisible())
      await page.getByRole("button", { name: "Close" }).first().click();
  }
  await page.locator("tbody .name").first().click();
  await page.getByText(/model reached its output limit/).waitFor();
  const target = "12345678-1111-4444-8888-123456789abc";
  agents[1].id = target;
  await page.goto("http://127.0.0.1:5173/#agent=" + target);
  await page.reload();
  assert.equal(await page.getByLabel("Chat agent").inputValue(), target);
  await page.goto("http://127.0.0.1:5173/#agent=12345678-1111-4444-8888-123456789abd");
  await page.getByText("This agent is unavailable or archived.").waitFor();
  assert.equal(await page.getByLabel("Chat agent").count(), 0);
  assert.deepEqual(errors, []);
  console.log("Dashboard launcher, mobile width and failure help passed");
} finally {
  await browser.close();
}
