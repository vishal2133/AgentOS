import { chromium } from "playwright-core";
import { paths } from "./youtube.mjs";
import { pathToFileURL } from "node:url";
const stores = ["www.amazon.in", "www.flipkart.com"];
async function lookup(browser, index, query) {
  const page = await browser.newPage({
    serviceWorkers: "block",
    locale: "en-IN",
  });
  try {
    const host = stores[index];
    const url =
      "https://" +
      host +
      (index ? "/search?q=" : "/s?k=") +
      encodeURIComponent(query);
    await page.route("**/*", (r) => {
      const u = new URL(r.request().url());
      return u.protocol === "https:" &&
        u.hostname === host &&
        ["document", "script", "xhr", "fetch"].includes(
          r.request().resourceType(),
        ) &&
        r.request().method() === "GET"
        ? r.continue()
        : r.abort();
    });
    await page.goto(url, { timeout: 15000, waitUntil: "domcontentloaded" });
    const selector = index
      ? "[data-id]"
      : '[data-component-type="s-search-result"]';
    await page.waitForSelector(selector, { timeout: 4000, state: "attached" });
    return await page.locator(selector).evaluateAll(
      (cards, flip) =>
        cards.slice(0, 40).flatMap((card) => {
          if (/sponsored/i.test(card.innerText)) return [];
          const title = flip
            ? card.querySelector("a[title]")?.title ||
              card.querySelector("img[alt]")?.alt
            : Array.from(card.querySelectorAll("h2"))
                .map((h) => h.textContent)
                .join(" ");
          const price = flip
            ? Array.from(card.querySelectorAll("div,span")).find(
                (e) =>
                  !e.children.length &&
                  /^₹[\d,]+$/.test(e.textContent.trim()) &&
                  getComputedStyle(e).textDecorationLine !== "line-through",
              )?.textContent
            : card.querySelector(".a-price:not(.a-text-price) .a-price-whole")
                ?.textContent;
          const digits = price?.trim().replace(/[₹,]/g, "").replace(/\.$/, "");
          return title && /^\d{1,8}$/.test(digits)
            ? [{ title: title.trim().slice(0, 180), price: Number(digits) }]
            : [];
        }),
      index,
    );
  } finally {
    await page.close();
  }
}
if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(process.argv[1]).href
) {
  let input = "";
  for await (const chunk of process.stdin) input += chunk;
  const query = JSON.parse(input);
  if (typeof query !== "string" || !/^[a-z0-9][a-z0-9 .+-]{1,79}$/i.test(query))
    throw Error("Invalid item");
  const browser = await chromium.launch({
    executablePath: paths.Brave,
    headless: true,
    timeout: 8000,
  });
  try {
    console.log(
      JSON.stringify(
        await Promise.all(
          stores.map((_, i) => lookup(browser, i, query).catch(() => [])),
        ),
      ),
    );
  } finally {
    await browser.close();
  }
}
