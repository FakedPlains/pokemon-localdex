import { useEffect, useMemo, useState } from "react";
import Modal from "../Modal.tsx";
import { useToast } from "../Toast.jsx";
import { unifiedApi } from "../../utils/api.js";
import {
  getBox,
  getTeams,
  saveBoxConfig,
  saveTeam,
  resolveTeamMembers,
} from "../../utils/teamStorage.js";
import { notifyBoxChanged } from "../../utils/boxFly.ts";
import { createDefaultStats } from "../../utils/helpers.js";
import {
  parseShowdownText,
  formatTeamToShowdown,
  createLocalBackupPayload,
  parseLocalBackupPayload,
  type ShowdownExportMember,
} from "../../utils/showdownFormat.ts";
import { generateTeamShareImage } from "../../utils/teamCardImage.ts";

interface TeamImportExportModalProps {
  open: boolean;
  initialMode?: "import" | "export" | "backup";
  initialTeamId?: string;
  onClose: () => void;
  onDataChanged: () => void;
}

interface ResolveNamesApiResp {
  pokemon: Array<{
    pokemonId: number;
    formId: number;
    formName?: string;
    nameZh: string;
    nameEn?: string;
    formNameEn?: string;
    primaryType?: string;
    secondaryType?: string;
    imageUrl?: string;
    baseStats?: Record<string, number>;
  } | null>;
  items: Array<{ id: number; nameZh: string; nameEn?: string; imageUrl?: string } | null>;
  abilities: Array<{ id: number; nameZh: string; nameEn?: string } | null>;
  moves: Array<{ id: number; nameZh: string; nameEn?: string; type?: string; category?: string; power?: number } | null>;
}

const SAMPLE_PLACEHOLDER = `粘贴 Pokémon Showdown / Pokepaste 文本（支持英文或中文），例如：

Incineroar @ Sitrus Berry
Ability: Intimidate
Level: 50
EVs: 244 HP / 4 Atk / 100 Def / 156 SpD / 4 Spe
Careful Nature
- Fake Out
- Flare Blitz
- Knock Off
- Parting Shot`;

export default function TeamImportExportModal({
  open,
  initialMode = "import",
  initialTeamId = "",
  onClose,
  onDataChanged,
}: TeamImportExportModalProps) {
  const toast = useToast();
  const [mode, setMode] = useState<"import" | "export" | "backup">(initialMode);

  // ── Showdown 导入状态 ──
  const [importText, setImportText] = useState("");
  const [importTarget, setImportTarget] = useState<"team" | "box">("team");
  const [importTeamName, setImportTeamName] = useState("");
  const [importFormat, setImportFormat] = useState<"doubles" | "singles">("doubles");
  const [importing, setImporting] = useState(false);

  // ── Showdown 导出 & 长图状态 ──
  const [teams, setTeams] = useState<any[]>([]);
  const [selectedTeamId, setSelectedTeamId] = useState(initialTeamId);
  const [exportLang, setExportLang] = useState<"en" | "zh">("en");
  const [exportText, setExportText] = useState("");
  const [exportLoading, setExportLoading] = useState(false);
  const [shareImgUrl, setShareImgUrl] = useState("");
  const [generatingImg, setGeneratingImg] = useState(false);

  // ── 备份恢复状态 ──
  const [backupMergeMode, setBackupMergeMode] = useState<"merge" | "replace">("merge");

  useEffect(() => {
    if (!open) return;
    setMode(initialMode);
    const allTeams = getTeams();
    setTeams(allTeams);
    if (initialTeamId) {
      setSelectedTeamId(initialTeamId);
    } else if (allTeams.length > 0 && !selectedTeamId) {
      setSelectedTeamId(allTeams[0].teamId);
    }
    setShareImgUrl("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, initialMode, initialTeamId]);

  const parsedPreview = useMemo(() => parseShowdownText(importText), [importText]);

  const selectedTeam = useMemo(
    () => teams.find((t) => t.teamId === selectedTeamId) || null,
    [teams, selectedTeamId],
  );

  // 生成 Showdown 导出文本（英文模式下通过 /resolve-names 补齐标准英文名）
  useEffect(() => {
    if (!open || mode !== "export" || !selectedTeam) {
      setExportText("");
      return;
    }
    const members = resolveTeamMembers(selectedTeam).filter((m: any) => m && m.pokemonId);
    if (members.length === 0) {
      setExportText("");
      return;
    }

    if (exportLang === "zh") {
      setExportText(formatTeamToShowdown(members as ShowdownExportMember[], "zh"));
      return;
    }

    let cancelled = false;
    setExportLoading(true);

    const allMoveNames: string[] = [];
    const moveRanges: Array<{ start: number; count: number }> = [];
    for (const m of members) {
      const mvs = (m.moves || []).filter(Boolean);
      moveRanges.push({ start: allMoveNames.length, count: mvs.length });
      allMoveNames.push(...mvs);
    }

    unifiedApi<ResolveNamesApiResp>("/resolve-names", {
      method: "POST",
      body: JSON.stringify({
        pokemon: members.map((m: any) => ({
          pokemonId: Number(m.pokemonId) || undefined,
          formId: Number(m.formId) || undefined,
          query: m.nameZh || "",
        })),
        items: members.map((m: any) => ({
          id: Number(m.itemId) || undefined,
          query: m.itemName || "",
        })),
        abilities: members.map((m: any) => ({
          id: Number(m.abilityId) || undefined,
          query: m.abilityName || "",
        })),
        moves: allMoveNames.map((q) => ({ query: q })),
      }),
    })
      .then((r) => {
        if (cancelled) return;
        const d = r?.data;
        const enriched: ShowdownExportMember[] = members.map((m: any, idx: number) => {
          const pk = d?.pokemon?.[idx];
          const it = d?.items?.[idx];
          const ab = d?.abilities?.[idx];
          const range = moveRanges[idx];
          const movesEn: string[] = [];
          for (let j = 0; j < range.count; j++) {
            const mv = d?.moves?.[range.start + j];
            movesEn.push(mv?.nameEn || allMoveNames[range.start + j]);
          }
          return {
            ...m,
            nameEn: pk?.nameEn || m.nameEn,
            formNameEn: pk?.formNameEn || pk?.nameEn || m.nameEn,
            itemNameEn: it?.nameEn || m.itemName,
            abilityNameEn: ab?.nameEn || m.abilityName,
            movesEn,
          };
        });
        setExportText(formatTeamToShowdown(enriched, "en"));
        setExportLoading(false);
      })
      .catch(() => {
        if (!cancelled) {
          setExportText(formatTeamToShowdown(members as ShowdownExportMember[], "zh"));
          setExportLoading(false);
        }
      });

    return () => { cancelled = true; };
  }, [open, mode, selectedTeam, exportLang]);

  // 执行 Showdown 导入
  const handleRunImport = async () => {
    if (parsedPreview.length === 0) {
      toast.error("未识别到有效的宝可梦配置，请检查粘贴文本格式。");
      return;
    }
    setImporting(true);
    try {
      const allMoveNames: string[] = [];
      const moveRanges: Array<{ start: number; count: number }> = [];
      for (const s of parsedPreview) {
        moveRanges.push({ start: allMoveNames.length, count: s.moves.length });
        allMoveNames.push(...s.moves);
      }

      const res = await unifiedApi<ResolveNamesApiResp>("/resolve-names", {
        method: "POST",
        body: JSON.stringify({
          pokemon: parsedPreview.map((s) => ({ query: s.species })),
          items: parsedPreview.map((s) => ({ query: s.item })),
          abilities: parsedPreview.map((s) => ({ query: s.ability })),
          moves: allMoveNames.map((q) => ({ query: q })),
        }),
      });

      const d = res.data;
      const importedConfigs: any[] = [];
      const unmatchedNames: string[] = [];

      parsedPreview.forEach((s, idx) => {
        const pk = d.pokemon?.[idx];
        if (!pk) {
          unmatchedNames.push(s.species);
          return;
        }
        const it = d.items?.[idx];
        const ab = d.abilities?.[idx];
        const range = moveRanges[idx];
        const resolvedMoves: string[] = [];
        const movesInfo: Record<string, any> = {};

        for (let j = 0; j < range.count; j++) {
          const mv = d.moves?.[range.start + j];
          const mvName = mv?.nameZh || allMoveNames[range.start + j];
          resolvedMoves.push(mvName);
          if (mv) {
            movesInfo[mvName] = {
              moveId: mv.id,
              type: mv.type || "",
              category: mv.category || "",
              power: mv.power ?? 0,
            };
          }
        }

        const cfg = {
          pokemonId: String(pk.pokemonId),
          formId: pk.formId ? String(pk.formId) : "",
          formName: pk.formName || "",
          nameZh: pk.nameZh,
          configName: s.nickname ? `${pk.nameZh} (${s.nickname})` : pk.nameZh,
          primaryType: pk.primaryType || "",
          secondaryType: pk.secondaryType || "",
          imageUrl: pk.imageUrl || "",
          baseStats: pk.baseStats || null,
          level: s.level || 50,
          isShiny: s.shiny || false,
          nature: s.nature || "认真",
          abilityId: ab?.id ? String(ab.id) : "",
          abilityName: ab?.nameZh || s.ability || "",
          itemId: it?.id ? String(it.id) : "",
          itemName: it?.nameZh || s.item || "",
          itemImageUrl: it?.imageUrl || "",
          moves: resolvedMoves,
          _movesInfo: movesInfo,
          ivs: { ...createDefaultStats("iv"), ...s.ivs },
          evs: { ...createDefaultStats("ev"), ...s.evs },
          statMode: "classic",
        };
        importedConfigs.push(cfg);
      });

      if (importedConfigs.length === 0) {
        toast.error(`未能匹配到任何宝可梦（无法识别：${unmatchedNames.join("、")}）。`);
        setImporting(false);
        return;
      }

      // 全部保存到盒子以便复用
      const savedBoxConfigs = importedConfigs.map((cfg) => saveBoxConfig({ ...cfg }));

      if (importTarget === "team") {
        const teamMembers = savedBoxConfigs.slice(0, 6).map((c, i) => ({
          slot: i + 1,
          configId: c.configId,
        }));
        const teamName = importTeamName.trim() || `导入队伍 ${new Date().toLocaleDateString()}`;
        saveTeam({
          teamId: "",
          name: teamName,
          format: importFormat,
          members: teamMembers,
        });
        toast.success(
          `已创建队伍「${teamName}」（${teamMembers.length} 只，同步存入盒子）${
            unmatchedNames.length > 0 ? `；未匹配：${unmatchedNames.join("、")}` : ""
          }`,
        );
      } else {
        toast.success(
          `已导入 ${savedBoxConfigs.length} 只宝可梦配置到盒子${
            unmatchedNames.length > 0 ? `；未匹配：${unmatchedNames.join("、")}` : ""
          }`,
        );
      }

      setImportText("");
      setImportTeamName("");
      onDataChanged();
      onClose();
    } catch (err: any) {
      toast.error("导入失败：" + (err?.message || "未知错误"));
    } finally {
      setImporting(false);
    }
  };

  const handleCopyExport = () => {
    if (!exportText) return;
    navigator.clipboard?.writeText(exportText).then(() => {
      toast.success("已复制到剪贴板");
    }).catch(() => {
      toast.error("复制失败，请手动选中复制");
    });
  };

  const handleGenerateImage = async () => {
    if (!selectedTeam) return;
    setGeneratingImg(true);
    try {
      const members = resolveTeamMembers(selectedTeam);
      const dataUrl = await generateTeamShareImage(selectedTeam.name, selectedTeam.format, members);
      setShareImgUrl(dataUrl);
    } catch (err: any) {
      toast.error("生成长图失败：" + (err?.message || "未知错误"));
    } finally {
      setGeneratingImg(false);
    }
  };

  const handleDownloadImage = () => {
    if (!shareImgUrl || !selectedTeam) return;
    const a = document.createElement("a");
    a.href = shareImgUrl;
    a.download = `${selectedTeam.name || "pokemon-team"}.png`;
    a.click();
  };

  // ── 本地 JSON 备份导出 / 恢复 ──
  const handleDownloadBackup = () => {
    const json = createLocalBackupPayload(getBox(), getTeams());
    const blob = new Blob([json], { type: "application/json;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    const dateStr = new Date().toISOString().slice(0, 10).replace(/-/g, "");
    a.href = url;
    a.download = `pokemon-localdex-backup-${dateStr}.json`;
    a.click();
    URL.revokeObjectURL(url);
    toast.success("已下载完整本地备份 JSON");
  };

  const handleUploadBackup = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = () => {
      try {
        const parsed = parseLocalBackupPayload(String(reader.result || ""));
        if (backupMergeMode === "replace") {
          localStorage.setItem("localdex_box", JSON.stringify(parsed.box));
          localStorage.setItem("localdex_teams", JSON.stringify(parsed.teams));
        } else {
          // 合并模式：按 configId / teamId 去重追加
          const curBox = getBox();
          const curBoxIds = new Set(curBox.map((c: any) => c.configId));
          const mergedBox = [...curBox, ...parsed.box.filter((c: any) => !curBoxIds.has(c.configId))];
          const curTeams = getTeams();
          const curTeamIds = new Set(curTeams.map((t: any) => t.teamId));
          const mergedTeams = [...curTeams, ...parsed.teams.filter((t: any) => !curTeamIds.has(t.teamId))];
          localStorage.setItem("localdex_box", JSON.stringify(mergedBox));
          localStorage.setItem("localdex_teams", JSON.stringify(mergedTeams));
        }
        notifyBoxChanged();
        onDataChanged();
        toast.success(`备份恢复成功（${parsed.box.length} 个配置，${parsed.teams.length} 支队伍）`);
        onClose();
      } catch (err: any) {
        toast.error(err?.message || "恢复失败");
      }
    };
    reader.readAsText(file);
    e.target.value = "";
  };

  return (
    <Modal open={open} title="导入 / 导出 / 队伍分享" onClose={onClose} maxWidth="720px">
      <div className="tie-modal">
        <div className="tie-tabs">
          <button
            type="button"
            className={`tie-tab${mode === "import" ? " tie-tab-active" : ""}`}
            onClick={() => setMode("import")}
          >
            Showdown 导入
          </button>
          <button
            type="button"
            className={`tie-tab${mode === "export" ? " tie-tab-active" : ""}`}
            onClick={() => setMode("export")}
          >
            导出 & 分享长图
          </button>
          <button
            type="button"
            className={`tie-tab${mode === "backup" ? " tie-tab-active" : ""}`}
            onClick={() => setMode("backup")}
          >
            本地数据备份
          </button>
        </div>

        {/* ── 1. Showdown 导入 ── */}
        {mode === "import" && (
          <div className="tie-body">
            <textarea
              className="tie-textarea"
              rows={11}
              value={importText}
              onChange={(e) => setImportText(e.target.value)}
              placeholder={SAMPLE_PLACEHOLDER}
            />

            <div className="tie-preview-bar">
              <span>
                {parsedPreview.length > 0
                  ? `已识别 ${parsedPreview.length} 只宝可梦：${parsedPreview.map((p) => p.species).join("、")}`
                  : "粘贴标准 Showdown / Pokepaste 文本（多只用空行分隔）"}
              </span>
            </div>

            <div className="tie-import-options">
              <div className="tie-radio-group">
                <label>
                  <input
                    type="radio"
                    name="importTarget"
                    checked={importTarget === "team"}
                    onChange={() => setImportTarget("team")}
                  />
                  创建为新队伍（同步存入盒子）
                </label>
                <label>
                  <input
                    type="radio"
                    name="importTarget"
                    checked={importTarget === "box"}
                    onChange={() => setImportTarget("box")}
                  />
                  仅导入到盒子
                </label>
              </div>

              {importTarget === "team" && (
                <div className="tie-team-meta-row">
                  <input
                    className="tie-input"
                    type="text"
                    placeholder="新队伍名称（选填）"
                    value={importTeamName}
                    onChange={(e) => setImportTeamName(e.target.value)}
                  />
                  <select
                    className="tie-select"
                    value={importFormat}
                    onChange={(e) => setImportFormat(e.target.value as "doubles" | "singles")}
                  >
                    <option value="doubles">双打</option>
                    <option value="singles">单打</option>
                  </select>
                </div>
              )}
            </div>

            <div className="tie-footer">
              <button type="button" className="secondary" onClick={onClose}>取消</button>
              <button
                type="button"
                disabled={importing || parsedPreview.length === 0}
                onClick={handleRunImport}
              >
                {importing ? "正在解析并导入…" : `导入 ${parsedPreview.length > 0 ? `(${parsedPreview.length} 只)` : ""}`}
              </button>
            </div>
          </div>
        )}

        {/* ── 2. Showdown 导出 & 分享长图 ── */}
        {mode === "export" && (
          <div className="tie-body">
            {teams.length === 0 ? (
              <div className="team-analysis-empty">当前还没有队伍可供导出，请先创建一支队伍。</div>
            ) : (
              <>
                <div className="tie-export-controls">
                  <select
                    className="tie-select tie-select-grow"
                    value={selectedTeamId}
                    onChange={(e) => { setSelectedTeamId(e.target.value); setShareImgUrl(""); }}
                  >
                    {teams.map((t) => (
                      <option key={t.teamId} value={t.teamId}>
                        {t.name || "未命名队伍"} ({t.format === "doubles" ? "双打" : "单打"})
                      </option>
                    ))}
                  </select>
                  <div className="tie-lang-toggle">
                    <button
                      type="button"
                      className={`tie-lang-btn${exportLang === "en" ? " tie-lang-btn-active" : ""}`}
                      onClick={() => setExportLang("en")}
                    >
                      英文 Pokepaste
                    </button>
                    <button
                      type="button"
                      className={`tie-lang-btn${exportLang === "zh" ? " tie-lang-btn-active" : ""}`}
                      onClick={() => setExportLang("zh")}
                    >
                      中文文本
                    </button>
                  </div>
                </div>

                <textarea
                  className="tie-textarea"
                  rows={10}
                  readOnly
                  value={exportLoading ? "正在转换标准英文名称…" : exportText}
                />

                <div className="tie-export-actions">
                  <button type="button" onClick={handleCopyExport} disabled={!exportText || exportLoading}>
                    复制文本
                  </button>
                  <button
                    type="button"
                    className="secondary"
                    onClick={handleGenerateImage}
                    disabled={generatingImg || !selectedTeam}
                  >
                    {generatingImg ? "生成长图中…" : "生成队伍分享长图"}
                  </button>
                  {shareImgUrl && (
                    <button type="button" onClick={handleDownloadImage}>
                      下载 PNG 长图
                    </button>
                  )}
                </div>

                {shareImgUrl && (
                  <div className="tie-share-preview">
                    <img src={shareImgUrl} alt="队伍分享卡片预览" />
                  </div>
                )}
              </>
            )}
          </div>
        )}

        {/* ── 3. 本地 JSON 备份 / 恢复 ── */}
        {mode === "backup" && (
          <div className="tie-body">
            <div className="tie-backup-card">
              <h4>导出本地数据备份</h4>
              <p>将当前浏览器中的全部「宝可梦盒子」配置与「我的队伍」打包为 JSON 文件，防止清理缓存丢失或用于跨设备迁移。</p>
              <button type="button" onClick={handleDownloadBackup}>
                下载备份 JSON（{getBox().length} 配置 / {getTeams().length} 队伍）
              </button>
            </div>

            <div className="tie-backup-card">
              <h4>从 JSON 备份恢复</h4>
              <div className="tie-radio-group">
                <label>
                  <input
                    type="radio"
                    name="backupMode"
                    checked={backupMergeMode === "merge"}
                    onChange={() => setBackupMergeMode("merge")}
                  />
                  合并导入（保留现有数据，追加新配置与队伍）
                </label>
                <label>
                  <input
                    type="radio"
                    name="backupMode"
                    checked={backupMergeMode === "replace"}
                    onChange={() => setBackupMergeMode("replace")}
                  />
                  覆盖恢复（用备份文件替换当前数据）
                </label>
              </div>
              <label className="tie-file-btn">
                选择备份 JSON 文件…
                <input type="file" accept=".json,application/json" onChange={handleUploadBackup} hidden />
              </label>
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
}
