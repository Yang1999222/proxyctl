#!/usr/bin/env python3
"""Patch local Stitch Notion HTML to match main React shell (v1.7 sidebar IA)."""
from __future__ import annotations

import re
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent / "ui" / "desktop" / "stitch"
NOTION = ROOT / "notion"
NOTION.mkdir(parents=True, exist_ok=True)

NAV_ORDER = [
    ("overview", "dashboard", "概览"),
    ("residential", "cottage", "住宅槽"),
    ("sources", "dns", "来源"),
    ("nodes", "hub", "节点"),
    ("speedtest", "speed", "测速"),
    ("routes", "route", "链路"),
    ("connections", "device_hub", "连接"),
    ("diagnostics", "stethoscope", "诊断"),
]

ACTIVE = "secondary"
INACTIVE = "text-on-surface-variant hover:bg-surface-container hover:text-on-surface"
ACTIVE_CLS = "bg-surface-container text-primary font-semibold"


def nav_html(active: str) -> str:
    lines = ['<nav aria-label="主导航" class="flex flex-col gap-0.5">']
    for key, icon, label in NAV_ORDER:
        if key == active:
            lines.append(
                f'<a class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-lg {ACTIVE_CLS} transition-colors duration-150" href="#">'
            )
        else:
            lines.append(
                f'<a class="flex items-center gap-2.5 px-2.5 py-1.5 rounded-lg {INACTIVE} transition-colors duration-150" href="#">'
            )
        lines.append(f'<span class="material-symbols-outlined text-[18px]">{icon}</span>')
        lines.append(f'<span class="font-body-md text-body-md">{label}</span>')
        lines.append("</a>")
    lines.append("</nav>")
    return "\n".join(lines)


def footer_html() -> str:
    return """<div class="space-y-1.5 px-2.5 pt-2">
<button type="button" class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface-variant hover:bg-surface-container hover:text-on-surface">
<span class="material-symbols-outlined text-[18px]">palette</span>外观与配色
</button>
<a class="flex items-center gap-2 rounded-lg px-2.5 py-1.5 font-body-sm text-body-sm text-on-surface-variant hover:bg-surface-container hover:text-on-surface" href="#">
<span class="material-symbols-outlined text-[16px]">history</span>更新记录
</a>
<div class="inline-flex items-center gap-1.5 rounded-full bg-surface-container px-2.5 py-1 font-label-md text-label-md text-outline">
<span class="h-1.5 w-1.5 rounded-full bg-outline"></span><span>已停止</span>
</div>
</div>"""


def patch_sidebar(html: str, active: str) -> str:
    html = re.sub(
        r"<nav aria-label=\"主导航\"[\s\S]*?</nav>",
        nav_html(active),
        html,
        count=1,
    )
    # Replace bottom block before closing aside inner div
    html = re.sub(
        r"<!-- Bottom Status Pill -->[\s\S]*?(?=</div>\s*</div>\s*</aside>)",
        footer_html(),
        html,
        count=1,
    )
    # nodes.html variant comment
    html = re.sub(
        r"<!-- Bottom Status Pill -->[\s\S]*?(?=</div>\s*</div>\s*</aside>)",
        footer_html(),
        html,
        count=1,
    )
    return html


def extract_main_between(html: str, start_marker: str) -> str:
    i = html.find(start_marker)
    if i < 0:
        return ""
    # find matching main close — crude: last </main> before body end
    j = html.rfind("</main>")
    if j < 0:
        return html[i:]
    return html[i : j + len("</main>")]


def shell(title: str, active: str, main: str) -> str:
    head = (ROOT / "overview.html").read_text(encoding="utf-8")
    head = re.sub(r"<title>.*?</title>", f"<title>proxyctl — {title}</title>", head, count=1)
    head_end = head.find("</head>") + len("</head>")
    head_part = head[:head_end]
    aside = head[head.find("<aside"): head.find("</aside>") + len("</aside>")]
    aside = patch_sidebar(aside, active)
    body_open = '<body class="bg-background text-on-surface font-body-md text-body-md antialiased selection:bg-secondary-container">'
    return f"{head_part}\n{body_open}\n{aside}\n{main}\n</body>\n</html>\n"


def main_content_overview() -> str:
    html = (ROOT / "overview.html").read_text(encoding="utf-8")
    return extract_main_between(html, "<!-- Main Content Canvas -->")


def main_content_nodes() -> str:
    html = (ROOT / "nodes.html").read_text(encoding="utf-8")
    m = extract_main_between(html, "<!-- Main Workspace")
    if not m:
        m = extract_main_between(html, "<main")
    # Simplify to single main column like app
    m = m.replace('class="ml-60 flex min-h-screen bg-surface"', 'class="ml-60 min-h-screen bg-background"')
    return m


def main_content_sources() -> str:
    html = (ROOT / "sources.html").read_text(encoding="utf-8")
    # drop modal overlay for cleaner stitch board
    html = re.sub(
        r"<!-- Subtle Semi-Transparent Backdrop[\s\S]*$",
        "",
        html,
    )
    return extract_main_between(html, "<!-- Main Content Area")


def main_content_routes() -> str:
    html = (ROOT / "routes.html").read_text(encoding="utf-8")
    return extract_main_between(html, "<!-- Main Content Area -->")


def main_content_connections() -> str:
    return """<main class="ml-60 min-h-screen bg-background">
<div class="max-w-3xl mx-auto px-12 py-14">
<header class="mb-8">
<div class="mb-2 text-on-surface-variant"><span class="material-symbols-outlined text-[28px]">device_hub</span></div>
<h1 class="font-headline-lg text-headline-lg">连接</h1>
<p class="mt-2 font-body-sm text-body-sm text-on-surface-variant">本机 mixed 端口、活动连接与 Chain Map（P3.1）。</p>
</header>
<section class="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5">
<h2 class="mb-2 font-headline-sm text-headline-sm">Chain Map</h2>
<p class="mb-3 font-body-sm text-body-sm text-on-surface-variant">dialer-proxy 路径 ↔ 活动连接 proxy 链</p>
<div class="rounded-lg border border-dashed border-outline-variant px-4 py-8 text-center font-body-sm text-body-sm text-outline">暂无活动连接</div>
</section>
<section class="rounded-xl border border-outline-variant bg-surface-container-low p-5">
<p class="font-body-md font-medium">混合端口</p>
<code class="mt-1 block font-mono-md">127.0.0.1:17890</code>
</section>
</div>
</main>"""


def main_content_residential() -> str:
    return """<main class="ml-60 min-h-screen bg-background">
<div class="max-w-3xl mx-auto px-12 py-14">
<header class="mb-6">
<div class="mb-2 text-on-surface-variant"><span class="material-symbols-outlined text-[28px]">cottage</span></div>
<h1 class="font-headline-lg text-headline-lg">住宅三槽</h1>
<p class="mt-2 font-body-sm text-body-sm text-on-surface-variant">GET/PUT <code class="font-mono-sm">/api/residential/slots</code> · <code class="font-mono-sm">sources.json</code>（0600）· <code class="font-mono-sm">revision</code> 乐观锁；GET 仅 <code class="font-mono-sm">endpoint_summary</code>（脱敏）。</p>
<p class="mt-2 font-label-md text-label-md text-outline">字段：<code class="font-mono-sm">active_slot</code> · <code class="font-mono-sm">slots[]</code>（index, label, is_dynamic, session_mode, country）</p>
</header>
<p class="mb-6 rounded-xl border border-dashed border-secondary/40 bg-secondary-container/30 px-4 py-2 font-body-sm text-body-sm text-on-surface-variant">compiler：dialer-proxy 跟随链路跳板（P5.2+）。<code class="font-mono-sm">rotate</code> API 跟进中。</p>
<div class="grid gap-4 md:grid-cols-3">
<article class="rounded-xl border border-secondary bg-surface-container-low p-4"><p class="font-body-md font-medium">Slot 1 · 美国静态</p><p class="mt-1 font-mono-sm text-mono-sm text-outline">socks5h://***@us-static.example:1080</p><span class="mt-2 inline-block rounded-full bg-secondary-container px-2 py-0.5 font-label-sm text-secondary">活跃 · active_slot=1</span><label class="mt-3 block font-label-md text-on-surface-variant">更新 URI<input class="mt-1 w-full rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-mono-sm" placeholder="socks5h://user:pass@host:port"/></label><button class="mt-2 w-full rounded-lg border border-outline-variant px-3 py-1.5 font-label-md">保存到槽位</button></article>
<article class="rounded-xl border border-outline-variant bg-surface-container-lowest p-4"><p class="font-body-md font-medium">Slot 2 · 英国静态</p><p class="mt-1 font-mono-sm text-outline">socks5h://***@uk-static.example:1080</p><button class="mt-3 rounded-lg border border-outline-variant px-2.5 py-1 font-label-md">激活</button></article>
<article class="rounded-xl border border-outline-variant bg-surface-container-lowest p-4"><p class="font-body-md font-medium">Slot 3 · 动态住宅</p><p class="font-label-md text-outline">JP · session_mode 轮换</p><select class="mt-2 w-full rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-body-sm"><option>JP</option><option>US</option></select><button class="mt-2 w-full rounded-lg bg-primary-container px-3 py-1.5 font-label-md">轮换会话</button><p class="mt-2 font-label-sm text-outline">POST …/rotate · P5.2+</p></article>
</div>
</div>
</main>"""


def main_content_speedtest() -> str:
    return """<main class="ml-60 min-h-screen bg-background">
<div class="max-w-3xl mx-auto px-12 py-14">
<header class="mb-6">
<div class="mb-2 text-on-surface-variant"><span class="material-symbols-outlined text-[28px]">speed</span></div>
<h1 class="font-headline-lg text-headline-lg">测速选跳板</h1>
<p class="mt-2 font-body-sm text-body-sm text-on-surface-variant">当前：<code class="font-mono-sm">/api/nodes/rank</code> + <code class="font-mono-sm">delay-batch</code>。完整 benchmark：<code class="font-mono-sm">POST /api/benchmark/relays</code> → 501 + schema。</p>
</header>
<div class="mb-4 flex flex-wrap gap-2"><span class="rounded-full bg-secondary px-3 py-1 font-label-md text-on-secondary">全部订阅</span><span class="rounded-full border border-outline-variant px-3 py-1 font-label-md">当前订阅</span><span class="rounded-full border border-outline-variant px-3 py-1 font-label-md">每源 3 节点</span></div>
<div class="mb-6 flex flex-wrap items-end gap-4"><label class="font-label-md text-on-surface-variant">住宅验证跳（<code class="font-mono-sm">GET /api/residential/slots</code>）<select class="mt-1 block min-w-[12rem] rounded-lg border border-outline-variant bg-surface px-2 py-1.5 font-body-sm"><option>Slot1 US 静态</option><option>Slot2 UK 静态</option><option>Slot3 JP 动态</option></select></label><button class="rounded-lg bg-secondary px-4 py-2 font-label-md text-on-secondary">开始测速</button></div>
<div class="overflow-x-auto rounded-xl border border-outline-variant"><table class="w-full min-w-[36rem] text-left font-body-sm"><thead class="border-b border-outline-variant bg-surface-container-low font-label-md text-on-surface-variant"><tr><th class="px-3 py-2">节点</th><th class="px-3 py-2">来源</th><th class="px-3 py-2">direct_delay_ms</th><th class="px-3 py-2">res_ok</th><th class="px-3 py-2">speed_mb_s</th></tr></thead><tbody><tr class="border-b border-outline-variant/60"><td class="px-3 py-2">—</td><td class="px-3 py-2">—</td><td class="px-3 py-2">—</td><td class="px-3 py-2">—</td><td class="px-3 py-2">—</td></tr></tbody></table></div>
</div>
</main>"""


def main_content_rules_dns() -> str:
    return """<main class="ml-60 min-h-screen bg-background">
<div class="max-w-3xl mx-auto px-12 py-14">
<header class="mb-4">
<div class="mb-2 text-on-surface-variant"><span class="material-symbols-outlined text-[28px]">tune</span></div>
<h1 class="font-headline-lg text-headline-lg">规则与 DNS（极速）</h1>
<p class="mt-2 font-body-sm text-body-sm text-on-surface-variant"><code class="font-mono-sm">dns_policy</code> · <code class="font-mono-sm">direct_domains</code> · <code class="font-mono-sm">route_domains</code>；生效 <code class="font-mono-sm">POST /api/diagnostics</code> + <code class="font-mono-sm">POST /api/apply</code>。</p>
<a class="font-label-md text-secondary underline" href="#">返回诊断</a>
</header>
<section class="sticky top-0 z-10 mb-6 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-outline-variant bg-surface/95 px-4 py-3 backdrop-blur">
<div><p class="font-body-md font-medium">应用规则 + DNS</p><p class="font-body-sm text-on-surface-variant">上次 reload — · 目标 ~0.3s（fast apply API 待办）</p></div>
<div class="flex items-center gap-2"><span class="rounded-full border border-secondary/50 bg-secondary-container px-2 py-0.5 font-label-sm text-secondary">0.x s 生效</span><button class="rounded-lg bg-secondary px-4 py-2 font-label-md text-on-secondary">一键生效</button></div>
</section>
<section class="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5"><h2 class="mb-3 font-headline-sm text-headline-sm">走住宅预设</h2><div class="flex flex-wrap gap-3"><span class="rounded-lg border border-secondary bg-secondary-container px-3 py-2 font-label-md text-secondary">Google</span><span class="rounded-lg border border-outline-variant px-3 py-2 font-label-md">Stripe</span><span class="rounded-lg border border-outline-variant px-3 py-2 font-label-md">Claude</span></div></section>
<div class="mb-6 grid gap-4 md:grid-cols-2"><section class="rounded-xl border border-outline-variant bg-surface-container-low p-4"><h2 class="mb-2 font-headline-sm">route_domains</h2><p class="mb-2 font-body-sm text-on-surface-variant">走 ROUTE / 住宅链</p><div class="min-h-[120px] rounded-lg border border-dashed border-outline-variant px-3 py-2 font-mono-sm text-outline">accounts.google.com</div></section><section class="rounded-xl border border-outline-variant bg-surface-container-low p-4"><h2 class="mb-2 font-headline-sm">direct_domains</h2><p class="mb-2 font-body-sm text-on-surface-variant">DOMAIN-SUFFIX → DIRECT</p><div class="min-h-[120px] rounded-lg border border-dashed border-outline-variant px-3 py-2 font-mono-sm text-outline">example.cn</div></section></div>
<section class="rounded-xl border border-outline-variant bg-surface-container-low p-5"><h2 class="mb-3 font-headline-sm">DNS 档位</h2><div class="grid gap-3 sm:grid-cols-2"><div class="rounded-xl border border-secondary bg-surface p-4"><p class="font-medium">系统默认</p><p class="font-body-sm text-on-surface-variant">跟随 OS resolver</p></div><div class="rounded-xl border border-outline-variant p-4"><p class="font-medium">Cloudflare DoH</p><p class="font-body-sm text-outline">1.1.1.1</p></div><div class="rounded-xl border border-outline-variant p-4"><p class="font-medium">Google DoH</p><p class="font-body-sm text-outline">8.8.8.8</p></div><div class="rounded-xl border border-outline-variant p-4"><p class="font-medium">关闭</p><p class="font-body-sm text-outline">P0 dns.enable=false</p></div></div><label class="mt-4 flex items-center gap-2 font-body-sm"><input type="checkbox" checked/> apply 后 flush 活动连接</label></section>
</div>
</main>"""


def main_content_diagnostics() -> str:
    return """<main class="ml-60 min-h-screen bg-background">
<div class="max-w-3xl mx-auto px-12 py-14">
<header class="mb-8">
<div class="mb-2 text-on-surface-variant"><span class="material-symbols-outlined text-[28px]">stethoscope</span></div>
<h1 class="font-headline-lg text-headline-lg">诊断</h1>
<p class="mt-2 font-body-sm text-body-sm text-on-surface-variant">极速刷新条 + 症状芯片 checkout / 站点 / IP / 隧道。</p>
</header>
<div class="flex flex-wrap gap-2 mb-4"><span class="rounded-lg border-secondary bg-secondary-container px-3 py-1 text-sm">结账失败</span><span class="rounded-lg border px-3 py-1 text-sm">站点不可达</span></div>
<section class="mb-6 rounded-xl border border-outline-variant bg-surface-container-low p-5 divide-y divide-outline-variant/60">
<div class="flex py-3 gap-4"><span class="w-28 text-body-sm text-outline">静态 IP</span><span class="font-body-md">开启 · 一致性提示</span></div>
<div class="flex py-3 gap-4"><span class="w-28 text-body-sm text-outline">DNS</span><span class="font-body-md">系统默认</span></div>
<div class="flex py-3 gap-4"><span class="w-28 text-body-sm text-outline">TUN</span><span class="font-body-md text-outline">本机未启用（Linux 占位）</span></div>
</section>
</div>
</main>"""


SCREENS = {
    "overview": ("概览", main_content_overview),
    "residential": ("住宅三槽", main_content_residential),
    "nodes": ("内置代理", main_content_nodes),
    "sources": ("来源", main_content_sources),
    "speedtest": ("测速选跳板", main_content_speedtest),
    "routes": ("命名链路", main_content_routes),
    "connections": ("连接", main_content_connections),
    "rules_dns": ("规则与 DNS（极速）", main_content_rules_dns),
    "diagnostics": ("诊断", main_content_diagnostics),
}

for key, (title, fn) in SCREENS.items():
    doc = shell(title, key, fn())
    out = NOTION / f"{key}.html"
    out.write_text(doc, encoding="utf-8")
    print(key, out, len(doc))