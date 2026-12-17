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
 * Top-bar language picker. Opens a plain list of native language names (no
 * redundant heading), matching the compact style of the header controls.
 */
export default function LanguageMenu() {
  const { lang, setLang, t } = useI18n();
  const current = LANGUAGES.find((language) => language.id === lang) ?? LANGUAGES[0];

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          title={`${t('header.language')}: ${current.label}`}
          aria-label={`${t('header.language')}: ${current.label}`}
          className="flex items-center gap-1.5 rounded-md px-2.5 py-2 text-sm font-medium text-sidebar-foreground transition-colors hover:bg-sidebar-accent"
        >
          <Languages className="h-4 w-4" />
          <span className="hidden text-xs font-semibold uppercase sm:inline">
            {current.id}
          </span>
          <ChevronDown className="h-3.5 w-3.5 opacity-60" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48 p-1">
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
