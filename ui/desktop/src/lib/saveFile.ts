type WailsFileSaver = {
  SaveAuditReport(filename: string, markdown: string): Promise<string>;
};

declare global {
  interface Window {
    go?: { desktop?: { FileSaver?: Partial<WailsFileSaver> } };
  }
}

export type SaveResult = { kind: "saved"; path: string } | { kind: "canceled" } | { kind: "downloaded" };

function wailsFileSaver(): WailsFileSaver | null {
  const saver = window.go?.desktop?.FileSaver;
  return saver && typeof saver.SaveAuditReport === "function" ? (saver as WailsFileSaver) : null;
}

function blobDownload(filename: string, markdown: string) {
  const blob = new Blob([markdown], { type: "text/markdown;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 0);
}

/**
 * Saves a Markdown report: native save dialog in the Wails desktop window
 * (anchor downloads are ignored by the WebView), blob download in `proxyctl serve`.
 */
export async function saveMarkdownFile(filename: string, markdown: string): Promise<SaveResult> {
  const name = filename || "proxyctl-audit.md";
  const saver = wailsFileSaver();
  if (saver) {
    const path = await saver.SaveAuditReport(name, markdown);
    return path ? { kind: "saved", path } : { kind: "canceled" };
  }
  blobDownload(name, markdown);
  return { kind: "downloaded" };
}
