import {
  HOME_SEO,
  SEO_ROUTES,
  SITE_NAME,
  SITE_OG_IMAGE,
  SITE_ORIGIN,
  buildCanonicalUrl,
} from "./routes.js";

function escapeHtml(value) {
  return String(value ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function escapeJsonForScript(obj) {
  // Prevent premature closing of <script> tags if any string ever contains "</".
  return JSON.stringify(obj, null, 2).replace(/<\//g, "<\\/");
}

export function buildJsonLd(entry) {
  const canonicalUrl = buildCanonicalUrl(entry.path);
  return {
    "@context": "https://schema.org",
    "@type": "WebApplication",
    name: entry.key === "home" ? SITE_NAME : `${entry.label} - ${SITE_NAME}`,
    url: canonicalUrl,
    applicationCategory: "GameApplication",
    operatingSystem: "Web",
    inLanguage: "zh-CN",
    description: entry.description,
    offers: {
      "@type": "Offer",
      price: "0",
      priceCurrency: "CNY",
    },
  };
}

export function buildNoscriptHtml(entry) {
  const navLinks = SEO_ROUTES.map(
    (route) => `            <li><a href="${route.path}">${escapeHtml(route.label)}</a></li>`,
  ).join("\n");

  return [
    "    <noscript>",
    '      <main style="max-width:760px;margin:40px auto;padding:0 20px;font-family:system-ui,-apple-system,sans-serif;line-height:1.7;color:#1e293b;">',
    `        <h1>${escapeHtml(entry.noscriptHeading)}</h1>`,
    `        <p>${escapeHtml(entry.noscriptSummary)}</p>`,
    '        <nav aria-label="核心功能入口">',
    "          <ul>",
    navLinks,
    "          </ul>",
    "        </nav>",
    "        <p>请启用浏览器的 JavaScript 以使用完整交互式图鉴、伤害计算器与队伍工作台。</p>",
    "      </main>",
    "    </noscript>",
  ].join("\n");
}

function replaceTag(html, pattern, replacement, label) {
  if (!pattern.test(html)) {
    throw new Error(`prerenderHtml: missing expected ${label} placeholder in index.html`);
  }
  return html.replace(pattern, () => replacement);
}

/**
 * Injects route-specific SEO tags, JSON-LD, optional robots directive, and <noscript>
 * content into a built index.html template.
 */
export function renderRouteHtml(templateHtml, entry, options = {}) {
  const canonicalUrl = buildCanonicalUrl(entry.path);
  const title = escapeHtml(entry.title);
  const description = escapeHtml(entry.description);
  const keywords = escapeHtml(entry.keywords);
  const ogTitle = escapeHtml(entry.ogTitle || entry.title);
  const ogDescription = escapeHtml(entry.ogDescription || entry.description);

  let html = templateHtml;
  html = replaceTag(html, /<title>[\s\S]*?<\/title>/i, `<title>${title}</title>`, "<title>");
  if (options.robots) {
    const robotsTag = `<meta name="robots" content="${escapeHtml(options.robots)}" />`;
    if (/<meta\s+name="robots"\s+content="[^"]*"\s*\/?>/i.test(html)) {
      html = html.replace(/<meta\s+name="robots"\s+content="[^"]*"\s*\/?>/i, () => robotsTag);
    } else {
      html = html.replace(/<title>[\s\S]*?<\/title>/i, (match) => `${robotsTag}\n    ${match}`);
    }
  }
  html = replaceTag(
    html,
    /<meta\s+name="description"\s+content="[^"]*"\s*\/?>/i,
    `<meta name="description" content="${description}" />`,
    'meta[name="description"]',
  );
  html = replaceTag(
    html,
    /<meta\s+name="keywords"\s+content="[^"]*"\s*\/?>/i,
    `<meta name="keywords" content="${keywords}" />`,
    'meta[name="keywords"]',
  );
  html = replaceTag(
    html,
    /<link\s+rel="canonical"\s+href="[^"]*"\s*\/?>/i,
    `<link rel="canonical" href="${escapeHtml(canonicalUrl)}" />`,
    'link[rel="canonical"]',
  );
  html = replaceTag(
    html,
    /<meta\s+property="og:title"\s+content="[^"]*"\s*\/?>/i,
    `<meta property="og:title" content="${ogTitle}" />`,
    'meta[property="og:title"]',
  );
  html = replaceTag(
    html,
    /<meta\s+property="og:description"\s+content="[^"]*"\s*\/?>/i,
    `<meta property="og:description" content="${ogDescription}" />`,
    'meta[property="og:description"]',
  );
  html = replaceTag(
    html,
    /<meta\s+property="og:url"\s+content="[^"]*"\s*\/?>/i,
    `<meta property="og:url" content="${escapeHtml(canonicalUrl)}" />`,
    'meta[property="og:url"]',
  );
  html = replaceTag(
    html,
    /<meta\s+property="og:image"\s+content="[^"]*"\s*\/?>/i,
    `<meta property="og:image" content="${escapeHtml(SITE_OG_IMAGE)}" />`,
    'meta[property="og:image"]',
  );
  html = replaceTag(
    html,
    /<meta\s+name="twitter:title"\s+content="[^"]*"\s*\/?>/i,
    `<meta name="twitter:title" content="${ogTitle}" />`,
    'meta[name="twitter:title"]',
  );
  html = replaceTag(
    html,
    /<meta\s+name="twitter:description"\s+content="[^"]*"\s*\/?>/i,
    `<meta name="twitter:description" content="${ogDescription}" />`,
    'meta[name="twitter:description"]',
  );
  html = replaceTag(
    html,
    /<script\s+type="application\/ld\+json">[\s\S]*?<\/script>/i,
    `<script type="application/ld+json">\n${escapeJsonForScript(buildJsonLd(entry))}\n    </script>`,
    "JSON-LD script",
  );
  html = replaceTag(
    html,
    /[ \t]*<noscript>[\s\S]*?<\/noscript>/i,
    buildNoscriptHtml(entry),
    "<noscript>",
  );

  return html;
}

export function buildSitemapXml(lastmod = "") {
  const entries = [HOME_SEO, ...SEO_ROUTES];
  const urlNodes = entries.map((entry) => {
    const loc = buildCanonicalUrl(entry.path);
    const lines = [
      "  <url>",
      `    <loc>${escapeHtml(loc)}</loc>`,
      ...(lastmod ? [`    <lastmod>${escapeHtml(lastmod)}</lastmod>`] : []),
      `    <changefreq>${escapeHtml(entry.changefreq)}</changefreq>`,
      `    <priority>${escapeHtml(entry.priority)}</priority>`,
      "  </url>",
    ];
    return lines.join("\n");
  });

  return [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
    ...urlNodes,
    "</urlset>",
    "",
  ].join("\n");
}

export { SITE_ORIGIN };
