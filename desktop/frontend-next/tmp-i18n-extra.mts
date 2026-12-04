import { readFileSync, readdirSync } from "node:fs";
import { EN } from "./src/i18n/en.ts";
const ENTRY = /(?:^|\n)[ \t]*(?:"((?:[^"\\]|\\.)*)"|([^\s"',:{}]+))[ \t]*:/g;
const at = new Map<string,string>();
for (const f of readdirSync("src/i18n").filter((n) => /^en.*\.ts$/.test(n))) {
  const code = readFileSync("src/i18n/" + f, "utf8").replace(/^\s*\/\/.*$/gm, "");
  for (const m of code.matchAll(ENTRY)) {
    const k = m[1] ?? m[2];
    if (!(k in EN)) at.set(k, f + ":" + code.slice(0, m.index).split("\n").length);
  }
}
console.log("extra", at.size);
for (const [k, v] of at) console.log(v, JSON.stringify(k));
