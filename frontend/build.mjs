import { build } from "esbuild";
import fs from "node:fs/promises";
const { version } = JSON.parse(await fs.readFile("package.json", "utf8"));
const plist = await fs.readFile("../Info.plist", "utf8");
if (
  plist.match(
    /<key>CFBundleShortVersionString<\/key>\s*<string>([^<]+)<\/string>/,
  )?.[1] !== version
) {
  throw Error("Menvia version mismatch between Info.plist and package.json");
}
const { outputFiles } = await build({
  entryPoints: ["src/main.tsx"],
  bundle: true,
  loader: { ".webp": "dataurl", ".svg": "dataurl" },
  jsx: "automatic",
  write: false,
  minify: true,
  legalComments: "none",
  target: ["safari17"],
  outdir: "dist",
  define: {
    "process.env.NODE_ENV": '"production"',
    __MENVIA_VERSION__: JSON.stringify(version),
  },
});
const js = outputFiles
  .find((f) => f.path.endsWith(".js"))
  .text.replaceAll("</script", "<\\/script");
const css = outputFiles.find((f) => f.path.endsWith(".css")).text;
await fs.mkdir("dist", { recursive: true });
await fs.writeFile(
  "dist/index.html",
  `<!doctype html><html lang="zh-CN" data-start="overview"><head><title>Menvia</title><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="color-scheme" content="light dark"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none';"><style>${css}</style></head><body><div id="root"></div><script>${js}</script></body></html>`,
);
