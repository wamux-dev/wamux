import { act } from 'react';
import { mountUI, waitForUI, type MountedUI } from '@/test/render';
import axios, { AxiosHeaders } from 'axios';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import ApiTester from './ApiTester';

vi.mock('sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}));

vi.mock('@/hooks/useAuth', () => ({
  default: () => ({
    apiUrl: 'http://api.test',
    apiKey: 'global-key',
  }),
}));

vi.mock('@/hooks/useInstances', () => ({
  default: () => ({
    instances: [],
  }),
}));

const SPEC = {
  paths: {
    '/ai/{id}': {
      put: {
        tags: ['AI Agent'],
        summary: "Update the instance's AI agent configuration",
        parameters: [{ name: 'id', in: 'path', required: true, type: 'string' }],
        responses: {},
      },
    },
    '/groups/{group}/members/{member}': {
      post: {
        tags: ['Groups'],
        summary: 'Add a group member',
        responses: {},
      },
    },
  },
};

const buttonContaining = (text: string) =>
  [...document.querySelectorAll('button')].find((b) =>
    (b.textContent ?? '').includes(text),
  ) as HTMLButtonElement | undefined;

function setInputValue(input: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(
    window.HTMLInputElement.prototype,
    'value',
  )!.set!;
  setter.call(input, value);
  input.dispatchEvent(new Event('input', { bubbles: true }));
}

describe('ApiTester', () => {
  let ui: MountedUI;
  let getSpy: ReturnType<typeof vi.spyOn>;
  let requestSpy: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'en');
    ui = mountUI();
    getSpy = vi.spyOn(axios, 'get').mockResolvedValue({ data: SPEC } as never);
    requestSpy = vi.spyOn(axios, 'request').mockResolvedValue({
      status: 200,
      statusText: 'OK',
      data: {},
    } as never);
  });

  afterEach(() => {
    ui.unmount();
    vi.restoreAllMocks();
    localStorage.clear();
  });

  const render = async () => {
    await act(async () => {
      ui.render(
        <I18nProvider>
          <ApiTester />
        </I18nProvider>,
      );
    });
    await waitForUI(() => {
      expect(buttonContaining('/ai/{id}')).toBeTruthy();
    });
  };

  const selectEndpoint = async (path: string) => {
    await act(async () => {
      buttonContaining(path)?.click();
    });
    await waitForUI(() => {
      expect(buttonContaining('Run')).toBeTruthy();
    });
  };

  it('blocks empty path parameters instead of calling /ai/', async () => {
    await render();
    await selectEndpoint('/ai/{id}');

    const idInput = document.querySelector<HTMLInputElement>('input[aria-label="id"]');
    expect(idInput).toBeTruthy();

    await act(async () => {
      buttonContaining('Run')?.click();
    });

    expect(requestSpy).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain(
      'Fill in the required path parameters: id.',
    );
  });

  it('seeds and validates every placeholder from the path template', async () => {
    await render();
    await selectEndpoint('/groups/{group}/members/{member}');

    expect(document.querySelector<HTMLInputElement>('input[aria-label="group"]')).toBeTruthy();
    expect(document.querySelector<HTMLInputElement>('input[aria-label="member"]')).toBeTruthy();

    await act(async () => {
      buttonContaining('Run')?.click();
    });

    expect(requestSpy).not.toHaveBeenCalled();
    expect(document.body.textContent).toContain(
      'Fill in the required path parameters: group, member.',
    );
  });

  it('renders AxiosHeaders on a 404 response instead of throwing forEach is not a function', async () => {
    requestSpy.mockResolvedValue({
      status: 404,
      statusText: 'Not Found',
      data: {
        error: 'Not Found',
        response: { message: ['Cannot PUT /ai/tenant-1'] },
      },
      headers: new AxiosHeaders({
        'content-type': 'application/json',
        'x-request-id': 'req-404',
      }),
    } as never);

    await render();
    await selectEndpoint('/ai/{id}');

    const idInput = document.querySelector<HTMLInputElement>('input[aria-label="id"]')!;
    await act(async () => {
      setInputValue(idInput, 'tenant-1');
    });
    await act(async () => {
      buttonContaining('Run')?.click();
    });

    await waitForUI(() => {
      expect(document.body.textContent).toContain('Cannot PUT /ai/tenant-1');
    });

    expect(requestSpy).toHaveBeenCalledWith(
      expect.objectContaining({
        url: 'http://api.test/ai/tenant-1',
        method: 'PUT',
        headers: expect.objectContaining({ apikey: 'global-key' }),
      }),
    );
    const text = document.body.textContent ?? '';
    expect(text).toContain('404 Not Found');
    expect(text).toContain('x-request-id');
    expect(text).not.toContain('forEach is not a function');
    expect(getSpy).toHaveBeenCalledWith(
      'http://api.test/swagger/doc.json',
      expect.anything(),
    );
  });
});
