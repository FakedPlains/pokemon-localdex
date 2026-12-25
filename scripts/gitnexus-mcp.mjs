#!/usr/bin/env node
/**
 * Cross-platform MCP launcher for .mcp.json (Windows / macOS / Linux).
 * - Automatically injects OpenSSL 3 DLL path on Windows so LadybugDB BM25 FTS loads cleanly.
 * - Imports the globally installed gitnexus CLI directly in-process (no .cmd shim issues).
 */
import { pathToFileURL } from 'node:url';
import {
  DEFAULT_GITNEXUS_VERSION,
  findGitNexusCliEntry,
  findWindowsOpenSslBinDir,
} from './gitnexus-env.mjs';

const opensslBin = findWindowsOpenSslBinDir(process.env);
if (opensslBin) {
  const pathKey = Object.keys(process.env).find((k) => k.toLowerCase() === 'path') || 'PATH';
  const cur = process.env[pathKey] || '';
  process.env[pathKey] = cur ? `${cur};${opensslBin}` : opensslBin;
}

const cliEntry = findGitNexusCliEntry();
if (!cliEntry) {
  process.stderr.write(
    [
      '[gitnexus-mcp] Global `gitnexus` CLI was not found.',
      'Run the one-time setup from the repository root:',
      '  node scripts/setup-gitnexus.mjs',
      `Or install manually: npm install -g gitnexus@${DEFAULT_GITNEXUS_VERSION} --omit=optional`,
      '',
    ].join('\n'),
  );
  process.exit(1);
}

process.argv = [process.execPath, cliEntry, 'mcp', ...process.argv.slice(2)];
await import(pathToFileURL(cliEntry).href);
