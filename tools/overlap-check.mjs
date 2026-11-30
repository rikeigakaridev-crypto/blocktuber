// ちらつき（Z ファイティング）の回帰テスト
//
// 別パーツの面が「同じ平面で重なっている」箇所を数える。0 件なら OK。
// 全面に2層目があるスキンで、立体あり／なし・ゆらぎ・腕の開き・ランダムな頭の向きを組み合わせて調べる。
//
// 使い方：
//   npm install --no-save playwright
//   npx playwright install chromium
//   node tools/overlap-check.mjs            （何回か実行して毎回 0 件になることを確認）
//
// 設定ページを file:// で直接開くので、補助アプリは不要。保存済みの設定にも影響しない。
import { chromium } from "playwright";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const pageURL = pathToFileURL(path.join(here, "..", "helper", "web", "index.html")).href;
const skin = path.join(here, "skins", "full_overlay.png");

const CASES = [ // [2層目を立体に, ゆらぎ%, 腕の開き°]
  [true, 0, 0], [false, 0, 0], [true, 0, 7], [true, 50, 7],
  [false, 50, 7], [true, 100, 25], [true, 0, 25], [false, 100, 0],
];

// PW_CHANNEL=msedge で、PC に入っている Edge を使う（Playwright のブラウザのダウンロード不要）
const browser = await chromium.launch(process.env.PW_CHANNEL ? { channel: process.env.PW_CHANNEL } : {});
const page = await browser.newPage({ viewport: { width: 1200, height: 700 } });
await page.addInitScript(() => {
  // 描画に渡る頂点データとパーツの行列を横取りする
  const proto = WebGLRenderingContext.prototype;
  window.__bufs = []; window.__mats = [];
  const bd = proto.bufferData;
  proto.bufferData = function (t, d, u) { if (d instanceof Float32Array) __bufs.push(d); return bd.call(this, t, d, u); };
  const um = proto.uniformMatrix4fv;
  proto.uniformMatrix4fv = function (l, tr, m) { __mats.push(Array.from(m)); return um.call(this, l, tr, m); };
  // 補助アプリへは何も送らない
  WebSocket.prototype.send = function () {};
});
await page.goto(pageURL);
await page.setInputFiles("#file", skin);

let total = 0;
for (const [layer3d, breath, spread] of CASES) {
  const r = await page.evaluate(async ([layer3d, breath, spread]) => {
    const set = (k, v) => { const i = document.querySelector(`input[data-key="${k}"]`); if (i.type === "checkbox") i.checked = v; else i.value = v; i.dispatchEvent(new Event("input")); };
    __bufs.length = 0;
    set("layer3d", !layer3d); set("layer3d", layer3d); set("breath", breath); set("armSpread", spread);
    await new Promise(r => setTimeout(r, 300));
    const bufs = __bufs.slice(-6);   // legR, legL, body, armR, armL, head
    __mats.length = 0;
    await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
    const ms = __mats.slice(-6);     // 1フレーム = 投影1つ + パーツ6つ
    const tf = (m, p) => [0, 1, 2].map(r => m[r] * p[0] + m[4 + r] * p[1] + m[8 + r] * p[2] + m[12 + r]);
    const tn = (m, n) => [0, 1, 2].map(r => m[r] * n[0] + m[4 + r] * n[1] + m[8 + r] * n[2]);
    const quads = [];
    bufs.forEach((b, pi) => {
      for (let q = 0; q < b.length / 48; q++) {
        const o = q * 48, V = [0, 1, 2, 5].map(k => tf(ms[pi], [b[o + k * 8], b[o + k * 8 + 1], b[o + k * 8 + 2]]));
        const n = tn(ms[pi], [b[o + 5], b[o + 6], b[o + 7]]);
        quads.push({ part: pi, V, n, d: n[0] * V[0][0] + n[1] * V[0][1] + n[2] * V[0][2] });
      }
    });
    const proj = (q, n) => { const a = n.map(Math.abs), k = a.indexOf(Math.max(...a)), u = (k + 1) % 3, v = (k + 2) % 3; return q.V.map(p => [p[u], p[v]]); };
    const overlap = (P, Q) => { // 凸四角形どうしの分離軸判定
      for (const poly of [P, Q]) for (let e = 0; e < 4; e++) {
        const p1 = poly[e], p2 = poly[(e + 1) % 4], ax = [-(p2[1] - p1[1]), p2[0] - p1[0]], L = Math.hypot(ax[0], ax[1]);
        if (L < 1e-9) continue;
        const pr = R => R.map(p => (p[0] * ax[0] + p[1] * ax[1]) / L), a = pr(P), b = pr(Q);
        if (Math.min(Math.max(...a), Math.max(...b)) - Math.max(Math.min(...a), Math.min(...b)) < 1e-3) return false;
      }
      return true;
    };
    const names = ["右足", "左足", "胴体", "右腕", "左腕", "頭"];
    let bad = 0; const ex = [];
    for (let i = 0; i < quads.length; i++) for (let j = i + 1; j < quads.length; j++) {
      const A = quads[i], B = quads[j];
      if (A.part === B.part) continue;
      if (A.n[0] * B.n[0] + A.n[1] * B.n[1] + A.n[2] * B.n[2] < 0.9999 || Math.abs(A.d - B.d) > 0.002) continue;
      if (overlap(proj(A, A.n), proj(B, A.n))) { bad++; if (ex.length < 3) ex.push(`${names[A.part]}×${names[B.part]}`); }
    }
    return { bad, ex };
  }, [layer3d, breath, spread]);
  total += r.bad;
  console.log(`立体=${layer3d ? "あり" : "なし"} ゆらぎ=${breath}% 腕の開き=${spread}° → 重なり ${r.bad} 件 ${r.ex.join(" ")}`);
}
await browser.close();
console.log(total === 0 ? "OK：重なりはありません" : `NG：重なりが ${total} 件あります（ちらつきの原因になります）`);
process.exit(total === 0 ? 0 : 1);
