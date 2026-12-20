import { StitchLayout } from "../components/StitchLayout";
import { ClientManagementPanel } from "../components/ai-accounts/ClientManagementPanel";

/** Standalone client management page for the /clients shell route. */
export function ClientsPage() {
  return (
    <StitchLayout icon="devices" title="客户端管理">
      <ClientManagementPanel />
    </StitchLayout>
  );
}
