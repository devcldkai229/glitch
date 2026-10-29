/**
 * Download Unsplash photos for onboarding topics into public/onboarding/topics/.
 * License: https://unsplash.com/license
 */
import { createWriteStream, existsSync, mkdirSync } from "node:fs";
import { pipeline } from "node:stream/promises";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = dirname(fileURLToPath(import.meta.url));
const outDir = join(__dirname, "../public/onboarding/topics");

const TOPICS = [
  ["tech", "1518770660439-4636190af475"],
  ["gaming", "1542751371-adc38448a05e"],
  ["tech.ai", "1677442136019-21780ecad995"],
  ["tech.programming", "1461749280684-dccba630e2f6"],
  ["tech.cybersecurity", "1550751827-4bd374c3f58b"],
  ["tech.robotics", "1485827404703-89b55fcc595e"],
  ["tech.cloud-devops", "1451187580459-43490279c0fa"],
  ["tech.opensource", "1522071820081-009f0129c71c"],
  ["tech.gadgets", "1511707171634-5f897ff02aa9"],
  ["gaming.pc", "1593305841991-05c297ba4575"],
  ["gaming.console", "1606144042614-b2417e99c4e3"],
  ["gaming.indie", "1511512578049-df7c5e5f9a1d"],
  ["gaming.esports", "1542751110-97427bbecf20"],
  ["gaming.gamedev", "1552820728-8b83bb6b773f"],
  ["gaming.rpg", "1518709268805-4e9042af9f23"],
  ["design.uiux", "1561070791-2526d30994b5"],
  ["design.graphic", "1626785774573-4b7993143466"],
  ["design.digital-art", "1618005182384-a83a8bd57fbe"],
  ["design.photography", "1516035069371-29a1b244cc32"],
  ["design.3d", "1633356122544-f134324a6cee"],
  ["design.animation", "1574717024653-61fd2cf4d44d"],
  ["design.architecture", "1487958449943-2429e8be8625"],
  ["entertainment.music", "1470225620780-dba8ba36b745"],
  ["entertainment.movies", "1489599849927-2ee91cede3dd"],
  ["entertainment.anime", "1613376023733-0a73315d9b06"],
  ["entertainment.tv", "1522869635100-9f4c5e86aa37"],
  ["entertainment.kpop", "1501281668745-f7f57925c3b4"],
  ["entertainment.books", "1512820790803-83ca734da794"],
  ["entertainment.podcasts", "1478737270239-2f02b77fc618"],
  ["learning.science", "1532094349884-543bc11b234d"],
  ["learning.astronomy", "1446776653964-20c1d3a81b06"],
  ["learning.mathematics", "1635070041078-e363dbe005cb"],
  ["learning.physics", "1636466497211-0df2bfdb372f"],
  ["learning.history", "1461360374296-aa28c6f4e5f2"],
  ["learning.languages", "1546410531-bb4caa6b424d"],
  ["learning.education", "1509062522246-3755977927d7"],
  ["lifestyle.travel", "1506905925346-21bda4d32df4"],
  ["lifestyle.food", "1504674900247-0877df9cc836"],
  ["lifestyle.fashion", "1483985988104-cb0979e8f7e8"],
  ["lifestyle.sports", "1461896836934-fff3310e5e1c"],
  ["lifestyle.fitness", "1517836357463-d25dfeac3438"],
  ["lifestyle.pets", "1548199973-03cce0bbc87b"],
  ["lifestyle.outdoors", "1441974231531-c6227db76b6e"],
  ["building.startups", "1559136555-9303baea8ebd"],
  ["building.entrepreneurship", "1454165804606-c3d57bc86b40"],
  ["building.content", "1492691527719-9d1e07e534b4"],
  ["building.products", "1556761175-b413da4baf72"],
  ["building.marketing", "1460925895917-afdab827c52f"],
  ["building.finance", "1579621970563-ebec7560ff3e"],
];

mkdirSync(outDir, { recursive: true });

async function downloadOne(key, id) {
  const dest = join(outDir, `${key}.webp`);
  if (existsSync(dest)) {
    console.log(`skip ${key}`);
    return true;
  }
  const url = `https://images.unsplash.com/photo-${id}?w=800&q=75&fm=webp&fit=crop`;
  const res = await fetch(url, {
    headers: { "User-Agent": "glitch-onboarding-asset-fetch/1.0" },
    redirect: "follow",
  });
  if (!res.ok) {
    console.error(`FAIL ${key}: ${res.status} ${url}`);
    return false;
  }
  await pipeline(res.body, createWriteStream(dest));
  console.log(`ok ${key}`);
  return true;
}

let ok = 0;
let fail = 0;
for (const [key, id] of TOPICS) {
  const success = await downloadOne(key, id);
  if (success) ok++;
  else fail++;
  // gentle rate limit
  await new Promise((r) => setTimeout(r, 120));
}
console.log(`done ok=${ok} fail=${fail}`);
process.exit(fail > 0 ? 1 : 0);
