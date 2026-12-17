import { useCallback, useState } from 'react';
import { toast } from 'sonner';
import { Button } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import { useMountLoad } from '@/hooks/useMountLoad';
import * as rbacApi from '@/services/api/rbac';
import '@/i18n/namespaces/access';

const inputClass =
  'w-full rounded-md border border-input bg-background px-3 py-2 text-sm';

export default function Access() {
  const { t } = useI18n();
  const [users, setUsers] = useState<rbacApi.RBACUser[]>([]);
  const [tokens, setTokens] = useState<rbacApi.RBACToken[]>([]);
  const [created, setCreated] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);

  const [userName, setUserName] = useState('');
  const [userEmail, setUserEmail] = useState('');
  const [userRole, setUserRole] = useState<rbacApi.RBACRole>('operator');

  const [tokUser, setTokUser] = useState('');
  const [tokName, setTokName] = useState('');
  const [tokScope, setTokScope] = useState('');
  const [tokExpiry, setTokExpiry] = useState('');

  const load = useCallback(async () => {
    const [u, tk] = await Promise.all([
      rbacApi.listUsers().catch(() => []),
      rbacApi.listTokens().catch(() => []),
    ]);
    setUsers(u);
    setTokens(tk);
    setTokUser((prev) => prev || u[0]?.id || '');
  }, []);
  useMountLoad(load);

  const refreshTokens = async () => {
    setTokens(await rbacApi.listTokens().catch(() => []));
  };

  const handleCreateUser = async () => {
    if (!userName.trim()) return;
    setBusy('user');
    try {
      const user = await rbacApi.createUser({
        name: userName.trim(),
        email: userEmail.trim(),
        role: userRole,
      });
      setUsers((prev) => [...prev, user]);
      setTokUser((prev) => prev || user.id);
      setUserName('');
      setUserEmail('');
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('access.errors.createUser'));
    } finally {
      setBusy(null);
    }
  };

  const handleDeleteUser = async (id: string) => {
    setBusy(`del-${id}`);
    try {
      await rbacApi.deleteUser(id);
      setUsers((prev) => prev.filter((u) => u.id !== id));
      await refreshTokens();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('access.errors.deleteUser'));
    } finally {
      setBusy(null);
    }
  };

  const handleCreateToken = async () => {
    if (!tokUser || !tokName.trim()) return;
    setBusy('token');
    try {
      const days = Number(tokExpiry);
      const expiresAt =
        tokExpiry.trim() && Number.isFinite(days) && days > 0
          ? new Date(Date.now() + days * 86400_000).toISOString()
          : undefined;
      const instanceIds = tokScope
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean);
      const res = await rbacApi.createToken({
        userId: tokUser,
        name: tokName.trim(),
        instanceIds,
        expiresAt,
      });
      setCreated(res.token);
      setTokName('');
      setTokScope('');
      setTokExpiry('');
      await refreshTokens();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('access.errors.createToken'));
    } finally {
      setBusy(null);
    }
  };

  const handleRevokeToken = async (id: string) => {
    setBusy(`rev-${id}`);
    try {
      await rbacApi.revokeToken(id);
      await refreshTokens();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('access.errors.revokeToken'));
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="space-y-6 p-4 sm:p-6">
      <div>
        <h1 className="text-2xl font-bold text-foreground">{t('access.title')}</h1>
        <p className="mt-1 text-sm text-muted-foreground">{t('access.subtitle')}</p>
      </div>

      <section className="rounded-xl border border-sidebar-border bg-sidebar p-4">
        <h2 className="mb-3 text-base font-semibold text-foreground">{t('access.users')}</h2>
        <div className="mb-3 grid grid-cols-1 gap-2 sm:grid-cols-4">
          <input
            className={inputClass}
            value={userName}
            onChange={(e) => setUserName(e.target.value)}
            placeholder={t('access.userName')}
            aria-label={t('access.userName')}
          />
          <input
            className={inputClass}
            value={userEmail}
            onChange={(e) => setUserEmail(e.target.value)}
            placeholder={t('access.userEmail')}
            aria-label={t('access.userEmail')}
          />
          <select
            className={inputClass}
            value={userRole}
            onChange={(e) => setUserRole(e.target.value as rbacApi.RBACRole)}
            aria-label={t('access.userRole')}
          >
            <option value="admin">{t('access.roleAdmin')}</option>
            <option value="operator">{t('access.roleOperator')}</option>
            <option value="viewer">{t('access.roleViewer')}</option>
          </select>
          <Button
            type="button"
            disabled={busy !== null || !userName.trim()}
            onClick={() => void handleCreateUser()}
          >
            {t('access.createUser')}
          </Button>
        </div>
        {users.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('access.usersEmpty')}</p>
        ) : (
          <ul className="divide-y divide-border rounded-md border border-border text-sm">
            {users.map((u) => (
              <li key={u.id} className="flex flex-wrap items-center gap-2 px-3 py-2">
                <span className="min-w-0 flex-1 truncate font-medium">{u.name}</span>
                <span className="truncate text-xs text-muted-foreground">{u.email}</span>
                <span className="rounded-full bg-muted px-2 py-0.5 text-xs">{u.role}</span>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={busy !== null}
                  onClick={() => void handleDeleteUser(u.id)}
                >
                  {t('access.deleteUser')}
                </Button>
              </li>
            ))}
          </ul>
        )}
      </section>

      <section className="rounded-xl border border-sidebar-border bg-sidebar p-4">
        <h2 className="mb-3 text-base font-semibold text-foreground">{t('access.tokens')}</h2>
        {created && (
          <div className="mb-3 rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm">
            <p className="mb-1 font-medium">{t('access.tokenCreatedTitle')}</p>
            <div className="flex flex-wrap items-center gap-2">
              <code className="min-w-0 flex-1 break-all rounded bg-background px-2 py-1 font-mono text-xs">
                {created}
              </code>
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => {
                  void navigator.clipboard
                    .writeText(created)
                    .then(() => toast.success(t('access.copied')));
                }}
              >
                {t('access.copy')}
              </Button>
            </div>
          </div>
        )}
        <div className="mb-3 grid grid-cols-1 gap-2 sm:grid-cols-5">
          <select
            className={inputClass}
            value={tokUser}
            onChange={(e) => setTokUser(e.target.value)}
            aria-label={t('access.tokenUser')}
          >
            {users.length === 0 && <option value="">—</option>}
            {users.map((u) => (
              <option key={u.id} value={u.id}>
                {u.name}
              </option>
            ))}
          </select>
          <input
            className={inputClass}
            value={tokName}
            onChange={(e) => setTokName(e.target.value)}
            placeholder={t('access.tokenName')}
            aria-label={t('access.tokenName')}
          />
          <input
            className={inputClass}
            value={tokScope}
            onChange={(e) => setTokScope(e.target.value)}
            placeholder={t('access.tokenScope')}
            aria-label={t('access.tokenScope')}
          />
          <input
            className={inputClass}
            value={tokExpiry}
            onChange={(e) => setTokExpiry(e.target.value)}
            placeholder={t('access.tokenExpiry')}
            aria-label={t('access.tokenExpiry')}
            type="number"
            min={1}
          />
          <Button
            type="button"
            disabled={busy !== null || !tokUser || !tokName.trim()}
            onClick={() => void handleCreateToken()}
          >
            {t('access.createToken')}
          </Button>
        </div>
        {tokens.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('access.tokensEmpty')}</p>
        ) : (
          <ul className="divide-y divide-border rounded-md border border-border text-sm">
            {tokens.map((tk) => (
              <li key={tk.id} className="flex flex-wrap items-center gap-2 px-3 py-2">
                <span className="min-w-0 flex-1 truncate font-medium">{tk.name || tk.tokenPrefix}</span>
                <span className="text-xs text-muted-foreground">
                  {tk.userName} · {tk.userRole}
                </span>
                <span className="text-xs text-muted-foreground">{tk.tokenPrefix}…</span>
                {tk.instanceIds.length > 0 && (
                  <span className="text-xs text-muted-foreground">
                    {tk.instanceIds.join(', ')}
                  </span>
                )}
                <span className={tk.active ? 'text-xs text-green-500' : 'text-xs text-red-500'}>
                  {tk.active ? t('access.active') : t('access.revoked')}
                </span>
                {tk.active && (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    disabled={busy !== null}
                    onClick={() => void handleRevokeToken(tk.id)}
                  >
                    {t('access.revokeToken')}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}
