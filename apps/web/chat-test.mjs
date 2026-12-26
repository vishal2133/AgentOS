import { chromium } from "playwright-core";
import { zipSync, strToU8 } from "fflate";
import assert from "node:assert/strict";
const browser = await chromium.launch({ channel: "chrome", headless: true });
try {
  const page = await browser.newPage({
    viewport: { width: 1400, height: 900 },
  });
  page.setDefaultTimeout(7000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const records = new Map();
  const agents = ["Personal Interview Coach", "Senior Code Reviewer"].map(
    (name, i) => ({
      name,
      id: String(i + 1),
      model_config: { model: "qwen3:4b", provider: "ollama" },
      instructions:
        "Ask focused interview questions. Include practical examples.",
      limits: { max_tool_calls: 0, max_iterations: 4 },
    }),
  );
  const dashboard = {
    agents: 2,
    completed: 0,
    failed: 0,
    queued: 0,
    total: 0,
    active: 0,
    pending: 0,
    policies: {},
    days: [],
    runs: [],
  };
  let now = 0;
  let release = false;
  let uploaded;
  let library = [];
  let flows = [];
  let schedules = [];
  await page.route("**/v1/**", async (route) => {
    const req = route.request(),
      url = new URL(req.url()),
      path = url.pathname.slice(4);
    if (req.headers().accept === "text/event-stream")
      return route.fulfill({
        contentType: "text/event-stream",
        body: ": ready\n\n",
      });
    if (path === "agents" && req.method() === "POST") {
      const body = req.postDataJSON();
      assert.equal(body.limits.max_tool_calls, 0);
      assert.equal(body.name, "DSA Mentor");
      assert.match(body.instructions, /Use C\+\+17 by default/);
      const agent = { ...body, profile: {route:"auto", temperature:0.3}, id: "3", model_config: agents[0].model_config };
      agents.unshift(agent);
      return route.fulfill({ status: 201, json: agent });
    }
    if (path.endsWith("/research")) {
      assert.deepEqual(req.postDataJSON(), { query: "public topic" });
      return route.fulfill({
        json: {
          id: "search1",
          failed: [],
          items: [
            {
              title: "Topic guide",
              publisher: "Publisher",
              kind: "Introduction",
              text: "A useful excerpt",
              link: "https://example.org/guide",
            },
          ],
        },
      });
    }
    if (path === "schedules") {
      if (req.method() === "POST") {
        const b = req.postDataJSON();
        if (b.action === "create")
          schedules = [
            {
              ...b,
              id: "schedule",
              next: new Date().toISOString(),
              reports: [],
              agent: "DSA Mentor",
            },
          ];
        if (b.action === "pause" || b.action === "resume")
          schedules[0].paused = b.action === "pause";
        if (b.action === "delete") schedules = [];
        if (b.action === "run")
          schedules[0].reports = [
            {
              id: "report",
              status: "completed",
              created: new Date().toISOString(),
              answer: "Weekly recap",
            },
          ];
        return route.fulfill({ json: { id: "schedule" } });
      }
      return route.fulfill({ json: { items: schedules } });
    }
    if (path.endsWith("/workflows")) {
      let created = "";
      if (req.method() === "POST") {
        const data = req.postDataJSON();
        if (data.remove) flows = [];
        else {
          created = "flow1";
          flows = [{ id: created, ...data }];
        }
      }
      return route.fulfill({ json: { items: flows, created } });
    }
    if (path.endsWith("/knowledge")) {
      if (req.method() === "POST") {
        const data = req.postDataJSON();
        library = data.remove
          ? []
          : data.documents.map((d) => ({ name: d.name, id: "test", parts: 1 }));
      }
      return route.fulfill({ json: { items: path.includes("/3/") ? [] : library } });
    }
    if (path.endsWith("/chats")) {
      const agent = path.split("/")[1];
      if (req.method() === "POST") {
        const body = req.postDataJSON(),
          rows = records.get(body.thread) ?? [];
        assert.equal(rows.at(-1)?.id ?? "", body.parent);
        uploaded = body.documents;
        if (uploaded || body.research || body.workflowID || body.team) assert.equal(body.allowGroq, undefined);
        const flow = flows.find((f) => f.id === body.workflowID);
        if (flow) {
          assert.equal(body.team, undefined);
          body.team = [flow.author, flow.reviewer];
        }
        const id = String(++now);
        rows.push({
          agent,
          id,
          task: body.task,
          web: body.research
            ? [
                {
                  title: "Topic guide",
                  publisher: "Publisher",
                  kind: "Introduction",
                  text: "A useful excerpt",
                  link: "https://example.org/guide",
                },
              ]
            : undefined,
          workflowName: flow?.name,
          team: body.team?.map((id) => agents.find((a) => a.id === id).name),
          notes: body.team?.map(() => "Check retry behavior."),
          files: body.documents?.map((f) => f.name) ?? rows.at(-1)?.files,
          status: "queued",
          created: new Date().toISOString(),
        });
        records.set(body.thread, rows);
        return route.fulfill({ json: { run_id: id } });
      }
      const thread = url.searchParams.get("thread");
      const items = thread
        ? [...(records.get(thread) ?? [])].reverse()
        : [...records]
            .filter(([, r]) => r[0].agent === agent)
            .map(([id, r]) => ({
              id,
              title: r[0].task,
              updated: r[0].created,
            }));
      return route.fulfill({ json: { items, more: false } });
    }
    if (path.endsWith("/chat")) {
      const t = [...records.values()]
        .flat()
        .find((t) => t.id === path.split("/")[1]);
      if (library.length)
        t.evidence = [
          {
            name: library[0].name,
            location: "line 1",
            text: "Example excerpt",
          },
        ];
      t.status = release ? "completed" : "running";
      t.answer = t.web
        ? "Supported claim [W1]."
        : release
          ? t.id === "1"
            ? "**Idempotency** means repeating a request has the same intended effect as making it once. [K1]"
            : "Reuse the same idempotency key when retrying a payment."
          : "Partial answer";
      return route.fulfill({
        contentType: "application/x-ndjson",
        body: JSON.stringify(t) + "\n",
      });
    }
    const data = {
      "auth/login": { token: "fixture" },
      dashboard,
      agents: { agents },
      tools: { tools: [] },
    };
    return route.fulfill({ json: data[path] ?? {} });
  });
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).click();
  async function login() {
    await page.goto("http://127.0.0.1:5173");
    await page.getByLabel("Operator password").fill("fixture");
    await click("Sign in");
    await click("Chat");
  }
  await login();
  const box = page.getByLabel("Message agent");
  await click("Knowledge (0)");
  await page.getByLabel("Add knowledge files").setInputFiles({
    name: "notes.md",
    mimeType: "text/plain",
    buffer: Buffer.from("Example excerpt"),
  });
  await page.getByText("Saved for future chats.").waitFor();
  await click("Done");
  await click("Team");
  await page.getByRole("checkbox", { name: "Senior Code Reviewer" }).check();
  await click("Done");
  await box.fill("What is idempotency?");
  await box.press("Enter");
  await page.getByText("Partial answer").waitFor();
  release = true;
  await page.getByText(/repeating a request/).waitFor();
  await page.getByText("Team contributions (1/1)").click();
  await page.getByText("Check retry behavior.").waitFor();
  await click("Team (2)");
  await click("Use lead only");
  await click("Done");
  await page.getByText("Knowledge sources (1)").click();
  await page.getByText(/notes.md.*Cited/).click();
  await page.getByText("Example excerpt").waitFor();
  await click("Knowledge (1)");
  page.once("dialog", (dialog) => dialog.accept());
  await click("Remove");
  await page.getByText("Removed from future searches.").waitFor();
  await click("Done");
  await box.fill("Give me an example.");
  await box.press("Enter");
  await page.getByText(/Reuse the same/).waitFor();
  await login();
  await page.getByText(/Reuse the same/).waitFor();
  for (const width of [1400, 390]) {
    await page.setViewportSize({ width, height: 900 });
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
  }
  await click("New chat");
  await page.getByText("Start a conversation").waitFor();
  await page.getByLabel("Chat agent").selectOption("2");
  await page.getByText("Start a conversation").waitFor();
  assert.equal(await page.locator(".turn").count(), 0);
  await page.setViewportSize({ width: 1440, height: 940 });
  await click("Templates");
  await page.locator(".template-card").first().waitFor();
  assert.equal(await page.locator(".template-card").count(), 26);
  if (process.env.AGENTOS_PREVIEW)
    await page.screenshot({
      path: process.env.AGENTOS_PREVIEW + "templates.png",
      fullPage: true,
    });
  await click("Career");
  assert.equal(await page.locator(".template-card").count(), 5);
  await click("All");
  await page.getByLabel("Search templates").fill("DSA Mentor");
  await click("Create & chat");
  await page.getByText("Start a conversation").waitFor();
  assert.equal(await page.getByLabel("Chat agent").inputValue(), "3");
  await click("Templates");
  const card = page.locator(".template-card").filter({ hasText: "DSA Mentor" });
  await card.getByText("Open existing chat").click();
  await page.getByText("Start a conversation").waitFor();
  assert.equal(agents.length, 3);
  const cloud = page.getByLabel("Chat routing");
  await cloud.waitFor();
  if (process.env.TEST_AUTO_ROUTE) {
    assert.equal(await cloud.inputValue(), "profile");
  } else {
    await cloud.selectOption("profile");
  }
  for (const message of ["What is a stack?", "Compare algorithms"]) {
    const sent = page.waitForRequest(r => r.method() === "POST" && r.url().endsWith("/chats"));
    await box.fill(message);
    await click("Send message");
    const data = (await sent).postDataJSON();
    assert.equal(data.allowGroq, true);
    assert.equal(data.skipKnowledge, true);
    await page.getByText(message, { exact: true }).last().waitFor();
    await page.waitForFunction(() => document.querySelectorAll(".response-actions").length > 0);
  }
  await click("New chat");
  await page.getByText("Start a conversation").waitFor();
  const sample = await browser.newPage();
  await sample.setContent(
    '<h1>Resume</h1><p>Software engineer</p><h1 style="break-before:page">Project Juniper</h1><p>PostgreSQL job queue</p>',
  );
  const pdf = await sample.pdf();
  const docx = Buffer.from(
    zipSync({
      "word/document.xml": strToU8(
        '<w:document xmlns:w="urn:word"><w:p><w:r><w:t>Systems notes</w:t></w:r></w:p></w:document>',
      ),
    }),
  );
  const picker = page.locator('input[type="file"][hidden]');
  await picker.setInputFiles({
    name: "blank.txt",
    mimeType: "text/plain",
    buffer: Buffer.from(""),
  });
  await page.getByText(/No readable text/).waitFor();
  await picker.setInputFiles([
    { name: "resume.pdf", mimeType: "application/pdf", buffer: pdf },
    { name: "study.docx", mimeType: "application/octet-stream", buffer: docx },
    {
      name: "app.py",
      mimeType: "text/plain",
      buffer: Buffer.from("print(42)"),
    },
  ]);
  await page.getByText(/resume.pdf.*2 pages/).waitFor();
  await box.fill("What is the project name on page 2?");
  if (process.env.AGENTOS_PREVIEW)
    await page.screenshot({
      path: process.env.AGENTOS_PREVIEW + "files.png",
      fullPage: true,
    });
  await click("Send message");
  await page.getByText(/Using resume.pdf/).waitFor();
  assert.match(uploaded[0].pages[1], /Juniper/);
  assert.equal(uploaded[1].pages[0], "Systems notes");
  assert.equal(uploaded[2].pages[0], "print(42)");
  await box.fill("And its database?");
  await click("Send message");
  await page.locator(".turn").nth(1).waitFor();
  assert.equal(uploaded, undefined);
  console.log("PDF, DOCX, code, blank file rejection and follow-up passed");
  await click("New chat");
  await click("Workflows");
  await page.getByLabel("Workflow name").fill("Plan review");
  await page.getByLabel("1. Draft").selectOption("1");
  await page.getByLabel("2. Review").selectOption("2");
  await click("Save and use");
  await click("Turn off");
  await click("Workflows");
  await click("Use");
  await box.fill("Write my plan");
  await click("Send message");
  await page.getByText("Plan review / Delivered").click();
  await page.getByText("Draft / Personal Interview Coach").waitFor();
  await page.getByText("Review / Senior Code Reviewer").waitFor();
  const download = page.waitForEvent("download");
  await click("Download Markdown");
  assert.equal((await download).suggestedFilename(), "deliverable.md");
  console.log("Saved workflow, handoffs and download passed");
  await click("New chat");
  await page.getByText("Start a conversation").waitFor();
  await box.fill("Private question");
  await click("Research");
  await page.getByLabel("Web search query").fill("public topic");
  await click("Search web");
  await page.getByLabel("Select Topic guide").check();
  await click("Use sources (1)");
  await click("Send message");
  await page.getByText("Web sources", { exact: true }).waitFor();
  assert.equal(
    await page
      .getByRole("link", { name: "[W1]", exact: true })
      .getAttribute("href"),
    "https://example.org/guide",
  );
  const report = page.waitForEvent("download");
  await click("Download report");
  assert.equal((await report).suggestedFilename(), "deliverable.md");
  console.log("Research query isolation, clickable citation and report passed");
  await click("Schedules");
  await click("Learning report");
  await page.getByLabel("Topic or keyword").fill("Backend practice");
  await click("Create schedule");
  await page.getByText("Backend practice", { exact: true }).waitFor();
  assert.equal(schedules[0].weekday, 0);
  await click("Pause");
  await click("Resume");
  await click("Run now");
  await page.locator(".schedule-report summary").click();
  await page.getByText("Weekly recap").waitFor();
  const file = page.waitForEvent("download");
  await click("Download report");
  assert.equal((await file).suggestedFilename(), "deliverable.md");
  for (const width of [1400, 390]) {
    await page.setViewportSize({ width, height: 900 });
    assert(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    );
    if (process.env.AGENTOS_PREVIEW)
      await page.screenshot({
        path: process.env.AGENTOS_PREVIEW + "schedule" + width + ".png",
        fullPage: true,
      });
  }
  page.once("dialog", (dialog) => dialog.accept());
  await click("Delete");
  await page.getByText("No schedules yet").waitFor();
  console.log("Schedules, report download and responsive layout passed");
  assert.deepEqual(errors, []);
  console.log(
    "Chat stream, follow-up, reload, new chat, agent isolation and mobile layout passed",
  );
} finally {
  await browser.close();
}
