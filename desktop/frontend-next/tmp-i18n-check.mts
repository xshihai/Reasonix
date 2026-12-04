import { readFileSync, readdirSync } from "node:fs";
import { EN } from "./src/i18n/en.ts";
const ENTRY = /(?:^|\n)[ \t]*(?:"((?:[^"\\]|\\.)*)"|([^\s"',:{}]+))[ \t]*:/g;
const at = new Set<string>();
for (const f of readdirSync("src/i18n").filter((n) => /^en.*\.ts$/.test(n))) {
  const code = readFileSync("src/i18n/" + f, "utf8").replace(/^\s*\/\/.*$/gm, "");
  for (const m of code.matchAll(ENTRY)) at.add(m[1] ?? m[2]);
}
const all = Object.keys(EN);
const missing = all.filter((k) => !at.has(k));
console.log("en keys", all.length, "scanned", at.size, "unseen", missing.length);
console.log(missing.slice(0, 30).map((k) => JSON.stringify(k)).join("\n"));
