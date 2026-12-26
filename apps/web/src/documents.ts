/// <reference types="vite/client" />
export type Attachment = { name: string; pages: string[] };
export const extensions =
  ".pdf,.docx,.txt,.md,.markdown,.csv,.json,.yaml,.yml,.toml,.xml,.html,.css,.scss,.sql,.py,.js,.jsx,.ts,.tsx,.java,.c,.cpp,.h,.hpp,.cs,.go,.rs,.rb,.php,.kt,.swift,.sh,.ps1,.log,.rst";
const bytes = (s: string) => new TextEncoder().encode(s).length;

async function pdf(data: Uint8Array) {
  const parser = await import("pdfjs-dist");
  const url = await import("pdfjs-dist/build/pdf.worker.min.mjs?url");
  parser.GlobalWorkerOptions.workerSrc = url.default;
  const loading = parser.getDocument({
    data,
    isEvalSupported: false,
    useWorkerFetch: false,
    disableFontFace: true,
    stopAtErrors: true,
  });
  const timer = window.setTimeout(() => void loading.destroy(), 30000);
  try {
    const doc = await loading.promise;
    if (doc.numPages > 200)
      throw Error("PDFs can have up to 200 pages. Upload a smaller section.");
    const pages: string[] = [];
    let total = 0;
    for (let n = 1; n <= doc.numPages; n++) {
      const page = await doc.getPage(n);
      const content = await page.getTextContent();
      const text = content.items
        .map((item) =>
          "str" in item ? item.str + (item.hasEOL ? "\n" : " ") : "",
        )
        .join("")
        .trim();
      total += bytes(text);
      if (total > 300000)
        throw Error("Too much text. Upload a smaller section.");
      pages.push(text);
      page.cleanup();
    }
    return pages;
  } catch (e) {
    if (e instanceof Error && e.name === "PasswordException")
      throw Error("Remove the PDF password before attaching it.");
    if (e instanceof Error && /^(PDFs can|Too much)/.test(e.message)) throw e;
    throw Error(
      "Could not read this PDF. Try exporting a text-based PDF again.",
    );
  } finally {
    clearTimeout(timer);
    await loading.destroy();
  }
}

async function docx(data: Uint8Array) {
  const { unzipSync } = await import("fflate");
  const target = "word/document.xml";
  const xml = unzipSync(data, {
    filter: (f) => f.name === target && f.originalSize <= 4_000_000,
  })[target];
  if (!xml || xml.length > 4_000_000)
    throw Error("Invalid or oversized DOCX. Try exporting it as PDF.");
  const source = new TextDecoder("utf-8", { fatal: true }).decode(xml);
  if (/<!DOCTYPE|<!ENTITY/i.test(source))
    throw Error("Unsupported XML in Word file.");
  const doc = new DOMParser().parseFromString(source, "application/xml");
  if (doc.querySelector("parsererror"))
    throw Error("Cannot parse Word document.");
  return [
    Array.from(doc.getElementsByTagNameNS("*", "p"), (p) =>
      Array.from(p.getElementsByTagNameNS("*", "t"), (t) => t.textContent).join(
        "",
      ),
    ).join("\n"),
  ];
}

export async function extract(files: File[], current: Attachment[]) {
  if (files.length + current.length > 3)
    throw Error("Attach up to three files at once.");
  const result = [...current];
  let total = current.reduce((n, f) => n + bytes(f.pages.join("")), 0);
  for (const file of files) {
    const name = file.name,
      ext = name.slice(name.lastIndexOf(".")).toLowerCase();
    if (
      !extensions.split(",").includes(ext) ||
      bytes(name) > 180 ||
      /[/\\\x00-\x1f]/.test(name)
    )
      throw Error(
        "Choose PDF, DOCX, text, Markdown, data or source code files with short filenames.",
      );
    if (result.some((f) => f.name.toLowerCase() === name.toLowerCase()))
      throw Error("Choose files with different names.");
    if (file.size > 10 * 1024 * 1024)
      throw Error("Each file must be 10 MB or smaller.");
    const data = new Uint8Array(await file.arrayBuffer());
    let pages: string[];
    if (ext === ".pdf") pages = await pdf(data);
    else if (ext === ".docx") pages = await docx(data);
    else {
      try {
        pages = [new TextDecoder("utf-8", { fatal: true }).decode(data)];
      } catch {
        throw Error("Save text and code as UTF-8 before attaching.");
      }
    }
    if (!pages.some((p) => p.trim()))
      throw Error("No readable text. Scanned pages need OCR before upload.");
    if (pages.some((p) => p.includes("\x00")))
      throw Error("Binary files are unsupported.");
    total += bytes(pages.join(""));
    if (total > 300000)
      throw Error(
        "Extracted text exceeds 300 KB. Choose fewer files or a smaller section.",
      );
    result.push({ name, pages });
  }
  return result;
}
