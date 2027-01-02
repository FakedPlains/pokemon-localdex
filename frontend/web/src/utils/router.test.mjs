import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

import {
  buildExpandPath,
  buildPokemonPath,
  normalizeTargetUrl,
  parseExpandFromLocation,
  parseLocationState,
  resolveLegacyHashUrl,
} from "./router.ts";
import { HOME_SEO, SEO_ROUTES, SITE_ORIGIN } from "../seo/routes.js";
import { buildSitemapXml, renderRouteHtml } from "../seo/prerenderHtml.js";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

test("parses canonical History paths and root path", () => {
  assert.deepEqual(parseLocationState("/"), {
    route: "pokedex",
    isRoot: true,
    isUnknownPath: false,
    legacyTypeChart: false,
    pokemonTarget: { id: null, formId: null },
  });

  assert.deepEqual(parseLocationState("/index.html"), {
    route: "pokedex",
    isRoot: true,
    isUnknownPath: false,
    legacyTypeChart: false,
    pokemonTarget: { id: null, formId: null },
  });

  assert.deepEqual(parseLocationState("/damage/"), {
    route: "damage",
    isRoot: false,
    isUnknownPath: false,
    legacyTypeChart: false,
    pokemonTarget: { id: null, formId: null },
  });

  assert.deepEqual(parseLocationState("/field-effects"), {
    route: "field-effects",
    isRoot: false,
    isUnknownPath: false,
    legacyTypeChart: false,
    pokemonTarget: { id: null, formId: null },
  });
});

test("parses pokemon deep-link query params and legacy route aliases", () => {
  assert.deepEqual(parseLocationState("/pokemon", "?id=812&formId=1024"), {
    route: "pokedex",
    isRoot: false,
    isUnknownPath: false,
    legacyTypeChart: false,
    pokemonTarget: { id: "812", formId: 1024 },
  });

  assert.deepEqual(parseLocationState("/pokemon", "?id=25&formId=invalid"), {
    route: "pokedex",
    isRoot: false,
    isUnknownPath: false,
    legacyTypeChart: false,
    pokemonTarget: { id: "25", formId: null },
  });

  assert.deepEqual(parseLocationState("/ko"), {
    route: "damage",
    isRoot: false,
    isUnknownPath: false,
    legacyTypeChart: false,
    pokemonTarget: { id: null, formId: null },
  });

  assert.deepEqual(parseLocationState("/typechart"), {
    route: "pokedex",
    isRoot: false,
    isUnknownPath: false,
    legacyTypeChart: true,
    pokemonTarget: { id: null, formId: null },
  });
});

test("marks unknown paths for Soft 404 protection while falling back to pokedex", () => {
  assert.deepEqual(parseLocationState("/does-not-exist"), {
    route: "pokedex",
    isRoot: false,
    isUnknownPath: true,
    legacyTypeChart: false,
    pokemonTarget: { id: null, formId: null },
  });

  assert.deepEqual(parseLocationState("/damage/extra"), {
    route: "pokedex",
    isRoot: false,
    isUnknownPath: true,
    legacyTypeChart: false,
    pokemonTarget: { id: null, formId: null },
  });
});

test("resolves legacy #/... hash URLs into canonical History targets", () => {
  assert.deepEqual(resolveLegacyHashUrl("#/pokedex"), {
    targetUrl: "/pokedex",
    legacyTypeChart: false,
  });
  assert.deepEqual(resolveLegacyHashUrl("#/moves?expand=123"), {
    targetUrl: "/moves?expand=123",
    legacyTypeChart: false,
  });
  assert.deepEqual(resolveLegacyHashUrl("#/pokemon?id=812&formId=5"), {
    targetUrl: "/pokemon?id=812&formId=5",
    legacyTypeChart: false,
  });
  assert.deepEqual(resolveLegacyHashUrl("#/ko"), {
    targetUrl: "/damage",
    legacyTypeChart: false,
  });
  assert.deepEqual(resolveLegacyHashUrl("#/typechart"), {
    targetUrl: "/pokedex",
    legacyTypeChart: true,
  });
  // Protocol-relative hash targets must collapse leading slashes so replaceState cannot throw SecurityError.
  assert.deepEqual(resolveLegacyHashUrl("#//evil.com"), {
    targetUrl: "/evil.com",
    legacyTypeChart: false,
  });
  assert.deepEqual(resolveLegacyHashUrl("#///damage///?x=1"), {
    targetUrl: "/damage?x=1",
    legacyTypeChart: false,
  });
  assert.equal(resolveLegacyHashUrl("#section-1"), null);

  assert.deepEqual(parseLocationState("/", "", "#/pokemon?id=150&formId=300"), {
    route: "pokedex",
    isRoot: false,
    isUnknownPath: false,
    legacyTypeChart: false,
    pokemonTarget: { id: "150", formId: 300 },
  });
  assert.equal(normalizeTargetUrl("#/teams"), "/teams");
});

test("parses expand param from search string with legacy hash fallback", () => {
  assert.equal(parseExpandFromLocation("?expand=42", ""), "42");
  assert.equal(parseExpandFromLocation("", "#/abilities?expand=99"), "99");
  assert.equal(parseExpandFromLocation("?expand=42", "#/abilities?expand=99"), "42");
  assert.equal(parseExpandFromLocation("", "#/moves"), null);
});

test("builds clean History paths for pokemon and catalog expand links", () => {
  assert.equal(buildPokemonPath(812, 10), "/pokemon?id=812&formId=10");
  assert.equal(buildPokemonPath(25), "/pokemon?id=25");
  assert.equal(buildPokemonPath(null), "/pokedex");
  assert.equal(buildExpandPath("moves", 123), "/moves?expand=123");
  assert.equal(buildExpandPath("items"), "/items");
});

test("renders route-specific SEO HTML and sitemap from index.html template", () => {
  const indexHtmlPath = path.resolve(__dirname, "../../index.html");
  const templateHtml = fs.readFileSync(indexHtmlPath, "utf8");

  // Root-absolute runtime assets must be used so nested routes never 404.
  assert.match(templateHtml, /src="\/runtime-config\.js"/);
  assert.match(templateHtml, /href="\/assets\/site-icon\.png"/);

  for (const entry of [HOME_SEO, ...SEO_ROUTES]) {
    const rendered = renderRouteHtml(templateHtml, entry);
    const expectedCanonical = entry.path === "/" ? `${SITE_ORIGIN}/` : `${SITE_ORIGIN}${entry.path}`;
    assert.ok(rendered.includes(`<title>${entry.title}</title>`), `title mismatch for ${entry.key}`);
    assert.ok(
      rendered.includes(`<link rel="canonical" href="${expectedCanonical}" />`),
      `canonical mismatch for ${entry.key}`,
    );
    assert.ok(
      rendered.includes(`<meta property="og:url" content="${expectedCanonical}" />`),
      `og:url mismatch for ${entry.key}`,
    );
    assert.ok(
      rendered.includes(`<h1>${entry.noscriptHeading}</h1>`),
      `noscript heading mismatch for ${entry.key}`,
    );
    assert.ok(
      rendered.includes(`"url": "${expectedCanonical}"`),
      `JSON-LD url mismatch for ${entry.key}`,
    );
  }

  const pokemonDeepLink = renderRouteHtml(templateHtml, SEO_ROUTES[0], {
    robots: "noindex, follow",
  });
  assert.ok(pokemonDeepLink.includes('<meta name="robots" content="noindex, follow" />'));

  const sitemap = buildSitemapXml();
  assert.ok(sitemap.includes(`<loc>${SITE_ORIGIN}/</loc>`));
  for (const route of SEO_ROUTES) {
    assert.ok(sitemap.includes(`<loc>${SITE_ORIGIN}${route.path}</loc>`));
  }
  assert.ok(!sitemap.includes("/pokemon<"));
});
