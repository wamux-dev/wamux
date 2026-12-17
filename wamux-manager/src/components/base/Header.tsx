import { Bell, BellOff, Check, ChevronDown, Languages, LogOut, Menu, Moon, Palette, Sun } from 'lucide-react';
import { Link } from 'react-router-dom';
import useAuth from '@/hooks/useAuth';
import { useDarkMode } from '@/hooks/useDarkMode';
import type { Accent, Density } from '@/contexts/theme-context';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { PRODUCT_NAME } from '@/constants/branding';
import { useI18n } from '@/i18n/I18nContext';
import { LANGUAGES } from '@/i18n/translations';

const ACCENTS: { id: Accent; labelKey: string; swatch: string }[] = [
  { id: 'green', labelKey: 'header.accentGreen', swatch: 'oklch(0.67 0.153 159.64)' },
  { id: 'blue', labelKey: 'header.accentBlue', swatch: 'oklch(0.55 0.17 255)' },
  { id: 'violet', labelKey: 'header.accentViolet', swatch: 'oklch(0.55 0.22 295)' },
  { id: 'amber', labelKey: 'header.accentAmber', swatch: 'oklch(0.68 0.16 75)' },
];

/**
 * Top bar. API Tester and Swagger now live in the sidebar (they are separate
 * pages, so they belong with the other navigation), which leaves this bar with
 * the mobile menu button, the language switcher, the theme toggle and logout.
 */
function Header({
  onOpenMenu,
  notifications,
}: {
  onOpenMenu?: () => void;
  notifications?: { enabled: boolean; supported: boolean; onToggle: () => void };
}) {
  const { logout } = useAuth();
  const { theme, toggleTheme, accent, setAccent, density, setDensity } = useDarkMode();
  const { lang, setLang, t } = useI18n();

  const currentLanguage = LANGUAGES.find((l) => l.id === lang) ?? LANGUAGES[0];
  const iconButton =
    'flex items-center gap-2 rounded-md px-3 py-2 text-sm font-medium text-sidebar-foreground transition-colors hover:bg-sidebar-accent';

  return (
    <header className="flex h-16 items-center gap-2 border-b border-sidebar-border bg-sidebar px-3 py-3 shadow-sm sm:px-4">
      {/* Left: menu + product name, shown only where the sidebar is hidden. */}
      <div className="flex min-w-0 items-center gap-2 md:hidden">
        <button
          type="button"
          onClick={onOpenMenu}
          className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-md text-sidebar-foreground transition-colors hover:bg-sidebar-accent"
          aria-label={t('header.openMenu')}
        >
          <Menu className="h-5 w-5" />
        </button>
        <Link
          to="/manager"
          className="truncate text-base font-bold text-primary transition-colors hover:text-primary/80"
          title={t('sidebar.homeTitle')}
        >
          {PRODUCT_NAME}
        </Link>
      </div>

      {/* Right */}
      <div className="ml-auto flex items-center gap-1 sm:gap-2">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className={iconButton}
              title={`${t('header.language')}: ${currentLanguage.label}`}
              aria-label={`${t('header.language')}: ${currentLanguage.label}`}
            >
              <Languages className="h-4 w-4" />
              <span className="hidden text-xs font-semibold uppercase sm:inline">
                {currentLanguage.id}
              </span>
              <ChevronDown className="h-3.5 w-3.5 opacity-60" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-48 p-1">
            <DropdownMenuLabel>{t('header.language')}</DropdownMenuLabel>
            {LANGUAGES.map((option) => (
              <DropdownMenuItem
                key={option.id}
                lang={option.id}
                onSelect={() => setLang(option.id)}
                className={`flex cursor-pointer items-center justify-between gap-2 px-3 py-2 text-sm font-semibold ${
                  lang === option.id
                    ? 'bg-primary/10 text-primary focus:bg-primary/15 focus:text-primary'
                    : ''
                }`}
              >
                <span>{option.label}</span>
                {lang === option.id && <Check className="h-4 w-4" />}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>

        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <button
              type="button"
              className={iconButton}
              title={t('header.appearance')}
              aria-label={t('header.appearance')}
            >
              <Palette className="h-5 w-5" />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-56">
            <DropdownMenuLabel>{t('header.accent')}</DropdownMenuLabel>
            <DropdownMenuGroup>
              {ACCENTS.map((option) => (
                <DropdownMenuItem
                  key={option.id}
                  onSelect={() => setAccent(option.id)}
                  className="gap-2"
                >
                  <span
                    className="h-3.5 w-3.5 shrink-0 rounded-full border border-border"
                    style={{ backgroundColor: option.swatch }}
                  />
                  {t(option.labelKey)}
                  {accent === option.id && <Check className="ml-auto h-4 w-4" />}
                </DropdownMenuItem>
              ))}
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuLabel>{t('header.density')}</DropdownMenuLabel>
            <DropdownMenuRadioGroup
              value={density}
              onValueChange={(value) => setDensity(value as Density)}
            >
              <DropdownMenuRadioItem value="comfortable">
                {t('header.densityComfortable')}
              </DropdownMenuRadioItem>
              <DropdownMenuRadioItem value="compact">
                {t('header.densityCompact')}
              </DropdownMenuRadioItem>
            </DropdownMenuRadioGroup>
          </DropdownMenuContent>
        </DropdownMenu>

        {notifications && (
          <button
            type="button"
            onClick={notifications.onToggle}
            disabled={!notifications.supported}
            aria-pressed={notifications.enabled}
            className={iconButton}
            title={
              !notifications.supported
                ? t('header.notificationsUnsupported')
                : notifications.enabled
                  ? t('header.notificationsOn')
                  : t('header.notificationsOff')
            }
            aria-label={t('header.notifications')}
          >
            {notifications.enabled ? <Bell className="h-5 w-5" /> : <BellOff className="h-5 w-5" />}
          </button>
        )}

        <button
          type="button"
          onClick={toggleTheme}
          className={iconButton}
          title={theme === 'dark' ? t('header.lightMode') : t('header.darkMode')}
          aria-label={theme === 'dark' ? t('header.lightMode') : t('header.darkMode')}
        >
          {theme === 'dark' ? (
            <Sun className="h-4 w-4" />
          ) : (
            <Moon className="h-4 w-4" />
          )}
        </button>

        <button
          type="button"
          onClick={logout}
          className={iconButton}
          title={t('header.logout')}
        >
          <LogOut className="h-4 w-4" />
          <span className="hidden sm:inline">{t('header.logout')}</span>
        </button>
      </div>
    </header>
  );
}

export default Header;
