#!/usr/bin/env node
/**
 * Cross-platform (Windows / macOS / Linux) one-command GitNexus onboarding script.
 *
 * Steps:
 *   1. Ensure global `gitnexus` CLI (>= 1.7.0, default 1.7.0-rc.1) is installed.
 *   2. Detect OpenSSL 3 runtime on Windows (for LadybugDB BM25 FTS extension).
 *   3. Build / refresh the repository code index (`gitnexus analyze --skip-agents-md`).
 *   4. Run `gitnexus setup` for detected coding agents (+ ensure Antigravity Windows FTS path).
 *   5. Install idempotent async Git hooks (`post-commit`, `post-merge`, `post-checkout`)
 *      while preserving any existing hooks (e.g., git-lfs).
 *
 * Options:
 *   --skip-install     Skip installing/upgrading global gitnexus CLI
 *   --skip-setup       Skip running `gitnexus setup` & Antigravity global MCP patching
 *   --skip-hooks       Skip installing Git hooks
 *   --uninstall-hooks  Remove GitNexus blocks from .git/hooks/* and exit
 *   --force            Pass --force to `gitnexus analyze`
 *   --version <ver>    GitNexus npm version/tag to install (default: 1.7.0-rc.1)
 */
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import {
  DEFAULT_GITNEXUS_VERSION,
  buildGitNexusEnv,
  findGitNexusCliEntry,
  getInstalledGitNexusVersion,
  getRepoRoot,
  hasWindowsOpenSslOnPath,
  isVersionAtLeast17,
} from './gitnexus-env.mjs';

const HOOK_START = '# >>> gitnexus-auto-index >>>';
const HOOK_END = '# <<< gitnexus-auto-index <<<';
const HOOK_NAMES = ['post-commit', 'post-merge', 'post-checkout'];

function parseArgs(argv) {
  const opts = {
    skipInstall: false,
    skipSetup: false,
    skipHooks: false,
    uninstallHooks: false,
    force: false,
    version: DEFAULT_GITNEXUS_VERSION,
  };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--skip-install') opts.skipInstall = true;
    else if (arg === '--skip-setup') opts.skipSetup = true;
    else if (arg === '--skip-hooks') opts.skipHooks = true;
    else if (arg === '--uninstall-hooks') opts.uninstallHooks = true;
    else if (arg === '--force') opts.force = true;
    else if (arg === '--version' && argv[i + 1]) {
      opts.version = argv[i + 1];
      i += 1;
    } else if (arg === '-h' || arg === '--help') {
      console.log(
        [
          'Usage: node scripts/setup-gitnexus.mjs [options]',
          '',
          'Options:',
          '  --skip-install     Skip installing/upgrading global gitnexus CLI',
          '  --skip-setup       Skip running `gitnexus setup` for detected agents',
          '  --skip-hooks       Skip installing Git hooks',
          '  --uninstall-hooks  Remove GitNexus auto-index blocks from .git/hooks/*',
          '  --force            Force full index rebuild',
          `  --version <ver>    npm version/tag to install (default: ${DEFAULT_GITNEXUS_VERSION})`,
        ].join('\n'),
      );
      process.exit(0);
    }
  }
  return opts;
}

function resolveGitHooksDir(repoRoot) {
  const res = spawnSync('git', ['rev-parse', '--git-path', 'hooks'], {
    cwd: repoRoot,
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'ignore'],
    windowsHide: true,
  });
  if (res.status === 0 && res.stdout && res.stdout.trim()) {
    return path.resolve(repoRoot, res.stdout.trim());
  }
  return path.join(repoRoot, '.git', 'hooks');
}

function buildHookBlock(hookName) {
  const condition =
    hookName === 'post-checkout'
      ? 'if [ "${3:-1}" = "1" ] && command -v node >/dev/null 2>&1 && [ -f "scripts/gitnexus-refresh.mjs" ]; then'
      : 'if command -v node >/dev/null 2>&1 && [ -f "scripts/gitnexus-refresh.mjs" ]; then';
  return [
    HOOK_START,
    condition,
    `  node scripts/gitnexus-refresh.mjs --detach --reason ${hookName} >/dev/null 2>&1 || true`,
    'fi',
    HOOK_END,
  ].join('\n');
}

function stripHookBlock(content) {
  const normalized = content.replace(/\r\n/g, '\n');
  const pattern = new RegExp(`\\n?${HOOK_START}[\\s\\S]*?${HOOK_END}\\n?`, 'g');
  return normalized.replace(pattern, '\n').replace(/\n{3,}/g, '\n\n');
}

function installGitHooks(repoRoot) {
  const hooksDir = resolveGitHooksDir(repoRoot);
  fs.mkdirSync(hooksDir, { recursive: true });

  for (const hookName of HOOK_NAMES) {
    const hookPath = path.join(hooksDir, hookName);
    const block = buildHookBlock(hookName);
    let existing = '';
    if (fs.existsSync(hookPath)) {
      existing = fs.readFileSync(hookPath, 'utf8');
    }

    const cleaned = stripHookBlock(existing).trimEnd();
    let nextContent;
    if (!cleaned) {
      nextContent = `#!/bin/sh\n\n${block}\n`;
    } else {
      nextContent = `${cleaned}\n\n${block}\n`;
    }

    fs.writeFileSync(hookPath, nextContent, { encoding: 'utf8' });
    if (process.platform !== 'win32') {
      try {
        fs.chmodSync(hookPath, 0o755);
      } catch {
        // Ignore chmod failures on restricted filesystems.
      }
    }
  }
  console.log(`[setup-gitnexus] Installed idempotent Git hooks in ${hooksDir} (${HOOK_NAMES.join(', ')})`);
}

function uninstallGitHooks(repoRoot) {
  const hooksDir = resolveGitHooksDir(repoRoot);
  for (const hookName of HOOK_NAMES) {
    const hookPath = path.join(hooksDir, hookName);
    if (!fs.existsSync(hookPath)) continue;
    const existing = fs.readFileSync(hookPath, 'utf8');
    if (!existing.includes(HOOK_START)) continue;
    const cleaned = stripHookBlock(existing).trim();
    if (!cleaned || cleaned === '#!/bin/sh') {
      fs.unlinkSync(hookPath);
    } else {
      fs.writeFileSync(hookPath, `${cleaned}\n`, { encoding: 'utf8' });
    }
  }
  console.log(`[setup-gitnexus] Removed GitNexus blocks from ${hooksDir}`);
}

function installGlobalGitNexus(version) {
  console.log(`[setup-gitnexus] Installing gitnexus@${version} globally (--omit=optional)...`);
  const res =
    process.platform === 'win32'
      ? spawnSync('cmd.exe', ['/d', '/s', '/c', `npm.cmd install -g gitnexus@${version} --omit=optional`], {
          stdio: 'inherit',
        })
      : spawnSync('npm', ['install', '-g', `gitnexus@${version}`, '--omit=optional'], {
          stdio: 'inherit',
        });

  if (res.status !== 0) {
    throw new Error(`npm install -g gitnexus@${version} failed with exit code ${res.status}`);
  }
}

function ensureAntigravityWindowsOpenSsl(cliEntry, opensslBin) {
  if (process.platform !== 'win32' || !opensslBin) return;
  const configPath = path.join(os.homedir(), '.gemini', 'config', 'mcp_config.json');
  if (!fs.existsSync(configPath)) return;

  try {
    const raw = fs.readFileSync(configPath, 'utf8').trim();
    const config = raw ? JSON.parse(raw) : {};
    if (!config.mcpServers || typeof config.mcpServers !== 'object') {
      config.mcpServers = {};
    }

    const escapedOpenSsl = opensslBin.replace(/\\/g, '\\\\');
    const cliUrl = pathToFileURL(cliEntry).href;
    config.mcpServers.gitnexus = {
      command: process.execPath,
      args: [
        '--input-type=module',
        '-e',
        `process.env.PATH=(process.env.PATH||process.env.Path||'')+';${escapedOpenSsl}';process.argv=[process.execPath,'gitnexus','mcp'];await import('${cliUrl}');`,
      ],
    };

    fs.writeFileSync(configPath, `${JSON.stringify(config, null, 2)}\n`, 'utf8');
    console.log(`[setup-gitnexus] Updated Antigravity MCP config with Windows OpenSSL 3 path: ${configPath}`);
  } catch (err) {
    console.warn(`[setup-gitnexus] Could not patch ${configPath}: ${err.message}`);
  }
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  const repoRoot = getRepoRoot();

  if (opts.uninstallHooks) {
    uninstallGitHooks(repoRoot);
    return;
  }

  // 1. Check / install global gitnexus CLI.
  let cliEntry = findGitNexusCliEntry();
  let installedVersion = getInstalledGitNexusVersion(cliEntry);
  if (!opts.skipInstall && (!cliEntry || !isVersionAtLeast17(installedVersion))) {
    installGlobalGitNexus(opts.version);
    cliEntry = findGitNexusCliEntry();
    installedVersion = getInstalledGitNexusVersion(cliEntry);
  }

  if (!cliEntry) {
    console.error('[setup-gitnexus] Failed to locate global gitnexus CLI after installation.');
    process.exit(1);
  }
  console.log(`[setup-gitnexus] Using gitnexus@${installedVersion || 'unknown'} (${cliEntry})`);

  // 2. Prepare environment (OpenSSL 3 DLL path on Windows for LadybugDB BM25 FTS).
  const { env, opensslBin } = buildGitNexusEnv({
    GITNEXUS_LBUG_EXTENSION_INSTALL: 'auto',
  });
  if (process.platform === 'win32') {
    if (opensslBin) {
      console.log(`[setup-gitnexus] Detected Windows OpenSSL 3 DLLs: ${opensslBin}`);
    } else if (hasWindowsOpenSslOnPath(process.env)) {
      console.log('[setup-gitnexus] Windows OpenSSL 3 DLLs already available on PATH.');
    } else {
      console.warn(
        '[setup-gitnexus] Warning: OpenSSL 3 (libssl-3-x64.dll / libcrypto-3-x64.dll) not found. ' +
          'Graph index will still work, but BM25 FTS requires Git for Windows or OpenSSL 3 Win64.',
      );
    }
  }

  // 3. Build / update code knowledge graph & BM25 FTS index.
  console.log('[setup-gitnexus] Building GitNexus code index (--skip-agents-md)...');
  const analyzeArgs = [cliEntry, 'analyze', '--skip-agents-md'];
  if (opts.force) analyzeArgs.push('--force');
  const analyzeRes = spawnSync(process.execPath, analyzeArgs, {
    cwd: repoRoot,
    env,
    stdio: 'inherit',
  });
  if (analyzeRes.status !== 0) {
    console.error(`[setup-gitnexus] gitnexus analyze exited with code ${analyzeRes.status}`);
    process.exit(analyzeRes.status || 1);
  }

  // 4. Register MCP across detected coding agents.
  if (!opts.skipSetup) {
    console.log('[setup-gitnexus] Registering GitNexus MCP with detected coding agents...');
    const setupRes = spawnSync(process.execPath, [cliEntry, 'setup'], {
      cwd: repoRoot,
      env,
      stdio: 'inherit',
    });
    if (setupRes.status !== 0) {
      console.warn(
        `[setup-gitnexus] gitnexus setup returned code ${setupRes.status} (you can re-run manually if needed).`,
      );
    }
    ensureAntigravityWindowsOpenSsl(cliEntry, opensslBin);
  }

  // 5. Install idempotent Git hooks.
  if (!opts.skipHooks) {
    installGitHooks(repoRoot);
  }

  console.log('[setup-gitnexus] Done! Restart/refresh your agent MCP servers to use GitNexus.');
}

main();
