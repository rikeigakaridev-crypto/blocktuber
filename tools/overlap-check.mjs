// ちらつき（Z ファイティング）の回帰テスト
//
// 別パーツの面が「同じ平面で重なっている」箇所を数える。0 件なら OK。
// 全面に2層目があるスキンで、立体あり／なし・ゆらぎ・腕の開き・ランダムな頭の向きを組み合わせて調べる。
// ふわふわ（体の上下・腕の揺れ）と寝落ち（首のこくり・起きたときの跳ね）の姿勢も何コマか調べる。
//
// 使い方：
//   npm install --no-save playwright
//   PW_CHANNEL=msedge node tools/overlap-check.mjs   （PC の Edge を使う。何回か実行して毎回 0 件になることを確認）
//   SKIN=tools/skins/full_overlay_128.png PW_CHANNEL=msedge node tools/overlap-check.mjs   （128×128 のスキンでも確認する）
//
// 設定ページを file:// で直接開くので、補助アプリは不要。保存済みの設定にも影響しない。
import { chromium } from "playwright";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const pageURL = pathToFileURL(path.join(here, "..", "helper", "web", "index.html")).href;
// SKIN=tools/skins/full_overlay_128.png のように指定すると、そのスキンで調べる（128×128 の確認用）
const skin = process.env.SKIN ? path.resolve(process.env.SKIN) : path.join(here, "skins", "full_overlay.png");

const CASES = [ // [2層目を立体に, ゆらぎ%, 腕の開き°]
  [true, 0, 0], [false, 0, 0], [true, 0, 7], [true, 50, 7],
  [false, 50, 7], [true, 100, 25], [true, 0, 25], [false, 100, 0],
];
// 動きの追加：[名前, 2層目を立体に, 調べるコマ数]
const ACTIONS = [
  ["ふわふわ", true, 10], ["ふわふわ", false, 10], ["寝落ち", true, 8], ["寝落ち", false, 8], ["起きる", true, 5], ["起きる", false, 5],
  ["左クリック", true, 6], ["右クリック", false, 6],
  // キーボードで動かす（キーボードを読む版で使う動き。画面の部品は同じなので、通常版の設定ページで調べられる）
  ["歩く", true, 10], ["歩く", false, 10], ["ジャンプ", true, 6],
  ["しゃがむ", true, 8], ["しゃがむ", false, 8], ["しゃがみ歩き", true, 10], ["左を向く", true, 6], ["右を向く", false, 6],
];

// PW_CHANNEL=msedge で、PC に入っている Edge を使う（Playwright のブラウザのダウンロード不要）
const browser = await chromium.launch(process.env.PW_CHANNEL ? { channel: process.env.PW_CHANNEL } : {});
const page = await browser.newPage({ viewport: { width: 1200, height: 700 } });
await page.addInitScript(() => {
  // 描画に渡る頂点データとパーツの行列を横取りする
  const proto = WebGLRenderingContext.prototype;
  window.__bufs = []; window.__mats = [];
  const bd = proto.bufferData, bb = proto.bindBuffer, dataOf = new WeakMap();
  proto.bindBuffer = function (t, b) { this.__cur = b; return bb.call(this, t, b); };
  proto.bufferData = function (t, d, u) { if (d instanceof Float32Array) { __bufs.push(d); dataOf.set(this.__cur, d); } return bd.call(this, t, d, u); };
  const um = proto.uniformMatrix4fv;
  proto.uniformMatrix4fv = function (l, tr, m) { __mats.push(Array.from(m)); this.__lastM = Array.from(m); return um.call(this, l, tr, m); };
  // 1コマで描いたもの（頂点データと行列の組）を、描いた順に記録する。gl.clear がコマの始まり
  // （6 パーツのほか、足を大きく振ったときは付け根の扇も描くので、数は決まっていない）
  window.__frame = [];
  const cl = proto.clear;
  proto.clear = function (b) { window.__frame = []; return cl.call(this, b); };
  const da = proto.drawArrays;
  proto.drawArrays = function (m, f, n) { __frame.push({ data: dataOf.get(this.__cur), m: this.__lastM }); return da.call(this, m, f, n); };
  // 補助アプリへは何も送らない
  WebSocket.prototype.send = function () {};

  // 今のコマの「別パーツの同一平面の重なり」を数える（bufs = 直近に作ったパーツ 6 つ）
  window.__countFrame = async bufs => {
    __mats.length = 0;
    await new Promise(r => requestAnimationFrame(() => requestAnimationFrame(r)));
    const draws = __frame.slice();   // 今のコマで描いたもの（右足・左足・胴体・右腕・左腕・頭、そのあと付け根の扇）
    const tf = (m, p) => [0, 1, 2].map(r => m[r] * p[0] + m[4 + r] * p[1] + m[8 + r] * p[2] + m[12 + r]);
    const tn = (m, n) => [0, 1, 2].map(r => m[r] * n[0] + m[4 + r] * n[1] + m[8 + r] * n[2]);
    const quads = [];
    draws.forEach(({ data: b, m }, pi) => {
      for (let q = 0; q < b.length / 48; q++) {
        const o = q * 48, V = [0, 1, 2, 5].map(k => tf(m, [b[o + k * 8], b[o + k * 8 + 1], b[o + k * 8 + 2]]));
        const n = tn(m, [b[o + 5], b[o + 6], b[o + 7]]);
        const L = Math.hypot(...n), nn = n.map(v => v / L);
        quads.push({ part: pi, V, n: nn, d: nn[0] * V[0][0] + nn[1] * V[0][1] + nn[2] * V[0][2] });
      }
    });
    // 2つの面（ほぼ平行）が「重なっている部分」で、どれだけ離れているかを調べる。
    // A の法線の向きから見た平面に投影し、B を A で切り抜いた多角形の各頂点で、B 上の点と A の平面との距離を測る。
    // 原点から測った平面の位置で比べると、わずかに傾いた面を同じ平面と誤判定することがあるため。
    const axes = n => { const a = n.map(Math.abs), k = a.indexOf(Math.max(...a)); return [k, (k + 1) % 3, (k + 2) % 3]; };
    const area = P => { let s = 0; for (let i = 0; i < P.length; i++) { const a = P[i], b = P[(i + 1) % P.length]; s += a[0] * b[1] - b[0] * a[1]; } return s / 2; };
    const clip = (P, Q) => { // P を凸多角形 Q で切り抜く（Sutherland–Hodgman）
      const sgn = Math.sign(area(Q)) || 1;
      let out = P;
      for (let e = 0; e < Q.length && out.length; e++) {
        const a = Q[e], b = Q[(e + 1) % Q.length], inp = out; out = [];
        const side = p => sgn * ((b[0] - a[0]) * (p[1] - a[1]) - (b[1] - a[1]) * (p[0] - a[0]));
        for (let i = 0; i < inp.length; i++) {
          const c = inp[i], d = inp[(i + 1) % inp.length], sc = side(c), sd = side(d);
          if (sc >= 0) out.push(c);
          if ((sc >= 0) !== (sd >= 0)) { const t = sc / (sc - sd); out.push([c[0] + (d[0] - c[0]) * t, c[1] + (d[1] - c[1]) * t]); }
        }
      }
      return out;
    };
    // 重なっている部分のうち、2つの面の距離が 0.002 以内になっている広さを求める。
    // 同じ平面で重なる面は、その広さ全体でちらつく。角度を持って交差するだけの面は、細い線で触れるだけでちらつきにならない。
    // そこで、この広さが 0.01（スキンの 0.1×0.1 ピクセル）以上のときだけ「重なり」とする。
    const halfPlane = (P, a, b, c) => { // a*u + b*v + c >= 0 の部分を残す
      const out = [];
      for (let i = 0; i < P.length; i++) {
        const p = P[i], q = P[(i + 1) % P.length], sp = a * p[0] + b * p[1] + c, sq = a * q[0] + b * q[1] + c;
        if (sp >= 0) out.push(p);
        if ((sp >= 0) !== (sq >= 0)) { const t = sp / (sp - sq); out.push([p[0] + (q[0] - p[0]) * t, p[1] + (q[1] - p[1]) * t]); }
      }
      return out;
    };
    const close = (A, B) => {
      const [k, u, v] = axes(A.n), P2 = q => q.V.map(p => [p[u], p[v]]);
      let R = clip(P2(B), P2(A));
      if (R.length < 3 || Math.abs(area(R)) < 1e-6) return false;
      // B 上の点 (u, v) と A の平面との距離 = cu*u + cv*v + c0（u, v について一次式）
      const cu = A.n[u] - A.n[k] * B.n[u] / B.n[k], cv = A.n[v] - A.n[k] * B.n[v] / B.n[k], c0 = A.n[k] * B.d / B.n[k] - A.d;
      R = halfPlane(R, -cu, -cv, 0.002 - c0);   // 距離 <= 0.002
      if (R.length >= 3) R = halfPlane(R, cu, cv, c0 + 0.002);   // 距離 >= -0.002
      return R.length >= 3 && Math.abs(area(R)) >= 0.01;
    };
    const names = ["右足", "左足", "胴体", "右腕", "左腕", "頭"].concat(draws.slice(6).map(() => "足の付け根の扇"));
    let bad = 0; const ex = [];
    for (let i = 0; i < quads.length; i++) for (let j = i + 1; j < quads.length; j++) {
      const A = quads[i], B = quads[j];
      if (A.part === B.part) continue;
      if (A.n[0] * B.n[0] + A.n[1] * B.n[1] + A.n[2] * B.n[2] < 0.9999) continue;
      if (close(A, B)) { bad++; if (ex.length < 3) ex.push(`${names[A.part]}×${names[B.part]}`); }
    }
    return { bad, ex };
  };
});
await page.goto(pageURL);
await page.setInputFiles("#file", skin);

// 設定を変えて、パーツを作り直させる（作り直した 6 つを返す）
const setup = (layer3d, breath, spread, extra = {}) => page.evaluate(async ([layer3d, breath, spread, extra]) => {
  const set = (k, v) => { const i = document.querySelector(`input[data-key="${k}"]`); if (!i) return; if (i.type === "checkbox") i.checked = v; else i.value = v; i.dispatchEvent(new Event("input")); };
  __bufs.length = 0;
  set("layer3d", !layer3d); set("layer3d", layer3d); set("breath", breath); set("armSpread", spread);
  for (const [k, v] of Object.entries(extra)) set(k, v);
  await new Promise(r => setTimeout(r, 300));
  window.__parts = __bufs.slice(-6);   // legR, legL, body, armR, armL, head
}, [layer3d, breath, spread, extra]);

let total = 0;
for (const [layer3d, breath, spread] of CASES) {
  await setup(layer3d, breath, spread);
  const r = await page.evaluate(() => __countFrame(__parts));
  total += r.bad;
  console.log(`立体=${layer3d ? "あり" : "なし"} ゆらぎ=${breath}% 腕の開き=${spread}° → 重なり ${r.bad} 件 ${r.ex.join(" ")}`);
}

// 動きの追加がある版だけ（Motion.prototype.extra があるか）
const hasExtra = await page.evaluate(() => typeof Motion !== "undefined" && typeof Motion.prototype.extra === "function");
if (hasExtra) {
  for (const [name, layer3d, frames] of ACTIONS) {
    await setup(layer3d, 50, 7, { fuwa: 100, fuwaArm: true, sleep: true, clickSwing: true, kbdWalk: true, kbdTurn: true, kbdJump: true, kbdCrouch: true });
    let bad = 0; const ex = new Set();
    for (let f = 0; f < frames; f++) {
      const r = await page.evaluate(async ([name, f, frames]) => {
        const m = Motion.last, now = performance.now(), e = m.exState(now), k = (f + 0.5) / frames;
        Helper.connected = true;
        e.sleep = 0; e.lastActive = now; e.wakeAt = -1e9; Helper.lastMove = now;
        if (name === "寝落ち") { e.sleep = 1; e.lastActive = -1e12; Helper.lastMove = -Infinity; }
        if (name === "起きる") e.wakeAt = now - 350 * k;
        if (name !== "起きる") await new Promise(r => setTimeout(r, 120 + f * 330));   // 揺れ・こくりのいろいろな時点
        if (name.endsWith("クリック")) e.swings = [{ at: performance.now() - 300 * k, amp: name === "左クリック" ? 75 : 40 }];   // 腕の振りの途中
        if ("keys" in Helper) {
          // キーが届いている状態にして、動きの途中のいろいろな時点を作る
          const t = performance.now();
          Helper.inputAt = t + 1e9;
          Helper.keys = { "歩く": 1, "ジャンプ": 16, "しゃがむ": 32, "しゃがみ歩き": 33, "左を向く": 3, "右を向く": 9 }[name] || 0;
          e.space = Helper.keys === 16; e.jumpAt = name === "ジャンプ" ? t - 450 * k : -1e9;
          e.crouch = name.startsWith("しゃが") ? k : 0;
          e.turn = name === "左を向く" ? -10 * k : name === "右を向く" ? 10 * k : 0;
          const walking = Helper.keys & 15;
          e.walk = walking ? 1 : 0; e.phase = walking ? f * 0.77 : 0;   // 足の振りのいろいろな時点
        }
        return __countFrame(__parts);
      }, [name, f, frames]);
      bad += r.bad; r.ex.forEach(x => ex.add(x));
    }
    total += bad;
    console.log(`${name}（立体=${layer3d ? "あり" : "なし"}、${frames}コマ）→ 重なり ${bad} 件 ${[...ex].join(" ")}`);
  }
}
await browser.close();
console.log(total === 0 ? "OK：重なりはありません" : `NG：重なりが ${total} 件あります（ちらつきの原因になります）`);
process.exit(total === 0 ? 0 : 1);
