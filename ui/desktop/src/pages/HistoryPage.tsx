import { useEffect, useState } from "react";
import { StitchLayout } from "../components/StitchLayout";

type ChangelogSection = {
  title: string;
  html: string;
};

/** Minimal markdown → HTML for changelog (headings, lists, code, hr). */
function mdToHtml(md: string): string {
  const esc = (s: string) =>
    s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
  const lines = md.split("\n");
  const out: string[] = [];
  let inUl = false;
  for (const line of lines) {
    if (line.startsWith("### ")) {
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
    } else if (line.startsWith("# ")) {
      continue;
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
  return s
    .replace(/`([^`]+)`/g, "<code>$1</code>")
    .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
}

/** Split changelog markdown on ## headings into version/date cards. */
function parseChangelog(md: string): ChangelogSection[] {
  const lines = md.replace(/\r\n/g, "\n").split("\n");
  const sections: { title: string; body: string[] }[] = [];
  let current: { title: string; body: string[] } | null = null;

  for (const line of lines) {
    if (line.startsWith("## ")) {
      if (current) sections.push(current);
      current = { title: line.slice(3).trim(), body: [] };
      continue;
    }
    if (current) current.body.push(line);
  }
  if (current) sections.push(current);

  return sections
    .filter((s) => s.title)
    .map((s) => ({
      title: s.title,
      html: mdToHtml(s.body.join("\n")),
    }));
}

export function HistoryPage() {
  const [sections, setSections] = useState<ChangelogSection[]>([]);
  const [err, setErr] = useState("");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    void fetch("/changelog.md")
      .then((r) => {
        if (!r.ok) throw new Error(String(r.status));
        return r.text();
      })
      .then((t) => {
        setSections(parseChangelog(t));
        setLoading(false);
      })
      .catch((e) => {
        setErr(e instanceof Error ? e.message : String(e));
        setLoading(false);
      });
  }, []);

  return (
    <div>
      <StitchLayout
        icon="history"
        title="更新记录"
        subtitle="这是桌面界面变更记录，不是网络访问历史。条目来自本地 changelog.md。"
      />
      {err && (
        <p className="rounded-xl border border-danger/40 px-3 py-2 font-body-sm text-danger">
          无法加载 changelog：{err}
        </p>
      )}
      {loading && !err && (
        <p className="font-body-sm text-on-surface-variant">加载更新记录…</p>
      )}
      {!loading && !err && sections.length === 0 && (
        <p className="font-body-sm text-on-surface-variant">暂无更新记录。</p>
      )}
      <div className="space-y-4">
        {sections.map((section, i) => (
          <article
            key={`${section.title}-${i}`}
            className="changelog-md rounded-xl border border-outline-variant bg-surface-container-low p-5"
          >
            <h2 className="font-title-md text-title-md text-on-surface">{section.title}</h2>
            {section.html ? (
              <div
                className="mt-3"
                dangerouslySetInnerHTML={{ __html: section.html }}
              />
            ) : (
              <p className="mt-3 font-body-sm text-on-surface-variant">本条没有更多说明。</p>
            )}
          </article>
        ))}
      </div>
    </div>
  );
}
