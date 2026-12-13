import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { toast } from 'sonner';
import { Button, Input, Label } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/cloud';
import * as api from '@/services/api/instances';
import type { CloudTemplate } from '@/types/instance';

/** Sends one approved template, optionally through the Marketing Messages API. */
export default function TemplateSendForm({
  token,
  template,
  onClose,
}: {
  token: string;
  template: CloudTemplate;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const marketing = (template.category || '').toUpperCase() === 'MARKETING';

  const sendSchema = z.object({
    number: z.string().trim().min(1, { message: t('cloud.send.numberRequired') }),
    components: z.string().optional(),
    useMarketingApi: z.boolean(),
  });
  type SendFormData = z.infer<typeof sendSchema>;

  const {
    register,
    handleSubmit,
    watch,
    formState: { errors, isSubmitting },
  } = useForm<SendFormData>({
    resolver: zodResolver(sendSchema),
    defaultValues: { number: '', components: '', useMarketingApi: marketing },
  });
  // watch() only drives the submit button's disabled state.
  // eslint-disable-next-line react-hooks/incompatible-library
  const numberValue = watch('number');

  const send = async (data: SendFormData) => {
    let parsed: unknown;
    if (data.components?.trim()) {
      try {
        parsed = JSON.parse(data.components);
      } catch {
        toast.error(t('cloud.send.badJson'));
        return;
      }
    }
    try {
      await api.sendCloudTemplate(token, {
        number: data.number.trim(),
        name: template.name,
        language: template.language,
        components: parsed,
        marketingMessages: marketing && data.useMarketingApi,
      });
      toast.success(t('cloud.send.sent'));
      onClose();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.send.error'));
    }
  };

  return (
    <form onSubmit={handleSubmit(send)} className="space-y-2 rounded-md border border-primary/40 p-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold">
          {t('cloud.send.title', { name: template.name, language: template.language })}
        </h3>
        <Button type="button" variant="ghost" size="sm" onClick={onClose}>{t('cloud.cancel')}</Button>
      </div>
      <div className="space-y-1">
        <Label htmlFor="tpl-number">{t('cloud.send.number')}</Label>
        <Input id="tpl-number" placeholder="5511999999999" {...register('number')} />
        {errors.number && (
          <p className="text-destructive text-sm">{errors.number.message}</p>
        )}
      </div>
      <div className="space-y-1">
        <Label htmlFor="tpl-components">{t('cloud.send.components')}</Label>
        <textarea
          id="tpl-components"
          className="min-h-20 w-full rounded-md border border-sidebar-border bg-sidebar p-2 font-mono text-xs"
          placeholder='[{"type":"body","parameters":[{"type":"text","text":"12345"}]}]'
          {...register('components')}
        />
      </div>
      {marketing && (
        <label className="flex items-start gap-2 text-xs">
          <input
            type="checkbox"
            className="mt-0.5"
            {...register('useMarketingApi')}
          />
          <span>
            <span className="font-medium">{t('cloud.send.marketingApi')}</span>
            <span className="block text-sidebar-foreground/60">{t('cloud.send.marketingApiHint')}</span>
          </span>
        </label>
      )}
      <Button type="submit" disabled={isSubmitting || !numberValue.trim()}>
        {isSubmitting ? t('cloud.send.sending') : t('cloud.send.send')}
      </Button>
    </form>
  );
}
