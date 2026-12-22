import { useEffect, useRef } from 'react';
import type { Tramo } from './motor';

interface Gota { x: number; y: number; vx: number; vy: number; pasa: boolean; fondo: number }

/** Dibuja la presa: gotas que caen de cada servidor y se quedan o se desbordan. Solo pinta; quien decide es el motor. */
export function Presa({ servidores, compartida, tramo }: { servidores: number; compartida: boolean; tramo: { actual: Tramo | null; vez: number } }) {
  const lienzo = useRef<HTMLCanvasElement>(null);
  const ref = useRef({ servidores, compartida, tramo });
  ref.current = { servidores, compartida, tramo };

  useEffect(() => {
    const c = lienzo.current!;
    const g = c.getContext('2d')!;
    const quieto = matchMedia('(prefers-reduced-motion: reduce)');
    let gotas: Gota[] = [];
    let niveles: number[] = [];
    let vista = 0;
    let cuadro = 0;
    let antes = performance.now();
    let tinta: Record<string, string> = {};
    const colores = () => {
      // light-dark() solo se resuelve en una propiedad de color: se lee de un elemento de prueba.
      const p = document.createElement('i');
      c.parentElement!.append(p);
      for (const n of ['agua', 'agua-2', 'muro', 'muro-2', 'rojo', 'tenue']) { p.style.color = `var(--${n})`; tinta[n] = getComputedStyle(p).color; }
      p.remove();
    };
    colores();
    const oscuro = matchMedia('(prefers-color-scheme: dark)');
    oscuro.addEventListener('change', colores);

    const pintar = (ahora: number) => {
      cuadro = requestAnimationFrame(pintar);
      const { servidores: n, compartida: junta, tramo: { actual: t, vez } } = ref.current;
      const dt = Math.min((ahora - antes) / 1000, 0.05);
      antes = ahora;
      const escala = devicePixelRatio || 1;
      const w = c.clientWidth, h = c.clientHeight;
      if (c.width !== Math.round(w * escala) || c.height !== Math.round(h * escala)) { c.width = Math.round(w * escala); c.height = Math.round(h * escala); }
      g.setTransform(escala, 0, 0, escala, 0, 0);
      g.clearRect(0, 0, w, h);

      const presas = junta ? 1 : n;
      const muro = Math.max(16, w * 0.032);
      const ancho = w / presas;
      const borde = 78, piso = h - 26;
      const metas = junta ? [t?.nivel ?? 0] : Array.from({ length: n }, (_, i) => t?.nodos[i]?.nivel ?? 0);
      if (niveles.length !== presas) niveles = metas;
      niveles = niveles.map((v, i) => v + (metas[i]! - v) * Math.min(dt * 12, 1));

      if (t && vez !== vista) {
        vista = vez;
        if (!quieto.matches) t.nodos.forEach((nodo, i) => {
          const x = junta ? ((w - muro) * (i + 0.5)) / n : ancho * i + (ancho - muro) / 2;
          const soltar = (cuantas: number, pasa: boolean) => {
            for (let k = 0; k < Math.min(cuantas, 6) && gotas.length < 260; k++) {
              gotas.push({ x: x + (Math.random() - 0.5) * 12, y: 34 - Math.random() * 30, vx: 0, vy: 130, pasa, fondo: junta ? 0 : i });
            }
          };
          soltar(nodo.pasaron, true);
          soltar(nodo.rechazadas, false);
        });
      }

      for (let i = 0; i < presas; i++) {
        const x0 = ancho * i, x1 = x0 + ancho - muro;
        const y = piso - (piso - borde) * niveles[i]!;
        g.beginPath();
        g.moveTo(x0, piso);
        for (let x = x0; x <= x1 + 1; x += 6) g.lineTo(Math.min(x, x1), y + (quieto.matches ? 0 : Math.sin(x / 26 + ahora / 520) * 2.4));
        g.lineTo(x1, piso);
        const f = g.createLinearGradient(0, borde, 0, piso);
        f.addColorStop(0, tinta['agua']!); f.addColorStop(1, tinta['agua-2']!);
        g.fillStyle = f; g.fill();
        g.setLineDash([5, 6]); g.strokeStyle = tinta['tenue']!; g.lineWidth = 1;
        g.beginPath(); g.moveTo(x0, borde); g.lineTo(x1, borde); g.stroke(); g.setLineDash([]);
        // El muro y la salida constante por debajo
        g.fillStyle = tinta['muro']!;
        g.beginPath(); g.moveTo(x1, borde - 12); g.lineTo(x1 + muro * 0.55, borde - 12); g.lineTo(x1 + muro, piso); g.lineTo(x1, piso); g.fill();
        g.fillStyle = tinta['muro-2']!; g.fillRect(x0, piso, ancho, 5);
        if (niveles[i]! > 0.004) { g.fillStyle = tinta['agua']!; g.fillRect(x1 - 2, piso - 12, muro + 2, 7); g.fillRect(x1 + muro - 5, piso - 12, 5, 34); }
      }

      for (const q of gotas) {
        q.vy += 620 * dt; q.y += q.vy * dt; q.x += q.vx * dt;
        // La rechazada rebota en el borde y sale; nunca toca el agua
        if (!q.pasa && q.vx === 0 && q.y > borde - 14) { q.vy = -150 - Math.random() * 90; q.vx = (Math.random() < 0.5 ? -1 : 1) * (60 + Math.random() * 120); q.y = borde - 14; }
        g.fillStyle = q.pasa ? tinta['agua']! : tinta['rojo']!;
        g.beginPath();
        if (q.pasa) g.arc(q.x, q.y, 4.2, 0, 7); else g.rect(q.x - 3.8, q.y - 3.8, 7.6, 7.6);
        g.fill();
      }
      gotas = gotas.filter((q) => (q.pasa ? q.fondo < presas && q.y < piso - (piso - borde) * niveles[q.fondo]! : q.vx === 0 || q.y < borde + 6) && q.x > -10 && q.x < w + 10);
    };
    cuadro = requestAnimationFrame(pintar);
    return () => { cancelAnimationFrame(cuadro); oscuro.removeEventListener('change', colores); };
  }, []);

  return (
    <div className="presa">
      <ol className="bocas" style={{ gridTemplateColumns: `repeat(${servidores}, 1fr)` }}>
        {Array.from({ length: servidores }, (_, i) => <li key={i}><span>Servidor </span>{i + 1}</li>)}
      </ol>
      <canvas ref={lienzo} aria-hidden="true" />
    </div>
  );
}
