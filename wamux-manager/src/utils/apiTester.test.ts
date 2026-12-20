import { AxiosHeaders } from 'axios';
import { describe, expect, it } from 'vitest';

import { buildRequestPath, headersToRecord, pathParamNames } from './apiTester';

describe('API tester request helpers', () => {
  it('extracts unique path parameter names from a template', () => {
    expect(pathParamNames('/ai/{id}')).toEqual(['id']);
    expect(pathParamNames('/groups/{group}/members/{member}/groups/{group}')).toEqual([
      'group',
      'member',
    ]);
    expect(pathParamNames('/ai')).toEqual([]);
  });

  it('reports empty or whitespace-only path parameters without dropping placeholders', () => {
    expect(buildRequestPath('/ai/{id}', { id: '' }, {})).toEqual({
      path: '/ai/{id}',
      missing: ['id'],
    });
    expect(buildRequestPath('/ai/{id}', { id: '   ' }, {})).toEqual({
      path: '/ai/{id}',
      missing: ['id'],
    });
    expect(buildRequestPath('/ai/{id}/sessions/{sessionId}', { id: '' }, {})).toEqual({
      path: '/ai/{id}/sessions/{sessionId}',
      missing: ['id', 'sessionId'],
    });
  });

  it('encodes filled path parameters and query parameters', () => {
    expect(
      buildRequestPath(
        '/groups/{group}/messages/{message}',
        { group: '123@g.us', message: 'a/b c' },
        { limit: '10', empty: '' },
      ),
    ).toEqual({
      path: '/groups/123%40g.us/messages/a%2Fb%20c?limit=10',
      missing: [],
    });
  });

  it('converts AxiosHeaders response headers without forEach()', () => {
    const headers = new AxiosHeaders({
      'content-type': 'application/json',
      'x-test': ['a', 'b'],
    });

    expect(headersToRecord(headers)).toEqual({
      'content-type': 'application/json',
      'x-test': 'a, b',
    });
  });

  it('converts plain, missing, and malformed header objects safely', () => {
    expect(headersToRecord({ 'set-cookie': ['a=1', 'b=2'], empty: null })).toEqual({
      'set-cookie': 'a=1, b=2',
    });
    expect(headersToRecord(null)).toEqual({});
    expect(headersToRecord('not-an-object')).toEqual({});
  });
});
