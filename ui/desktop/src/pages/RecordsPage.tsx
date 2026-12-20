import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { StitchLayout } from "../components/StitchLayout";
import { AIAccountWorkbench } from "../components/ai-accounts/AIAccountWorkbench";
import { api, type AIAccountView } from "../api";

/** First-level route. Mounts the existing run-records panel until that page is restyled. */
export function RecordsPage() {
  const navigate = useNavigate();
  const [accounts, setAccounts] = useState<AIAccountView[]>([]);

  useEffect(() => {
    void api
      .aiAccounts()
      .then((res) => setAccounts(Array.isArray(res.accounts) ? res.accounts : []))
      .catch(() => setAccounts([]));
  }, []);

  return (
    <StitchLayout icon="history" title="运行记录" subtitle="本地预检、拦截与启动记录。不含凭据、邮箱、完整 IP 或本地路径。">
      <AIAccountWorkbench
        mode="records"
        actions={{
          accounts,
          busyById: {},
          onView: () => navigate("/ai-accounts"),
          onLaunch: () => navigate("/ai-accounts"),
          onCheckCompat: () => navigate("/clients"),
          onBind: () => navigate("/ai-accounts"),
          onBlocked: () => navigate("/ai-accounts"),
        }}
      />
    </StitchLayout>
  );
}
