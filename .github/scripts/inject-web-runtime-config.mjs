#!/usr/bin/env node
/**
 * Injects window.__LOCALDEX_CONFIG__ (apiBaseUrl) into a built Web SPA directory:
 * 1. Writes standalone `runtime-config.js` for diagnostics / compatibility.
 * 2. Inlines the config into `index.html` and all prerendered SPA entry HTML files
 *    (excluding static `404.html`) to eliminate an extra render-blocking RTT and keep
 *    the API base URL atomically synced with each deployment target.
 *
 * Usage:
 *   PUBLIC_API_BASE_URL=https://api.example.com node .github/scripts/inject-web-runtime-config.mjs [distDir]
 */
import fs from "node:fs";
import path from "node:path";

const distDir = path.resolve(process.argv[2] || "dist");
const envVarName = process.env.API_BASE_URL_ENV_NAME || "PUBLIC_API_BASE_URL";
const rawUrl = process.env.API_BASE_URL ?? process.env[envVarName] ?? "";
const apiBaseUrl = rawUrl.trim().replace(/\/+$/, "");

if (!apiBaseUrl) {
  console.error(`Error: ${envVarName} is required for Web SPA deployment.`);
  process.exit(1);
}
if (!/^https?:\/\//i.test(apiBaseUrl)) {
  console.error(`Error: ${envVarName} must start with http:// or https://, got "${apiBaseUrl}".`);
  process.exit(1);
}
if (!fs.existsSync(distDir) || !fs.statSync(distDir).isDirectory()) {
  console.error(`Error: dist directory not found at "${distDir}".`);
  process.exit(1);
}

// Escape `<` so the serialized JSON can never break out of an inline <script> tag.
const serialized = JSON.stringify({ apiBaseUrl }).replace(/</g, "\\u003c");
const configJs = `window.__LOCALDEX_CONFIG__ = ${serialized};`;

let apiOrigin = "";
try {
  apiOrigin = new URL(apiBaseUrl).origin;
} catch {
  console.error(`Error: invalid ${envVarName} URL "${apiBaseUrl}".`);
  process.exit(1);
}
const escapedOrigin = apiOrigin.replace(/&/g, "&amp;").replace(/"/g, "&quot;");
// Preconnect to the cross-origin API host during initial HTML parsing so DNS+TCP+TLS
// finishes in parallel with JS bundle loading instead of blocking the first API/image waterfall.
const preconnectTags =
  `<link rel="preconnect" href="${escapedOrigin}" crossorigin />\n` +
  `    <link rel="dns-prefetch" href="${escapedOrigin}" />\n    `;

// Keep standalone runtime-config.js for diagnostics / compatibility.
fs.writeFileSync(path.join(distDir, "runtime-config.js"), `${configJs}\n`, "utf8");

// Inline into index.html and all prerendered SPA entry pages (excluding static 404.html).
const htmlFiles = fs
  .readdirSync(distDir)
  .filter((f) => f.endsWith(".html") && f !== "404.html")
  .sort();

if (!htmlFiles.includes("index.html")) {
  console.error(`Error: expected index.html in "${distDir}".`);
  process.exit(1);
}

const scriptRe = /<script\s+src=["']\.?\/runtime-config\.js["']\s*><\/script>/;
for (const file of htmlFiles) {
  const filePath = path.join(distDir, file);
  const html = fs.readFileSync(filePath, "utf8");
  if (!scriptRe.test(html)) {
    console.error(`Error: expected <script src="/runtime-config.js"></script> tag in ${filePath}.`);
    process.exit(1);
  }
  const hasPreconnect = html.includes(`rel="preconnect" href="${escapedOrigin}"`);
  const replacement = `${hasPreconnect ? "" : preconnectTags}<script>${configJs}</script>`;
  // Use a replacer function so literal `$` characters in API URLs never trigger $&/$' expansion.
  fs.writeFileSync(filePath, html.replace(scriptRe, () => replacement), "utf8");
}

console.log(
  `Injected inline runtime config and preconnect (${apiOrigin}) into ${htmlFiles.length} HTML entry files in ${distDir}.`,
);
