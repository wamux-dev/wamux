import { afterEach, describe, expect, it } from 'vitest';

import { loadDraft, saveDraft } from './drafts';

afterEach(() => {
  localStorage.clear();
});

describe('per-chat drafts', () => {
  it('round-trips a draft per chat', () => {
    saveDraft('inst-1', '5511@s.whatsapp.net', 'hello');
    saveDraft('inst-1', '5512@s.whatsapp.net', 'other chat');

    expect(loadDraft('inst-1', '5511@s.whatsapp.net')).toBe('hello');
    expect(loadDraft('inst-1', '5512@s.whatsapp.net')).toBe('other chat');
    expect(loadDraft('inst-1', '5513@s.whatsapp.net')).toBe('');
    expect(loadDraft('inst-2', '5511@s.whatsapp.net')).toBe('');
  });

  it('an empty draft removes the entry', () => {
    saveDraft('inst-1', '5511@s.whatsapp.net', 'hello');
    saveDraft('inst-1', '5511@s.whatsapp.net', '');

    expect(loadDraft('inst-1', '5511@s.whatsapp.net')).toBe('');
  });

  it('tolerates corrupted storage', () => {
    localStorage.setItem('wamux-drafts:inst-1', '{not json');
    expect(loadDraft('inst-1', '5511@s.whatsapp.net')).toBe('');

    localStorage.setItem('wamux-drafts:inst-1', JSON.stringify({ a: 42, b: 'ok' }));
    expect(loadDraft('inst-1', 'b')).toBe('ok');
    expect(loadDraft('inst-1', 'a')).toBe('');
  });
});
