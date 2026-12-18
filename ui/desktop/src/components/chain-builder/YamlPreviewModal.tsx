import { useEffect, useState } from "react";

type YamlPreviewModalProps = {
  open: boolean;
  yaml: string;
  onClose: () => void;
};

export function YamlPreviewModal({ open, yaml, onClose }: YamlPreviewModalProps) {
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!open) {
      setCopied(false);
      return;
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, onClose]);

  if (!open) return null;

  async function handleCopy() {
    try {
      await navigator.clipboard.writeText(yaml);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      /* clipboard may be unavailable in restricted contexts */
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-on-surface/25 p-4 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="yaml-preview-title"
      onClick={onClose}
    >
      <div
        className="flex max-h-[85vh] w-full max-w-2xl flex-col rounded-xl border border-outline-variant bg-surface-container-lowest p-5 shadow-lg"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="mb-3 flex items-center justify-between gap-3">
          <div>
            <h3 id="yaml-preview-title" className="font-title-lg text-title-lg text-on-surface">
              完整 YAML 预览
            </h3>
            <p className="mt-0.5 font-label-sm text-label-sm text-on-surface-variant">
              仅展示脱敏后的结构化配置片段（已隐藏密码、UUID 与订阅密钥）
            </p>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => void handleCopy()}
              className="inline-flex items-center gap-1 rounded-lg border border-outline-variant bg-surface-container-lowest px-2.5 py-1 font-label-md text-label-md text-on-surface-variant transition-colors hover:bg-surface-container-low hover:text-on-surface"
            >
              {copied ? (
                <span className="font-medium text-secondary">已复制 ✓</span>
              ) : (
                <>
                  <span className="material-symbols-outlined text-[14px]">content_copy</span>
                  <span>复制</span>
                </>
              )}
            </button>
            <button
              type="button"
              onClick={onClose}
              aria-label="关闭 YAML 预览"
              className="rounded-lg p-1 text-on-surface-variant transition-colors hover:bg-surface-container-low hover:text-on-surface"
            >
              <span className="material-symbols-outlined text-[20px]">close</span>
            </button>
          </div>
        </div>
        <pre className="flex-1 overflow-auto rounded-lg border border-outline-variant bg-surface-container-low p-3.5 font-mono-sm text-mono-sm leading-relaxed text-on-surface">
          <code>{yaml}</code>
        </pre>
      </div>
    </div>
  );
}
