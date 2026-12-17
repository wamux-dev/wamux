import { ReactNode, Suspense, lazy, useEffect, useState } from 'react';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useMessageNotifications } from '@/hooks/useMessageNotifications';
import Sidebar from './Sidebar';
import Header from './Header';
import ErrorBoundary from './ErrorBoundary';
import ConnectionBanner from './ConnectionBanner';
import CommandPalette from './CommandPalette';
import { useI18n } from '@/i18n/I18nContext';
import PageSkeleton from './PageSkeleton';

// The drawer (and with it Radix Dialog) is only needed once the menu is opened,
// so it is kept out of the initial bundle.
const MobileNav = lazy(() => import('./MobileNav'));

interface LayoutProps {
  children?: ReactNode;
}

function Layout({ children }: LayoutProps) {
  const { t } = useI18n();
  const location = useLocation();
  const [menuOpen, setMenuOpen] = useState(false);
  // Once opened, keep the drawer mounted so its close animation can play. This
  // is derived during render rather than via an effect, so opening the menu does
  // not trigger an extra render pass.
  const [menuOpenedOnce, setMenuOpenedOnce] = useState(false);
  const menuMounted = menuOpen || menuOpenedOnce;

  const navigate = useNavigate();
  const messageNotifications = useMessageNotifications((instanceId, chat) => {
    navigate(
      `/manager/messages?instance=${encodeURIComponent(instanceId)}&chat=${encodeURIComponent(chat)}`
    );
  });

  const handleMenuOpenChange = (open: boolean) => {
    setMenuOpen(open);
    if (open) setMenuOpenedOnce(true);
  };

  // On phones the drawer is the only navigation, so fetch its chunk up front
  // (without rendering it) and it opens instantly on the first tap.
  useEffect(() => {
    if (window.matchMedia('(max-width: 767px)').matches) {
      void import('./MobileNav');
    }
  }, []);

  const notifications = {
    enabled: messageNotifications.enabled,
    supported: messageNotifications.supported,
    onToggle: messageNotifications.toggle,
  };

  return (
    <div className="flex h-screen bg-background">
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-50 focus:rounded-md focus:bg-popover focus:px-3 focus:py-2 focus:text-sm focus:shadow-md"
      >
        {t('header.skipToContent')}
      </a>
      <Sidebar notifications={notifications} />

      {/* Mobile navigation. The fixed sidebar is hidden below `md`, so without
          this drawer there would be no way to switch pages on a phone. It reuses
          SidebarNav so the two can never drift. */}
      <Suspense fallback={null}>
        {menuMounted && (
          <MobileNav
            open={menuOpen}
            onOpenChange={handleMenuOpenChange}
            notifications={notifications}
          />
        )}
      </Suspense>

      <div className="flex min-w-0 flex-1 flex-col overflow-hidden">
        <ConnectionBanner />
        <Header onOpenMenu={() => handleMenuOpenChange(true)} />
        <main id="main-content" tabIndex={-1} className="flex-1 overflow-y-auto outline-none">
          <ErrorBoundary key={location.pathname}>
            <Suspense fallback={<PageSkeleton />}>{children || <Outlet />}</Suspense>
          </ErrorBoundary>
        </main>
      </div>

      <CommandPalette />
    </div>
  );
}

export default Layout;
