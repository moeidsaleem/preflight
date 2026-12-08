// Runs after astro build: writes dist/.docs-build.json so deploys can see which commit the docs came from.
import fs from 'node:fs';
import path from 'node:path';
import { execSync } from 'node:child_process';
import { siteRoot, repoRoot } from './lib.mjs';
let sha = 'unknown';
try { sha = execSync('git rev-parse --short HEAD', { cwd: repoRoot }).toString().trim(); } catch {}
fs.writeFileSync(path.join(siteRoot, 'dist/docs-build.json'), JSON.stringify({ commit: sha, built_at: new Date().toISOString() }) + '\n');
console.log(`postbuild: docs built from ${sha}`);
