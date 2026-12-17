import { Check, LogOut, Menu, Moon, Palette, Sun } from 'lucide-react';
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

const ACCENTS: { id: Accent; labelKey: string; swatch: string }[] = [
  { id: 'green', labelKey: 'header.accentGreen', swatch: 'oklch(0.67 0.153 159.64)' },
  { id: 'blue', labelKey: 'header.accentBlue', swatch: 'oklch(0.55 0.17 255)' },
  { id: 'violet', labelKey: 'header.accentViolet', swatch: 'oklch(0.55 0.22 295)' },
  { id: 'amber', labelKey: 'header.accentAmber', swatch: 'oklch(0.68 0.16 75)' },
];

/**
 * Top bar. API Tester, Swagger, language picker and notification toggle live
 * in the sidebar, leaving this bar with the mobile menu button, appearance,
 * theme and logout.
 */
function Header({ onOpenMenu }: { onOpenMenu?: () => void }) {
  const { logout } = useAuth();
  const { theme, toggleTheme, accent, setAccent, density, setDensity } = useDarkMode();
  const { t } = useI18n();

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
