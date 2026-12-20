import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import { api } from "../api";

type AdvancedState = {
  enabled: boolean;
  loaded: boolean;
  setEnabled: (on: boolean) => Promise<void>;
};

const AdvancedContext = createContext<AdvancedState>({
  enabled: false,
  loaded: false,
  setEnabled: async () => {},
});

/** 「高级功能」开关（默认关闭），持久化在意图 store；PATCH /api/desktop/session 仍是写入路径。缺失或读取失败视为关闭。 */
export function AdvancedProvider({ children }: { children: ReactNode }) {
  const [enabled, setEnabledState] = useState(false);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    void api
      .desktopSession()
      .then((s) => setEnabledState(s.advanced_features === true))
      .catch(() => setEnabledState(false))
      .finally(() => setLoaded(true));
  }, []);

  const setEnabled = useCallback(async (on: boolean) => {
    const s = await api.patchDesktopSession({ advanced_features: on });
    setEnabledState(s.advanced_features === true);
  }, []);

  return (
    <AdvancedContext.Provider value={{ enabled, loaded, setEnabled }}>{children}</AdvancedContext.Provider>
  );
}

export function useAdvanced() {
  return useContext(AdvancedContext);
}

export function AdvancedOnly({ title, children }: { title: string; children: ReactNode }) {
  const { enabled, loaded } = useAdvanced();
  if (!loaded) return null;
  if (enabled) return <>{children}</>;
  return (
    <section className="rounded-xl border border-outline-variant bg-surface-container-low p-5">
      <h2 className="mb-2 font-headline-sm text-headline-sm">{title}属于高级功能</h2>
      <p className="mb-4 font-body-sm text-body-sm text-on-surface-variant">
        高级功能默认关闭，已保存的配置不会被删除。如需使用，请先在诊断页开启「高级功能」。
      </p>
      <Link
        to="/diagnostics"
        className="inline-flex rounded-lg border border-outline-variant px-3 py-1.5 font-label-md text-label-md hover:bg-surface-container-high"
      >
        前往诊断页
      </Link>
    </section>
  );
}
