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
    if (arg === "--source" && argv[i + 1]) {
      opts.source = argv[++i].trim().replace(/\/+$/, "");
    } else if (arg === "--targets" && argv[i + 1]) {
      opts.targets = argv[++i]
        .split(",")
        .map((s) => s.trim().replace(/\/+$/, ""))
        .filter(Boolean);
    } else if (arg === "--concurrency" && argv[i + 1]) {
      opts.concurrency = Math.max(1, Math.min(32, Number.parseInt(argv[++i], 10) || 8));
    } else if (arg === "--limit" && argv[i + 1]) {
      opts.limit = Math.max(0, Number.parseInt(argv[++i], 10) || 0);
    } else if (arg === "--no-forms") {
      opts.includeForms = false;
    } else if (arg === "--shiny") {
      opts.includeShiny = true;
    } else if (arg === "--no-items") {
      opts.includeItems = false;
    } else if (arg === "--dry-run") {
      opts.dryRun = true;
    } else if (arg === "-h" || arg === "--help") {
      console.log(
        "Usage: node scripts/warm-image-cache.mjs [--source URL] [--targets URL1,URL2] [--concurrency 8] [--no-forms] [--shiny] [--no-items] [--limit N] [--dry-run]",
      );
      process.exit(0);
    }
  }
  return opts;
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
    failed: 0,
    bytes: 0,
  };
  const startedAt = Date.now();

  await runPool(imageUrls, concurrency, async (imgUrl, idx) => {
    const proxyUrl = `${targetBase}/api/image-proxy?url=${encodeURIComponent(imgUrl)}`;
    const headers = {
      Accept: "image/avif,image/webp,image/png,image/*,*/*;q=0.8",
    };
    // Send matching Origin header so CORS-enabled image responses are warmed
    // identically to browser crossOrigin="anonymous" requests.
    if (origin) headers.Origin = origin;

    try {
      const resp = await fetch(proxyUrl, { headers, signal: AbortSignal.timeout(20_000) });
      const buf = await resp.arrayBuffer();
      stats.bytes += buf.byteLength;
      const cacheStatus = (
        resp.headers.get("cf-cache-status") ||
        resp.headers.get("eo-cache-status") ||
        ""
      ).toUpperCase();

      if (resp.status === 200) {
        stats.ok += 1;
        if (cacheStatus === "HIT") stats.hit += 1;
        else stats.miss += 1;
      } else if (resp.status === 404) {
        stats.notFound += 1;
      } else if (resp.status === 429) {
        stats.rateLimited += 1;
      } else {
        stats.failed += 1;
      }
    } catch {
      stats.failed += 1;
    }

    if ((idx + 1) % 200 === 0 || idx + 1 === imageUrls.length) {
      const sec = ((Date.now() - startedAt) / 1000).toFixed(1);
      const mb = (stats.bytes / (1024 * 1024)).toFixed(2);
      console.log(
        `[Warm ${targetBase}] ${idx + 1}/${stats.total} ok=${stats.ok} (hit=${stats.hit}, miss=${stats.miss}) 404=${stats.notFound} 429=${stats.rateLimited} err=${stats.failed} ${mb}MB (${sec}s)`,
      );
    }
  });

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
  for (const target of opts.targets) {
    await warmTarget(target, imageUrls, opts.concurrency);
  }
}

main().catch((err) => {
  console.error(`[Warm] Fatal: ${err?.message || err}`);
  process.exit(1);
});
