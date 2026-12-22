import { useEffect, useMemo, useRef, useState } from 'react';
import { abrirDescargo, Aviso } from './Aviso';
import { cargar, Segundo, type Motor, type Peticion, type SiFalla, type Tramo } from './motor';
import { Presa } from './Presa';

const REPO = 'https://github.com/ChristianIvanDev/dique';
const PASO = 100;
const PUNTOS = 200;
const LIMITE = 10;
const RAFAGA = 20;

const FALLA: Record<SiFalla, string> = {
  local: 'cada servidor cuenta aparte',
  permitir: 'todo pasa',
  negar: 'nada pasa',
};

export function App() {
  const [motor, setMotor] = useState<Motor | null>(null);
  const [error, setError] = useState('');
  const [servidores, setServidores] = useState(3);
  const [ritmo, setRitmo] = useState(40);
  const [redis, setRedis] = useState(true);
  const [falla, setFalla] = useState<SiFalla>('local');
  const [pausa, setPausa] = useState(false);
  const [tramo, setTramo] = useState<{ actual: Tramo | null; vez: number }>({ actual: null, vez: 0 });
  const [serie, setSerie] = useState<{ pasaron: number; aparte: number }[]>([]);
  const golpe = useRef(0);
  const segundo = useRef(new Segundo(1000 / PASO));

  useEffect(() => { cargar().then(setMotor, (e: Error) => setError(e.message)); }, []);
  useEffect(() => {
    if (!motor) return;
    motor.reiniciar(servidores, falla);
    segundo.current = new Segundo(1000 / PASO);
    setSerie([]);
  }, [motor, servidores, falla]);
  useEffect(() => motor?.redis(redis), [motor, redis]);
  useEffect(() => {
    if (!motor || pausa) return;
    const reloj = setInterval(() => {
      if (document.hidden) return;
      const t = motor.avanzar(PASO, ritmo, golpe.current);
      golpe.current = 0;
      const punto = segundo.current.meter(t);
      setTramo((a) => ({ actual: t, vez: a.vez + 1 }));
      setSerie((s) => [...s.slice(1 - PUNTOS), punto]);
    }, PASO);
    return () => clearInterval(reloj);
  }, [motor, pausa, ritmo]);

  const orilla = useMemo(() => motor?.orilla() ?? [], [motor]);
  const t = tramo.actual;
  const ultimo = serie.at(-1);
  // «sinRedis» viene del motor y no del botón: Dique tarda un momento en notar la caída y otro en notar la vuelta.
  const solo = !!t && t.sinRedis > 0 || !redis;
  const quien = !t || t.redis + t.memoria + t.sinRedis === 0 ? 'Sin tráfico'
    : t.sinRedis > 0 ? `Sin Redis: ${FALLA[falla]}`
    : t.memoria > t.redis ? 'Casi todo se rechaza de memoria, sin preguntar a Redis' : 'Redis lleva una sola cuenta';

  return (
    <div className="app">
      <header className="cabecera">
        <a className="marca" href="."><img src="favicon.svg" width="34" height="34" alt="" />Dique</a>
        <a className="boton" href={REPO}>Ver el código</a>
      </header>
      <main>
        <section className="entrada">
          <h1>Diez por segundo son diez, aunque tengas cinco servidores.</h1>
          <p>Dique decide qué peticiones entran a una API para que un solo cliente no la tumbe. Todos los servidores comparten la cuenta. Abre la llave, agrega servidores y apaga Redis.</p>
        </section>

        {error && <p className="falla" role="alert">No se pudo cargar la demostración: {error}. Recarga la página.</p>}

        <section className="tablero" aria-label="Simulador">
          <div className="obra">
            <Presa servidores={servidores} compartida={!solo} tramo={tramo} />
            <p className="quien">{motor || error ? quien : 'Cargando el motor…'}</p>
          </div>

          <div className="mandos">
            <label className="mando">
              <span>Tráfico del cliente <output>{ritmo} por segundo</output></span>
              <input type="range" min="0" max="120" step="5" value={ritmo} onChange={(e) => setRitmo(+e.target.value)} />
            </label>
            <label className="mando">
              <span>Servidores <output>{servidores}</output></span>
              <input type="range" min="1" max="5" value={servidores} onChange={(e) => setServidores(+e.target.value)} />
            </label>
            <div className="botones">
              <button type="button" className="boton" disabled={!motor || pausa} onClick={() => { golpe.current += 50; }}>50 de golpe</button>
              <button type="button" className="boton" disabled={!motor} aria-pressed={pausa} onClick={() => setPausa(!pausa)}>{pausa ? 'Seguir' : 'Pausar'}</button>
            </div>
            <fieldset className="redis">
              <legend>Redis</legend>
              <label className="interruptor">
                <input type="checkbox" role="switch" checked={redis} onChange={(e) => setRedis(e.target.checked)} />
                <span>{redis ? 'Encendido' : 'Apagado'}</span>
              </label>
              <label className="elige">Si se cae,
                <select value={falla} onChange={(e) => setFalla(e.target.value as SiFalla)}>
                  {Object.entries(FALLA).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
                </select>
              </label>
            </fieldset>
          </div>

          <Grafica serie={serie} servidores={servidores} pasaron={ultimo?.pasaron ?? 0} aparte={ultimo?.aparte ?? 0} />
        </section>

        <section className="orilla">
          <div>
            <h2>El hueco de contar por ventana</h2>
            <p>Lo más común es contar desde cero en cada segundo. Diez peticiones al final de uno y diez al inicio del siguiente pasan todas: veinte en dos décimas, con un límite de diez.</p>
            <p>Dique no tiene orillas. Cada petición sube el nivel y el nivel baja a ritmo constante, así que el cambio de segundo no significa nada.</p>
          </div>
          <Orilla lista={orilla} />
        </section>

        <section className="porque">
          <h2>Lo que pasa cuando algo sale mal</h2>
          <dl>
            <div><dt>Dos servidores preguntan a la vez</dt><dd>La cuenta entera corre dentro de Redis en un solo paso. Ninguna otra petición puede meterse a la mitad.</dd></div>
            <div><dt>Un cliente insiste sin parar</dt><dd>Cada servidor recuerda hasta cuándo está rechazado y contesta solo. Quien más insiste es quien menos trabajo le da a Redis.</dd></div>
            <div><dt>Redis se congela</dt><dd>Tras tres fallas seguidas se deja de esperarlo. Cada servidor manda una petición por segundo a ver si ya volvió.</dd></div>
            <div><dt>Los relojes no coinciden</dt><dd>La hora la pone Redis, así que un servidor adelantado no regala permisos.</dd></div>
          </dl>
        </section>
      </main>
      <footer>
        <p>Las decisiones las toma el código Go del servicio, compilado para el navegador. Redis está simulado y el tráfico es ficticio.</p>
        <p>Hecho por <a href="https://christianivandev.github.io/">Christian Espinoza</a>. <button type="button" className="enlace-descargo" onClick={abrirDescargo}>Descargo de responsabilidad</button></p>
      </footer>
      <Aviso clave="dique:descargo:v1" nombre="Dique" fuenteOficial="tu propio tráfico y tu propio Redis"
        especificos={[<><strong>No es una medición.</strong> El reloj avanza a mano para que se vea; la velocidad real depende de tu red y de tu equipo.</>,
          <><strong>Un límite no es toda la seguridad.</strong> No sustituye el inicio de sesión ni detiene un ataque repartido entre muchos clientes.</>]} />
    </div>
  );
}

function Grafica({ serie, servidores, pasaron, aparte }: { serie: { pasaron: number; aparte: number }[]; servidores: number; pasaron: number; aparte: number }) {
  const W = 1000, H = 170;
  const tope = Math.max(35, ...serie.map((p) => p.aparte)) * 1.1;
  const y = (v: number) => H - (v / tope) * H;
  const linea = (k: 'pasaron' | 'aparte') => serie.map((p, i) => `${((i + PUNTOS - serie.length) / (PUNTOS - 1)) * W},${y(p[k]).toFixed(1)}`).join(' ');
  return (
    <div className="grafica">
      <h2>Peticiones que pasaron en el último segundo</h2>
      <dl className="cuentas">
        <div className="con"><dt>Con Dique</dt><dd>{pasaron}</dd></div>
        <div className="sin"><dt>Si cada servidor contara aparte</dt><dd>{aparte}</dd></div>
        <div><dt>Límite sostenido</dt><dd>{LIMITE}</dd></div>
      </dl>
      <svg viewBox={`0 0 ${W} ${H}`} preserveAspectRatio="none" role="img" aria-label={`En el último segundo pasaron ${pasaron} con Dique y habrían pasado ${aparte} contando aparte.`}>
        <line x1="0" x2={W} y1={y(LIMITE)} y2={y(LIMITE)} className="tope" />
        <polyline points={linea('aparte')} className="linea sin" />
        <polyline points={linea('pasaron')} className="linea con" />
      </svg>
      <p className="nota">Últimos 20 segundos. La línea punteada es el límite: {LIMITE} por segundo, con {RAFAGA} de golpe si el cliente había estado callado. {servidores === 1 ? 'Con un solo servidor las dos líneas son la misma.' : `Contando aparte, ${servidores} servidores dejan pasar hasta ${servidores} veces el límite.`}</p>
    </div>
  );
}

function Orilla({ lista }: { lista: Peticion[] }) {
  const filas = [['Contando por ventana', 'ventana'], ['Con Dique', 'dique']] as const;
  return (
    <div className="tiras">
      {filas.map(([nombre, k]) => (
        <div key={k} className="tira">
          <p>{nombre} <b>{lista.filter((p) => p[k]).length} de {lista.length} pasan</b></p>
          <div className="tira__riel" aria-hidden="true">
            {lista.map((p) => <i key={p.ms} className={p[k] ? 'si' : 'no'} style={{ left: `${((p.ms - 890) / 210) * 100}%` }} />)}
          </div>
        </div>
      ))}
      <p className="nota tiras__pie"><span>segundo 1</span><span>segundo 2</span></p>
    </div>
  );
}
