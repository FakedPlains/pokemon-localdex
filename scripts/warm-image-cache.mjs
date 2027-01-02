#!/usr/bin/env node
/**
 * Warm VPS disk cache & dual-line CDN edge caches (Cloudflare + EdgeOne) for all
 * 52Poké images referenced by Pokemon, alternate forms, and items.
 *
 * Zero external dependencies (requires Node.js 22+ built-in fetch).
 *
 * Usage:
 *   node scripts/warm-image-cache.mjs [options]
 *
 * Options:
 *   --source <url>       API base URL to enumerate catalog image URLs
 *                        (default: https://api.pokechampdex.win)
 *   --targets <urls>     Comma-separated API base URLs to warm
 *                        (default: https://api.pokechampdex.win,https://api-cn.pokechampdex.win)
 *   --concurrency <n>    Max concurrent image requests per target (default: 8)
 *   --no-forms           Skip per-pokemon /summary enumeration (only default form + items)
 *   --shiny              Also warm shinyOfficial / shinySprite URLs
 *   --no-items           Skip item icon warmup
 *   --limit <n>          Cap total unique image URLs warmed (useful for smoke tests)
 *   --dry-run            Only collect and print URL counts without fetching images
 */

const DEFAULT_SOURCE = "https://api.pokechampdex.win";
const DEFAULT_TARGETS = [
  "https://api.pokechampdex.win",
  "https://api-cn.pokechampdex.win",
];

const PROXY_HOSTS = new Set([
  "s1.52poke.com",
  "s2.52poke.com",
  "media.52poke.com",
  "wiki.52poke.com",
]);

function inferSiteOrigin(apiBase) {
  try {
    const u = new URL(apiBase);
    if (u.hostname === "api.pokechampdex.win") return "https://pokechampdex.win";
    if (u.hostname === "api-cn.pokechampdex.win") return "https://cn.pokechampdex.win";
    return u.origin;
  } catch {
    return "";
  }
}

const USAGE =
  "Usage: node scripts/warm-image-cache.mjs [--source URL] [--targets URL1,URL2] [--concurrency 1..32] [--no-forms] [--shiny] [--no-items] [--limit N] [--dry-run]";

function failArg(msg) {
  console.error(`[Warm] Argument error: ${msg}\n${USAGE}`);
  process.exit(2);
}

function parseIntArg(flag, raw, minVal, maxVal) {
  if (!raw || !/^\d+$/.test(raw.trim())) {
    failArg(`${flag} requires a non-negative integer (got ${JSON.stringify(raw)})`);
  }
  const parsed = Number.parseInt(raw.trim(), 10);
  if (parsed < minVal || (maxVal !== undefined && parsed > maxVal)) {
    failArg(`${flag} must be between ${minVal} and ${maxVal ?? "∞"} (got ${parsed})`);
  }
  return parsed;
}

function validateHttpUrl(flag, raw) {
  const cleaned = String(raw || "").trim().replace(/\/+$/, "");
  try {
    const u = new URL(cleaned);
    if (u.protocol !== "http:" && u.protocol !== "https:") {
      failArg(`${flag} must be an http(s) URL (got ${JSON.stringify(raw)})`);
    }
    return cleaned;
  } catch {
    failArg(`${flag} is not a valid URL (got ${JSON.stringify(raw)})`);
  }
}

function parseArgs(argv) {
  const opts = {
    source: DEFAULT_SOURCE,
    targets: DEFAULT_TARGETS,
    concurrency: 8,
    includeForms: true,
    includeShiny: false,
    includeItems: true,
    limit: 0,
    dryRun: false,
  };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === "--source") {
      if (i + 1 >= argv.length) failArg("--source requires a URL value");
      opts.source = validateHttpUrl("--source", argv[++i]);
    } else if (arg === "--targets") {
      if (i + 1 >= argv.length) failArg("--targets requires a comma-separated URL list");
      const rawTargets = argv[++i]
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean);
      if (rawTargets.length === 0) failArg("--targets must contain at least one URL");
      opts.targets = rawTargets.map((t) => validateHttpUrl("--targets", t));
    } else if (arg === "--concurrency") {
      if (i + 1 >= argv.length) failArg("--concurrency requires a value");
      opts.concurrency = parseIntArg("--concurrency", argv[++i], 1, 32);
    } else if (arg === "--limit") {
      if (i + 1 >= argv.length) failArg("--limit requires a value");
      opts.limit = parseIntArg("--limit", argv[++i], 0);
    } else if (arg === "--no-forms") {
      opts.includeForms = false;
    } else if (arg === "--shiny") {
      opts.includeShiny = true;
    } else if (arg === "--no-items") {
      opts.includeItems = false;
    } else if (arg === "--dry-run") {
      opts.dryRun = true;
    } else if (arg === "-h" || arg === "--help") {
      console.log(USAGE);
      process.exit(0);
    } else {
      failArg(`unknown option or argument ${JSON.stringify(arg)}`);
    }
  }
  return opts;
}

const MAX_WARM_RETRIES = 3;

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function computeRetryDelayMs(resp, attempt) {
  const retryAfter = resp?.headers?.get("retry-after");
  if (retryAfter) {
    const sec = Number(retryAfter);
    if (Number.isFinite(sec) && sec > 0) {
      return Math.min(30_000, Math.round(sec * 1000));
    }
  }
  const base = 1000 * 2 ** attempt;
  const jitter = Math.floor(Math.random() * 400);
  return Math.min(15_000, base + jitter);
}

function isProxyableImage(rawUrl) {
  if (!rawUrl || typeof rawUrl !== "string") return false;
  try {
    const parsed = new URL(rawUrl.trim());
    return PROXY_HOSTS.has(parsed.hostname.toLowerCase());
  } catch {
    return false;
  }
}

async function fetchJson(url, origin) {
  const headers = { Accept: "application/json" };
  if (origin) headers.Origin = origin;
  const resp = await fetch(url, { headers, signal: AbortSignal.timeout(20_000) });
  if (!resp.ok) {
    throw new Error(`HTTP ${resp.status} for ${url}`);
  }
  const envelope = await resp.json();
  if (envelope?.code !== 0) {
    throw new Error(`API error code=${envelope?.code} msg=${envelope?.msg} for ${url}`);
  }
  return envelope.data;
}

async function runPool(items, concurrency, worker) {
  let cursor = 0;
  const runners = Array.from({ length: Math.min(concurrency, items.length) }, async () => {
    while (cursor < items.length) {
      const idx = cursor++;
      await worker(items[idx], idx);
    }
  });
  await Promise.all(runners);
}

async function collectImageUrls(opts) {
  const origin = inferSiteOrigin(opts.source);
  const urlSet = new Set();
  const pokemonIds = [];

  // 1. Paginate all base Pokemon cards.
  let offset = 0;
  const pageSize = 200;
  while (true) {
    const data = await fetchJson(
      `${opts.source}/api/pokemon?limit=${pageSize}&offset=${offset}`,
      origin,
    );
    const list = Array.isArray(data?.list) ? data.list : [];
    for (const p of list) {
      if (p?.id) pokemonIds.push(p.id);
      if (isProxyableImage(p?.image?.url)) {
        urlSet.add(p.image.url.trim());
      }
    }
    if (!data?.hasMore || list.length === 0) break;
    offset += list.length;
  }
  console.log(`[Collect] Base Pokemon: ${pokemonIds.length} species, ${urlSet.size} images`);

  // 2. Optionally enumerate alternate forms & shiny artwork via /pokemon/:id/summary.
  if (opts.includeForms && pokemonIds.length > 0) {
    let summaryErrors = 0;
    await runPool(pokemonIds, opts.concurrency, async (id) => {
      try {
        const detail = await fetchJson(`${opts.source}/api/pokemon/${id}/summary`, origin);
        const addAsset = (asset) => {
          if (isProxyableImage(asset?.url)) urlSet.add(asset.url.trim());
        };
        addAsset(detail?.image);
        if (opts.includeShiny) addAsset(detail?.shinyImage);
        for (const form of detail?.forms || []) {
          addAsset(form?.images?.official);
          addAsset(form?.images?.sprite);
          if (opts.includeShiny) {
            addAsset(form?.images?.shinyOfficial);
            addAsset(form?.images?.shinySprite);
          }
          if (isProxyableImage(form?.requiredItem?.imageUrl)) {
            urlSet.add(form.requiredItem.imageUrl.trim());
          }
        }
      } catch {
        summaryErrors += 1;
      }
    });
    console.log(
      `[Collect] After form summaries: ${urlSet.size} unique images (summary errors: ${summaryErrors})`,
    );
  }

  // 3. Optionally collect all item icons.
  if (opts.includeItems) {
    let itemOffset = 0;
    while (true) {
      const data = await fetchJson(
        `${opts.source}/api/items?limit=${pageSize}&offset=${itemOffset}`,
        origin,
      );
      const list = Array.isArray(data?.list) ? data.list : [];
      for (const it of list) {
        if (isProxyableImage(it?.imageUrl)) {
          urlSet.add(it.imageUrl.trim());
        }
      }
      if (!data?.hasMore || list.length === 0) break;
      itemOffset += list.length;
    }
    console.log(`[Collect] After items: ${urlSet.size} unique images`);
  }

  const allUrls = Array.from(urlSet);
  return opts.limit > 0 ? allUrls.slice(0, opts.limit) : allUrls;
}

async function warmTarget(targetBase, imageUrls, concurrency) {
  const origin = inferSiteOrigin(targetBase);
  const stats = {
    total: imageUrls.length,
    ok: 0,
    hit: 0,
    miss: 0,
    notFound: 0,
    rateLimited: 0,
    retried: 0,
    failed: 0,
    bytes: 0,
  };
  const startedAt = Date.now();
  let completed = 0;

  await runPool(imageUrls, concurrency, async (imgUrl) => {
    const proxyUrl = `${targetBase}/api/image-proxy?url=${encodeURIComponent(imgUrl)}`;
    const headers = {
      Accept: "image/avif,image/webp,image/png,image/*,*/*;q=0.8",
    };
    // Send matching Origin header so CORS-enabled image responses are warmed
    // identically to browser crossOrigin="anonymous" requests.
    if (origin) headers.Origin = origin;

    let lastStatus = 0;
    let succeeded = false;
    for (let attempt = 0; attempt <= MAX_WARM_RETRIES; attempt++) {
      try {
        const resp = await fetch(proxyUrl, { headers, signal: AbortSignal.timeout(20_000) });
        const buf = await resp.arrayBuffer();
        stats.bytes += buf.byteLength;
        lastStatus = resp.status;

        if (resp.status === 200) {
          const cacheStatus = (
            resp.headers.get("cf-cache-status") ||
            resp.headers.get("eo-cache-status") ||
            ""
          ).toUpperCase();
          stats.ok += 1;
          if (cacheStatus === "HIT") stats.hit += 1;
          else stats.miss += 1;
          succeeded = true;
          break;
        }
        if (resp.status === 404) {
          stats.notFound += 1;
          succeeded = true;
          break;
        }
        const retryable = resp.status === 429 || resp.status >= 500;
        if (retryable && attempt < MAX_WARM_RETRIES) {
          stats.retried += 1;
          await sleep(computeRetryDelayMs(resp, attempt));
          continue;
        }
        break;
      } catch {
        lastStatus = 0;
        if (attempt < MAX_WARM_RETRIES) {
          stats.retried += 1;
          await sleep(computeRetryDelayMs(null, attempt));
          continue;
        }
      }
    }

    if (!succeeded) {
      if (lastStatus === 429) stats.rateLimited += 1;
      else stats.failed += 1;
    }

    completed += 1;
    if (completed % 200 === 0 && completed < stats.total) {
      const sec = ((Date.now() - startedAt) / 1000).toFixed(1);
      const mb = (stats.bytes / (1024 * 1024)).toFixed(2);
      console.log(
        `[Warm ${targetBase}] ${completed}/${stats.total} ok=${stats.ok} (hit=${stats.hit}, miss=${stats.miss}) 404=${stats.notFound} 429=${stats.rateLimited} err=${stats.failed} retried=${stats.retried} ${mb}MB (${sec}s)`,
      );
    }
  });

  // Always emit the exact final summary after all concurrent pool workers finish.
  const sec = ((Date.now() - startedAt) / 1000).toFixed(1);
  const mb = (stats.bytes / (1024 * 1024)).toFixed(2);
  console.log(
    `[Warm ${targetBase}] DONE ${stats.total}/${stats.total} ok=${stats.ok} (hit=${stats.hit}, miss=${stats.miss}) 404=${stats.notFound} 429=${stats.rateLimited} err=${stats.failed} retried=${stats.retried} ${mb}MB (${sec}s)`,
  );

  return stats;
}

async function main() {
  const opts = parseArgs(process.argv.slice(2));
  console.log(
    `[Warm] source=${opts.source} targets=${opts.targets.join(",")} concurrency=${opts.concurrency} forms=${opts.includeForms} shiny=${opts.includeShiny} items=${opts.includeItems}`,
  );

  const imageUrls = await collectImageUrls(opts);
  if (opts.dryRun) {
    console.log(`[DryRun] Would warm ${imageUrls.length} unique images across ${opts.targets.length} target(s).`);
    return;
  }

  // Warm targets sequentially so the first target populates the shared VPS disk
  // cache and subsequent targets (e.g. EdgeOne) backfill directly from VPS disk.
  let totalFailed = 0;
  let totalRateLimited = 0;
  let totalOk = 0;
  for (const target of opts.targets) {
    const stats = await warmTarget(target, imageUrls, opts.concurrency);
    totalFailed += stats.failed;
    totalRateLimited += stats.rateLimited;
    totalOk += stats.ok;
  }

  if (totalFailed > 0 || totalRateLimited > 0 || (imageUrls.length > 0 && totalOk === 0)) {
    console.error(
      `[Warm] Completed with errors: ok=${totalOk} failed=${totalFailed} rateLimited=${totalRateLimited}`,
    );
    process.exitCode = 1;
  }
}

main().catch((err) => {
  console.error(`[Warm] Fatal: ${err?.message || err}`);
  process.exit(1);
});
