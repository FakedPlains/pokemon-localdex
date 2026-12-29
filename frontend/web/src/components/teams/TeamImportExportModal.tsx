import { useEffect, useMemo, useState } from "react";
import Modal from "../Modal.tsx";
import CustomSelect from "../CustomSelect.jsx";
import { useToast } from "../Toast.jsx";
import { unifiedApi } from "../../utils/api.js";
import {
  createTeamMemberSnapshot,
  getBox,
  getTeams,
  replaceAllLocalData,
  saveBoxConfig,
  saveTeam,
  resolveTeamMembers,
} from "../../utils/teamStorage.js";
import { migrateRawLocalData } from "../../utils/migrateStorage.js";
import { hydrateConfigs, primeEntityCache } from "../../utils/entityHydration.ts";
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

  // 生成 Showdown 导出文本（统一经全局批量水合获取中英文标准名，免重复请求）
  useEffect(() => {
    if (!open || mode !== "export" || !selectedTeam) {
      setExportText("");
      return;
    }
    const rawMembers = resolveTeamMembers(selectedTeam).filter((m: any) => m && m.pokemonId);
    if (rawMembers.length === 0) {
      setExportText("");
      return;
    }

    let cancelled = false;
    setExportLoading(true);
    hydrateConfigs(rawMembers)
      .then((hydrated) => {
        if (cancelled) return;
        setExportText(formatTeamToShowdown(hydrated as unknown as ShowdownExportMember[], exportLang));
        setExportLoading(false);
      })
      .catch(() => {
        if (!cancelled) {
          setExportText("");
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
      primeEntityCache({
        pokemon: (d.pokemon || []).filter(Boolean) as any,
        items: (d.items || []).filter(Boolean) as any,
        abilities: (d.abilities || []).filter(Boolean) as any,
        moves: (d.moves || []).filter(Boolean) as any,
      });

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
        const resolvedMoveIds: number[] = [];

        for (let j = 0; j < range.count; j++) {
          const mv = d.moves?.[range.start + j];
          if (mv?.id) resolvedMoveIds.push(mv.id);
        }

        const cfg = {
          pokemonId: pk.pokemonId,
          formId: pk.formId,
          configName: s.nickname || "",
          level: s.level || 50,
          isShiny: s.shiny || false,
          nature: s.nature || "认真",
          teraType: s.teraType || "",
          abilityId: ab?.id || null,
          itemId: it?.id || null,
          moveIds: resolvedMoveIds,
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

      // 全部以纯 ID 保存到盒子，队伍成员按策略 1 生成独立快照
      const savedBoxConfigs = importedConfigs.map((cfg) => saveBoxConfig({ ...cfg })).filter(Boolean);

      if (importTarget === "team") {
        const teamMembers = savedBoxConfigs
          .slice(0, 6)
          .map((c, i) => createTeamMemberSnapshot(c, i + 1))
          .filter(Boolean);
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
      const members = await hydrateConfigs(resolveTeamMembers(selectedTeam));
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
    reader.onload = async () => {
      try {
        const parsed = parseLocalBackupPayload(String(reader.result || ""));
        const migrated = await migrateRawLocalData(parsed.box, parsed.teams);
        if (backupMergeMode === "replace") {
          replaceAllLocalData(migrated.box, migrated.teams);
        } else {
          // 合并模式：按 configId / teamId 去重追加
          const curBox = getBox();
          const curBoxIds = new Set(curBox.map((c: any) => c.configId));
          const mergedBox = [...curBox, ...migrated.box.filter((c: any) => !curBoxIds.has(c.configId))];
          const curTeams = getTeams();
          const curTeamIds = new Set(curTeams.map((t: any) => t.teamId));
          const mergedTeams = [...curTeams, ...migrated.teams.filter((t: any) => !curTeamIds.has(t.teamId))];
          replaceAllLocalData(mergedBox, mergedTeams);
        }
        onDataChanged();
        toast.success(`备份恢复成功（${migrated.box.length} 个配置，${migrated.teams.length} 支队伍）`);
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
          <div key="import" className="tie-body shared-tab-pane">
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
                  <CustomSelect
                    className="tie-custom-select"
                    value={importFormat}
                    options={[
                      { value: "doubles", label: "双打" },
                      { value: "singles", label: "单打" },
                    ]}
                    onChange={(val) => setImportFormat(val as "doubles" | "singles")}
                    align="right"
                  />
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
          <div key="export" className="tie-body shared-tab-pane">
            {teams.length === 0 ? (
              <div className="team-analysis-empty">当前还没有队伍可供导出，请先创建一支队伍。</div>
            ) : (
              <>
                <div className="tie-export-controls">
                  <CustomSelect
                    className="tie-custom-select tie-select-grow"
                    value={selectedTeamId}
                    options={teams.map((t) => ({
                      value: t.teamId,
                      label: `${t.name || "未命名队伍"} (${t.format === "doubles" ? "双打" : "单打"})`,
                    }))}
                    onChange={(val) => { setSelectedTeamId(val); setShareImgUrl(""); }}
                  />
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
          <div key="backup" className="tie-body shared-tab-pane">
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
