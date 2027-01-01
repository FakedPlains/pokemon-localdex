import ExternalImage from "./ExternalImage.tsx";
import { primeEntityCache } from "../utils/entityHydration.ts";
import { usePokemonEditorData } from "../hooks/usePokemonEditorData.js";
import { useToast } from "./Toast.jsx";
import StatCalculator from "./StatCalculator.jsx";
import EditorItemPicker from "./editor/EditorItemPicker.jsx";
import EditorMovePicker from "./editor/EditorMovePicker.jsx";
import EditorStatsSummaryCard from "./editor/EditorStatsSummaryCard.jsx";

const CLOSE_ICON = (
  <svg width="11" height="11" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
    <path d="M4 4l8 8M12 4l-8 8" />
  </svg>
);

/**
 * 宝可梦配置编辑器（步骤 2）
 *
 * 集成了宝可梦身份栏（形态切换、配置备注名、一键套用主流配置、更换宝可梦）、
 * 核心预览（闪光/属性/特性/道具可清空）、2x2 招式槽（支持单槽清空）与能力值摘要/分配面板。
 */
export default function PokemonEditor({
  config,
  onChange,
  onSave,
  onCancel,
  onChangePokemon,
  saveLabel,
  hideFooter = false,
  seasonId = "",
  format = "double",
}) {
  const toast = useToast();
  const pokemonId = config.pokemonId;
  const {
    pokemonDetail,
    detailLoading,
    isShiny,
    setIsShiny,
    selectedFormId,
    activePanel,
    setActivePanel,
    panelSearch,
    setPanelSearch,
    itemsLoading,
    movesLoading,
    movesList,
    currentForm,
    formOptions,
    abilityGroups,
    allAbilities,
    usageData,
    usageLoading,
    isItemLocked,
    previewImage,
    baseStats,
    types,
    statInitialValues,
    panelFilteredItems,
    panelFilteredMoves,
    finalStats,
    statTotal,
    isChampionsMode,
    activeNature,
    natureEffect,
    investedTotal,
    filledMovesCount,
    openPanel,
    handleFormChange,
    handleApplyUsagePreset,
    handleItemScroll,
    handleClearItem,
    handleSelectItem,
    handleMove,
    handleStatChange,
  } = usePokemonEditorData({ config, onChange, seasonId, format, toast });

  const activeMoveIndex = activePanel?.startsWith("move-") ? Number(activePanel.split("-")[1]) : -1;

  return (
    <div className="cfg-editor">
      {/* ══ 顶部一体身份栏：名称 / 形态 / 主流配置 / 备注名 / 更换 ══ */}
      <div className="cfg-identity-bar">
        <div className="cfg-identity-left">
          <span className="cfg-identity-name">{config.nameZh || pokemonDetail?.nameZh || config.pokemonId}</span>
          {formOptions.length > 1 && (
            <div className="cfg-form-slider-inline" role="tablist" aria-label="形态切换">
              {formOptions.map((opt) => (
                <button
                  key={opt.value}
                  type="button"
                  role="tab"
                  aria-selected={String(selectedFormId) === opt.value}
                  className={`cfg-form-slider-item${String(selectedFormId) === opt.value ? " cfg-form-slider-active" : ""}`}
                  onClick={() => handleFormChange(opt.value)}
                >
                  {opt.label}
                </button>
              ))}
            </div>
          )}
        </div>

        <div className="cfg-identity-right">
          {seasonId && (
            <button
              type="button"
              className="cfg-preset-btn"
              disabled={usageLoading || !usageData}
              onClick={handleApplyUsagePreset}
              title={usageData ? "套用当前赛季 TOP1 特性、道具、4 招式、性格与能力值分配" : "当前形态在此赛季暂无主流数据"}
            >
              <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M9 1.5L3.5 9H8l-1 5.5L12.5 7H8l1-5.5z" />
              </svg>
              <span>{usageLoading ? "读取主流…" : usageData ? "套用主流配置" : "暂无主流数据"}</span>
            </button>
          )}
          <input
            className="cfg-toolbar-name"
            value={config.configName || ""}
            onChange={(e) => onChange({ ...config, configName: e.target.value })}
            placeholder="配置备注名（选填）"
          />
          {onChangePokemon && (
            <button type="button" className="cfg-toolbar-pokemon-change" onClick={onChangePokemon}>
              更换
            </button>
          )}
        </div>
      </div>

      {/* ══ 主配置区：核心信息（左）+ 四招式 2x2（右） ══ */}
      <div className="cfg-build-grid">
        {/* 左卡：预览图 + 属性 + 特性 + 道具 */}
        <div className="cfg-card cfg-card-core">
          <div className="cfg-first-inner">
            <div className="cfg-first-img">
              <div className="cfg-preview-img">
                {previewImage?.url
                  ? <ExternalImage src={previewImage.url} alt={config.nameZh || ""} loading="eager" fallbackClassName="cfg-preview-empty" />
                  : <span className="cfg-preview-empty">{pokemonId ? "…" : "?"}</span>}
                {config.itemImageUrl && (
                  <ExternalImage className="cfg-item-overlay" src={config.itemImageUrl} alt={config.itemName || config.itemId || ""} fallbackText="" />
                )}
                <button
                  type="button"
                  className={`cfg-shiny-badge${isShiny ? " cfg-shiny-badge-active" : ""}`}
                  onClick={() => { const next = !isShiny; setIsShiny(next); onChange({ ...config, isShiny: next }); }}
                  title={isShiny ? "切换为普通" : "切换为闪光"}
                  aria-label={isShiny ? "切换为普通" : "切换为闪光"}
                >
                  ✨
                </button>
              </div>
              <div className="cfg-types">
                {types.map((t) => (
                  <span key={t} className={`type-chip type-${t}`}>
                    <img className="type-chip-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${t}@sm.png`} alt="" />
                    {t}
                  </span>
                ))}
              </div>
            </div>

            <div className="cfg-first-meta">
              <div className="cfg-meta-block">
                <div className="cfg-section-label">特性</div>
                <div className="cfg-ability-tabs">
                  {abilityGroups.normal.map((ab) => (
                    <button
                      key={ab.name}
                      type="button"
                      className={`te-ability-tab${(config.abilityName || String(config.abilityId || "")) === ab.name || (ab.id && String(config.abilityId || "") === String(ab.id)) ? " te-ability-tab-active" : ""}`}
                      onClick={() => {
                        if (ab.id) primeEntityCache({ abilities: [{ id: Number(ab.id), nameZh: ab.name }] });
                        onChange((prev) => ({ ...prev, abilityId: ab.id ? String(ab.id) : "", abilityName: ab.name }));
                      }}
                    >
                      {ab.name}
                    </button>
                  ))}
                  {abilityGroups.hidden.map((ab) => (
                    <button
                      key={ab.name}
                      type="button"
                      className={`te-ability-tab te-ability-tab-hidden${(config.abilityName || String(config.abilityId || "")) === ab.name || (ab.id && String(config.abilityId || "") === String(ab.id)) ? " te-ability-tab-active" : ""}`}
                      onClick={() => {
                        if (ab.id) primeEntityCache({ abilities: [{ id: Number(ab.id), nameZh: ab.name }] });
                        onChange((prev) => ({ ...prev, abilityId: ab.id ? String(ab.id) : "", abilityName: ab.name }));
                      }}
                      title="隐藏特性"
                    >
                      {ab.name}
                      <span className="te-ha-badge">HA</span>
                    </button>
                  ))}
                  {allAbilities.length === 0 && (
                    <span className="muted" style={{ fontSize: 12 }}>{detailLoading ? "加载中…" : "暂无"}</span>
                  )}
                </div>
              </div>

              <div className="cfg-meta-block">
                <div className="cfg-section-label">
                  携带道具
                  {isItemLocked && <span className="cfg-section-lock-badge">形态绑定</span>}
                </div>
                {isItemLocked ? (
                  <div className="cfg-slot-btn cfg-slot-locked" title="该形态必须携带此道具">
                    <span className="cfg-item-selected">
                      {config.itemImageUrl && <ExternalImage className="cfg-item-selected-img" src={config.itemImageUrl} alt="" fallbackText="" />}
                      <span>{currentForm?.requiredItem?.nameZh || config.itemName || config.itemId}</span>
                    </span>
                  </div>
                ) : activePanel === "item" ? (
                  <div className="cfg-item-search-wrap">
                    <input
                      className="cfg-item-search-input"
                      placeholder="搜索道具名称…"
                      value={panelSearch}
                      onChange={(e) => setPanelSearch(e.target.value)}
                      autoFocus
                    />
                    {panelSearch && (
                      <button type="button" className="cfg-inline-clear-btn" onClick={() => setPanelSearch("")} aria-label="清空搜索">
                        {CLOSE_ICON}
                      </button>
                    )}
                    <button type="button" className="cfg-item-search-close" onClick={() => setActivePanel(null)}>完成</button>
                  </div>
                ) : (
                  <div className="cfg-item-slot-row">
                    <button
                      type="button"
                      className={`cfg-slot-btn${config.itemId ? " is-filled" : ""}`}
                      onClick={() => openPanel("item")}
                    >
                      {config.itemId ? (
                        <span className="cfg-item-selected">
                          {config.itemImageUrl && <ExternalImage className="cfg-item-selected-img" src={config.itemImageUrl} alt="" fallbackText="" />}
                          <span className="cfg-item-selected-name">{config.itemName || config.itemId}</span>
                        </span>
                      ) : (
                        <span className="cfg-slot-placeholder">选择道具…</span>
                      )}
                    </button>
                    {config.itemId && (
                      <button
                        type="button"
                        className="cfg-slot-clear-btn"
                        onClick={handleClearItem}
                        title="卸下道具"
                        aria-label="卸下道具"
                      >
                        {CLOSE_ICON}
                      </button>
                    )}
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>

        {/* 右卡：四招式 2x2 网格 */}
        <div className="cfg-card cfg-card-moves">
          <div className="cfg-card-head">
            <span className="cfg-section-label">招式配置</span>
            <span className="cfg-card-count">{filledMovesCount}/4</span>
          </div>
          <div className="cfg-moves-grid">
            {[0, 1, 2, 3].map((mi) => {
              if (activePanel === `move-${mi}`) {
                return (
                  <div key={mi} className="cfg-move-search-wrap">
                    <input
                      className="cfg-move-search-input"
                      placeholder={`搜索招式 ${mi + 1}…`}
                      value={panelSearch}
                      onChange={(e) => setPanelSearch(e.target.value)}
                      autoFocus
                    />
                    {panelSearch && (
                      <button type="button" className="cfg-inline-clear-btn" onClick={() => setPanelSearch("")} aria-label="清空搜索">
                        {CLOSE_ICON}
                      </button>
                    )}
                    <button type="button" className="cfg-move-search-close" onClick={() => setActivePanel(null)}>完成</button>
                  </div>
                );
              }
              const moveName = config.moves?.[mi];
              if (moveName) {
                const savedInfo = config._movesInfo?.[moveName];
                const moveInfo = movesList.find((m) => m.value === moveName);
                const moveType = savedInfo?.type || moveInfo?.moveType || "";
                const movePower = savedInfo?.power || moveInfo?.movePower;
                return (
                  <div
                    key={mi}
                    className={`box-card-move type-bg-${moveType || "unknown"} cfg-move-slot`}
                    onClick={() => openPanel(`move-${mi}`)}
                  >
                    {moveType && (
                      <img className="box-card-move-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${moveType}@sm.png`} alt={moveType} />
                    )}
                    <span className="box-card-move-name" title={moveName}>{moveName}</span>
                    {Number(movePower) > 0 && <span className="box-card-move-power">{movePower}</span>}
                    <button
                      type="button"
                      className="cfg-move-clear-btn"
                      onClick={(e) => {
                        e.stopPropagation();
                        handleMove(mi, "", null);
                      }}
                      title="清空该招式"
                      aria-label={`清空招式 ${mi + 1}`}
                    >
                      {CLOSE_ICON}
                    </button>
                  </div>
                );
              }
              return (
                <button
                  key={mi}
                  type="button"
                  className="cfg-slot-btn cfg-move-empty-slot"
                  onClick={() => openPanel(`move-${mi}`)}
                >
                  + 招式 {mi + 1}
                </button>
              );
            })}
          </div>
        </div>
      </div>

      {/* ══ 能力值与性格摘要条 ══ */}
      <EditorStatsSummaryCard
        config={config}
        pokemonId={pokemonId}
        detailLoading={detailLoading}
        isExpanded={activePanel === "stats"}
        isChampionsMode={isChampionsMode}
        activeNature={activeNature}
        natureEffect={natureEffect}
        investedTotal={investedTotal}
        statTotal={statTotal}
        finalStats={finalStats}
        onToggle={() => openPanel(activePanel === "stats" ? null : "stats")}
      />

      {/* ══ 下方：联动面板（道具 / 招式 / 能力值分配） ══ */}
      {activePanel && (
        <div className="cfg-bottom-panel">
          {activePanel === "item" && (
            <EditorItemPicker
              selectedItemId={config.itemId}
              isItemLocked={isItemLocked}
              items={panelFilteredItems}
              loading={itemsLoading}
              closeIcon={CLOSE_ICON}
              onScroll={handleItemScroll}
              onSelect={handleSelectItem}
              onClear={handleClearItem}
              onClose={() => setActivePanel(null)}
            />
          )}

          {activeMoveIndex >= 0 && (
            <EditorMovePicker
              moveIndex={activeMoveIndex}
              currentMove={config.moves?.[activeMoveIndex]}
              isSearching={Boolean(panelSearch.trim())}
              moves={panelFilteredMoves}
              movesLoading={movesLoading}
              detailLoading={detailLoading}
              closeIcon={CLOSE_ICON}
              onSelect={(opt) => {
                handleMove(activeMoveIndex, opt.value, opt);
                setActivePanel(null);
                setPanelSearch("");
              }}
              onClear={() => handleMove(activeMoveIndex, "", null)}
              onClose={() => setActivePanel(null)}
            />
          )}

          {activePanel === "stats" && baseStats && (
            <>
              <div className="cfg-panel-header">
                <span className="cfg-panel-title">能力值、性格与努力值/SP 分配</span>
                <button type="button" className="cfg-panel-close" onClick={() => setActivePanel(null)} aria-label="关闭面板">
                  {CLOSE_ICON}
                </button>
              </div>
              <div className="cfg-panel-stats">
                <StatCalculator baseStats={baseStats} initialValues={statInitialValues} onChange={handleStatChange} />
              </div>
            </>
          )}
        </div>
      )}

      {/* ══ 底部操作栏 ══ */}
      {!hideFooter && (
        <div className="cfg-actions">
          <button type="button" className="cfg-action-primary" onClick={onSave}>
            {saveLabel || "保存配置"}
          </button>
          {onCancel && (
            <button type="button" className="cfg-action-secondary" onClick={onCancel}>
              取消
            </button>
          )}
        </div>
      )}
    </div>
  );
}
