import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { HOME_SEO, SEO_ROUTES, SEO_ROUTES_BY_KEY } from "../src/seo/routes.js";
import { buildSitemapXml, renderRouteHtml } from "../src/seo/prerenderHtml.js";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const distDir = path.resolve(__dirname, "../../dist");
const indexPath = path.join(distDir, "index.html");

if (!fs.existsSync(indexPath)) {
  console.error(`[prerender-seo] Missing build output: ${indexPath}`);
  process.exit(1);
}

const templateHtml = fs.readFileSync(indexPath, "utf8");

// Ensure root index.html stays synchronized with HOME_SEO metadata.
const rootHtml = renderRouteHtml(templateHtml, HOME_SEO);
fs.writeFileSync(indexPath, rootHtml, "utf8");

// Generate flat static HTML files (e.g. dist/damage.html) instead of directory indexes
// so Cloudflare Pages serves clean extensionless URLs (/damage) with HTTP 200 OK and
// avoids 308 trailing-slash redirects against canonical/sitemap URLs.
for (const entry of SEO_ROUTES) {
  const routeSlug = entry.path.replace(/^\/+/, "");
  const routeHtml = renderRouteHtml(templateHtml, entry);
  fs.writeFileSync(path.join(distDir, `${routeSlug}.html`), routeHtml, "utf8");
}

// Generate dist/pokemon.html for /pokemon?id=...&formId=... deep links so they still
// return HTTP 200 when public/404.html disables Cloudflare Pages' implicit SPA fallback.
// Marked noindex with canonical=/pokedex until FEAT-12 adds persistent per-pokemon URLs.
const pokemonDeepLinkHtml = renderRouteHtml(templateHtml, SEO_ROUTES_BY_KEY.pokedex, {
  robots: "noindex, follow",
});
fs.writeFileSync(path.join(distDir, "pokemon.html"), pokemonDeepLinkHtml, "utf8");

// Keep dist/sitemap.xml generated from the same route registry.
const sitemapXml = buildSitemapXml();
fs.writeFileSync(path.join(distDir, "sitemap.xml"), sitemapXml, "utf8");

console.log(
  `[prerender-seo] Generated ${SEO_ROUTES.length} core static route pages, pokemon.html, and sitemap.xml in ${distDir}`,
);
