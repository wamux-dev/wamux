import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useSearchParams } from 'react-router-dom';
import { Circle, Mic, MicOff, Phone, PhoneIncoming, PhoneOff, Square, Users, Video, VideoOff } from 'lucide-react';
import { toast } from 'sonner';

import { Alert, AlertTitle, Button, Input } from '@/components/ui';
import useAuth from '@/hooks/useAuth';
import useCallAudio from '@/hooks/useCallAudio';
import useCallVideo from '@/hooks/useCallVideo';
import useGroupVideo from '@/hooks/useGroupVideo';
import useInstances from '@/hooks/useInstances';
import { useI18n } from '@/i18n/I18nContext';
import * as callsApi from '@/services/api/calls';
import type { CallInfo } from '@/services/api/calls';
import { cn } from '@/utils/cn';
import '@/i18n/namespaces/calls';

const POLL_MS = 2000;
const KNOWN_STATES = new Set(['calling', 'ringing', 'connecting', 'active', 'ended']);

/** Phone-number JIDs read as the bare number; LID/group JIDs show as-is. */
function peerLabel(peer: string): string {
  const at = peer.indexOf('@');
  if (at > 0 && peer.slice(at) === '@s.whatsapp.net') {
    return peer.slice(0, at).split(':')[0].replace(/^\+/, '');
  }
  return peer;
}

function startedLabel(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? '' : d.toLocaleTimeString();
}

function Calls() {
  const { t } = useI18n();
  const { apiUrl } = useAuth();
  const { instances } = useInstances();
  const [searchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const videoRx = useCallVideo();
  const groupVideo = useGroupVideo();
  const audio = useCallAudio(apiUrl, {
    onVideoFrame: videoRx.feed,
    onKeyframeRequest: videoRx.requestKeyframe,
    onOrientation: videoRx.feedOrientation,
    onParticipantVideoFrame: groupVideo.feedParticipant,
  });
  const resetVideo = videoRx.reset;
  const resetGroupVideo = groupVideo.reset;
  useEffect(() => {
    if (audio.state === 'idle') {
      resetVideo();
      resetGroupVideo();
    }
  }, [audio.state, resetVideo, resetGroupVideo]);

  const connected = useMemo(() => instances.filter((i) => i.connected), [instances]);
  const requestedId = searchParams.get('instance') || '';
  const requested = instances.find((i) => i.id === requestedId);
  const [pickedId, setPickedId] = useState('');
  const instanceId = pickedId && instances.some((i) => i.id === pickedId && i.connected)
    ? pickedId
    : requested?.connected
      ? requestedId
      : (connected[0]?.id ?? '');
  const instance = instances.find((i) => i.id === instanceId);
  const token = instance?.apikey ?? '';

  const [number, setNumber] = useState('');
  const [video, setVideo] = useState(false);
  const [groupId, setGroupId] = useState('');
  const [recordingIds, setRecordingIds] = useState<Set<string>>(new Set());

  const callsQuery = useQuery<CallInfo[]>({
    queryKey: ['calls', instanceId],
    queryFn: () => callsApi.listActiveCalls(token),
    enabled: Boolean(token),
    refetchInterval: POLL_MS,
  });
  const calls = useMemo(() => callsQuery.data ?? [], [callsQuery.data]);

  // If the joined call disappears (peer hung up), drop the audio bridge.
  useEffect(() => {
    if (audio.callId && callsQuery.isSuccess && !calls.some((c) => c.callId === audio.callId)) {
      audio.leave();
    }
  }, [audio, calls, callsQuery.isSuccess]);

  const invalidate = () =>
    queryClient.invalidateQueries({ queryKey: ['calls', instanceId] });

  const onError = (err: unknown) => {
    toast.error(err instanceof Error ? err.message : t('common.error'));
  };

  const startMutation = useMutation({
    mutationFn: () => callsApi.startCall(token, number.trim(), video),
    onSuccess: () => {
      setNumber('');
      void invalidate();
    },
    onError,
  });
  const acceptMutation = useMutation({
    mutationFn: (callId: string) => callsApi.acceptCall(token, callId),
    onSuccess: async (_info, callId) => {
      void invalidate();
      await audio.join(token, callId);
    },
    onError,
  });
  const endMutation = useMutation({
    mutationFn: (callId: string) => callsApi.endCall(token, callId),
    onSuccess: (_v, callId) => {
      if (audio.callId === callId) audio.leave();
      void invalidate();
    },
    onError,
  });
  const rejectMutation = useMutation({
    mutationFn: (call: CallInfo) => callsApi.rejectCall(token, call.peer, call.callId),
    onSuccess: () => void invalidate(),
    onError,
  });
  const groupStartMutation = useMutation({
    mutationFn: () => callsApi.startGroupCall(token, { groupId: groupId.trim(), video }),
    onSuccess: () => {
      setGroupId('');
      void invalidate();
    },
    onError,
  });
  const startRecordMutation = useMutation({
    mutationFn: (callId: string) => callsApi.startRecording(token, callId),
    onSuccess: (_info, callId) => {
      setRecordingIds((prev) => new Set(prev).add(callId));
      toast.success(t('calls.recordingStarted'));
    },
    onError,
  });
  const stopRecordMutation = useMutation({
    mutationFn: (callId: string) => callsApi.stopRecording(token, callId),
    onSuccess: (_info, callId) => {
      setRecordingIds((prev) => {
        const next = new Set(prev);
        next.delete(callId);
        return next;
      });
      toast.success(t('calls.recordingStopped'));
    },
    onError: (err: unknown, callId: string) => {
      setRecordingIds((prev) => {
        const next = new Set(prev);
        next.delete(callId);
        return next;
      });
      onError(err);
    },
  });

  const submitStart = (e: FormEvent) => {
    e.preventDefault();
    if (!token || !number.trim()) return;
    startMutation.mutate();
  };

  const submitGroupStart = (e: FormEvent) => {
    e.preventDefault();
    if (!token || !groupId.trim()) return;
    groupStartMutation.mutate();
  };

  const stateLabel = (state: string) =>
    KNOWN_STATES.has(state) ? t(`calls.state.${state}`) : state;

  return (
    <div className="space-y-4 p-4 sm:p-6">
      <div className="min-w-0">
        <h1 className="text-2xl font-bold text-foreground">{t('calls.title')}</h1>
        <p className="mt-1 text-sm text-muted-foreground">{t('calls.subtitle')}</p>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <label htmlFor="calls-instance" className="text-sm text-muted-foreground">
          {t('calls.instance')}
        </label>
        <select
          id="calls-instance"
          value={instanceId}
          onChange={(e) => setPickedId(e.target.value)}
          className="h-9 min-w-0 rounded-md border border-input bg-background px-3 text-sm"
        >
          {connected.length === 0 && <option value="">{t('calls.noInstance')}</option>}
          {connected.map((i) => (
            <option key={i.id} value={i.id}>
              {i.instanceName}
            </option>
          ))}
        </select>
      </div>

      <form
        onSubmit={submitStart}
        className="flex flex-wrap items-end gap-2 rounded-xl border border-sidebar-border bg-sidebar p-3"
      >
        <div className="min-w-48 flex-1 sm:max-w-xs">
          <label htmlFor="calls-number" className="mb-1 block text-xs text-muted-foreground">
            {t('calls.number')}
          </label>
          <Input
            id="calls-number"
            inputMode="tel"
            value={number}
            onChange={(e) => setNumber(e.target.value)}
            placeholder="5511999999999"
          />
        </div>
        <label className="flex h-9 items-center gap-2 text-sm text-muted-foreground">
          <input type="checkbox" checked={video} onChange={(e) => setVideo(e.target.checked)} />
          <Video className="h-4 w-4" />
          {t('calls.video')}
        </label>
        <Button type="submit" disabled={!token || !number.trim() || startMutation.isPending} className="gap-1.5">
          <Phone className="h-4 w-4" />
          {t('calls.start')}
        </Button>
      </form>

      <form
        onSubmit={submitGroupStart}
        className="flex flex-wrap items-end gap-2 rounded-xl border border-sidebar-border bg-sidebar p-3"
      >
        <div className="min-w-48 flex-1 sm:max-w-md">
          <label htmlFor="calls-group" className="mb-1 block text-xs text-muted-foreground">
            {t('calls.groupId')}
          </label>
          <Input
            id="calls-group"
            value={groupId}
            onChange={(e) => setGroupId(e.target.value)}
            placeholder="120363000000000000@g.us"
          />
        </div>
        <Button type="submit" disabled={!token || !groupId.trim() || groupStartMutation.isPending} className="gap-1.5">
          <Users className="h-4 w-4" />
          {t('calls.startGroup')}
        </Button>
      </form>

      {audio.state === 'error' && (
        <Alert>
          <AlertTitle>{t('calls.audioError')}</AlertTitle>
        </Alert>
      )}

      <section aria-label={t('calls.activeTitle')} className="space-y-2">
        <h2 className="text-base font-semibold text-foreground">{t('calls.activeTitle')}</h2>
        {calls.length === 0 ? (
          <p className="rounded-xl border border-sidebar-border bg-sidebar p-8 text-center text-sm text-muted-foreground">
            {t('calls.empty')}
          </p>
        ) : (
          <ul className="space-y-2">
            {calls.map((call) => {
              const joined = audio.callId === call.callId;
              const ringing = call.incoming && call.state === 'ringing';
              return (
                <li
                  key={call.callId}
                  className="flex flex-wrap items-center gap-2 rounded-xl border border-sidebar-border bg-sidebar p-3"
                >
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium text-foreground">{peerLabel(call.peer)}</p>
                    <p className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-muted-foreground">
                      <span
                        className={cn(
                          'rounded-full px-2 py-0.5 font-medium',
                          call.state === 'active'
                            ? 'bg-green-500/10 text-green-600 dark:text-green-400'
                            : call.state === 'ringing'
                              ? 'bg-yellow-500/10 text-yellow-700 dark:text-yellow-400'
                              : 'bg-muted text-muted-foreground'
                        )}
                      >
                        {stateLabel(call.state)}
                      </span>
                      <span>{call.incoming ? t('calls.incoming') : t('calls.outgoing')}</span>
                      <span>{call.video ? t('calls.videoCall') : t('calls.audioCall')}</span>
                      {call.group && (
                        <span className="rounded-full bg-blue-500/10 px-2 py-0.5 font-medium text-blue-600 dark:text-blue-400">
                          {t('calls.groupBadge')}
                        </span>
                      )}
                      <span>{startedLabel(call.startedAt)}</span>
                      {joined && audio.state === 'live' && (
                        <span className="text-green-600 dark:text-green-400">{t('calls.audioLive')}</span>
                      )}
                    </p>
                    {call.group && <GroupRosterPanel token={token} callId={call.callId} />}
                    {joined && call.group && <GroupVideoGrid video={groupVideo} />}
                    {joined && call.video && !call.group && (
                      <>
                        {videoRx.supported ? (
                          <canvas
                            ref={videoRx.canvasRef}
                            className="mt-2 block max-h-64 w-full max-w-sm rounded bg-black"
                          />
                        ) : (
                          <p className="mt-1 text-xs text-muted-foreground">{t('calls.videoUnsupported')}</p>
                        )}
                        {videoRx.cameraOn && (
                          <video
                            ref={videoRx.videoRef}
                            autoPlay
                            muted
                            playsInline
                            className="mt-2 block max-h-32 w-full max-w-40 rounded bg-black"
                          />
                        )}
                      </>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-1.5">
                    {ringing && (
                      <>
                        <Button
                          size="sm"
                          className="gap-1.5"
                          disabled={acceptMutation.isPending}
                          onClick={() => acceptMutation.mutate(call.callId)}
                        >
                          <PhoneIncoming className="h-4 w-4" />
                          {t('calls.answer')}
                        </Button>
                        <Button
                          size="sm"
                          variant="outline"
                          className="gap-1.5"
                          disabled={rejectMutation.isPending}
                          onClick={() => rejectMutation.mutate(call)}
                        >
                          <PhoneOff className="h-4 w-4" />
                          {t('calls.reject')}
                        </Button>
                      </>
                    )}
                    {!ringing && !joined && (
                      <Button
                        size="sm"
                        variant="outline"
                        className="gap-1.5"
                        disabled={audio.state === 'connecting'}
                        onClick={() => void audio.join(token, call.callId)}
                      >
                        <Mic className="h-4 w-4" />
                        {t('calls.joinAudio')}
                      </Button>
                    )}
                    {joined && (
                      <>
                        <Button
                          size="sm"
                          variant="outline"
                          className="gap-1.5"
                          onClick={audio.toggleMute}
                          aria-pressed={audio.muted}
                        >
                          {audio.muted ? <MicOff className="h-4 w-4" /> : <Mic className="h-4 w-4" />}
                          {audio.muted ? t('calls.unmute') : t('calls.mute')}
                        </Button>
                        {call.video && videoRx.encoderSupported && (
                          <Button
                            size="sm"
                            variant="outline"
                            className="gap-1.5"
                            aria-pressed={videoRx.cameraOn}
                            onClick={() => {
                              if (videoRx.cameraOn) {
                                videoRx.stopCamera();
                              } else {
                                void videoRx
                                  .startCamera(audio.sendVideo)
                                  .catch(() => toast.error(t('calls.cameraError')));
                              }
                            }}
                          >
                            {videoRx.cameraOn ? <VideoOff className="h-4 w-4" /> : <Video className="h-4 w-4" />}
                            {videoRx.cameraOn ? t('calls.cameraStop') : t('calls.cameraStart')}
                          </Button>
                        )}
                        <Button size="sm" variant="outline" className="gap-1.5" onClick={audio.leave}>
                          {t('calls.leaveAudio')}
                        </Button>
                      </>
                    )}
                    {call.state === 'active' &&
                      (recordingIds.has(call.callId) ? (
                        <Button
                          size="sm"
                          variant="outline"
                          className="gap-1.5 text-destructive"
                          disabled={stopRecordMutation.isPending}
                          onClick={() => stopRecordMutation.mutate(call.callId)}
                        >
                          <Square className="h-4 w-4" />
                          {t('calls.stopRecording')}
                        </Button>
                      ) : (
                        <Button
                          size="sm"
                          variant="outline"
                          className="gap-1.5"
                          disabled={startRecordMutation.isPending}
                          onClick={() => startRecordMutation.mutate(call.callId)}
                        >
                          <Circle className="h-4 w-4 fill-red-500 text-red-500" />
                          {t('calls.record')}
                        </Button>
                      ))}
                    {!ringing && (
                      <Button
                        size="sm"
                        variant="outline"
                        className="gap-1.5 text-destructive"
                        disabled={endMutation.isPending}
                        onClick={() => endMutation.mutate(call.callId)}
                      >
                        <PhoneOff className="h-4 w-4" />
                        {t('calls.end')}
                      </Button>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </section>
    </div>
  );
}

function GroupRosterPanel({ token, callId }: { token: string; callId: string }) {
  const { t } = useI18n();
  const queryClient = useQueryClient();
  const query = useQuery({
    queryKey: ['call-group', callId],
    queryFn: () => callsApi.getGroupCallState(token, callId),
    enabled: Boolean(token && callId),
    refetchInterval: POLL_MS,
  });
  const handMutation = useMutation({
    mutationFn: (raised: boolean) => callsApi.groupCallSetHand(token, callId, raised),
    onSuccess: () => void queryClient.invalidateQueries({ queryKey: ['call-group', callId] }),
    onError: (err: unknown) => toast.error(err instanceof Error ? err.message : t('common.error')),
  });
  const participants = query.data?.participants ?? [];
  return (
    <div className="mt-2 text-xs">
      <p className="font-medium text-muted-foreground">{t('calls.participants')}</p>
      <ul className="mt-1 space-y-0.5">
        {participants.length === 0 && (
          <li className="text-muted-foreground">{t('calls.noParticipants')}</li>
        )}
        {participants.map((p) => (
          <li key={`${p.jid}-${p.pn ?? ''}`} className="flex flex-wrap items-center gap-2">
            <span className="truncate">{p.pn || p.jid}</span>
            <span className="text-muted-foreground">{p.state}</span>
            {p.handRaised && <span aria-label="hand raised">✋</span>}
          </li>
        ))}
      </ul>
      <div className="mt-1 flex gap-1">
        <Button size="sm" variant="ghost" disabled={handMutation.isPending} onClick={() => handMutation.mutate(true)}>
          {t('calls.raiseHand')}
        </Button>
        <Button size="sm" variant="ghost" disabled={handMutation.isPending} onClick={() => handMutation.mutate(false)}>
          {t('calls.lowerHand')}
        </Button>
      </div>
    </div>
  );
}

function GroupVideoGrid({ video }: { video: ReturnType<typeof useGroupVideo> }) {
  const { t } = useI18n();
  if (!video.supported) {
    return <p className="mt-2 text-xs text-muted-foreground">{t('calls.videoUnsupported')}</p>;
  }
  if (video.participants.length === 0) {
    return <p className="mt-2 text-xs text-muted-foreground">{t('calls.groupVideoWaiting')}</p>;
  }
  return (
    <div className="mt-2 grid max-w-xl grid-cols-2 gap-2 sm:grid-cols-3">
      {video.participants.map((pid) => (
        <div key={pid} className="relative overflow-hidden rounded bg-black">
          <canvas ref={(el) => video.registerCanvas(pid, el)} className="block w-full" />
          <span className="absolute bottom-1 left-1 max-w-[90%] truncate rounded bg-black/60 px-1.5 py-0.5 text-[10px] text-white">
            {pid}
          </span>
        </div>
      ))}
    </div>
  );
}

export default Calls;
