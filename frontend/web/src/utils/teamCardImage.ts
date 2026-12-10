/**
 * Rental Team 风格队伍分享长图生成工具（HTML5 Canvas，零额外依赖）
 */
import { TYPE_COLORS, STAT_KEYS, STAT_LABELS_COMPACT } from "@pokemon-localdex/store-types/constants";
import { proxyImageUrl } from "./imageProxy.ts";
import type { TeamAnalysisMember } from "./teamAnalysis.ts";

function loadImage(src: string): Promise<HTMLImageElement | null> {
  return new Promise((resolve) => {
    if (!src) {
      resolve(null);
      return;
    }
    const img = new Image();
    img.crossOrigin = "anonymous";
    img.onload = () => resolve(img);
    img.onerror = () => resolve(null);
    img.src = proxyImageUrl(src);
  });
}

function roundRect(
  ctx: CanvasRenderingContext2D,
  x: number,
  y: number,
  w: number,
  h: number,
  r: number,
) {
  ctx.beginPath();
  ctx.moveTo(x + r, y);
  ctx.arcTo(x + w, y, x + w, y + h, r);
  ctx.arcTo(x + w, y + h, x, y + h, r);
  ctx.arcTo(x, y + h, x, y, r);
  ctx.arcTo(x, y, x + w, y, r);
  ctx.closePath();
}

function formatSpreadCompact(m: TeamAnalysisMember): string {
  const isChamp = m.statMode === "champions";
  const src = isChamp ? (m.sps || {}) : (m.evs || {});
  const parts = STAT_KEYS
    .filter((k) => Number(src[k] || 0) > 0)
    .map((k) => `${STAT_LABELS_COMPACT[k]}${src[k]}`);
  if (parts.length === 0) return isChamp ? "无 SP 分配" : "无努力值分配";
  return `${parts.join(" / ")}${isChamp ? " (SP)" : ""}`;
}

/**
 * 生成队伍长图并返回 PNG dataURL
 */
export async function generateTeamShareImage(
  teamName: string,
  format: string,
  members: TeamAnalysisMember[],
): Promise<string> {
  const validMembers = (members || []).filter((m) => m && m.pokemonId).slice(0, 6);
  const cols = 2;
  const rows = Math.max(1, Math.ceil(validMembers.length / cols));

  const W = 1080;
  const padX = 36;
  const headerH = 92;
  const footerH = 44;
  const cardGap = 20;
  const cardW = (W - padX * 2 - cardGap) / 2;
  const cardH = 210;
  const H = headerH + rows * cardH + (rows - 1) * cardGap + footerH + 24;

  const canvas = document.createElement("canvas");
  canvas.width = W;
  canvas.height = H;
  const ctx = canvas.getContext("2d");
  if (!ctx) throw new Error("浏览器不支持 Canvas 绘图");

  // 背景渐变
  const bgGrad = ctx.createLinearGradient(0, 0, W, H);
  bgGrad.addColorStop(0, "#EEF5F2");
  bgGrad.addColorStop(0.5, "#F2F6FA");
  bgGrad.addColorStop(1, "#F7F3F9");
  ctx.fillStyle = bgGrad;
  ctx.fillRect(0, 0, W, H);

  // 顶部标题栏
  ctx.fillStyle = "#1A1A1A";
  ctx.font = "700 30px -apple-system, BlinkMacSystemFont, 'PingFang SC', 'Helvetica Neue', sans-serif";
  ctx.fillText(teamName || "未命名队伍", padX, 52);

  // 赛制标签
  const fmtText = format === "doubles" ? "双打 DOUBLES" : "单打 SINGLES";
  ctx.font = "600 14px -apple-system, BlinkMacSystemFont, 'PingFang SC', sans-serif";
  const badgeW = ctx.measureText(fmtText).width + 24;
  roundRect(ctx, W - padX - badgeW, 28, badgeW, 30, 15);
  ctx.fillStyle = "#E8453C";
  ctx.fill();
  ctx.fillStyle = "#FFFFFF";
  ctx.fillText(fmtText, W - padX - badgeW + 12, 48);

  // 分隔线
  ctx.strokeStyle = "rgba(0,0,0,0.08)";
  ctx.lineWidth = 1;
  ctx.beginPath();
  ctx.moveTo(padX, 74);
  ctx.lineTo(W - padX, 74);
  ctx.stroke();

  // 预加载全部立绘与道具图标
  const imgs = await Promise.all(
    validMembers.map(async (m) => ({
      poke: await loadImage(m.imageUrl || ""),
      item: await loadImage(m.itemImageUrl || ""),
    })),
  );

  // 绘制 6 张成员卡片
  validMembers.forEach((m, idx) => {
    const col = idx % cols;
    const row = Math.floor(idx / cols);
    const cx = padX + col * (cardW + cardGap);
    const cy = headerH + row * (cardH + cardGap);

    // 卡片背景
    roundRect(ctx, cx, cy, cardW, cardH, 16);
    ctx.fillStyle = "rgba(255, 255, 255, 0.88)";
    ctx.fill();
    ctx.strokeStyle = "rgba(0, 0, 0, 0.08)";
    ctx.lineWidth = 1.2;
    ctx.stroke();

    // 左侧立绘圆角框
    roundRect(ctx, cx + 14, cy + 16, 108, 108, 14);
    ctx.fillStyle = "rgba(240, 244, 248, 0.9)";
    ctx.fill();

    const pokeImg = imgs[idx]?.poke;
    if (pokeImg) {
      ctx.drawImage(pokeImg, cx + 20, cy + 22, 96, 96);
    }

    const itemImg = imgs[idx]?.item;
    if (itemImg) {
      roundRect(ctx, cx + 92, cy + 94, 30, 30, 8);
      ctx.fillStyle = "#FFFFFF";
      ctx.fill();
      ctx.drawImage(itemImg, cx + 95, cy + 97, 24, 24);
    }

    // 右上：宝可梦名 & 属性胶囊
    const textX = cx + 138;
    ctx.fillStyle = "#1A1A1A";
    ctx.font = "700 20px -apple-system, BlinkMacSystemFont, 'PingFang SC', sans-serif";
    ctx.fillText(m.nameZh || String(m.pokemonId), textX, cy + 38);

    // 属性标签
    const types = [m.primaryType, m.secondaryType].filter(Boolean) as string[];
    let typeX = textX;
    ctx.font = "600 12px -apple-system, BlinkMacSystemFont, 'PingFang SC', sans-serif";
    for (const t of types) {
      const tw = ctx.measureText(t).width + 16;
      roundRect(ctx, typeX, cy + 48, tw, 22, 11);
      ctx.fillStyle = TYPE_COLORS[t] || "#888";
      ctx.fill();
      ctx.fillStyle = "#FFFFFF";
      ctx.fillText(t, typeX + 8, cy + 63);
      typeX += tw + 6;
    }

    // 道具 / 特性 / 性格
    ctx.fillStyle = "#4B5563";
    ctx.font = "500 13px -apple-system, BlinkMacSystemFont, 'PingFang SC', sans-serif";
    const meta1 = [
      m.abilityName ? `特性: ${m.abilityName}` : "",
      m.nature ? `性格: ${m.statMode === "champions" ? (m.champNature || m.nature) : m.nature}` : "",
    ].filter(Boolean).join("  ·  ");
    ctx.fillText(meta1 || "特性/性格未配置", textX, cy + 92);

    const meta2 = m.itemName ? `道具: ${m.itemName}` : "道具: 无";
    ctx.fillText(meta2, textX, cy + 114);

    // 底部努力值摘要
    ctx.fillStyle = "#6B7280";
    ctx.font = "500 12px -apple-system, BlinkMacSystemFont, 'PingFang SC', sans-serif";
    ctx.fillText(formatSpreadCompact(m), cx + 16, cy + 146);

    // 4 招式 2x2 网格
    const moves = (m.moves || []).filter(Boolean).slice(0, 4);
    const mw = (cardW - 32 - 10) / 2;
    const mh = 22;
    for (let mi = 0; mi < 4; mi++) {
      const mx = cx + 16 + (mi % 2) * (mw + 10);
      const my = cy + 156 + Math.floor(mi / 2) * (mh + 5);
      roundRect(ctx, mx, my, mw, mh, 6);
      ctx.fillStyle = moves[mi] ? "#F3F4F6" : "rgba(243,244,246,0.4)";
      ctx.fill();
      ctx.fillStyle = moves[mi] ? "#1F2937" : "#9CA3AF";
      ctx.font = "500 12px -apple-system, BlinkMacSystemFont, 'PingFang SC', sans-serif";
      ctx.fillText(moves[mi] || "—", mx + 8, my + 15);
    }
  });

  // 底部水印
  ctx.fillStyle = "#9CA3AF";
  ctx.font = "500 12px -apple-system, BlinkMacSystemFont, sans-serif";
  ctx.fillText("Generated by Pokemon LocalDex", padX, H - 18);

  return canvas.toDataURL("image/png");
}
