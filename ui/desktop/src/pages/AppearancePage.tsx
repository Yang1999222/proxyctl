import { StitchLayout } from "../components/StitchLayout";
import { AppearancePanel } from "../theme/AppearancePanel";

export function AppearancePage() {
  return (
    <StitchLayout
      icon="palette"
      title="外观与配色"
      subtitle="界面主题与显示偏好设置"
    >
      <section className="mb-8 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
        <AppearancePanel />
        <p className="mt-4 font-body-sm text-body-sm text-on-surface-variant">
          产品默认采用 Notion 浅色主题，提供高对比度与柔和的纸张质感阅读体验。主色沿用炭黑 #37352f。
        </p>
      </section>
      <p className="font-body-sm text-body-sm text-on-surface-variant">
        外观与配色偏好仅作用于本机桌面控制面显示。
      </p>
    </StitchLayout>
  );
}
