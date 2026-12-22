export interface Nodo { pasaron: number; rechazadas: number; nivel: number }
export interface Tramo {
  pasaron: number; rechazadas: number; aparte: number;
  redis: number; memoria: number; sinRedis: number;
  nivel: number; esperaMs: number; nodos: Nodo[];
}
export interface Peticion { ms: number; ventana: boolean; dique: boolean }
export type SiFalla = 'local' | 'permitir' | 'negar';

interface Crudo {
  reiniciar(servidores: number, falla: string): string;
  redis(encendido: boolean): void;
  avanzar(ms: number, porSegundo: number, deGolpe: number): string;
  orilla(): string;
}
declare global {
  var Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };
  var dique: Crudo;
}

export class Motor {
  private crudo: Crudo;
  constructor(crudo: Crudo) { this.crudo = crudo; }
  reiniciar(servidores: number, falla: SiFalla) {
    const error = this.crudo.reiniciar(servidores, falla);
    if (error) throw new Error(error);
  }
  redis(encendido: boolean) { this.crudo.redis(encendido); }
  avanzar(ms: number, porSegundo: number, deGolpe = 0): Tramo { return JSON.parse(this.crudo.avanzar(ms, porSegundo, deGolpe)); }
  orilla(): Peticion[] { return JSON.parse(this.crudo.orilla()); }
}

export async function arrancar(bytes: BufferSource): Promise<Motor> {
  const go = new globalThis.Go();
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  void go.run(instance);
  return new Motor(globalThis.dique);
}

let cargado: Promise<Motor> | undefined;
export function cargar(): Promise<Motor> {
  cargado ??= (async () => {
    const base = import.meta.env.BASE_URL;
    await new Promise<void>((bien, mal) => {
      const s = document.createElement('script');
      s.src = `${base}wasm_exec.js`;
      s.onload = () => bien();
      s.onerror = () => mal(new Error('No cargó el arranque de Go'));
      document.head.append(s);
    });
    const r = await fetch(`${base}dique.wasm`);
    if (!r.ok) throw new Error(`No cargó el motor (${r.status})`);
    return arrancar(await r.arrayBuffer());
  })();
  return cargado;
}

/** Suma lo que pasó en el último segundo, a partir de tramos de duración fija. */
export class Segundo {
  private datos: { pasaron: number; aparte: number }[] = [];
  private cuantos: number;
  constructor(cuantos: number) { this.cuantos = cuantos; }
  meter(t: { pasaron: number; aparte: number }) {
    this.datos.push(t);
    if (this.datos.length > this.cuantos) this.datos.shift();
    return this.datos.reduce((a, b) => ({ pasaron: a.pasaron + b.pasaron, aparte: a.aparte + b.aparte }), { pasaron: 0, aparte: 0 });
  }
}
