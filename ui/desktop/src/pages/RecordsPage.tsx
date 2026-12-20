import { StitchLayout } from "../components/StitchLayout";
import { RunRecordsPanel } from "../components/ai-accounts/RunRecordsPanel";

/** Standalone run records page for the /records shell route. */
export function RecordsPage() {
  return (
    <StitchLayout icon="history" title="运行记录">
      <RunRecordsPanel />
    </StitchLayout>
  );
}
