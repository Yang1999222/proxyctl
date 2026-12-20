import { StitchLayout } from "../components/StitchLayout";
import { ClientManagementPanel } from "../components/ai-accounts/ClientManagementPanel";

/** First-level route. Restyle belongs to the clients page worker; this mounts the existing panel. */
export function ClientsPage() {
  return (
    <StitchLayout icon="desktop_windows" title="客户端管理" subtitle="检查本机客户端安装情况。不展示本地路径，也不收集邮箱、密码或令牌。">
      <ClientManagementPanel />
    </StitchLayout>
  );
}
