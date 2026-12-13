import { useEffect } from 'react';

/**
 * Runs load once on mount and whenever load's identity changes (token, id).
 * The load function owns the network fetch and its resulting state, which the
 * set-state-in-effect rule would otherwise flag at every call site.
 */
export function useMountLoad(load: () => Promise<void>) {
  useEffect(() => { void load(); }, [load]);
}

export default useMountLoad;
