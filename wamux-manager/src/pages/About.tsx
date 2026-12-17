import { CalendarDays, Check, GitCommitHorizontal, Info, Palette, Scale, Settings2, ShieldCheck } from 'lucide-react';
import GithubIcon from '@/components/base/GithubIcon';
import { COPYRIGHT_LINE, PRODUCT_NAME, REPO } from '@/constants/branding';
import { useI18n } from '@/i18n/I18nContext';
import useServerStats from '@/hooks/useServerStats';
import { useDarkMode } from '@/hooks/useDarkMode';
import type { Accent, Density } from '@/contexts/theme-context';
import { cn } from '@/utils/cn';

const ACCENTS: { id: Accent; labelKey: string; swatch: string }[] = [
  { id: 'green', labelKey: 'header.accentGreen', swatch: 'oklch(0.67 0.153 159.64)' },
  { id: 'blue', labelKey: 'header.accentBlue', swatch: 'oklch(0.55 0.17 255)' },
  { id: 'violet', labelKey: 'header.accentViolet', swatch: 'oklch(0.55 0.22 295)' },
  { id: 'amber', labelKey: 'header.accentAmber', swatch: 'oklch(0.68 0.16 75)' },
];

const DENSITIES: { id: Density; labelKey: string }[] = [
  { id: 'comfortable', labelKey: 'header.densityComfortable' },
  { id: 'compact', labelKey: 'header.densityCompact' },
];

function formatBuildDate(raw: string | undefined, locale: string): string | null {
  if (!raw || raw === 'unknown') return null;
  const date = new Date(raw);
  if (Number.isNaN(date.getTime())) return raw;
  return date.toLocaleString(locale, { dateStyle: 'medium', timeStyle: 'short' });
}

/**
 * About / "Sobre".
 *
 * Also serves as the administrator-visible "this system uses WaMux" notice.
 */
export default function About() {
  const { t, locale } = useI18n();
  const { stats, loading } = useServerStats();
  const { accent, setAccent, density, setDensity } = useDarkMode();

  const commit = stats?.build?.commit;
  const hasCommit = Boolean(commit && commit !== 'unknown');
  const commitLabel = hasCommit ? commit!.slice(0, 7) : t('about.buildUnknown');
  const commitDate = formatBuildDate(stats?.build?.commitDate, locale);
  const version = stats?.system?.version;
  const configItems = stats?.config ?? [];

  return (
    <div className="h-full overflow-y-auto p-4 sm:p-6">
      <div className="mx-auto max-w-3xl space-y-6">
        <div>
          <h1 className="text-2xl font-bold text-foreground">{t('about.title')}</h1>
          <p className="text-sm text-muted-foreground">
            {PRODUCT_NAME} — {t('home.tagline')}
          </p>
        </div>

        {/* Build provenance: version, commit hash and commit date of this image. */}
        <div className="rounded-xl border border-sidebar-border bg-sidebar p-5">
          <div className="flex items-start gap-3">
            <GitCommitHorizontal className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
            <div className="min-w-0 flex-1 space-y-3">
              <h2 className="font-semibold text-foreground">{t('about.buildTitle')}</h2>
              <dl className="grid grid-cols-1 gap-3 text-sm sm:grid-cols-3">
                <div>
                  <dt className="text-xs text-muted-foreground">{t('about.buildVersion')}</dt>
                  <dd className="mt-0.5 font-mono text-foreground">
                    {loading && !version ? t('about.buildLoading') : version || t('about.buildUnknown')}
                  </dd>
                </div>
                <div>
                  <dt className="text-xs text-muted-foreground">{t('about.buildCommit')}</dt>
                  <dd className="mt-0.5 font-mono text-foreground" title={hasCommit ? commit : undefined}>
                    {loading && !stats?.build ? t('about.buildLoading') : commitLabel}
                  </dd>
                </div>
                <div>
                  <dt className="flex items-center gap-1 text-xs text-muted-foreground">
                    <CalendarDays className="h-3 w-3" />
                    {t('about.buildDate')}
                  </dt>
                  <dd className="mt-0.5 font-mono text-foreground">
                    {loading && !stats?.build
                      ? t('about.buildLoading')
                      : commitDate || t('about.buildUnknown')}
                  </dd>
                </div>
              </dl>
            </div>
          </div>
        </div>

        {/* Appearance: accent color + density (moved out of the top header). */}
        <div className="rounded-xl border border-sidebar-border bg-sidebar p-5">
          <div className="flex items-start gap-3">
            <Palette className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
            <div className="min-w-0 flex-1 space-y-4">
              <div>
                <h2 className="font-semibold text-foreground">{t('header.appearance')}</h2>
                <p className="mt-1 text-sm text-muted-foreground">
                  {t('about.appearanceSubtitle')}
                </p>
              </div>
              <div>
                <div className="text-xs font-medium text-muted-foreground">
                  {t('header.accent')}
                </div>
                <div className="mt-2 flex flex-wrap gap-2">
                  {ACCENTS.map((option) => (
                    <button
                      key={option.id}
                      type="button"
                      onClick={() => setAccent(option.id)}
                      aria-pressed={accent === option.id}
                      className={cn(
                        'inline-flex items-center gap-2 rounded-md border px-3 py-1.5 text-sm transition-colors',
                        accent === option.id
                          ? 'border-primary bg-primary/10 text-primary'
                          : 'border-input text-foreground hover:bg-accent'
                      )}
                    >
                      <span
                        className="h-3.5 w-3.5 shrink-0 rounded-full border border-border"
                        style={{ backgroundColor: option.swatch }}
                      />
                      {t(option.labelKey)}
                      {accent === option.id && <Check className="h-3.5 w-3.5" />}
                    </button>
                  ))}
                </div>
              </div>
              <div>
                <div className="text-xs font-medium text-muted-foreground">
                  {t('header.density')}
                </div>
                <div className="mt-2 inline-flex rounded-lg border border-input bg-background/40 p-1">
                  {DENSITIES.map((option) => (
                    <button
                      key={option.id}
                      type="button"
                      onClick={() => setDensity(option.id)}
                      aria-pressed={density === option.id}
                      className={cn(
                        'rounded-md px-3 py-1.5 text-sm transition-colors',
                        density === option.id
                          ? 'bg-primary/10 font-medium text-primary'
                          : 'text-muted-foreground hover:bg-accent hover:text-foreground'
                      )}
                    >
                      {t(option.labelKey)}
                    </button>
                  ))}
                </div>
              </div>
            </div>
          </div>
        </div>

        {/* Administrator-visible notice that this system uses WaMux. */}
        <div className="rounded-xl border border-primary/40 bg-primary/5 p-5">
          <div className="flex items-start gap-3">
            <ShieldCheck className="mt-0.5 h-5 w-5 shrink-0 text-primary" />
            <div className="space-y-1">
              <h2 className="font-semibold text-foreground">
                {t('about.noticeTitle', { product: PRODUCT_NAME })}
              </h2>
              <p className="text-sm text-muted-foreground">
                {t('about.noticeBody', { product: PRODUCT_NAME })}
              </p>
            </div>
          </div>
        </div>

        {/* Effective non-sensitive configuration from the server allowlist. */}
        <div className="rounded-xl border border-sidebar-border bg-sidebar p-5">
          <div className="flex items-start gap-3">
            <Settings2 className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
            <div className="min-w-0 flex-1 space-y-3">
              <div>
                <h2 className="font-semibold text-foreground">{t('about.configTitle')}</h2>
                <p className="mt-1 text-sm text-muted-foreground">
                  {t('about.configSubtitle')}
                </p>
              </div>
              {configItems.length === 0 ? (
                <p className="text-xs text-muted-foreground">
                  {loading ? t('about.buildLoading') : t('about.configEmpty')}
                </p>
              ) : (
                <dl className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                  {configItems.map((item) => (
                    <div
                      key={item.key}
                      className="rounded-lg border border-sidebar-border/70 bg-background/40 p-3"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <dt className="truncate font-mono text-[11px] font-semibold text-foreground">
                          {item.key}
                        </dt>
                        <dd className="shrink-0 rounded bg-primary/10 px-1.5 py-0.5 font-mono text-[11px] text-primary">
                          {item.value}
                        </dd>
                      </div>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {t(`about.config.${item.key}`)}
                      </p>
                    </div>
                  ))}
                </dl>
              )}
            </div>
          </div>
        </div>

        {/* License. */}
        <div className="rounded-xl border border-sidebar-border bg-sidebar p-5">
          <div className="flex items-start gap-3">
            <Scale className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
            <div className="space-y-2">
              <h2 className="font-semibold text-foreground">
                {t('about.licenseTitle')}
              </h2>
              <p className="text-sm text-muted-foreground">
                {t('about.licenseBody')}
              </p>
              <p className="text-sm text-muted-foreground">{COPYRIGHT_LINE}</p>
            </div>
          </div>
        </div>

        {/* About the project. */}
        <div className="rounded-xl border border-sidebar-border bg-sidebar p-5">
          <div className="flex items-start gap-3">
            <Info className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground" />
            <div className="space-y-2">
              <h2 className="font-semibold text-foreground">
                {t('about.projectTitle', { product: PRODUCT_NAME })}
              </h2>
              <p className="text-sm text-muted-foreground">
                {t('about.projectBody')}
              </p>
              <a
                className="inline-flex items-center gap-1.5 text-sm text-primary hover:underline"
                href={REPO}
                target="_blank"
                rel="noreferrer noopener"
              >
                <GithubIcon className="h-4 w-4" />
                {t('about.repo')}
              </a>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
