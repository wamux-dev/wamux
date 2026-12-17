import { describe, expect, it } from 'vitest';
import { toCurl } from './curl';

describe('toCurl', () => {
  it('renders method, url, headers and JSON body', () => {
    const out = toCurl({
      method: 'post',
      url: 'http://localhost:8081/send/text',
      headers: { apikey: 'secret', 'Content-Type': 'application/json' },
      body: { number: '5511999999999', text: "it's ok" },
    });
    expect(out).toContain("curl -X POST 'http://localhost:8081/send/text'");
    expect(out).toContain("-H 'apikey: secret'");
    expect(out).toContain("-H 'Content-Type: application/json'");
    expect(out).toContain('--data-raw');
    expect(out).toContain('5511999999999');
  });

  it('escapes single quotes in values', () => {
    const out = toCurl({ method: 'GET', url: "http://x/a'b" });
    expect(out).toContain(`'http://x/a'\\''b'`);
  });

  it('omits the body when undefined or null', () => {
    expect(toCurl({ method: 'GET', url: 'http://x' })).toBe("curl -X GET 'http://x'");
    expect(toCurl({ method: 'GET', url: 'http://x', body: null })).toBe(
      "curl -X GET 'http://x'"
    );
  });
});
