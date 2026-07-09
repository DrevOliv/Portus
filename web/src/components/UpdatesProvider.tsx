import { createContext, useContext } from "react";
import type { ReactNode } from "react";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import type { UpdateAvailability } from "../lib/types";

interface UpdatesCtx {
  availability: UpdateAvailability | null;
  hasUpdate: boolean; // an app or system update is available
  refresh: () => void;
}

const UpdatesContext = createContext<UpdatesCtx>({
  availability: null,
  hasUpdate: false,
  refresh: () => {},
});

// UpdatesProvider polls the server's cached update availability (cheap — the
// daemon does the real checking in the background) and shares it with the nav
// badge, the homepage banner, and the Settings updates card.
export function UpdatesProvider({ children }: { children: ReactNode }) {
  const { data, refresh } = usePolling(api.updates.availability, 180_000); // every 3 min
  const hasUpdate = !!data && (data.app.available || data.system_count > 0);
  return (
    <UpdatesContext.Provider value={{ availability: data, hasUpdate, refresh }}>
      {children}
    </UpdatesContext.Provider>
  );
}

// eslint-disable-next-line react-refresh/only-export-components
export function useUpdates() {
  return useContext(UpdatesContext);
}
