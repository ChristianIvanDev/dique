// Compila el motor de Go a WebAssembly y copia el arranque que trae la misma versión de Go.
import { execFileSync } from 'node:child_process';
import { copyFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';

const demo = fileURLToPath(new URL('..', import.meta.url));
execFileSync('go', ['build', '-trimpath', '-ldflags=-s -w', '-o', join(demo, 'public/dique.wasm'), './motor'],
  { cwd: demo, stdio: 'inherit', env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' } });
const raiz = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
copyFileSync(join(raiz, 'lib/wasm/wasm_exec.js'), join(demo, 'public/wasm_exec.js'));
