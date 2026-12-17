import { useCallback, useMemo } from 'react';
import { useQueries, useQuery, useQueryClient } from '@tanstack/react-query';
import * as instancesApi from '@/services/api/instances';
import type { Instance, InstanceOverview } from '@/types/instance';
import queryClient from '@/lib/queryClient';

export const instanceKeys = {
  list: ['instances'] as const,
  detail: (id: string) => ['instance', id] as const,
  overview: (id: string) => ['instance-overview', id] as const,
};

export interface UseInstancesOptions {
  /**
   * Fetch the per-instance overviews (profile picture, contact and message
   * counts, health summary). They are one request per connected instance, so
   * only pages that actually render them should opt in; other pages poll the
   * list without triggering that N+1 fan-out.
   */
  withOverviews?: boolean;
}

// Instances change often (connect/disconnect, pairing) — poll centrally here so
// no page needs its own interval.
const POLL_MS = 30_000;
const EMPTY: Instance[] = [];
const EMPTY_OVERVIEWS: Record<string, InstanceOverview> = {};

/**
 * The instances list, and optionally each connected instance's overview, from
 * the shared query cache. Pass `pollMs` to change how often the list refreshes,
 * or 0 to stop.
 */
export function useInstances(
  pollMs = POLL_MS,
  { withOverviews = false }: UseInstancesOptions = {}
) {
  const qc = useQueryClient();

  const list = useQuery<Instance[], Error>({
    queryKey: instanceKeys.list,
    queryFn: instancesApi.fetchInstances,
    refetchInterval: pollMs > 0 ? pollMs : false,
  });
  const instances = list.data ?? EMPTY;

  const connected = useMemo(
    () => instances.filter((i) => i.connected),
    [instances]
  );

  const overviewResults = useQueries({
    queries: withOverviews
      ? connected.map((i) => ({
          queryKey: instanceKeys.overview(i.id),
          queryFn: () => instancesApi.fetchInstanceOverview(i.id),
          staleTime: 60_000,
          retry: 0,
        }))
      : [],
  });

  const overviews = useMemo(() => {
    if (!withOverviews) return EMPTY_OVERVIEWS;
    const out: Record<string, InstanceOverview> = {};
    connected.forEach((instance, index) => {
      const data = overviewResults[index]?.data;
      if (data) out[instance.id] = data;
    });
    return out;
  }, [withOverviews, connected, overviewResults]);

  const fetchInstances = useCallback(
    async () => {
      await qc.refetchQueries({ queryKey: instanceKeys.list, type: 'active' });
    },
    [qc]
  );

  // Manual refresh: keep the list on screen and spin the button long enough to
  // be perceptible (matches the previous behaviour).
  const refreshInstances = useCallback(async () => {
    const startedAt = Date.now();
    await qc.refetchQueries({ queryKey: instanceKeys.list, type: 'active' });
    const elapsed = Date.now() - startedAt;
    if (elapsed < 500) {
      await new Promise((resolve) => setTimeout(resolve, 500 - elapsed));
    }
  }, [qc]);

  const addInstance = useCallback(
    (instance: Instance) => {
      qc.setQueryData<Instance[]>(instanceKeys.list, (old) =>
        old ? [...old, instance] : [instance]
      );
    },
    [qc]
  );

  const updateInstance = useCallback(
    (instanceName: string, updates: Partial<Instance>) => {
      qc.setQueryData<Instance[]>(instanceKeys.list, (old) =>
        old?.map((i) =>
          i.instanceName === instanceName ? { ...i, ...updates } : i
        )
      );
    },
    [qc]
  );

  const removeInstance = useCallback(
    (instanceName: string) => {
      qc.setQueryData<Instance[]>(instanceKeys.list, (old) =>
        old?.filter((i) => i.instanceName !== instanceName)
      );
    },
    [qc]
  );

  return {
    instances,
    isLoading: list.isLoading,
    isRefreshing: list.isFetching && !list.isLoading,
    error: list.error ? list.error.message : null,
    overviews,
    fetchInstances,
    refreshInstances,
    addInstance,
    updateInstance,
    removeInstance,
  };
}

/** Optimistically patch one instance in the cache (usable outside components). */
export function updateInstanceInCache(
  instanceName: string,
  updates: Partial<Instance>
): void {
  queryClient.setQueryData<Instance[]>(instanceKeys.list, (old) =>
    old?.map((i) => (i.instanceName === instanceName ? { ...i, ...updates } : i))
  );
}

/** Force a refetch of the instances list from anywhere. */
export function invalidateInstances(): Promise<unknown> {
  return queryClient.invalidateQueries({ queryKey: instanceKeys.list });
}

export default useInstances;
