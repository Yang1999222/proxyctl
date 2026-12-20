import { StitchLayout } from "../components/StitchLayout";
import { CredentialCustodyNote } from "../components/ai-accounts/CredentialCustodyNote";

/** First-level route. Read-only custody note; never a password vault. */
export function CredentialsPage() {
  return (
    <StitchLayout
      icon="lock"
      title="凭据管理"
      subtitle="登录状态由官方客户端或独立浏览器数据目录保管。本页不展示密码、令牌或邮箱。"
    >
      <CredentialCustodyNote />
    </StitchLayout>
  );
}
