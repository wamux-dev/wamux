import assert from 'node:assert/strict';
import { describe, it } from 'node:test';

import { WaMux, WaMuxError } from '../dist/index.js';

function mockFetch(handler) {
  const calls = [];
  const fetchImpl = async (url, init) => {
    calls.push({ url: String(url), init });
    const { status = 200, body } = handler(String(url), init, calls.length);
    return {
      ok: status >= 200 && status < 300,
      status,
      text: async () => (typeof body === 'string' ? body : JSON.stringify(body)),
    };
  };
  return { calls, fetchImpl };
}

const headerOf = (call, name) => call.init.headers[name];

describe('WaMux client', () => {
  it('requires a key', () => {
    assert.throws(() => new WaMux({ baseUrl: 'http://x' }), /apiKey/);
  });

  it('sends the admin key and unwraps the envelope', async () => {
    const { calls, fetchImpl } = mockFetch(() => ({
      body: { message: 'success', data: [{ id: 'i1' }] },
    }));
    const client = new WaMux({ baseUrl: 'http://x/', apiKey: 'adm', fetch: fetchImpl });
    const list = await client.instances.list();
    assert.deepEqual(list, [{ id: 'i1' }]);
    assert.equal(calls[0].url, 'http://x/instance/all');
    assert.equal(headerOf(calls[0], 'apikey'), 'adm');
  });

  it('strips trailing slashes from the base URL', async () => {
    const { calls, fetchImpl } = mockFetch(() => ({
      body: { message: 'success', data: [] },
    }));
    const client = new WaMux({ baseUrl: 'http://x///', apiKey: 'adm', fetch: fetchImpl });
    await client.instances.list();
    assert.equal(calls[0].url, 'http://x/instance/all');
  });

  it('passes bare (unenveloped) payloads through', async () => {
    const { fetchImpl } = mockFetch(() => ({ body: { id: 'i2', name: 'loja' } }));
    const client = new WaMux({ baseUrl: 'http://x', apiKey: 'adm', fetch: fetchImpl });
    assert.deepEqual(await client.instances.create({ instanceName: 'loja' }), {
      id: 'i2',
      name: 'loja',
    });
  });

  it('scopes instance tokens with withInstanceToken without mutating the original', async () => {
    const { calls, fetchImpl } = mockFetch(() => ({ body: { message: 'success', data: {} } }));
    const client = new WaMux({ baseUrl: 'http://x', apiKey: 'adm', fetch: fetchImpl });
    const scoped = client.withInstanceToken('inst-token');
    await scoped.send.text({ number: '5511999999999', text: 'oi' });
    assert.equal(headerOf(calls[0], 'apikey'), 'inst-token');
    assert.equal(calls[0].url, 'http://x/send/text');
    assert.deepEqual(JSON.parse(calls[0].init.body), {
      number: '5511999999999',
      text: 'oi',
    });
    await client.instances.list();
    assert.equal(headerOf(calls[1], 'apikey'), 'adm');
  });

  it('sends media files as multipart and URLs as JSON', async () => {
    const { calls, fetchImpl } = mockFetch(() => ({ body: { message: 'success', data: {} } }));
    const client = new WaMux({ baseUrl: 'http://x', instanceToken: 't', fetch: fetchImpl });

    await client.send.media({
      number: '5511999999999',
      type: 'image',
      caption: 'foto',
      filename: 'a.jpg',
      file: new Uint8Array([1, 2, 3]),
    });
    const form = calls[0].init.body;
    assert.ok(form instanceof FormData);
    assert.equal(form.get('number'), '5511999999999');
    assert.equal(form.get('type'), 'image');
    assert.equal(form.get('caption'), 'foto');
    const sent = form.get('file');
    assert.equal(sent.name, 'a.jpg');
    assert.equal(sent.size, 3);
    assert.equal(headerOf(calls[0], 'content-type'), undefined);

    await client.send.media({
      number: '5511999999999',
      type: 'document',
      url: 'https://example.com/f.pdf',
    });
    assert.equal(headerOf(calls[1], 'content-type'), 'application/json');
    assert.deepEqual(JSON.parse(calls[1].init.body), {
      number: '5511999999999',
      type: 'document',
      url: 'https://example.com/f.pdf',
    });
  });

  it('maps API errors to WaMuxError with status and code', async () => {
    const { fetchImpl } = mockFetch(() => ({
      status: 429,
      body: { error: 'avatar rate limit exceeded; retry shortly', code: 'AVATAR_RATE_LIMITED' },
    }));
    const client = new WaMux({ baseUrl: 'http://x', instanceToken: 't', fetch: fetchImpl });
    await assert.rejects(client.user.avatar('5511999999999'), (err) => {
      assert.ok(err instanceof WaMuxError);
      assert.equal(err.status, 429);
      assert.equal(err.code, 'AVATAR_RATE_LIMITED');
      return true;
    });
  });

  it('handles non-JSON error bodies', async () => {
    const { fetchImpl } = mockFetch(() => ({ status: 502, body: 'bad gateway' }));
    const client = new WaMux({ baseUrl: 'http://x', instanceToken: 't', fetch: fetchImpl });
    await assert.rejects(client.server.health(), (err) => {
      assert.ok(err instanceof WaMuxError);
      assert.equal(err.status, 502);
      assert.match(err.message, /502/);
      return true;
    });
  });

  it('normalizes QR casing (both spellings) and pairing codes', async () => {
    const { fetchImpl } = mockFetch((url) =>
      url.endsWith('/instance/qr')
        ? { body: { message: 'success', data: { Qrcode: 'AA==', Code: '1234', connected: false } } }
        : { body: { message: 'success', data: { PairingCode: 'ABCD-1234' } } }
    );
    const client = new WaMux({ baseUrl: 'http://x', instanceToken: 't', fetch: fetchImpl });
    assert.deepEqual(await client.instances.qrcode(), {
      qrcode: 'AA==',
      code: '1234',
      paired: undefined,
      connected: false,
    });
    assert.equal(await client.instances.pair({ phone: '5511999999999' }), 'ABCD-1234');
  });

  it('history returns messages with hasMore from the envelope', async () => {
    const { calls, fetchImpl } = mockFetch(() => ({
      body: { message: 'success', data: [{ id: 'm1' }], has_more: true },
    }));
    const client = new WaMux({ baseUrl: 'http://x', instanceToken: 't', fetch: fetchImpl });
    const page = await client.chat.history('5511999999999@s.whatsapp.net', { limit: 1 });
    assert.equal(page.length, 1);
    assert.equal(page.hasMore, true);
    assert.match(calls[0].url, /chat=5511999999999%40s\.whatsapp\.net/);
    assert.match(calls[0].url, /limit=1/);
  });

  it('raw passes method/path/body through with envelope unwrapping', async () => {
    const { calls, fetchImpl } = mockFetch(() => ({
      body: { message: 'success', data: { ok: 1 } },
    }));
    const client = new WaMux({ baseUrl: 'http://x', instanceToken: 't', fetch: fetchImpl });
    const out = await client.raw('POST', '/group/create', {
      groupName: 'Equipe',
      participants: ['5511999999999'],
    });
    assert.deepEqual(out, { ok: 1 });
    assert.equal(calls[0].init.method, 'POST');
    assert.match(calls[0].url, /\/group\/create$/);
    assert.deepEqual(JSON.parse(calls[0].init.body), {
      groupName: 'Equipe',
      participants: ['5511999999999'],
    });
  });

  it('avatars posts the batch shape', async () => {
    const { calls, fetchImpl } = mockFetch(() => ({
      body: {
        message: 'success',
        data: [
          { jid: '5511999999999@s.whatsapp.net', url: 'https://pps.example/x.jpg' },
          { jid: '120363000000000001@g.us' },
        ],
      },
    }));
    const client = new WaMux({ baseUrl: 'http://x', instanceToken: 't', fetch: fetchImpl });
    const results = await client.user.avatars([
      '5511999999999@s.whatsapp.net',
      '120363000000000001@g.us',
    ]);
    assert.equal(results[0].url, 'https://pps.example/x.jpg');
    assert.equal(results[1].url, undefined);
    assert.deepEqual(JSON.parse(calls[0].init.body), {
      number: ['5511999999999@s.whatsapp.net', '120363000000000001@g.us'],
      preview: true,
    });
  });
});
