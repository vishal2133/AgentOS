// The Go API supplies a reviewed, fixed YouTube destination. Use a disposable
// profile, never attach to an existing browser or accept arbitrary navigation.
import { chromium } from "playwright-core";
import { pathToFileURL } from "node:url";

export const paths = {
  Brave: String.raw`C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`,
  Chrome: String.raw`C:\Program Files\Google\Chrome\Application\chrome.exe`,
};

export function validate({ app, url, pick }) {
  const u = new URL(url);
  if (
    !Object.hasOwn(paths, app) ||
    !Number.isInteger(pick) ||
    pick < 1 ||
    pick > 5 ||
    u.origin !== "https://www.youtube.com" ||
    u.username ||
    u.password ||
    u.hash
  )
    throw Error("Invalid video request");
  const channel = /^\/@[\w.-]{2,30}\/(videos|search)$/.exec(u.pathname);
  const key =
    u.pathname === "/results"
      ? "search_query"
      : channel?.[1] === "search"
        ? "query"
        : null;
  if (
    key
      ? !u.searchParams.get(key) || u.searchParams.size !== 1
      : !channel || u.search
  )
    throw Error("Unsupported video page");
  return u;
}

export async function select(page, pick, timeout = 7500) {
  const result = await page.waitForFunction(
    (position) => {
      const ids = new Set();
      for (const item of document.querySelectorAll(
        "ytd-video-renderer, ytd-rich-grid-media, ytd-rich-item-renderer, yt-lockup-view-model",
      )) {
        if (
          item.closest(
            "ytd-ad-slot-renderer,ytd-promoted-video-renderer,ytd-reel-shelf-renderer,ytd-playlist-renderer",
          ) ||
          item.querySelector(
            "ytd-ad-slot-renderer,ytd-promoted-video-renderer,ytd-display-ad-renderer",
          )
        )
          continue;
        const link = item.querySelector(
          'a[href^="/watch?"],a[href^="https://www.youtube.com/watch?"]',
        );
        if (!link) continue;
        const dest = new URL(link.href);
        const id = dest.searchParams.get("v");
        if (
          dest.origin !== "https://www.youtube.com" ||
          dest.pathname !== "/watch" ||
          !id ||
          !/^[\w-]{11}$/.test(id)
        )
          continue;
        ids.add(id);
        if (ids.size === position) return id;
      }
      return false;
    },
    pick,
    { timeout, polling: 250 },
  );
  return result.jsonValue();
}

async function channelTarget(page, step, target) {
  if (
    target.pathname !== "/results" ||
    target.searchParams.get("search_query") !== step.channel ||
    (step.topic && (typeof step.topic !== "string" || step.topic.length > 240))
  )
    throw Error("Invalid channel request");
  const result = await page.waitForFunction(
    (name) => {
      const norm = (s) =>
        s
          .normalize("NFKC")
          .toLowerCase()
          .replace(/[^\p{L}\p{N}]/gu, "");
      const matches = new Set();
      for (const card of document.querySelectorAll("ytd-channel-renderer")) {
        if (card.closest("ytd-ad-slot-renderer,ytd-promoted-video-renderer"))
          continue;
        const title =
          card.querySelector("#channel-title,#text")?.textContent || "";
        const path = card
          .querySelector('a[href^="/@"]')
          ?.getAttribute("href")
          ?.split("/")[1];
        if (
          path &&
          /^@[\w.-]{2,30}$/.test(path) &&
          (norm(title) === norm(name) || norm(path) === norm(name))
        )
          matches.add(path);
      }
      return matches.size === 1 ? [...matches][0] : false;
    },
    step.channel,
    { timeout: 4500 },
  );
  const handle = await result.jsonValue();
  const url = new URL(
    "https://www.youtube.com/" + handle + (step.topic ? "/search" : "/videos"),
  );
  if (step.topic) url.searchParams.set("query", step.topic);
  return validate({ ...step, url: url.href });
}

export async function lookup(step) {
  const target = validate(step);
  const browser = await chromium.launch({
    executablePath: paths[step.app],
    headless: true,
    chromiumSandbox: true,
    timeout: 5000,
  });
  try {
    const page = await browser.newPage({ serviceWorkers: "block" });
    await page.route("**/*", (route) => {
      const request = route.request(),
        u = new URL(request.url());
      const allowed =
        u.protocol === "https:" &&
        !u.port &&
        (u.hostname === "www.youtube.com" ||
          (!request.isNavigationRequest() && u.hostname === "i.ytimg.com"));
      if (
        !allowed ||
        ["media", "image", "font"].includes(request.resourceType())
      )
        return route.abort();
      return route.continue();
    });
    await page.goto(target.href, {
      waitUntil: "domcontentloaded",
      timeout: 8000,
    });
    if (new URL(page.url()).pathname !== target.pathname)
      throw Error("Unexpected destination");
    if (step.channel) {
      const channel = await channelTarget(page, step, target);
      await page.goto(channel.href, {
        waitUntil: "domcontentloaded",
        timeout: 6500,
      });
      if (new URL(page.url()).pathname !== channel.pathname)
        throw Error("Channel mismatch");
    }
    return { id: await select(page, step.pick) };
  } finally {
    await browser.close();
  }
}

if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(process.argv[1]).href
) {
  try {
    let input = "";
    process.stdin.setEncoding("utf8");
    for await (const chunk of process.stdin) {
      input += chunk;
      if (input.length > 4096) throw Error("Input limit");
    }
    console.log(JSON.stringify(await lookup(JSON.parse(input))));
  } catch {
    process.exitCode = 1;
  }
}
