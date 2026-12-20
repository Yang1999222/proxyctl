function ImpactRow({
  icon,
  tone,
  children,
}: {
  icon: string;
  tone: "neutral" | "danger";
  children: string;
}) {
  const box =
    tone === "danger"
      ? "border-danger/20 bg-danger/5 text-on-surface"
      : "border-outline-variant bg-surface-container-low text-on-surface";
  return (
    <div className={`flex items-start gap-2 rounded-lg border px-3 py-2.5 ${box}`}>
      <span
        className={[
          "material-symbols-outlined mt-0.5 shrink-0 text-[16px]",
          tone === "danger" ? "text-danger" : "text-on-surface-variant",
        ].join(" ")}
      >
        {icon}
      </span>
      <p className="font-body-sm text-body-sm">{children}</p>
    </div>
  );
}

export function ProfileImpactNotes() {
  return (
    <section className="mb-6 rounded-xl border border-outline-variant bg-surface-container-lowest p-5">
      <h2 className="font-label-md text-label-md text-on-surface">分级确认与影响说明</h2>
      <div className="mt-3 space-y-2">
        <ImpactRow icon="info" tone="neutral">
          出口变化提示：切换绑定链路或出口 IP 变化时，需重新执行「预检」确认连通性。
        </ImpactRow>
        <ImpactRow icon="restart_alt" tone="neutral">
          重置数据（二级确认）：将清空该环境的本地 Cookie、缓存与会话存储，但保留环境配置与链路绑定。
        </ImpactRow>
        <ImpactRow icon="delete" tone="danger">
          删除环境（高危确认）：将永久移除该隔离环境目录及全部本地数据，不可恢复。
        </ImpactRow>
      </div>
    </section>
  );
}
