import React, { useState, useEffect } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  Button,
  Input,
  Label,
  Alert,
  AlertTitle,
  AlertDescription,
} from '@/components/ui';
import { toast } from 'sonner';
import { useForm } from 'react-hook-form';
import { z } from 'zod';
import { zodResolver } from '@hookform/resolvers/zod';
import { AlertCircle, Eye, EyeOff } from 'lucide-react';

import useAuth from '@/hooks/useAuth';
import * as rbacApi from '@/services/api/rbac';
import { COPYRIGHT_LINE, PRODUCT_NAME } from '@/constants/branding';
import { useI18n } from '@/i18n/I18nContext';

export const Login: React.FC = () => {
  const { t } = useI18n();
  const { login, isAuthenticated, apiUrl: defaultApiUrl, apiKey: storedApiKey } = useAuth();
  const navigate = useNavigate();

  const [isLoading, setIsLoading] = useState(false);
  const [loginError, setLoginError] = useState('');
  const [showApiKey, setShowApiKey] = useState(false);
  const [mode, setMode] = useState<'key' | 'password'>('key');
  const [pwApiUrl, setPwApiUrl] = useState(defaultApiUrl);
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');

  // If already authenticated, go straight to the dashboard.
  useEffect(() => {
    if (isAuthenticated) {
      navigate('/manager', { replace: true });
    }
  }, [isAuthenticated, navigate]);

  // Use the current browser origin as the placeholder.
  const currentUrl = window.location.origin;

  const loginSchema = z.object({
    apiUrl: z
      .string()
      .min(1, { message: t('login.urlRequired') })
      .url({ message: t('login.urlInvalid', { example: currentUrl }) })
      .refine((url) => url.startsWith('http://') || url.startsWith('https://'), {
        message: t('login.urlScheme'),
      }),
    apiKey: z
      .string()
      .min(1, { message: t('login.keyRequired') })
      .min(10, { message: t('login.keyTooShort') }),
  });

  type LoginFormData = z.infer<typeof loginSchema>;

  const loginForm = useForm<LoginFormData>({
    resolver: zodResolver(loginSchema),
    defaultValues: {
      apiUrl: defaultApiUrl,
      apiKey: storedApiKey || '',
    },
  });

  const onLoginSubmit = async (data: LoginFormData) => {
    setIsLoading(true);
    setLoginError('');

    try {
      // Validate the API key against the backend (no license check).
      await login(data.apiUrl, data.apiKey);

      toast.success(t('login.success'));
      navigate('/manager', { replace: true });
    } catch (error) {
      const errorMessage =
        error instanceof Error ? error.message : t('login.errorFallback');

      toast.error(t('common.error'), { description: errorMessage });
      setLoginError(errorMessage);
    } finally {
      setIsLoading(false);
    }
  };

  const onPasswordLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setLoginError('');
    const cleanUrl = pwApiUrl.trim().replace(/\/$/, '');
    if (!cleanUrl) {
      setLoginError(t('login.urlRequired'));
      return;
    }
    if (!email.trim()) {
      setLoginError(t('login.emailRequired'));
      return;
    }
    if (!password) {
      setLoginError(t('login.passwordRequired'));
      return;
    }
    setIsLoading(true);
    try {
      const res = await rbacApi.login(cleanUrl, email.trim(), password);
      await login(cleanUrl, res.token);
      toast.success(t('login.success'));
      navigate('/manager', { replace: true });
    } catch (error) {
      const errorMessage = error instanceof Error ? error.message : t('login.errorFallback');
      toast.error(t('common.error'), { description: errorMessage });
      setLoginError(errorMessage);
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center p-4 bg-gradient-to-t from-primary/20 via-background/95 to-background relative">
      <div className="w-full max-w-md space-y-6">
        {/* Logo */}
        <div className="text-center">
          <h1 className="text-3xl font-bold text-primary">{PRODUCT_NAME}</h1>
        </div>

        {/* Form */}
        <div className="bg-background/80 backdrop-blur-sm border rounded-lg p-6 shadow-lg">
          <div className="space-y-2 mb-6">
            <h2 className="text-2xl font-bold">{t('login.heading')}</h2>
            <p className="text-muted-foreground">{t('login.subheading')}</p>
          </div>

          {loginError && (
            <Alert variant="destructive" className="mb-4">
              <AlertCircle className="h-4 w-4" />
              <AlertTitle>{t('common.error')}</AlertTitle>
              <AlertDescription>{loginError}</AlertDescription>
            </Alert>
          )}

          <div role="tablist" className="mb-4 flex gap-1 rounded-lg border border-input/60 bg-background/40 p-1">
            <button
              type="button"
              role="tab"
              aria-selected={mode === 'key'}
              onClick={() => {
                setMode('key');
                setLoginError('');
              }}
              className={`flex-1 rounded-md px-3 py-1.5 text-sm ${mode === 'key' ? 'bg-primary/10 font-medium text-primary' : 'text-muted-foreground hover:bg-accent'}`}
            >
              {t('login.modeKey')}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={mode === 'password'}
              onClick={() => {
                setMode('password');
                setLoginError('');
              }}
              className={`flex-1 rounded-md px-3 py-1.5 text-sm ${mode === 'password' ? 'bg-primary/10 font-medium text-primary' : 'text-muted-foreground hover:bg-accent'}`}
            >
              {t('login.modePassword')}
            </button>
          </div>

          {mode === 'key' && (
          <form onSubmit={loginForm.handleSubmit(onLoginSubmit)} className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="login-apiUrl">{t('login.apiUrl')}</Label>
              <Input
                id="login-apiUrl"
                type="text"
                placeholder={currentUrl}
                disabled={isLoading}
                {...loginForm.register('apiUrl')}
              />
              {loginForm.formState.errors.apiUrl && (
                <p className="text-destructive text-sm">
                  {loginForm.formState.errors.apiUrl.message}
                </p>
              )}
            </div>

            <div className="space-y-2">
              <Label htmlFor="login-apiKey">{t('login.apiKey')} (GLOBAL_API_KEY)</Label>
              <div className="relative">
                <Input
                  id="login-apiKey"
                  type={showApiKey ? 'text' : 'password'}
                  placeholder={t('login.apiKeyPlaceholder')}
                  disabled={isLoading}
                  className="pr-10"
                  {...loginForm.register('apiKey')}
                />
                <button
                  type="button"
                  onClick={() => setShowApiKey((value) => !value)}
                  aria-label={showApiKey ? t('login.hideKey') : t('login.showKey')}
                  title={showApiKey ? t('login.hideKey') : t('login.showKey')}
                  className="absolute inset-y-0 right-0 flex items-center px-3 text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none"
                >
                  {showApiKey ? (
                    <EyeOff className="h-4 w-4" />
                  ) : (
                    <Eye className="h-4 w-4" />
                  )}
                </button>
              </div>
              {loginForm.formState.errors.apiKey && (
                <p className="text-destructive text-sm">
                  {loginForm.formState.errors.apiKey.message}
                </p>
              )}
            </div>

            <div className="text-xs text-muted-foreground">
              <p>{t('login.tip', { product: PRODUCT_NAME })}</p>
            </div>

            <Button type="submit" disabled={isLoading} className="w-full">
              {isLoading ? t('login.submitting') : t('login.submit')}
            </Button>
          </form>
          )}

          {mode === 'password' && (
            <form onSubmit={onPasswordLogin} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="login-pw-apiUrl">{t('login.apiUrl')}</Label>
                <Input
                  id="login-pw-apiUrl"
                  type="text"
                  placeholder={currentUrl}
                  disabled={isLoading}
                  value={pwApiUrl}
                  onChange={(e) => setPwApiUrl(e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="login-email">{t('login.email')}</Label>
                <Input
                  id="login-email"
                  type="email"
                  placeholder={t('login.emailPlaceholder')}
                  disabled={isLoading}
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="login-password">{t('login.password')}</Label>
                <Input
                  id="login-password"
                  type="password"
                  disabled={isLoading}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
              </div>
              <p className="text-xs text-muted-foreground">{t('login.passwordLoginTip')}</p>
              <Button type="submit" disabled={isLoading} className="w-full">
                {isLoading ? t('login.submitting') : t('login.passwordSubmit')}
              </Button>
            </form>
          )}
        </div>

        {/* Terms */}
        <div className="text-center text-xs text-muted-foreground">
          <p>
            {t('login.termsPrefix')}{' '}
            <Link to="/manager/terms" className="underline hover:text-primary">
              {t('login.terms')}
            </Link>{' '}
            {t('login.and')}{' '}
            <Link to="/manager/privacy" className="underline hover:text-primary">
              {t('login.privacy')}
            </Link>
            .
          </p>
          <p className="mt-3">{COPYRIGHT_LINE}</p>
        </div>
      </div>
    </div>
  );
};

export default Login;
