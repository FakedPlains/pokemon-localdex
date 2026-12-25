/**
 * 异步请求 latest-win 保护与双向分页并发协调工具。
 *
 * - createLatestRequestGuard: 维护单调递增序号与 AbortController，每次新请求自动作废并中止上一条未完成请求。
 * - createBidirectionalCoordinator: 为双向无限滚动提供「会话代际（epoch）+ 方向独立锁（first/down/up）」，
 *   保证向上/向下并发互不干扰、不卡死，并在列表条件变化或重置时统一作废上一会话的全部在途请求。
 */

export interface LatestRequestToken {
  readonly seq: number;
  readonly signal: AbortSignal;
  isCurrent: () => boolean;
}

export interface LatestRequestGuard {
  /** 开启新一轮请求：自动 abort 上一轮并递增序号 */
  next: () => LatestRequestToken;
  /** 作废当前所有在途请求并触发 abort（适用于清空、重置、组件卸载） */
  invalidate: () => void;
  /** 判断给定序号是否仍是最新请求 */
  isCurrent: (seq: number) => boolean;
}

export function isAbortError(err: unknown): boolean {
  if (!err || typeof err !== "object") return false;
  const name = (err as { name?: unknown }).name;
  return name === "AbortError";
}

export function createLatestRequestGuard(): LatestRequestGuard {
  let seq = 0;
  let controller: AbortController | null = null;

  const abortActive = () => {
    if (controller) {
      controller.abort();
      controller = null;
    }
  };

  return {
    next() {
      abortActive();
      seq += 1;
      const currentSeq = seq;
      const nextController = new AbortController();
      controller = nextController;
      return {
        seq: currentSeq,
        signal: nextController.signal,
        isCurrent: () => currentSeq === seq,
      };
    },
    invalidate() {
      seq += 1;
      abortActive();
    },
    isCurrent(targetSeq: number) {
      return targetSeq === seq;
    },
  };
}

export interface BidirectionalRequestTicket {
  readonly epoch: number;
  readonly signal: AbortSignal;
  isCurrent: () => boolean;
  finish: () => void;
}

export interface BidirectionalCoordinator {
  /** 开启新会话（筛选变更、重置或卸载）：递增 epoch、中止上下方向在途请求并清空所有方向锁 */
  beginSession: () => number;
  /** 启动首屏加载（独占 first 锁） */
  startFirst: (expectedEpoch?: number) => BidirectionalRequestTicket | null;
  /** 启动向下加载（仅与 first/down 互斥，不与 up 互斥） */
  startDown: () => BidirectionalRequestTicket | null;
  /** 启动向上加载（仅与 first/up 互斥，不与 down 互斥） */
  startUp: () => BidirectionalRequestTicket | null;
  /** 当前会话代际 */
  getEpoch: () => number;
  /** 各方向锁状态快照（便于调试与测试） */
  getLocks: () => { first: boolean; down: boolean; up: boolean };
}

export function createBidirectionalCoordinator(): BidirectionalCoordinator {
  let epoch = 0;
  let firstLocked = false;
  let downLocked = false;
  let upLocked = false;
  let downController: AbortController | null = null;
  let upController: AbortController | null = null;

  const abortAll = () => {
    if (downController) {
      downController.abort();
      downController = null;
    }
    if (upController) {
      upController.abort();
      upController = null;
    }
  };

  return {
    beginSession() {
      epoch += 1;
      abortAll();
      firstLocked = false;
      downLocked = false;
      upLocked = false;
      return epoch;
    },
    startFirst(expectedEpoch?: number) {
      const targetEpoch = expectedEpoch ?? epoch;
      if (targetEpoch !== epoch) return null;
      if (downController) {
        downController.abort();
        downController = null;
      }
      firstLocked = true;
      downLocked = false;
      const controller = new AbortController();
      downController = controller;
      let finished = false;
      return {
        epoch: targetEpoch,
        signal: controller.signal,
        isCurrent: () => targetEpoch === epoch,
        finish: () => {
          if (finished) return;
          finished = true;
          if (downController === controller) {
            downController = null;
          }
          if (targetEpoch === epoch) {
            firstLocked = false;
          }
        },
      };
    },
    startDown() {
      if (firstLocked || downLocked) return null;
      const targetEpoch = epoch;
      downLocked = true;
      const controller = new AbortController();
      downController = controller;
      let finished = false;
      return {
        epoch: targetEpoch,
        signal: controller.signal,
        isCurrent: () => targetEpoch === epoch,
        finish: () => {
          if (finished) return;
          finished = true;
          if (downController === controller) {
            downController = null;
          }
          if (targetEpoch === epoch) {
            downLocked = false;
          }
        },
      };
    },
    startUp() {
      if (firstLocked || upLocked) return null;
      const targetEpoch = epoch;
      upLocked = true;
      const controller = new AbortController();
      upController = controller;
      let finished = false;
      return {
        epoch: targetEpoch,
        signal: controller.signal,
        isCurrent: () => targetEpoch === epoch,
        finish: () => {
          if (finished) return;
          finished = true;
          if (upController === controller) {
            upController = null;
          }
          if (targetEpoch === epoch) {
            upLocked = false;
          }
        },
      };
    },
    getEpoch() {
      return epoch;
    },
    getLocks() {
      return { first: firstLocked, down: downLocked, up: upLocked };
    },
  };
}
