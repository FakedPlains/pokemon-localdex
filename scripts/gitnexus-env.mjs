import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

export const DEFAULT_GITNEXUS_VERSION = '1.7.0-rc.1';

export function getRepoRoot() {
  return path.resolve(__dirname, '..');
}

function getPathKey(env) {
  return Object.keys(env).find((k) => k.toLowerCase() === 'path') || 'PATH';
}

function hasOpenSsl3Dlls(dir) {
  if (!dir) return false;
  return (
    fs.existsSync(path.join(dir, 'libssl-3-x64.dll')) &&
    fs.existsSync(path.join(dir, 'libcrypto-3-x64.dll'))
  );
}

export function hasWindowsOpenSslOnPath(env = process.env) {
  if (process.platform !== 'win32') return true;
  const pathKey = getPathKey(env);
  const currentEntries = (env[pathKey] || '')
    .split(path.delimiter)
    .map((p) => p.trim())
    .filter(Boolean);
  return currentEntries.some((dir) => hasOpenSsl3Dlls(dir));
}

/**
 * On Windows, LadybugDB's FTS extension (libfts.lbug_extension) dynamically links
 * against OpenSSL 3 (libssl-3-x64.dll & libcrypto-3-x64.dll).
 * Returns a directory containing both DLLs if they are not already on PATH, else null.
 */
export function findWindowsOpenSslBinDir(env = process.env) {
  if (process.platform !== 'win32') return null;
  if (hasWindowsOpenSslOnPath(env)) return null;

  const candidates = [];

  // 1. Derive from installed Git for Windows location (most common on Windows dev machines).
  try {
    const out = execFileSync('where.exe', ['git'], {
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
      windowsHide: true,
    });
    const firstGit = out
      .split(/\r?\n/)
      .map((line) => line.trim())
      .find(Boolean);
    if (firstGit) {
      const gitRoot = path.resolve(path.dirname(firstGit), '..');
      candidates.push(path.join(gitRoot, 'mingw64', 'bin'));
      candidates.push(path.join(gitRoot, 'usr', 'bin'));
    }
  } catch {
    // Ignore if git is not on PATH.
  }

  // 2. Common standalone / system locations.
  candidates.push(
    'C:\\Program Files\\Git\\mingw64\\bin',
    'C:\\Program Files (x86)\\Git\\mingw64\\bin',
    'C:\\Program Files\\OpenSSL-Win64\\bin',
    'C:\\OpenSSL-Win64\\bin',
    'C:\\Windows\\System32\\Microsoft-Edge-WebView\\undocked_copilot',
  );

  for (const dir of candidates) {
    if (hasOpenSsl3Dlls(dir)) {
      return dir;
    }
  }
  return null;
}

export function buildGitNexusEnv(extraEnv = {}) {
  const env = { ...process.env, ...extraEnv };
  const opensslBin = findWindowsOpenSslBinDir(env);
  if (opensslBin) {
    const pathKey = getPathKey(env);
    const cur = env[pathKey] || '';
    env[pathKey] = cur ? `${cur}${path.delimiter}${opensslBin}` : opensslBin;
  }
  return { env, opensslBin };
}

/**
 * Locate the globally installed gitnexus CLI entrypoint (dist/cli/index.js)
 * across Windows, macOS, and Linux without spawning npm unless needed.
 */
export function findGitNexusCliEntry() {
  const candidates = [];
  const nodeBinDir = path.dirname(process.execPath);

  if (process.platform === 'win32') {
    if (process.env.APPDATA) {
      candidates.push(
        path.join(process.env.APPDATA, 'npm', 'node_modules', 'gitnexus', 'dist', 'cli', 'index.js'),
      );
    }
    candidates.push(
      path.join(nodeBinDir, 'node_modules', 'gitnexus', 'dist', 'cli', 'index.js'),
      path.join(os.homedir(), 'AppData', 'Roaming', 'npm', 'node_modules', 'gitnexus', 'dist', 'cli', 'index.js'),
    );
  } else {
    candidates.push(
      path.resolve(nodeBinDir, '..', 'lib', 'node_modules', 'gitnexus', 'dist', 'cli', 'index.js'),
      '/opt/homebrew/lib/node_modules/gitnexus/dist/cli/index.js',
      '/usr/local/lib/node_modules/gitnexus/dist/cli/index.js',
      path.join(os.homedir(), '.npm-global', 'lib', 'node_modules', 'gitnexus', 'dist', 'cli', 'index.js'),
    );
  }

  for (const p of candidates) {
    if (fs.existsSync(p)) {
      return p;
    }
  }

  // Fallback: ask npm for the global node_modules root.
  try {
    const res =
      process.platform === 'win32'
        ? spawnSync('cmd.exe', ['/d', '/s', '/c', 'npm.cmd root -g'], {
            encoding: 'utf8',
            stdio: ['ignore', 'pipe', 'ignore'],
            windowsHide: true,
          })
        : spawnSync('npm', ['root', '-g'], {
            encoding: 'utf8',
            stdio: ['ignore', 'pipe', 'ignore'],
          });
    if (res.status === 0 && res.stdout) {
      const globalRoot = res.stdout.trim();
      const entry = path.join(globalRoot, 'gitnexus', 'dist', 'cli', 'index.js');
      if (fs.existsSync(entry)) {
        return entry;
      }
    }
  } catch {
    // Ignore fallback failure.
  }

  return null;
}

export function getInstalledGitNexusVersion(cliEntry) {
  if (!cliEntry) return null;
  try {
    const pkgPath = path.resolve(path.dirname(cliEntry), '..', '..', 'package.json');
    const pkg = JSON.parse(fs.readFileSync(pkgPath, 'utf8'));
    return typeof pkg.version === 'string' ? pkg.version : null;
  } catch {
    return null;
  }
}

export function isVersionAtLeast17(version) {
  if (!version) return false;
  const match = /^(\d+)\.(\d+)\.(\d+)/.exec(version.trim());
  if (!match) return false;
  const major = Number(match[1]);
  const minor = Number(match[2]);
  return major > 1 || (major === 1 && minor >= 7);
}
