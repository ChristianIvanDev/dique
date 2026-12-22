import { readFileSync } from 'node:fs';
import { beforeAll, describe, expect, it } from 'vitest';
import { arrancar, Segundo, type Motor, type Tramo } from './motor';

let m: Motor;
beforeAll(async () => {
  (0, eval)(readFileSync('public/wasm_exec.js', 'utf8'));
  m = await arrancar(readFileSync('public/dique.wasm'));
});
const correr = (segundos: number, ritmo: number) => {
  const t: Tramo[] = [];
  for (let i = 0; i < segundos * 10; i++) t.push(m.avanzar(100, ritmo));
  return (k: 'pasaron' | 'aparte' | 'sinRedis' | 'memoria') => t.reduce((a, x) => a + x[k], 0);
};

describe('el motor compilado', () => {
  it('no da más permiso por tener más servidores', () => {
    for (const n of [1, 3, 5]) {
      m.reiniciar(n, 'local');
      const suma = correr(10, 200);
      expect(suma('pasaron')).toBeGreaterThanOrEqual(119);
      expect(suma('pasaron')).toBeLessThanOrEqual(120);
      expect(suma('aparte')).toBeGreaterThanOrEqual(119 * n);
    }
  });
  it('hace lo que dice la regla con Redis apagado, y vuelve', () => {
    m.redis(false);
    m.reiniciar(3, 'negar');
    expect(correr(2, 50)('pasaron')).toBe(0);
    m.reiniciar(3, 'permitir');
    expect(correr(2, 50)('pasaron')).toBe(100);
    m.redis(true);
    correr(2, 50);
    expect(correr(1, 50)('sinRedis')).toBe(0);
  });
  it('compara la orilla de la ventana', () => {
    const o = m.orilla();
    expect(o.filter((p) => p.ventana)).toHaveLength(20);
    expect(o.filter((p) => p.dique)).toHaveLength(11);
  });
  it('rechaza una cantidad imposible de servidores', () => expect(() => m.reiniciar(9, 'local')).toThrow());
});

it('el último segundo olvida lo viejo', () => {
  const s = new Segundo(2);
  s.meter({ pasaron: 5, aparte: 9 });
  s.meter({ pasaron: 1, aparte: 1 });
  expect(s.meter({ pasaron: 2, aparte: 3 })).toEqual({ pasaron: 3, aparte: 4 });
});
