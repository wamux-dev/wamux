# Bun + jsdom ≥ 30.1 (frontend tests) — resolved in Bun 1.5

## Histórico

Entre Bun 1.4.2 e 1.4.4, `jsdom >= 30.1` quebrava o ambiente jsdom do Vitest:

```
TypeError: 'addEventListener' called on an object that is not a valid instance of EventTarget.
```

Causa: jsdom 30.1 passou a construir a janela com
`vm.createContext(vm.constants.DONT_CONTEXTIFY)` e a marcar wrappers com campos
privados. Nessas versões do Bun, `createContext(DONT_CONTEXTIFY)` devolvia um
objeto diferente do `globalThis` do contexto, então a checagem de marca falhava
no worker do Vitest. Por isso o projeto fixou `jsdom` em `30.0.0` e cogitou
manter um fallback Node no CI.

Referências: oven-sh/bun #45198, #45102 e #43671.

## Estado atual

**Resolvido no Bun 1.5** (#45102/#45198, ver as notas de lançamento: jsdom 30 e
31 iniciam normalmente sob Vitest e `bun test`). O projeto agora usa
`jsdom@31.3.0` sem pin, o Dockerfile e o workflow `manager-tests` usam Bun 1.5,
e não há fallback Node no CI.

Validação feita com Bun 1.5.0 em `wamux-manager/`:

```bash
bun install --frozen-lockfile
bun run lint
bun run build
bun run test
```

Todos passam (388 testes).

## Workaround restante (não é do Bun)

`src/test/setup.ts` ainda substitui `URL.createObjectURL`/`revokeObjectURL` por
um stub determinístico: nem o runner embutido do Bun 1.5 nem o Vitest 5
conseguem ler os bytes de um `Blob` do jsdom 31 nessa função. O problema ocorre
também no Bun 1.4 e em Node; é uma incompatibilidade do ambiente jsdom, não o
bug de `node:vm`. Remover o stub exige uma versão do jsdom/runner que corrija
essa leitura.

O runner de testes agora é o `bun test --isolate` embutido (compatível com as
importações `from 'vitest'` usadas pelos testes); `vitest` e
`@vitest/coverage-v8` foram removidos, e `bun-types/vitest` fornece os tipos.
`--isolate` é necessário para que stubs globais de um arquivo não vazem para
outro. Testes que esperam queries assíncronas usam `waitForUI()` (em
`src/test/render.tsx`), que roda `vi.waitFor` dentro de `act()`: sem isso o
runner do Bun avisava que atualizações do React ocorriam fora de `act()`.
