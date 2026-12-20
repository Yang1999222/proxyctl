import { useCallback, useState } from "react";
import { Outlet, useLocation } from "react-router-dom";
import { Sidebar } from "./Sidebar";
import { HelpModal, useHelpHotkey } from "./HelpModal";
import { AdvancedProvider } from "../lib/advanced";

export function AppShell() {
  const [helpOpen, setHelpOpen] = useState(false);
  const { pathname } = useLocation();
  const isFullWidth = pathname === "/routes" || pathname.startsWith("/routes/");
  const openHelp = useCallback(() => setHelpOpen(true), []);
  const closeHelp = useCallback(() => setHelpOpen(false), []);
  useHelpHotkey(openHelp);

  return (
    <AdvancedProvider>
      <div className="min-h-screen bg-background text-on-surface selection:bg-secondary-container selection:text-on-surface">
        <Sidebar />
        <button
          type="button"
          className="pc-btn pc-btn-secondary fixed bottom-4 right-4 z-30 h-9 w-9 rounded-full p-0 shadow-sm"
          title="小白向导 (?)"
          aria-label="打开小白向导"
          onClick={openHelp}
        >
          ?
        </button>
        <HelpModal open={helpOpen} onClose={closeHelp} />
        <main className="pc-main min-h-screen bg-background">
          {isFullWidth ? (
            <div className="min-h-screen w-full">
              <Outlet />
            </div>
          ) : (
            <div className="pc-page">
              <Outlet />
            </div>
          )}
        </main>
      </div>
    </AdvancedProvider>
  );
}
