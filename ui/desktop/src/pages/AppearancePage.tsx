import { useTheme } from "../theme/ThemeProvider";
import type { AppearanceMode } from "../theme/tokens";

const MODES: { id: AppearanceMode; label: string; icon: string }[] = [
  { id: "system", label: "跟随系统", icon: "desktop_windows" },
  { id: "light", label: "浅色", icon: "light_mode" },
  { id: "dark", label: "深色", icon: "dark_mode" },
];

/** Notion charcoal used as the product primary; this page does not offer a picker. */
const CHARCOAL = "#37352f";

export function AppearancePage() {
  const { appearance, setAppearance } = useTheme();

  return (
    <div>
      <header className="mb-8 border-b border-outline-variant pb-6">
        <h1 className="font-headline-lg text-headline-lg text-on-surface">外观与配色</h1>
        <p className="mt-2 font-body-sm text-body-sm text-on-surface-variant">界面主题与显示偏好设置</p>
      </header>

      <section className="mb-8">
        <h2 className="mb-3 font-headline-sm text-headline-sm text-on-surface">主题模式</h2>
        <div className="rounded-xl border border-outline-variant bg-surface-container-lowest p-4">
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3" role="radiogroup" aria-label="主题模式">
            {MODES.map((mode) => {
              const selected = appearance === mode.id;
              return (
                <button
                  key={mode.id}
                  type="button"
                  role="radio"
                  aria-checked={selected}
                  className={[
                    "flex items-center gap-2 rounded-lg border px-3 py-2.5 text-left transition-colors",
                    selected
                      ? "border-primary bg-surface-container-lowest text-on-surface"
                      : "border-outline-variant bg-surface-container-lowest text-on-surface-variant hover:bg-surface-container",
                  ].join(" ")}
                  onClick={() => setAppearance(mode.id)}
                >
                  <span className="material-symbols-outlined text-[18px]">{mode.icon}</span>
                  <span className="flex-1 font-body-md text-body-md">{mode.label}</span>
                  {selected ? (
                    <span className="material-symbols-outlined text-[18px] text-on-surface" aria-hidden="true">
                      check_circle
                    </span>
                  ) : null}
                </button>
              );
            })}
          </div>
          <p className="mt-3 font-body-sm text-body-sm text-on-surface-variant">
            产品默认采用 Notion 浅色主题，提供高对比度与柔和的纸张质感阅读体验。
          </p>
        </div>
      </section>

      <section className="mb-8">
        <h2 className="mb-3 font-headline-sm text-headline-sm text-on-surface">主色调</h2>
        <div className="flex flex-wrap items-stretch overflow-hidden rounded-xl border border-outline-variant bg-surface-container-lowest">
          <div className="flex min-w-[8rem] items-center px-4 py-3 font-body-md text-body-md text-on-surface-variant">
            当前主色
          </div>
          <div className="flex flex-1 items-center gap-2 border-outline-variant px-4 py-3 sm:border-l">
            <span
              className="h-4 w-4 shrink-0 rounded-sm border border-outline"
              style={{ background: CHARCOAL }}
              aria-hidden="true"
            />
            <span className="font-body-md text-body-md text-on-surface">炭黑主色</span>
            <span className="font-mono-sm text-mono-sm text-on-surface-variant">{CHARCOAL}</span>
          </div>
        </div>
      </section>

      <p className="font-body-sm text-body-sm text-on-surface-variant">
        外观与配色偏好仅作用于本机桌面控制面显示。
      </p>
    </div>
  );
}
