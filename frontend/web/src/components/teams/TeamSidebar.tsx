import { useMemo, useState } from "react";
import { proxyImageUrl } from "../../utils/imageProxy.js";
import { validateTeamCompliance } from "../../utils/teamAnalysis.ts";
import type { HydratedPokemonConfig } from "../../utils/entityHydration.ts";
import type { StoredTeam } from "../../hooks/useBoxStore";

interface TeamSidebarProps {
  teams: StoredTeam[];
  hydratedMembersByTeam: Map<string, HydratedPokemonConfig[]>;
  activeTeamId: string;
  onSelectTeam: (teamId: string) => void;
  onCreateTeam: () => void;
  onDuplicateTeam: (teamId: string) => void;
  onExportTeam: (teamId: string) => void;
  onDeleteTeam: (teamId: string) => void;
  onOpenImport: () => void;
  onOpenBackup: () => void;
}

export default function TeamSidebar({
  teams,
  hydratedMembersByTeam,
  activeTeamId,
  onSelectTeam,
  onCreateTeam,
  onDuplicateTeam,
  onExportTeam,
  onDeleteTeam,
  onOpenImport,
  onOpenBackup,
}: TeamSidebarProps) {
  const [search, setSearch] = useState("");
  const [menuTeamId, setMenuTeamId] = useState<string | null>(null);

  const filteredTeams = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return teams;
    return teams.filter((t) => {
      if ((t.name || "").toLowerCase().includes(q)) return true;
      const members = hydratedMembersByTeam.get(t.teamId) || [];
      return members.some(
        (m) =>
          (m.nameZh || "").toLowerCase().includes(q) ||
          (m.configName || "").toLowerCase().includes(q),
      );
    });
  }, [teams, search, hydratedMembersByTeam]);

  return (
    <aside className="team-sidebar">
      <div className="team-sb-head">
        <div className="team-sb-title-row">
          <h2 className="team-sb-title">我的队伍</h2>
          <span className="team-sb-count">{teams.length}</span>
        </div>
        <div className="team-sb-head-actions">
          <button type="button" className="team-sb-new-btn" onClick={onCreateTeam}>
            <svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
              <path d="M8 3v10M3 8h10" />
            </svg>
            新建
          </button>
          <button
            type="button"
            className="team-sb-icon-btn"
            onClick={onOpenImport}
            title="Showdown / Pokepaste 导入"
          >
            导入
          </button>
          <button
            type="button"
            className="team-sb-icon-btn"
            onClick={onOpenBackup}
            title="本地 JSON 备份与恢复"
          >
            备份
          </button>
        </div>
      </div>

      {teams.length > 3 && (
        <div className="team-sb-search-wrap">
          <input
            className="team-sb-search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="搜索队伍或成员…"
          />
          {search && (
            <button type="button" className="team-sb-search-clear" onClick={() => setSearch("")}>✕</button>
          )}
        </div>
      )}

      <div className="team-sb-list">
        {filteredTeams.length === 0 ? (
          <div className="team-sb-empty">
            {teams.length === 0 ? "暂无队伍，点击上方「新建」或「导入」开始构筑。" : "没有匹配的队伍。"}
          </div>
        ) : (
          filteredTeams.map((team) => {
            const members = hydratedMembersByTeam.get(team.teamId) || [];
            const isActive = team.teamId === activeTeamId;
            const compliance = validateTeamCompliance(members, null);
            const hasErr = compliance.errorCount > 0;
            const isMenuOpen = menuTeamId === team.teamId;

            return (
              <div
                key={team.teamId}
                className={`team-sb-item${isActive ? " is-active" : ""}`}
                onClick={() => onSelectTeam(team.teamId)}
                role="button"
                tabIndex={0}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    onSelectTeam(team.teamId);
                  }
                }}
              >
                <div className="team-sb-item-top">
                  <span
                    className={`team-sb-status-dot${hasErr ? " is-err" : members.length > 0 ? " is-ok" : ""}`}
                    title={hasErr ? `存在 ${compliance.errorCount} 项基础规则冲突` : "基础规则通过"}
                  />
                  <strong className="team-sb-item-name">{team.name || "未命名队伍"}</strong>
                  <span className="team-sb-format">{team.format === "doubles" ? "双打" : "单打"}</span>
                  <div className="team-sb-menu-wrap" onClick={(e) => e.stopPropagation()}>
                    <button
                      type="button"
                      className="team-sb-menu-btn"
                      onClick={() => setMenuTeamId(isMenuOpen ? null : team.teamId)}
                      title="队伍操作"
                      aria-label="队伍操作"
                    >
                      ⋯
                    </button>
                    {isMenuOpen && (
                      <div className="team-sb-dropdown">
                        <button type="button" onClick={() => { setMenuTeamId(null); onDuplicateTeam(team.teamId); }}>
                          复制队伍
                        </button>
                        <button type="button" onClick={() => { setMenuTeamId(null); onExportTeam(team.teamId); }}>
                          导出 / 长图
                        </button>
                        <button
                          type="button"
                          className="danger-text"
                          onClick={() => { setMenuTeamId(null); onDeleteTeam(team.teamId); }}
                        >
                          删除队伍
                        </button>
                      </div>
                    )}
                  </div>
                </div>

                <div className="team-sb-sprites">
                  {[0, 1, 2, 3, 4, 5].map((idx) => {
                    const m = members[idx];
                    const imgUrl = m
                      ? (m.isShiny && m.shinyImageUrl ? m.shinyImageUrl : m.imageUrl)
                      : "";
                    return (
                      <span
                        key={idx}
                        className={`team-sb-sprite${m ? " is-filled" : ""}`}
                        title={m ? (m.configName || m.nameZh || "") : `空槽 ${idx + 1}`}
                      >
                        {imgUrl ? (
                          <img src={proxyImageUrl(imgUrl)} alt={m?.nameZh || ""} />
                        ) : m ? (
                          <span className="team-sb-sprite-fallback">{(m.nameZh || "?").slice(0, 1)}</span>
                        ) : null}
                      </span>
                    );
                  })}
                </div>
              </div>
            );
          })
        )}
      </div>
    </aside>
  );
}
