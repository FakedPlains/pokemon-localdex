#!/usr/bin/env node
/**
 * Background-safe GitNexus index refresher for Git hooks and manual use.
 *
 * Usage:
 *   node scripts/gitnexus-refresh.mjs --detach --reason post-commit
 *   node scripts/gitnexus-refresh.mjs --worker --reason manual
 */
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import {
  buildGitNexusEnv,
  findGitNexusCliEntry,
  getRepoRoot,
} from './gitnexus-env.mjs';

const __filename = fileURLToPath(import.meta.url);
const LOCK_STALE_MS = 10 * 60 * 1000;

function parseArgs(argv) {
  const args = { detach: false, worker: false, force: false, reason: 'manual' };
  for (let i = 0; i < argv.length; i += 1) {
    const token = argv[i];
    if (token === '--detach') args.detach = true;
    else if (token === '--worker') args.worker = true;
    else if (token === '--force') args.force = true;
    else if (token === '--reason' && argv[i + 1]) {
      args.reason = argv[i + 1];
      i += 1;
    }
  }
  return args;
}

function isProcessAlive(pid) {
  if (!Number.isInteger(pid) || pid <= 0) return false;
  try {
    process.kill(pid, 0);
    return true;
  } catch (err) {
    return err && err.code === 'EPERM';
  }
}

function tryAcquireLock(lockPath) {
  const payload = JSON.stringify({ pid: process.pid, startedAt: Date.now() });
  for (let attempt = 0; attempt < 2; attempt += 1) {
    try {
      const fd = fs.openSync(lockPath, 'wx');
      fs.writeFileSync(fd, payload, 'utf8');
      fs.closeSync(fd);
      return true;
    } catch (err) {
      if (!err || err.code !== 'EEXIST') return false;
      try {
        const existing = JSON.parse(fs.readFileSync(lockPath, 'utf8'));
        const age = Date.now() - Number(existing.startedAt || 0);
        if (age < LOCK_STALE_MS && isProcessAlive(Number(existing.pid))) {
          return false;
        }
      } catch {
        // Corrupt or unreadable lock file -> treat as stale.
      }
      try {
        fs.unlinkSync(lockPath);
      } catch {
        return false;
      }
    }
  }
  return false;
}

function appendLog(logPath, message) {
  try {
    fs.appendFileSync(logPath, `[${new Date().toISOString()}] ${message}\n`, 'utf8');
  } catch {
    // Never fail a Git hook because of logging.
  }
}

function main() {
  const args = parseArgs(process.argv.slice(2));
  const repoRoot = getRepoRoot();
  const gitnexusDir = path.join(repoRoot, '.gitnexus');
  const metaPath = path.join(gitnexusDir, 'meta.json');
  const logPath = path.join(gitnexusDir, 'refresh.log');

  // If this machine has not indexed the repo yet, hooks are a silent no-op unless --force is passed.
  if (!args.force && !fs.existsSync(metaPath)) {
    return;
  }

  const cliEntry = findGitNexusCliEntry();
  if (!cliEntry) {
    if (fs.existsSync(gitnexusDir)) {
      appendLog(logPath, `skip (${args.reason}): gitnexus CLI not found`);
    }
    return;
  }

  if (args.detach) {
    fs.mkdirSync(gitnexusDir, { recursive: true });
    let logFd = 'ignore';
    try {
      logFd = fs.openSync(logPath, 'a');
    } catch {
      logFd = 'ignore';
    }
    const workerArgs = [__filename, '--worker', '--reason', args.reason];
    if (args.force) workerArgs.push('--force');
    const child = spawn(process.execPath, workerArgs, {
      cwd: repoRoot,
      detached: true,
      stdio: ['ignore', logFd, logFd],
      windowsHide: true,
    });
    child.unref();
    if (typeof logFd === 'number') {
      try {
        fs.closeSync(logFd);
      } catch {
        // Ignore close error.
      }
    }
    return;
  }

  fs.mkdirSync(gitnexusDir, { recursive: true });
  const lockPath = path.join(gitnexusDir, '.refresh.lock');
  const pendingPath = path.join(gitnexusDir, '.refresh.pending');

  if (!tryAcquireLock(lockPath)) {
    try {
      fs.writeFileSync(pendingPath, `${Date.now()}:${args.reason}\n`, 'utf8');
    } catch {
      // Ignore pending marker errors.
    }
    appendLog(logPath, `queued (${args.reason}): refresh already running`);
    return;
  }

  try {
    const { env } = buildGitNexusEnv({
      GITNEXUS_LBUG_EXTENSION_INSTALL: 'auto',
    });

    for (let round = 0; round < 2; round += 1) {
      if (fs.existsSync(pendingPath)) {
        try {
          fs.unlinkSync(pendingPath);
        } catch {
          // Ignore unlink error.
        }
      }

      const reasonTag = round === 0 ? args.reason : `${args.reason}:coalesced`;
      appendLog(logPath, `start (${reasonTag}): gitnexus analyze --skip-agents-md`);
      const analyzeArgs = [cliEntry, 'analyze', '--skip-agents-md'];
      if (args.force && round === 0) analyzeArgs.push('--force');

      const res = spawnSync(process.execPath, analyzeArgs, {
        cwd: repoRoot,
        env,
        stdio: 'inherit',
        windowsHide: true,
      });

      appendLog(
        logPath,
        `done (${reasonTag}): exit=${res.status ?? 'null'}${res.error ? ` err=${res.error.message}` : ''}`,
      );

      if (!fs.existsSync(pendingPath)) {
        break;
      }
    }
  } finally {
    try {
      fs.unlinkSync(lockPath);
    } catch {
      // Ignore unlock error.
    }
  }
}

main();
