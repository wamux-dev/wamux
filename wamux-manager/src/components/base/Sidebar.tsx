import { type FocusEvent, type MouseEvent, useEffect, useState } from 'react';
import { NavLink } from 'react-router-dom';
import { Bell, BellOff, BookOpen, ExternalLink, PanelLeftClose, PanelLeftOpen } from 'lucide-react';
import { cn } from '@/utils/cn';
import { navItems } from '@/constants/navigation';
import useAuth from '@/hooks/useAuth';
import useServerStats from '@/hooks/useServerStats';
import { useSidebarCollapsed } from '@/hooks/useSidebarCollapsed';
import GithubIcon from './GithubIcon';
import { PRODUCT_NAME, REPO } from '@/constants/branding';
import { prefetchLikelyRoutes, prefetchRoute } from '@/utils/prefetch';
import { useI18n } from '@/i18n/I18nContext';

export interface NotificationToggleProps {
  enabled: boolean;
  supported: boolean;
  onToggle: () => void;
}

function NotificationButton({
  notifications,
  collapsed,
}: {
  notifications: NotificationToggleProps;
  collapsed: boolean;
}) {
  const { t } = useI18n();
  const label = notifications.supported
    ? notifications.enabled
      ? t('header.notificationsOn')
      : t('header.notificationsOff')
    : t('header.notificationsUnsupported');
  return (
    <button
      type="button"
      onClick={notifications.onToggle}
      disabled={!notifications.supported}
      aria-pressed={notifications.enabled}
      title={
        notifications.supported
          ? notifications.enabled
            ? t('header.notificationsOn')
            : t('header.notificationsOff')
          : t('header.notificationsUnsupported')
      }
      aria-label={
        notifications.supported ? `${t('header.notifications')}: ${label}` : label
      }
      className={cn(
        itemClass(false, collapsed),
        'w-full',
        notifications.enabled && 'text-primary',
        !notifications.supported && 'cursor-not-allowed opacity-50'
      )}
    >
      {notifications.enabled ? (
        <Bell className="h-5 w-5 shrink-0" />
      ) : (
        <BellOff className="h-5 w-5 shrink-0" />
      )}
      {!collapsed && (
        <span className="truncate text-sm font-medium">{t('header.notifications')}</span>
      )}
    </button>
  );
}

// Dashboard/Instâncias/Sobre are SPA routes; API Tester is also a route, and
// Swagger is served by the Go server (outside the SPA), so it is a plain link.
// The nav items live in `@/constants/navigation` (shared with the palette).

const itemClass = (isActive: boolean, collapsed = false) =>
  cn(
    'flex items-center rounded-md py-2.5 transition-all',
    collapsed ? 'justify-center px-0' : 'gap-3 px-3',
    isActive
      ? 'bg-primary/10 text-primary'
      : 'text-muted-foreground hover:bg-accent hover:text-foreground'
  );

/**
 * The sidebar's contents. Rendered both by the fixed desktop sidebar and inside
 * the mobile drawer, so the two can never drift. `onNavigate` lets the drawer
 * close itself when an item is picked. `collapsed` shows only the icons, each
 * with its title on hover or focus; the drawer never uses it.
 */
export function SidebarNav({
  onNavigate,
  collapsed = false,
  onToggleCollapsed,
  notifications,
}: {
  onNavigate?: () => void;
  collapsed?: boolean;
  onToggleCollapsed?: () => void;
  notifications?: NotificationToggleProps;
}) {
  const { t } = useI18n();
  // Fixed position, because the nav scrolls and would clip anything inside it.
  const [tip, setTip] = useState<{ label: string; top: number; left: number } | null>(null);

  const showTip = (label: string) => (e: MouseEvent<HTMLElement> | FocusEvent<HTMLElement>) => {
    if (!collapsed) return;
    const box = e.currentTarget.getBoundingClientRect();
    setTip({ label, top: box.top + box.height / 2, left: box.right + 10 });
  };
  const hideTip = () => setTip(null);
  const { stats } = useServerStats();
  const { apiUrl } = useAuth();
  const version = stats?.system?.version;
  const clientName = stats?.system?.clientName;

  // Warm the most likely next route chunks once the app is idle.
  useEffect(() => {
    prefetchLikelyRoutes();
  }, []);

  const swaggerHref = apiUrl
    ? `${apiUrl.replace(/\/$/, '')}/swagger/index.html`
    : '/swagger/index.html';

  return (
    <div className="flex h-full w-full flex-col bg-sidebar text-sidebar-foreground">
      {/* Logo Header. Expanded: brand on the left, collapse control on the
          right. Collapsed: only the centered expand control so the narrow rail
          never squeezes a brand and an icon into the same row. */}
      <div
        className={cn(
          'flex h-16 shrink-0 items-center border-b border-sidebar-border',
          collapsed ? 'justify-center px-2' : 'justify-between px-4'
        )}
      >
        {collapsed ? (
          onToggleCollapsed && (
            <button
              type="button"
              onClick={() => {
                hideTip();
                onToggleCollapsed();
              }}
              aria-expanded={false}
              aria-label={t('sidebar.expand')}
              title={t('sidebar.expand')}
              className="inline-flex h-9 w-9 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground"
            >
              <PanelLeftOpen className="h-5 w-5" />
            </button>
          )
        ) : (
          <>
            <NavLink
              to="/manager"
              end
              onClick={onNavigate}
              onMouseEnter={() => prefetchRoute('/manager')}
              onFocus={() => prefetchRoute('/manager')}
              title={t('sidebar.homeTitle')}
              className="flex min-w-0 items-center"
            >
              <h2 className="text-lg font-bold leading-tight text-primary">{PRODUCT_NAME}</h2>
            </NavLink>
            {onToggleCollapsed && (
              <button
                type="button"
                onClick={() => {
                  hideTip();
                  onToggleCollapsed();
                }}
                aria-expanded
                aria-label={t('sidebar.collapse')}
                title={t('sidebar.collapse')}
                className="inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-foreground"
              >
                <PanelLeftClose className="h-4 w-4" />
              </button>
            )}
          </>
        )}
      </div>

      {/* Navigation Menu */}
      <nav className="flex-1 space-y-1.5 overflow-y-auto px-2 py-4">
        {navItems.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.end}
            onClick={onNavigate}
            onMouseEnter={(e) => {
              prefetchRoute(item.to);
              showTip(t(item.labelKey))(e);
            }}
            onMouseLeave={hideTip}
            onFocus={(e) => {
              prefetchRoute(item.to);
              showTip(t(item.labelKey))(e);
            }}
            onBlur={hideTip}
            className={({ isActive }) => itemClass(isActive, collapsed)}
          >
            {({ isActive }) => (
              <>
                <item.icon
                  className={cn('h-5 w-5 shrink-0', isActive && 'text-primary')}
                />
                <span className={collapsed ? 'sr-only' : 'font-medium'}>
                  {t(item.labelKey)}
                </span>
              </>
            )}
          </NavLink>
        ))}

        <a
          href={swaggerHref}
          target="_blank"
          rel="noreferrer noopener"
          onClick={onNavigate}
          className={itemClass(false, collapsed)}
          title={collapsed ? undefined : t('sidebar.swaggerTitle')}
          onMouseEnter={showTip(t('sidebar.swagger'))}
          onMouseLeave={hideTip}
          onFocus={showTip(t('sidebar.swagger'))}
          onBlur={hideTip}
        >
          <BookOpen className="h-5 w-5 shrink-0" />
          <span className={collapsed ? 'sr-only' : 'font-medium'}>{t('sidebar.swagger')}</span>
          {!collapsed && <ExternalLink className="ml-auto h-3.5 w-3.5 opacity-60" />}
        </a>
      </nav>

      {/* Notification toggle lives in the sidebar above the compact footer. */}
      {notifications && (
        <div
          className={cn(
            'border-t border-sidebar-border p-2',
            collapsed && 'flex flex-col items-center'
          )}
        >
          <NotificationButton notifications={notifications} collapsed={collapsed} />
        </div>
      )}

      {/* Sidebar Footer: version, client name and GitHub link only. */}
      {!collapsed && (
        <div className="space-y-1.5 border-t border-sidebar-border px-4 py-3 text-xs text-muted-foreground">
          <div>{version ? t('sidebar.version', { version }) : t('sidebar.versionEmpty')}</div>
          <div className="truncate" title={clientName}>
            {t('sidebar.clientName', { name: clientName || '—' })}
          </div>
          <a
            href={REPO}
            target="_blank"
            rel="noreferrer noopener"
            className="inline-flex items-center gap-1.5 text-xs text-muted-foreground transition-colors hover:text-foreground"
            title={t('sidebar.repoTitle')}
          >
            <GithubIcon className="h-3.5 w-3.5" />
            {t('sidebar.github')}
          </a>
        </div>
      )}

      {collapsed && tip && (
        <div
          role="tooltip"
          style={{ top: tip.top, left: tip.left }}
          className="pointer-events-none fixed z-50 -translate-y-1/2 whitespace-nowrap rounded-md border border-border bg-popover px-2.5 py-1.5 text-xs font-medium text-popover-foreground shadow-md"
        >
          {tip.label}
        </div>
      )}
    </div>
  );
}

/**
 * The fixed sidebar. Hidden below `md`, where Layout opens the same content in a
 * drawer instead.
 */
function Sidebar({ notifications }: { notifications?: NotificationToggleProps }) {
  const { collapsed, toggle } = useSidebarCollapsed();
  return (
    <aside
      className={cn(
        'hidden shrink-0 border-r border-sidebar-border transition-[width] duration-200 md:block',
        collapsed ? 'w-16' : 'w-56'
      )}
    >
      <SidebarNav
        collapsed={collapsed}
        onToggleCollapsed={toggle}
        notifications={notifications}
      />
    </aside>
  );
}

export default Sidebar;
