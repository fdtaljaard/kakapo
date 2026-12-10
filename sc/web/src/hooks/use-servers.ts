import { api, type Server } from "@/api"
import { useAsync, type Async } from "@/hooks/use-async"

export type ServersLoad = Async<Server[]>

// The registered servers from GET /api/servers, read on mount and on reload().
export function useServers() {
  const { load, reload } = useAsync(() => api.listServers(), [])
  return { load, reload }
}
