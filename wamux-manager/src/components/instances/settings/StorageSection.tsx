import { useCallback, useState } from "react";
import { useForm } from "react-hook-form";
import { toast } from "sonner";
import { Button, Switch } from "@/components/ui";
import * as instancesApi from "@/services/api/instances";
import { useI18n } from "@/i18n/I18nContext";
import { useMountLoad } from "@/hooks/useMountLoad";
import type { S3Config } from "@/types/instance";
import { sectionClass } from "./shared";
import '@/i18n/namespaces/instanceSettings';

const EMPTY_S3_CONFIG: S3Config = {
  enabled: false,
  endpoint: "",
  region: "",
  bucket: "",
  accessKey: "",
  secretKey: "",
  pathStyle: false,
  publicUrl: "",
  mediaDelivery: "base64",
};


export default function StorageSection({ token }: { token: string }) {
  const { t } = useI18n();
  const { register, getValues, reset } = useForm<S3Config>({ defaultValues: EMPTY_S3_CONFIG });
  const [secretKeySet, setSecretKeySet] = useState(false);
  const [s3Busy, setS3Busy] = useState<null | "save" | "test" | "delete">(null);

  // Stable load identity (see ChatwootSection): an inline closure would
  // re-run the fetch after every render this load itself triggers.
  const loadStorage = useCallback(async () => {
    const config = await instancesApi.getS3Config(token).catch(() => null);
    if (config) {
      reset({ ...EMPTY_S3_CONFIG, ...config, secretKey: "" });
      setSecretKeySet(Boolean(config.secretKeySet));
    }
  }, [token, reset]);
  useMountLoad(loadStorage);

  const handleSaveS3 = async () => {
    const s3Form = getValues();
    setS3Busy("save");
    try {
      const status = await instancesApi.setS3Config(token, {
        ...s3Form,
        // Empty means "keep the stored secret" on the backend.
        secretKey: s3Form.secretKey || undefined,
      });
      reset({ ...s3Form, ...status, secretKey: "" });
      setSecretKeySet(Boolean(status.secretKeySet));
      toast.success(t('instanceSettings.toast.s3Saved'));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('instanceSettings.toast.s3SaveError'));
    } finally {
      setS3Busy(null);
    }
  };

  const handleTestS3 = async () => {
    setS3Busy("test");
    try {
      const result = await instancesApi.testS3Config(token, getValues());
      toast.success(t('instanceSettings.toast.s3TestOk', { bucket: result.bucket }));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('instanceSettings.toast.s3TestError'));
    } finally {
      setS3Busy(null);
    }
  };

  const handleDeleteS3 = async () => {
    setS3Busy("delete");
    try {
      await instancesApi.deleteS3Config(token);
      reset(EMPTY_S3_CONFIG);
      setSecretKeySet(false);
      toast.success(t('instanceSettings.toast.s3Removed'));
    } catch (e) {
      toast.error(e instanceof Error ? e.message : t('instanceSettings.toast.s3RemoveError'));
    } finally {
      setS3Busy(null);
    }
  };


  return (
          <section id="storage" className={sectionClass(false)}>
            <h2 className="mb-1 text-lg font-semibold text-foreground">
              {t('instanceSettings.nav.storage')}
            </h2>
            <p className="mb-4 text-sm text-muted-foreground">
              {t('instanceSettings.s3.description')}
            </p>
            <div className="space-y-4">
              <label className="flex cursor-pointer items-center justify-between gap-4 rounded-lg border border-input/60 bg-background/40 p-3 text-sm font-medium text-foreground">
                {t('instanceSettings.s3.enabled')}
                <Switch {...register('enabled')} />
              </label>
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                <label className="text-sm">
                  <span className="font-medium">{t('instanceSettings.s3.endpoint')}</span>
                  <input
                    className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                    {...register('endpoint')}
                    placeholder="s3.amazonaws.com"
                  />
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t('instanceSettings.s3.bucket')}</span>
                  <input
                    className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                    {...register('bucket')}
                  />
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t('instanceSettings.s3.region')}</span>
                  <input
                    className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                    {...register('region')}
                  />
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t('instanceSettings.s3.accessKey')}</span>
                  <input
                    className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                    {...register('accessKey')}
                  />
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t('instanceSettings.s3.secretKey')}</span>
                  <input
                    type="password"
                    className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                    {...register('secretKey')}
                    placeholder={secretKeySet ? t('instanceSettings.s3.secretStored') : ''}
                  />
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t('instanceSettings.s3.delivery')}</span>
                  <select
                    className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                    {...register('mediaDelivery')}
                  >
                    <option value="base64">base64</option>
                    <option value="s3">s3</option>
                    <option value="both">both</option>
                  </select>
                </label>
                <label className="text-sm">
                  <span className="font-medium">{t('instanceSettings.s3.publicUrl')}</span>
                  <input
                    className="mt-1 w-full rounded-md border border-input bg-background px-3 py-2 text-sm"
                    {...register('publicUrl')}
                  />
                </label>
                <label className="flex cursor-pointer items-center justify-between gap-3 self-end rounded-lg border border-input/60 bg-background/40 px-3 py-2 text-sm text-foreground">
                  {t('instanceSettings.s3.pathStyle')}
                  <Switch {...register('pathStyle')} />
                </label>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button type="button" variant="outline" onClick={handleTestS3} disabled={s3Busy !== null}>
                  {s3Busy === "test" ? t('instanceSettings.s3.testing') : t('instanceSettings.s3.test')}
                </Button>
                <Button type="button" onClick={handleSaveS3} disabled={s3Busy !== null}>
                  {s3Busy === "save" ? t('instanceSettings.action.saving') : t('instanceSettings.s3.save')}
                </Button>
                <Button type="button" variant="ghost" onClick={handleDeleteS3} disabled={s3Busy !== null}>
                  {t('instanceSettings.s3.remove')}
                </Button>
              </div>
            </div>
          </section>

  );
}
