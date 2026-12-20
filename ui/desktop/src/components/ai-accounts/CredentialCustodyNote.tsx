export const CREDENTIAL_CUSTODY_TITLE = "凭据保管";

export const CREDENTIAL_CUSTODY_NOTE =
  "登录状态由官方客户端或独立浏览器数据目录保管。本说明只读，proxyctl 不保存也不展示密码、令牌或邮箱，也不展示本地路径。";

export function CredentialCustodyNote({
  compact = false,
  headingId = "ai-account-custody-title",
}: {
  compact?: boolean;
  headingId?: string;
}) {
  if (compact) {
    return (
      <section
        className="rounded-lg border border-outline-variant bg-surface-container-low px-3 py-2"
        aria-labelledby={headingId}
      >
        <div className="flex items-start gap-2">
          <span className="material-symbols-outlined mt-0.5 text-[18px] text-secondary" aria-hidden="true">
            lock
          </span>
          <div>
            <h4 id={headingId} className="font-label-md text-label-md text-on-surface">
              {CREDENTIAL_CUSTODY_TITLE}
            </h4>
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">{CREDENTIAL_CUSTODY_NOTE}</p>
          </div>
        </div>
      </section>
    );
  }

  return (
    <section className="space-y-3" aria-labelledby={headingId}>
      <div className="rounded-xl border border-secondary/25 bg-secondary-container/20 px-4 py-3">
        <div className="flex items-start gap-2">
          <span className="material-symbols-outlined mt-0.5 text-[18px] text-secondary" aria-hidden="true">
            verified_user
          </span>
          <div>
            <h2 id={headingId} className="font-label-md text-label-md text-on-surface">
              核心保管边界
            </h2>
            <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">
              登录状态由官方客户端或独立浏览器数据目录保管。proxyctl 不读取、不存储密码、令牌（Token）或登录邮箱。
            </p>
          </div>
        </div>
      </div>

      <div className="divide-y divide-outline-variant rounded-xl border border-outline-variant bg-surface-container-lowest">
        <CustodyBlock
          icon="desktop_windows"
          title="官方客户端（如 Claude Desktop / Claude Code）"
          body="登录态与凭据完全由官方应用自身管理，proxyctl 仅负责网络环境与启动前预检。"
        />
        <CustodyBlock
          icon="language"
          title="独立浏览器（Chrome / Edge 隔离配置）"
          body="登录会话保存在各自隔离的浏览器用户数据目录中，互不串号；proxyctl 不读取 Cookie 或会话令牌。"
        />
        <CustodyBlock
          icon="shield"
          title="隐私与安全边界"
          body="界面不展示本地路径、不收集或展示登录邮箱、密码或任何密钥/Token，也不提供密码托管或自动填表单。"
        />
      </div>
    </section>
  );
}

function CustodyBlock({ icon, title, body }: { icon: string; title: string; body: string }) {
  return (
    <div className="flex items-start gap-3 px-4 py-3">
      <span className="material-symbols-outlined mt-0.5 text-[18px] text-on-surface-variant" aria-hidden="true">
        {icon}
      </span>
      <div>
        <h3 className="font-label-md text-label-md text-on-surface">{title}</h3>
        <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">{body}</p>
      </div>
    </div>
  );
}
