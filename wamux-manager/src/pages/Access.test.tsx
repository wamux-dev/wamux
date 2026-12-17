import { act } from 'react';
import { mountUI, type MountedUI } from '@/test/render';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import * as rbacApi from '@/services/api/rbac';
import Access from './Access';

vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

vi.mock('@/services/api/rbac', async (original) => ({
  ...(await original<typeof rbacApi>()),
  listUsers: vi.fn(),
  createUser: vi.fn(),
  deleteUser: vi.fn(),
  listTokens: vi.fn(),
  createToken: vi.fn(),
  revokeToken: vi.fn(),
}));

const USER: rbacApi.RBACUser = {
  id: 'u1',
  name: 'Alice',
  email: 'alice@example.com',
  role: 'operator',
  createdAt: '2026-01-01T00:00:00Z',
};

const TOKEN: rbacApi.RBACToken = {
  id: 't1',
  userId: 'u1',
  userName: 'Alice',
  userRole: 'operator',
  name: 'ci',
  tokenPrefix: 'wmx_12345678',
  instanceIds: ['inst-1'],
  createdAt: '2026-01-01T00:00:00Z',
  active: true,
};

const flush = async () => {
  await act(async () => {
    await Promise.resolve();
    await Promise.resolve();
  });
};

function setValue(el: HTMLInputElement | HTMLSelectElement, value: string) {
  const proto =
    el instanceof HTMLSelectElement
      ? window.HTMLSelectElement.prototype
      : window.HTMLInputElement.prototype;
  const setter = Object.getOwnPropertyDescriptor(proto, 'value')!.set!;
  setter.call(el, value);
  el.dispatchEvent(new Event(el instanceof HTMLSelectElement ? 'change' : 'input', { bubbles: true }));
}

describe('Access page', () => {
  let ui: MountedUI;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'en');
    ui = mountUI();
    vi.mocked(rbacApi.listUsers).mockResolvedValue([]);
    vi.mocked(rbacApi.listTokens).mockResolvedValue([]);
    vi.mocked(rbacApi.createUser).mockResolvedValue(USER);
    vi.mocked(rbacApi.createToken).mockResolvedValue({ token: 'wmx_secret_token', tokenInfo: TOKEN });
    vi.mocked(rbacApi.revokeToken).mockResolvedValue(undefined);
    vi.mocked(rbacApi.deleteUser).mockResolvedValue(undefined);
  });

  afterEach(() => {
    ui.unmount();
    localStorage.clear();
    vi.clearAllMocks();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <Access />
        </I18nProvider>
      );
    });
    await flush();
  };

  const button = (label: string) =>
    [...document.querySelectorAll('button')].find((b) => b.textContent?.trim() === label) as
      | HTMLButtonElement
      | undefined;

  it('creates a user and a scoped token showing the secret once, then revokes it', async () => {
    await render();
    const nameInput = document.querySelector<HTMLInputElement>('input[placeholder="Name"]')!;
    await act(async () => {
      setValue(nameInput, 'Alice');
    });
    const emailInput = document.querySelector<HTMLInputElement>(
      'input[placeholder="Email (optional)"]'
    )!;
    await act(async () => {
      setValue(emailInput, 'alice@example.com');
    });
    await act(async () => {
      button('Create user')?.click();
    });
    await flush();
    expect(rbacApi.createUser).toHaveBeenCalledWith({
      name: 'Alice',
      email: 'alice@example.com',
      role: 'operator',
    });
    expect(document.body.textContent).toContain('Alice');

    const tokenName = document.querySelector<HTMLInputElement>(
      'input[placeholder="Token name"]'
    )!;
    const scope = document.querySelector<HTMLInputElement>(
      'input[placeholder="Instances (comma-separated IDs; empty = all)"]'
    )!;
    await act(async () => {
      setValue(tokenName, 'ci');
      setValue(scope, 'inst-1, inst-2');
    });
    vi.mocked(rbacApi.listTokens).mockResolvedValue([TOKEN]);
    await act(async () => {
      button('Create token')?.click();
    });
    await flush();
    expect(rbacApi.createToken).toHaveBeenCalledWith(
      expect.objectContaining({ userId: 'u1', name: 'ci', instanceIds: ['inst-1', 'inst-2'] })
    );
    expect(document.body.textContent).toContain('wmx_secret_token');

    await act(async () => {
      button('Revoke')?.click();
    });
    await flush();
    expect(rbacApi.revokeToken).toHaveBeenCalledWith('t1');
  });
});
