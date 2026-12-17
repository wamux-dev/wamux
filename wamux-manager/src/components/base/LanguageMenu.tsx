import { Check, ChevronDown, Languages } from 'lucide-react';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu';
import { useI18n } from '@/i18n/I18nContext';
import { LANGUAGES } from '@/i18n/translations';
import { cn } from '@/utils/cn';

/**
 * Sidebar language picker. Opens a plain list of native language names (no
 * redundant heading) and works both collapsed (icon-only) and expanded.
 */
export default function LanguageMenu({ collapsed = false }: { collapsed?: boolean }) {
  const { lang, setLang, t } = useI18n();
  const current = LANGUAGES.find((language) => language.id === lang) ?? LANGUAGES[0];

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          title={`${t('header.language')}: ${current.label}`}
          aria-label={`${t('header.language')}: ${current.label}`}
          className={cn(
            'flex items-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground',
            collapsed
              ? 'h-10 w-10 justify-center'
              : 'w-full justify-between gap-2 px-3 py-2 text-sm'
          )}
        >
          <span className={cn('flex items-center gap-2', collapsed && 'justify-center')}>
            <Languages className="h-4 w-4 shrink-0" />
            {!collapsed && (
              <span className="truncate text-xs font-semibold text-foreground">
                {current.label}
              </span>
            )}
          </span>
          {!collapsed && <ChevronDown className="h-3.5 w-3.5 shrink-0 opacity-60" />}
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent side="top" align="start" className="w-48 p-1">
        {LANGUAGES.map((option) => (
          <DropdownMenuItem
            key={option.id}
            lang={option.id}
            onSelect={() => setLang(option.id)}
            className={cn(
              'flex cursor-pointer items-center justify-between gap-2 px-3 py-2 text-sm font-semibold',
              lang === option.id
                ? 'bg-primary/10 text-primary focus:bg-primary/15 focus:text-primary'
                : ''
            )}
          >
            <span>{option.label}</span>
            {lang === option.id && <Check className="h-4 w-4" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
