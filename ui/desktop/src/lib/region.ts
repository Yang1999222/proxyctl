const REGION_RULES: { key: string; label: string; re: RegExp }[] = [
  { key: "HK", label: "中国香港", re: /香港|hong\s*kong|\bhk\b/i },
  { key: "US", label: "美国", re: /美国|united states|\bus\b|salt lake|utah/i },
  { key: "JP", label: "日本", re: /日本|japan|\bjp\b|tokyo/i },
  { key: "TW", label: "中国台湾", re: /台湾|taiwan|\btw\b/i },
  { key: "SG", label: "新加坡", re: /新加坡|singapore|\bsg\b/i },
  { key: "KR", label: "韩国", re: /韩国|korea|\bkr\b|首尔/i },
  { key: "GB", label: "英国", re: /英国|united kingdom|\buk\b|\bgb\b|london/i },
  { key: "KH", label: "柬埔寨", re: /柬埔寨|cambodia|\bkh\b/i },
];

export function regionForNodeName(name: string): { key: string; label: string } {
  for (const r of REGION_RULES) {
    if (r.re.test(name)) return { key: r.key, label: r.label };
  }
  return { key: "OTHER", label: "其他" };
}

export { REGION_RULES };