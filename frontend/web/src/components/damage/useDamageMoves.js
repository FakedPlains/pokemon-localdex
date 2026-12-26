import { useCallback, useEffect, useRef, useState } from "react";
import { unifiedApi } from "../../utils/api.js";
import { createLatestRequestGuard } from "../../utils/latestRequest.ts";
import { hydrateConfigs } from "../../utils/entityHydration.ts";

const EMPTY_MOVES = ["", "", "", ""];

function moveInfoFromOption(opt) {
  return {
    moveId: opt.moveId || null,
    type: opt.moveType || "",
    power: opt.movePower ?? 0,
    category: opt.moveCategory || "",
    _opt: opt,
  };
}

function fetchMoveDetail(name, moveId, signal) {
  const options = signal ? { signal } : undefined;
  const request = moveId
    ? unifiedApi(`/moves/${moveId}`, options)
    : unifiedApi(`/moves?q=${encodeURIComponent(name)}&limit=5`, options);

  return request.then((r) => (
    moveId ? r.data : (r.data?.list || []).find((m) => m.nameZh === name)
  ));
}

export default function useDamageMoves() {
  const [atkMoves, setAtkMoves] = useState(EMPTY_MOVES);
  const [atkMovesInfo, setAtkMovesInfo] = useState({});
  const [atkSelectedSlot, setAtkSelectedSlot] = useState(null);
  const [defMoves, setDefMoves] = useState(EMPTY_MOVES);
  const [defMovesInfo, setDefMovesInfo] = useState({});
  const [defSelectedSlot, setDefSelectedSlot] = useState(null);
  const [selectedMove, setSelectedMove] = useState(null);
  const [calcDirection, setCalcDirection] = useState("atk");

  const selectGuardRef = useRef(null);
  if (!selectGuardRef.current) selectGuardRef.current = createLatestRequestGuard();
  const atkSyncGuardRef = useRef(null);
  if (!atkSyncGuardRef.current) atkSyncGuardRef.current = createLatestRequestGuard();
  const defSyncGuardRef = useRef(null);
  if (!defSyncGuardRef.current) defSyncGuardRef.current = createLatestRequestGuard();

  useEffect(() => {
    const selectGuard = selectGuardRef.current;
    const atkSyncGuard = atkSyncGuardRef.current;
    const defSyncGuard = defSyncGuardRef.current;
    return () => {
      selectGuard.invalidate();
      atkSyncGuard.invalidate();
      defSyncGuard.invalidate();
    };
  }, []);

  const applyMoveSelection = useCallback((index, opt, side) => {
    if (!opt) {
      selectGuardRef.current.invalidate();
      if (side === "atk") {
        setAtkMoves((prev) => { const next = [...prev]; next[index] = ""; return next; });
        setAtkSelectedSlot(null);
      } else {
        setDefMoves((prev) => { const next = [...prev]; next[index] = ""; return next; });
        setDefSelectedSlot(null);
      }
      setSelectedMove(null);
      return;
    }

    const name = opt.value || opt.label || "";
    const info = moveInfoFromOption(opt);

    if (side === "atk") {
      setAtkMoves((prev) => { const next = [...prev]; next[index] = name; return next; });
      setAtkMovesInfo((prev) => ({ ...prev, [name]: info }));
      setAtkSelectedSlot(index);
    } else {
      setDefMoves((prev) => { const next = [...prev]; next[index] = name; return next; });
      setDefMovesInfo((prev) => ({ ...prev, [name]: info }));
      setDefSelectedSlot(index);
      setCalcDirection("def");
      setAtkSelectedSlot(null);
    }

    const token = selectGuardRef.current.next();
    fetchMoveDetail(name, info.moveId, token.signal).then((found) => {
      if (token.isCurrent() && found) setSelectedMove(found);
    }).catch(() => {});
  }, []);

  const handleAtkSetMove = useCallback((index, opt) => {
    applyMoveSelection(index, opt, "atk");
  }, [applyMoveSelection]);

  const handleDefSetMove = useCallback((index, opt) => {
    applyMoveSelection(index, opt, "def");
  }, [applyMoveSelection]);

  const handleAtkSelectSlot = useCallback((index) => {
    if (index === null) {
      selectGuardRef.current.invalidate();
      setAtkSelectedSlot(null);
      setSelectedMove(null);
      return;
    }
    setAtkSelectedSlot(index);
    setCalcDirection("atk");
    setDefSelectedSlot(null);

    const moveName = atkMoves[index];
    if (!moveName) {
      selectGuardRef.current.invalidate();
      return;
    }
    const info = atkMovesInfo[moveName];
    if (info?._opt?._moveObj) {
      selectGuardRef.current.invalidate();
      setSelectedMove(info._opt._moveObj);
      return;
    }

    const token = selectGuardRef.current.next();
    fetchMoveDetail(moveName, info?.moveId, token.signal).then((found) => {
      if (token.isCurrent() && found) setSelectedMove(found);
    }).catch(() => {});
  }, [atkMoves, atkMovesInfo]);

  const handleDefSelectSlot = useCallback((index) => {
    if (index === null) {
      selectGuardRef.current.invalidate();
      setDefSelectedSlot(null);
      setSelectedMove(null);
      return;
    }
    setDefSelectedSlot(index);
    setCalcDirection("def");
    setAtkSelectedSlot(null);

    const moveName = defMoves[index];
    if (!moveName) {
      selectGuardRef.current.invalidate();
      return;
    }
    const info = defMovesInfo[moveName];
    if (info?._opt?._moveObj) {
      selectGuardRef.current.invalidate();
      setSelectedMove(info._opt._moveObj);
      return;
    }

    const token = selectGuardRef.current.next();
    fetchMoveDetail(moveName, info?.moveId, token.signal).then((found) => {
      if (token.isCurrent() && found) setSelectedMove(found);
    }).catch(() => {});
  }, [defMoves, defMovesInfo]);

  const syncMovesFromConfig = useCallback((cfg, side) => {
    const syncGuard = side === "atk" ? atkSyncGuardRef.current : defSyncGuardRef.current;
    const token = syncGuard.next();

    const applyMoves = (movesList, infoObj) => {
      const padded = [0, 1, 2, 3].map((i) => movesList[i] || "");
      if (side === "atk") {
        setAtkMoves(padded);
        setAtkMovesInfo(infoObj);
        setAtkSelectedSlot(null);
      } else {
        setDefMoves(padded);
        setDefMovesInfo(infoObj);
        setDefSelectedSlot(null);
      }
    };

    const rawMoves = Array.isArray(cfg.moves) ? cfg.moves : [];
    const rawMoveIds = Array.isArray(cfg.moveIds) ? cfg.moveIds.filter((id) => Number(id) > 0) : [];
    const info = { ...(cfg._movesInfo || {}) };

    // 如果只传了纯 ID 的 moveIds（未带招式名），走单次批量水合
    if (rawMoves.filter(Boolean).length === 0 && rawMoveIds.length > 0) {
      applyMoves(EMPTY_MOVES, {});
      hydrateConfigs([cfg]).then(([hydrated]) => {
        if (!token.isCurrent() || !hydrated) return;
        applyMoves(hydrated.moves || EMPTY_MOVES, hydrated._movesInfo || {});
      }).catch(() => {});
      return;
    }

    applyMoves(rawMoves, info);

    const missing = rawMoves.filter((name) => name && (!info[name] || !info[name].type));
    if (missing.length === 0) return;

    // 合并缺失招式为单次批量解析请求
    unifiedApi("/resolve-names", {
      method: "POST",
      body: JSON.stringify({
        moves: missing.map((name) => {
          const mid = Number(info[name]?.moveId || 0);
          return mid > 0 ? { id: mid } : { query: name };
        }),
      }),
      signal: token.signal,
    }).then((r) => {
      if (!token.isCurrent() || !r?.data?.moves) return;
      const patchMap = {};
      r.data.moves.forEach((found, idx) => {
        if (!found) return;
        const name = missing[idx];
        patchMap[name] = {
          ...(info[name] || {}),
          moveId: found.id,
          type: found.type || "",
          power: found.power ?? 0,
          category: found.category || "",
        };
      });
      if (Object.keys(patchMap).length === 0) return;
      if (side === "atk") {
        setAtkMovesInfo((prev) => ({ ...prev, ...patchMap }));
      } else {
        setDefMovesInfo((prev) => ({ ...prev, ...patchMap }));
      }
    }).catch(() => {});
  }, []);

  const clearAttackerMoves = useCallback(() => {
    selectGuardRef.current.invalidate();
    atkSyncGuardRef.current.invalidate();
    setAtkMoves(EMPTY_MOVES);
    setAtkMovesInfo({});
    setAtkSelectedSlot(null);
    setSelectedMove(null);
  }, []);

  const clearDefenderMoves = useCallback(() => {
    selectGuardRef.current.invalidate();
    defSyncGuardRef.current.invalidate();
    setDefMoves(EMPTY_MOVES);
    setDefMovesInfo({});
    setDefSelectedSlot(null);
    setSelectedMove(null);
  }, []);

  const resetMoves = useCallback(() => {
    clearAttackerMoves();
    defSyncGuardRef.current.invalidate();
    setDefMoves(EMPTY_MOVES);
    setDefMovesInfo({});
    setDefSelectedSlot(null);
    setCalcDirection("atk");
  }, [clearAttackerMoves]);

  // Swap both sides' 4-move slots and flip calcDirection so the selected move stays on its owner.
  const swapMoves = useCallback(() => {
    setAtkMoves(defMoves);
    setDefMoves(atkMoves);
    setAtkMovesInfo(defMovesInfo);
    setDefMovesInfo(atkMovesInfo);
    setAtkSelectedSlot(defSelectedSlot);
    setDefSelectedSlot(atkSelectedSlot);
    setCalcDirection((prev) => (prev === "atk" ? "def" : "atk"));
  }, [atkMoves, defMoves, atkMovesInfo, defMovesInfo, atkSelectedSlot, defSelectedSlot]);

  return {
    atkMoves,
    atkMovesInfo,
    atkSelectedSlot,
    defMoves,
    defMovesInfo,
    defSelectedSlot,
    selectedMove,
    calcDirection,
    handleAtkSetMove,
    handleAtkSelectSlot,
    handleDefSetMove,
    handleDefSelectSlot,
    syncMovesFromConfig,
    clearAttackerMoves,
    clearDefenderMoves,
    resetMoves,
    swapMoves,
  };
}
