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
  const Heading = compact ? "h4" : "h2";
  return (
    <section
      className={
        compact
          ? "rounded-lg border border-outline-variant bg-surface-container-low px-3 py-2"
          : "rounded-xl border border-secondary/25 bg-secondary-container/20 px-4 py-3"
      }
      aria-labelledby={headingId}
    >
      <div className="flex items-start gap-2">
        <span className="material-symbols-outlined mt-0.5 text-[18px] text-secondary" aria-hidden="true">
          lock
        </span>
        <div>
          <Heading id={headingId} className="font-label-md text-label-md text-on-surface">
            {CREDENTIAL_CUSTODY_TITLE}
          </Heading>
          <p className="mt-1 font-body-sm text-body-sm text-on-surface-variant">{CREDENTIAL_CUSTODY_NOTE}</p>
        </div>
      </div>
    </section>
  );
}
