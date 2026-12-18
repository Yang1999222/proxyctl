import { useEffect, useState } from "react";
import { StitchLayout } from "../components/StitchLayout";

/** Minimal markdown → HTML for changelog (headings, lists, code, hr). */
function mdToHtml(md: string): string {
  const esc = (s: string) =>
    s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  const lines = md.split("\n");
  const out: string[] = [];
  let inUl = false;
  for (const line of lines) {
    if (line.startsWith("## ")) {
      if (inUl) {
        out.push("</ul>");
        inUl = false;
      }
      out.push(`<h2>${esc(line.slice(3))}</h2>`);
    } else if (line.startsWith("### ")) {
      if (inUl) {
        out.push("</ul>");
        inUl = false;
      }
      out.push(`<h3>${esc(line.slice(4))}</h3>`);
    } else if (line.trim() === "---") {
      if (inUl) {
        out.push("</ul>");
        inUl = false;
      }
      out.push("<hr />");
    } else if (line.startsWith("- ")) {
      if (!inUl) {
        out.push("<ul>");
        inUl = true;
      }
      out.push(`<li>${inlineMd(esc(line.slice(2)))}</li>`);
    } else if (line.trim() === "") {
      if (inUl) {
        out.push("</ul>");
        inUl = false;
      }
    } else {
      if (inUl) {
        out.push("</ul>");
        inUl = false;
      }
      out.push(`<p>${inlineMd(esc(line))}</p>`);
    }
  }
  if (inUl) out.push("</ul>");
  return out.join("\n");
}

function inlineMd(s: string): string {
  return s.replace(/`([^`]+)`/g, "<code>$1</code>");
}

export function HistoryPage() {
  const [html, setHtml] = useState("");
  const [err, setErr] = useState("");

  useEffect(() => {
    void fetch("/changelog.md")
      .then((r) => {
        if (!r.ok) throw new Error(String(r.status));
        return r.text();
      })
      .then((t) => setHtml(mdToHtml(t)))
      .catch((e) => setErr(e instanceof Error ? e.message : String(e)));
  }, []);

  return (
    <div>
      <StitchLayout
        icon="history"
        title="更新记录"
        subtitle="与仓库 docs/UI-CHANGELOG.md 同步；构建时复制到本页。"
      />
      {err && (
        <p className="rounded-xl border border-danger/40 px-3 py-2 font-body-sm text-danger">
          无法加载 changelog：{err}
        </p>
      )}
      {html && (
        <article
          className="changelog-md rounded-xl border border-outline-variant bg-surface-container-low p-6"
          dangerouslySetInnerHTML={{ __html: html }}
        />
      )}
    </div>
  );
}