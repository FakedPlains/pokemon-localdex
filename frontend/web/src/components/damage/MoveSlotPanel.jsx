import { useEffect, useRef, useState } from "react";
import { unifiedApi } from "../../utils/api.ts";
import { isAbortError } from "../../utils/latestRequest.ts";
import { CompactListSkeleton } from "../Skeleton.tsx";

//  子组件：2×2 招式槽位面板（对齐队伍/编辑器风格）
// ══════════════════════════════════════════════════════════════

export default function MoveSlotPanel({ moves, movesInfo, selectedIndex, onSelectSlot, onSetMove, pokemonId, generation, formId }) {
  const [editingSlot, setEditingSlot] = useState(null);
  const [query, setQuery] = useState("");
  const [learnset, setLearnset] = useState([]);
  const [learnsetLoaded, setLearnsetLoaded] = useState(false);
  const [searchResults, setSearchResults] = useState(null);
  const [loading, setLoading] = useState(false);
  const wrapRef = useRef(null);
  const searchTimer = useRef(null);
  const learnsetPokemonRef = useRef(null);
  const learnsetFormRef = useRef(null);

  // Reset learnset cache when pokemonId or formId changes.
  useEffect(() => {
    if (pokemonId !== learnsetPokemonRef.current || formId !== learnsetFormRef.current) {
      setLearnset([]);
      setLearnsetLoaded(false);
      learnsetPokemonRef.current = pokemonId;
      learnsetFormRef.current = formId;
    }
  }, [pokemonId, formId]);

  // Lazy-load learnset only when the move picker overlay is opened.
  useEffect(() => {
    if (editingSlot === null || !pokemonId || learnsetLoaded) return;
    let cancelled = false;
    setLoading(true);
    unifiedApi(`/pokemon/${pokemonId}/learnset/meta`).then((meta) => {
      if (cancelled) return;
      const gens = meta.data?.generations || [];
      const latestGen = gens.length > 0 ? gens[gens.length - 1] : 9;
      const metaForms = meta.data?.forms || [];
      const matchedForm = (formId && metaForms.find((f) => f.formId === Number(formId))) || metaForms.find((f) => f.isDefault) || metaForms[0];
      const resolvedFormId = matchedForm?.formId;
      const formIdParam = resolvedFormId ? `&formId=${resolvedFormId}` : "";
      return unifiedApi(`/pokemon/${pokemonId}/learnset?generation=${latestGen}${formIdParam}`);
    }).then((r) => {
      if (cancelled || !r) return;
      const entries = r.data?.list || [];
      const seen = new Set();
      const list = [];
      for (const entry of entries) {
        const name = entry.moveNameZh || entry.moveId;
        if (name && !seen.has(name)) {
          seen.add(name);
          list.push({
            value: name,
            label: name,
            moveId: entry.moveId ?? null,
            moveType: entry.moveType || "",
            moveCategory: entry.moveCategory || "",
            movePower: entry.movePower ?? null,
            moveAccuracy: entry.moveAccuracy ?? null,
            movePP: entry.movePP ?? null,
            moveDescription: entry.moveDescription || "",
          });
        }
      }
      setLearnset(list);
      setLearnsetLoaded(true);
      setLoading(false);
    }).catch(() => { if (!cancelled) { setLearnset([]); setLearnsetLoaded(true); setLoading(false); } });
    return () => { cancelled = true; };
  }, [editingSlot, pokemonId, formId, learnsetLoaded]);

  // Debounced on-demand move search via /moves API.
  useEffect(() => {
    if (editingSlot === null) return;
    if (!query.trim()) {
      setSearchResults(null);
      setLoading(false);
      return;
    }
    if (searchTimer.current) clearTimeout(searchTimer.current);
    let cancelled = false;
    const controller = new AbortController();
    setLoading(true);
    searchTimer.current = setTimeout(() => {
      unifiedApi(`/moves?q=${encodeURIComponent(query.trim())}&limit=50`, {
        signal: controller.signal,
      }).then((r) => {
        if (cancelled) return;
        setSearchResults((r.data?.list || []).map((m) => ({
          value: m.nameZh || String(m.id),
          label: m.nameZh || String(m.id),
          moveId: m.id || null,
          moveType: m.type || "",
          moveCategory: m.category || "",
          movePower: m.power ?? null,
          moveAccuracy: m.accuracy ?? null,
          movePP: m.pp ?? null,
          moveDescription: m.description || "",
        })));
        setLoading(false);
      }).catch((err) => {
        if (cancelled || isAbortError(err)) return;
        setSearchResults([]);
        setLoading(false);
      });
    }, 300);
    return () => {
      cancelled = true;
      controller.abort();
      if (searchTimer.current) clearTimeout(searchTimer.current);
    };
  }, [query, editingSlot]);

  // Close picker on outside click or Escape.
  useEffect(() => {
    if (editingSlot === null) return;
    const handlePointer = (e) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target)) {
        setEditingSlot(null);
        setQuery("");
        setSearchResults(null);
      }
    };
    const handleKey = (e) => {
      if (e.key === "Escape") {
        setEditingSlot(null);
        setQuery("");
        setSearchResults(null);
      }
    };
    document.addEventListener("mousedown", handlePointer);
    document.addEventListener("keydown", handleKey);
    return () => {
      document.removeEventListener("mousedown", handlePointer);
      document.removeEventListener("keydown", handleKey);
    };
  }, [editingSlot]);

  const displayedMoves = searchResults !== null ? searchResults : learnset;

  const handleSlotClick = (index) => {
    if (moves[index]) {
      onSelectSlot(index);
    } else {
      setEditingSlot(index);
      setQuery("");
      setSearchResults(null);
    }
  };

  const handlePickMove = (opt) => {
    if (editingSlot !== null) {
      onSetMove(editingSlot, opt);
      setEditingSlot(null);
      setQuery("");
      setSearchResults(null);
    }
  };

  const handleClearSlot = (index, e) => {
    e.stopPropagation();
    onSetMove(index, null);
    if (selectedIndex === index) onSelectSlot(null);
  };

  return (
    <div className="dc-move-slots" ref={wrapRef}>
      {/* 2×2 招式槽位网格 */}
      <div className="dc-move-slots-grid">
        {[0, 1, 2, 3].map((i) => {
          const moveName = moves[i];
          const info = movesInfo?.[moveName] || {};
          const moveType = info.type || info.moveType || "";
          const isSelected = selectedIndex === i && !!moveName;
          if (moveName) {
            return (
              <div
                key={i}
                role="button"
                tabIndex={0}
                aria-pressed={isSelected}
                className={`box-card-move type-bg-${moveType || "unknown"} dc-move-slot-card${isSelected ? " dc-move-slot-card-active" : ""}`}
                onClick={() => handleSlotClick(i)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    handleSlotClick(i);
                  }
                }}
              >
                {moveType && (
                  <img className="box-card-move-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${moveType}@sm.png`} alt={moveType} />
                )}
                <span className="box-card-move-name">{moveName}</span>
                {info.power > 0 && <span className="box-card-move-power">{info.power}</span>}
                <button
                  type="button"
                  className="dc-move-slot-clear-btn"
                  onClick={(e) => handleClearSlot(i, e)}
                  title="清除招式"
                  aria-label={`清除招式 ${moveName}`}
                >
                  <svg width="9" height="9" viewBox="0 0 10 10" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                    <path d="M2 2l6 6M8 2L2 8" />
                  </svg>
                </button>
              </div>
            );
          }
          return (
            <button
              key={i}
              type="button"
              className="dc-move-slot-empty-btn"
              onClick={() => handleSlotClick(i)}
            >
              <svg width="11" height="11" viewBox="0 0 12 12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
                <path d="M6 2.5v7M2.5 6h7" />
              </svg>
              <span>招式 {i + 1}</span>
            </button>
          );
        })}
      </div>

      {/* 招式搜索面板 */}
      {editingSlot !== null && (
        <div className="dc-move-panel-overlay">
          <div className="dc-move-panel-header">
            <div className="dc-search-box dc-move-panel-search-box">
              <svg className="dc-search-svg" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <circle cx="8.5" cy="8.5" r="5.5" /><path d="M13 13l4 4" />
              </svg>
              <input
                className="dc-search-field"
                placeholder="搜索招式名称…"
                value={query}
                autoFocus
                onChange={(e) => setQuery(e.target.value)}
              />
              {query && (
                <button
                  type="button"
                  className="dc-search-clear"
                  aria-label="清空搜索"
                  onClick={() => { setQuery(""); setSearchResults(null); }}
                >
                  <svg width="9" height="9" viewBox="0 0 10 10" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                    <path d="M2 2l6 6M8 2L2 8" />
                  </svg>
                </button>
              )}
            </div>
            <button
              type="button"
              className="dc-move-panel-close"
              onClick={() => { setEditingSlot(null); setQuery(""); setSearchResults(null); }}
            >
              取消
            </button>
          </div>
          <div className="dc-move-panel-list">
            {loading && <CompactListSkeleton variant="moves-dropdown" rows={5} />}
            {!loading && displayedMoves.length === 0 && <div className="dc-move-panel-hint">{query.trim() ? "无匹配结果" : "暂无招式数据"}</div>}
            {!loading && displayedMoves.map((opt) => (
              <button
                key={opt.value}
                type="button"
                className={`dc-move-panel-item${moves.includes(opt.value) ? " dc-move-panel-item-selected" : ""}`}
                onClick={() => handlePickMove(opt)}
              >
                <span className={`dc-move-panel-item-type type-bg-${opt.moveType || "unknown"}`}>
                  {opt.moveType && <img className="box-card-move-icon" src={`${import.meta.env.BASE_URL}assets/type-icons/type-${opt.moveType}@sm.png`} alt="" />}
                  {opt.moveType || "—"}
                </span>
                <span className="dc-move-panel-item-name">{opt.label}</span>
                <span className="dc-move-panel-item-cat">
                  {opt.moveCategory === "physical" ? "物理" : opt.moveCategory === "special" ? "特殊" : "变化"}
                </span>
                <span className="dc-move-panel-item-power">{opt.movePower ?? "—"}</span>
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
