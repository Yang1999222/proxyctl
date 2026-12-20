import { Navigate, Route, Routes } from "react-router-dom";
import { AppShell } from "./components/AppShell";
import { HomePage } from "./pages/HomePage";
import { NodesWorkspace } from "./pages/NodesWorkspace";
import { SourcesPage } from "./pages/SourcesPage";
import { RoutesPage } from "./pages/RoutesPage";
import { ProfilesPage } from "./pages/ProfilesPage";
import { AIAccountsPage } from "./pages/AIAccountsPage";
import { ConnectionsPage } from "./pages/ConnectionsPage";
import { DiagnosticsPage } from "./pages/DiagnosticsPage";
import { HistoryPage } from "./pages/HistoryPage";
import { ResidentialSlotsPage } from "./pages/ResidentialSlotsPage";
import { SpeedtestPage } from "./pages/SpeedtestPage";
import { RulesDnsPage } from "./pages/RulesDnsPage";
import { AboutPage } from "./pages/AboutPage";
import { AppearancePage } from "./pages/AppearancePage";
import { ClientsPage } from "./pages/ClientsPage";
import { CredentialsPage } from "./pages/CredentialsPage";
import { RecordsPage } from "./pages/RecordsPage";
import { AdvancedOnly } from "./lib/advanced";

export default function App() {
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route path="/" element={<Navigate to="/workbench" replace />} />
        <Route path="/workbench" element={<HomePage />} />
        <Route path="/overview" element={<HomePage />} />
        <Route
          path="/residential"
          element={
            <AdvancedOnly title="住宅槽">
              <ResidentialSlotsPage />
            </AdvancedOnly>
          }
        />
        <Route path="/sources" element={<SourcesPage />} />
        <Route path="/nodes" element={<NodesWorkspace />} />
        <Route path="/speedtest" element={<SpeedtestPage />} />
        <Route path="/routes" element={<RoutesPage />} />
        <Route path="/profiles" element={<ProfilesPage />} />
        <Route path="/ai-accounts" element={<AIAccountsPage />} />
        <Route path="/clients" element={<ClientsPage />} />
        <Route path="/credentials" element={<CredentialsPage />} />
        <Route path="/records" element={<RecordsPage />} />
        <Route path="/connections" element={<ConnectionsPage />} />
        <Route path="/diagnostics" element={<DiagnosticsPage />} />
        <Route path="/rules-dns" element={<RulesDnsPage />} />
        <Route path="/appearance" element={<AppearancePage />} />
        <Route path="/history" element={<HistoryPage />} />
        <Route path="/about" element={<AboutPage />} />
      </Route>
    </Routes>
  );
}