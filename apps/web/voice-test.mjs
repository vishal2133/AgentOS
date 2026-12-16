// Exercise the run form and results without microphone, speakers or a backend.
import { chromium } from "playwright-core";
import { createServer } from "vite";
import assert from "node:assert/strict";

const server = await createServer({
  configFile: false,
  optimizeDeps: {
    include: [
      "react-dom",
      "react-dom/client",
      "react",
      "react/jsx-runtime",
      "lucide-react",
    ],
  },
  cacheDir: "node_modules/.vite-voice-test",
  server: { host: "127.0.0.1", port: 4198, strictPort: true },
  esbuild: { jsx: "automatic" },
  plugins: [
    {
      name: "voice-fixture",
      resolveId(id) {
        if (id === "/fixture.js") return id;
      },
      load(id) {
        if (id === "/fixture.js")
          return `
      import {createRoot} from 'react-dom/client';
      import {createElement} from 'react';
      import {RunForm} from '/src/forms.tsx';
      import {Details} from '/src/views.tsx';
      window.showAnswer=(status,answer)=>{
        window.panel ??= createRoot(document.body.appendChild(document.createElement('main')));
        panel.render(createElement(Details,{
          id:'example',token:'fixture',tick:0,
          api:async()=>({status,result:{answer,usage:{tokens:999}},steps:[],events:[]})
        }));
      };
      import '/src/style.css';
      window.sent=[];
      window.root=createRoot(document.body.appendChild(document.createElement('main')));
      window.form=(tools,turns=[])=>root.render(createElement(RunForm,{
        key:tools,turns,
        agents:[{id:'test',name:'test',limits:{max_tool_calls:tools,max_iterations:4,max_retries:1}}],
        lab:true,save:fn=>fn(),opened:()=>{},
        api:async (url,method,data)=>{sent.push(data);return {run_id:'test'}}
      }));
      form(8);`;
      },
    },
  ],
});
let browser;
try {
  await server.listen();
  browser = await chromium.launch({ channel: "chrome" });
  const page = await browser.newPage();
  page.setDefaultTimeout(6000);
  await page.route("**/fixture.html", (r) =>
    r.fulfill({
      contentType: "text/html",
      body: '<body><script type="module" src="/fixture.js"></script></body>',
    }),
  );
  await page.addInitScript(() => {
    window.SpeechRecognition = class {
      static state = "downloadable";
      static async available(opts) {
        return opts.processLocally ? this.state : "unavailable";
      }
      static async install() {
        this.state = "available";
        return true;
      }
      processLocally = false;
      start() {
        window.rec = this;
        this.onstart();
      }
      abort() {
        this.aborted = true;
      }
      stop() {
        this.onresult({
          results: [{ isFinal: true, 0: { transcript: "hello world" } }],
        });
      }
    };
  });
  await page.goto(server.resolvedUrls.local[0] + "fixture.html");
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).click();
  const task = page.getByLabel("Task", { exact: true });
  await task.fill("Summarize");
  await click("Install English");
  await click("Dictate");
  assert(await page.evaluate(() => rec.processLocally && rec.lang === "en-US"));
  assert(await page.getByText("Submit run").isDisabled());
  await page.evaluate(() =>
    rec.onresult({
      results: [{ isFinal: false, 0: { transcript: "partial" } }],
    }),
  );
  await page.getByText("partial").waitFor();
  await click("Cancel");
  await page.evaluate(() => rec.stop());
  assert.equal(await task.inputValue(), "Summarize");
  await click("Dictate");
  await page.evaluate(() => rec.onerror({ error: "not-allowed" }));
  await page.getByText(/Check microphone/).waitFor();
  await click("Dictate");
  await click("Stop");
  assert.equal(await task.inputValue(), "Summarize hello world");
  assert.deepEqual(await page.evaluate(() => sent), []);
  await task.fill("Edited");
  await click("Submit run");
  assert.deepEqual(await page.evaluate(() => sent), [{ task: "Edited" }]);
  await page.getByLabel("Execution").selectOption("incident");
  assert.equal(await page.getByText("Dictate").count(), 0);
  await page.getByLabel("Execution").selectOption("local");
  const wake = () => click("Enable Hey Jarvis");
  const speak = (...texts) =>
    page.evaluate(
      (phrases) =>
        rec.onresult({
          results: phrases.map((transcript) => ({
            isFinal: true,
            0: { transcript },
          })),
        }),
      texts,
    );
  assert.equal(await page.getByRole("checkbox").count(), 0);
  await wake();
  await page.evaluate(() => {
    Object.defineProperty(document, "hidden", {
      value: true,
      configurable: true,
    });
    document.dispatchEvent(new Event("visibilitychange"));
    delete document.hidden;
  });
  assert(await page.evaluate(() => rec.aborted));
  await speak("Hey Jarvis, stale task");
  assert.equal(await task.inputValue(), "");
  await wake();
  assert(await page.evaluate(() => rec.continuous && rec.processLocally));
  await speak("Not hey Jarvis", "Hey Jarvison");
  assert.equal(await task.inputValue(), "");
  await speak("Not hey Jarvis", "Hey Jarvison", "Hey, Jarvis!");
  await page.getByText(/Go ahead/).waitFor();
  await speak("Not hey Jarvis", "Hey Jarvison", "Hey, Jarvis!", "Plan my week");
  assert.equal(await task.inputValue(), "Plan my week");
  assert.equal(await page.evaluate(() => sent.length), 1);
  const turns = [{ question: "What is my project?", answer: "AgentOS" }];
  await page.evaluate((history) => form(0, history), turns);
  await page.getByRole("checkbox").check();
  await wake();
  await speak("Hey Jarvis, describe it");
  await speak("Hey Jarvis, describe it", "Jarvis submit run please");
  assert.equal(await page.evaluate(() => sent.length), 1);
  await task.fill("");
  await wake();
  await speak("Hey Jarvis, describe it");
  await speak("Hey Jarvis, describe it", "Jarvis, submit run.");
  assert.deepEqual(await page.evaluate(() => sent[1]), {
    task: "describe it",
    context: { conversation: turns },
  });
  await click("Remove context");
  await click("Submit run");
  assert.deepEqual(await page.evaluate(() => sent[2]), { task: "describe it" });
  await page.evaluate((history) => form(1, history), turns);
  await page.getByLabel("Execution").selectOption("local");
  await page.evaluate((history) => form(0, history), turns);
  await page.getByLabel("Execution").selectOption("groq");
  await page.getByRole("checkbox").check();
  await task.fill("Fresh question");
  await click("Submit run");
  assert.deepEqual(await page.evaluate(() => sent[3]), {
    task: "Fresh question",
    fallback: "groq",
  });
  await page.getByLabel("Execution").selectOption("local");
  await click("Dictate");
  await page.evaluate(() => root.unmount());
  await page.waitForFunction(() => rec.aborted);
  console.log("Voice form checks passed");
  console.log(
    "Chrome local voice count:",
    await page.evaluate(
      () =>
        window.speechSynthesis?.getVoices().filter((v) => v.localService)
          .length,
    ),
  );
  await page.route("**/v1/**", (r) => r.fulfill({ status: 401 }));
  await page.addInitScript(() => {
    const fake = Object.assign(new EventTarget(), {
      voices: [
        {
          name: "Cloud",
          voiceURI: "cloud",
          localService: false,
          lang: "en-US",
        },
      ],
      spoken: [],
      paused: false,
      getVoices() {
        return this.voices;
      },
      speak(item) {
        this.spoken.push(item);
      },
      cancel() {
        this.cancelled = true;
      },
      pause() {
        this.paused = true;
      },
      resume() {
        this.paused = false;
      },
    });
    Object.defineProperty(window, "speechSynthesis", { value: fake });
    window.SpeechSynthesisUtterance = class {
      constructor(text) {
        this.text = text;
      }
    };
  });
  await page.reload();
  await page.evaluate(() => showAnswer("failed", "Failure details"));
  await page.getByText("Failure details").waitFor();
  assert.equal(await page.getByLabel("Jarvis playback").count(), 0);
  const answer = "This is a local answer. ".repeat(20).trim();
  await page.evaluate((text) => showAnswer("completed", text), answer);
  await page.getByText(/No on-device voice/).waitFor();
  await page.evaluate(() => {
    speechSynthesis.voices.push(
      ...["A", "B"].map((name) => ({
        name,
        voiceURI: name,
        localService: true,
        lang: "en-US",
      })),
    );
    speechSynthesis.dispatchEvent(new Event("voiceschanged"));
  });
  await page.getByLabel("On-device voice").selectOption("B");
  assert.equal(
    await page.locator("option").filter({ hasText: "Cloud" }).count(),
    0,
  );
  assert.equal(await page.evaluate(() => speechSynthesis.spoken.length), 0);
  await click("Read aloud");
  await click("Pause");
  assert(await page.evaluate(() => speechSynthesis.paused));
  await click("Resume");
  assert(await page.evaluate(() => !speechSynthesis.paused));
  const parts = await page.evaluate(() => {
    const items = speechSynthesis.spoken;
    for (let i = 0; i < items.length && i < 20; i++) items[i].onend();
    return items.map((item) => [item.text, item.voice.voiceURI]);
  });
  assert(
    parts.length > 1 &&
      parts.every(([text, id]) => text.length <= 180 && id === "B"),
  );
  assert.equal(parts.map(([text]) => text).join(" "), answer);
  await click("Play again");
  await click("Stop");
  await page.evaluate(() => speechSynthesis.spoken.at(-1).onend());
  assert.equal(
    await page.evaluate(() => speechSynthesis.spoken.length),
    parts.length + 1,
  );
  await click("Read aloud");
  await page.evaluate(() => speechSynthesis.spoken.at(-1).onerror());
  await page.getByText(/Playback interrupted/).waitFor();
  await click("Read aloud");
  await page.evaluate(() => {
    speechSynthesis.cancelled = false;
    panel.unmount();
  });
  await page.waitForFunction(() => speechSynthesis.cancelled);
  console.log("Playback checks passed");
  const requests = [];
  const desktop = [];
  await page.route("**/v1/**", async (route) => {
    const req = route.request(),
      path = new URL(req.url()).pathname.slice(4);
    if (path.endsWith("/stream")) return route.fulfill({ status: 503 });
    let json = {};
    if (path === "auth/login") json = { token: "fixture" };
    if (path === "dashboard")
      json = {
        desktop: true,
        agents: 1,
        active: 0,
        completed: 0,
        pending: 0,
        queued: 0,
        failed: 0,
        total: 0,
        runs: [],
        days: [],
        policies: {},
      };
    if (path === "agents")
      json = {
        agents: [
          {
            id: "local",
            name: "Local",
            limits: { max_tool_calls: 0, max_iterations: 4 },
          },
        ],
      };
    if (path === "tools") json = { tools: [] };
    if (path.startsWith("desktop/")) {
      desktop.push(req.postDataJSON());
      json =
        path === "desktop/preview" || path === "desktop/plan"
          ? req.postDataJSON().command.includes("then")
            ? {
                ticket: "plan",
                steps: [
                  { operation: "mkdir", path: "Study" },
                  {
                    operation: "create",
                    path: "Study/Plan.txt",
                    text: "Practice Go",
                  },
                  { operation: "list", path: "Study" },
                ],
              }
            : { ticket: "once", steps: [{ app: "Calculator" }] }
          : req.postDataJSON().ticket === "plan"
            ? {
                status: "stopped",
                results: [
                  { status: "completed" },
                  { status: "failed", output: "Destination already exists." },
                ],
              }
            : {
                status: "started",
                results: [
                  { status: "completed", output: "Launch request sent" },
                ],
              };
    }
    if (path === "agents/local/runs") {
      requests.push(req.postDataJSON());
      json = { run_id: String(requests.length) };
    }
    if (path.endsWith("/result"))
      json = {
        status: "completed",
        result: { answer: "Answer " + path.split("/")[1] },
      };
    if (path.endsWith("/steps")) json = { steps: [] };
    if (path === "audit") json = { events: [] };
    return route.fulfill({ json });
  });
  await page.goto(server.resolvedUrls.local[0]);
  await page.getByLabel("Operator password").fill("fixture-password");
  await click("Sign in");
  await click("New run");
  for (let i = 1; i <= 5; i++) {
    if (i > 1) await click("Follow up");
    await task.fill("Question " + i);
    await click("Submit run");
    await page.getByText("Answer " + i, { exact: true }).waitFor();
  }
  assert.deepEqual(
    requests[4].context.conversation,
    [2, 3, 4].map((i) => ({
      question: "Question " + i,
      answer: "Answer " + i,
    })),
  );
  await click("Close");
  await click("New run");
  await task.fill("Separate question");
  await click("Submit run");
  await page.getByText("Answer 6", { exact: true }).waitFor();
  assert.deepEqual(requests[5], { task: "Separate question" });
  console.log("Dashboard follow-up and new-run isolation passed");
  await click("Close");
  await click("Jarvis");
  await click("Install English");
  await wake();
  await speak("Hey Jarvis, open calculator");
  assert.equal(
    await page.getByLabel("Command", { exact: true }).inputValue(),
    "open calculator",
  );
  assert.equal(desktop.length, 0);
  await click("Preview command");
  await click("Cancel");
  assert.deepEqual(desktop, [{ command: "open calculator", plan: true }]);
  await click("Open Calculator");
  await click("Preview command");
  await click("Confirm launch");
  await page.getByText(/Launch request sent/).waitFor();
  assert.deepEqual(desktop.slice(1), [
    { command: "Open Calculator", plan: true },
    { ticket: "once" },
  ]);
  await click(
    "Create folder Study then create note Study/Plan saying Practice Go then list files in Study",
  );
  await click("Preview command");
  await page.getByText("Practice Go", { exact: true }).waitFor();
  await click("Confirm plan");
  await page.getByText("Destination already exists.").waitFor();
  await page.getByText(/skipped/).waitFor();
  await click("Clear results");
  assert.equal(
    await page.getByLabel("Command", { exact: true }).inputValue(),
    "",
  );
  console.log("Jarvis voice, preview, cancellation and confirmation passed");
  await page.getByLabel("Plan with local Qwen").check();
  await page
    .getByLabel("Command", { exact: true })
    .fill("I need to do arithmetic");
  await click("Generate plan");
  await page.getByText("Review 1 step").waitFor();
  assert.deepEqual(desktop.at(-1), { command: "I need to do arithmetic" });
  await click("Cancel");
  console.log("AI preview without automatic execution passed");
} finally {
  await browser?.close();
  await server.close();
}
