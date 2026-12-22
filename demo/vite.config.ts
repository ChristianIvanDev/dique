/// <reference types="vitest/config" />
import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';

/**
 * Política de seguridad del contenido. GitHub Pages no deja poner cabeceras, así que va como
 * <meta>. Solo en la versión publicada: en desarrollo, Vite y React inyectan scripts en línea.
 * 'wasm-unsafe-eval' permite compilar el motor de WebAssembly y nada más: no habilita eval.
 * connect-src 'self' basta para cargar el .wasm.
 */
const CSP = [
  "default-src 'self'",
  "script-src 'self' 'wasm-unsafe-eval'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data:",
  "font-src 'self'",
  "connect-src 'self'",
  "worker-src 'self'",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'none'",
].join('; ');

const politica = (): Plugin => ({
  name: 'politica-de-contenido',
  apply: 'build',
  transformIndexHtml: () => [{ tag: 'meta', attrs: { 'http-equiv': 'Content-Security-Policy', content: CSP }, injectTo: 'head-prepend' }],
});

export default defineConfig({
  // Publicado en GitHub Pages bajo /dique/
  base: process.env.GITHUB_PAGES ? '/dique/' : '/',
  plugins: [react(), politica()],
  // Nada incrustado como data: la política solo admite fuentes del propio sitio.
  build: { sourcemap: false, assetsInlineLimit: 0 },
  test: { environment: 'node' },
});
