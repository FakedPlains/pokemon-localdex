import { useMemo } from "react";
import { formatUsagePercent } from "../../utils/usageLearnset.ts";
import TypeChip from "../TypeChip.tsx";
import WikiLink from "../WikiLink.tsx";
import CustomSelect from "../CustomSelect.jsx";
import DrawerImage from "./DrawerImage.jsx";
import type { FormGenerationSwitcher } from "../../utils/helpers.ts";
import type { DisplayVariant, PokemonDetail } from "./types";

interface PokedexHeroCardProps {
  detail: PokemonDetail;
  display: DisplayVariant;
  displayNameZh: string;
  displayNameEn: string;
  currentFormId: number | null;
  imageMode: string;
  onImageModeChange: (mode: string) => void;
  onArtworkReady: (img: HTMLImageElement, loadedUrl: string) => void;
  hasSeason: boolean;
  selectedAbilityName: string;
  abilityUsage: Map<string, number>;
  onToggleAbility: (ab: { abilityId?: number | null; nameZh: string }) => void;
  onFormChange: (formId: number) => void;
  genSwitcher: FormGenerationSwitcher | null;
  onDetailGenerationChange: (gen: string) => void;
}

export default function PokedexHeroCard({
  detail,
  display,
  displayNameZh,
  displayNameEn,
  currentFormId,
  imageMode,
  onImageModeChange,
  onArtworkReady,
  hasSeason,
  selectedAbilityName,
  abilityUsage,
  onToggleAbility,
  onFormChange,
  genSwitcher,
  onDetailGenerationChange,
}: PokedexHeroCardProps) {
  const metaParts = useMemo(() => {
    const parts: string[] = [];
    if (display.category) parts.push(display.category);
    if (display.heightM) parts.push(`${display.heightM}m`);
    if (display.weightKg) parts.push(`${display.weightKg}kg`);
    return parts;
  }, [display.category, display.heightM, display.weightKg]);

  const hasFormSelector = display.formOptions.length > 1;
  const useFormDropdown = display.formOptions.length >= 6;
  const formSelectOptions = useMemo(
    () => display.formOptions.map((f) => ({ value: String(f.id), label: f.nameZh })),
    [display.formOptions],
  );

  const useGenDropdown = Boolean(genSwitcher && genSwitcher.options.length >= 4);
  const genSelectOptions = useMemo(
    () => (genSwitcher ? genSwitcher.options.map((o) => ({ value: o.value, label: o.label })) : []),
    [genSwitcher],
  );
  const activeGenTargetValue = genSwitcher
    ? (genSwitcher.options[genSwitcher.activeIndex]?.value ?? "")
    : "";

  return (
    <section className={`dex-bento-card dex-bento-hero${hasFormSelector || genSwitcher ? " has-context-bar" : ""}`}>
      <div className="drawer-img-box">
        <DrawerImage
          images={display.images}
          mode={imageMode}
          onModeChange={onImageModeChange}
          onArtworkReady={onArtworkReady}
        />
      </div>

      <div className="drawer-intro">
        <div className="drawer-title-row">
          <span className="drawer-dex">#{String(detail.dexNumber).padStart(4, "0")}</span>
          <h3 className="drawer-name">{displayNameZh}</h3>
          {(displayNameEn || detail.nameJa) && (
            <span className="drawer-subnames">
              {displayNameEn && <span className="drawer-en">{displayNameEn}</span>}
              {displayNameEn && detail.nameJa && <span className="drawer-subname-sep" aria-hidden="true">/</span>}
              {detail.nameJa && <span className="drawer-ja">{detail.nameJa}</span>}
            </span>
          )}
          <WikiLink url={detail.source?.url} title={detail.source?.title || "Wiki"} className="drawer-wiki-link" />
        </div>

        <div className="drawer-types-meta-row">
          <div className="drawer-types-row">
            <TypeChip type={display.primaryType} />
            <TypeChip type={display.secondaryType} />
          </div>
          {metaParts.length > 0 && (
            <div className="drawer-meta-inline" aria-label="基本资料">
              {metaParts.map((part, idx) => (
                <span key={idx} className="drawer-meta-inline-item">
                  {idx > 0 && <span className="drawer-meta-dot" aria-hidden="true">·</span>}
                  <span>{part}</span>
                </span>
              ))}
            </div>
          )}
        </div>

        <div className="drawer-abilities">
          <span className="drawer-ability-label">特性</span>
          {(display.abilitiesDetailed || []).map((ab, i) => {
            const isSelected = selectedAbilityName === ab.nameZh;
            const pct = hasSeason && abilityUsage.has(ab.nameZh)
              ? formatUsagePercent(abilityUsage.get(ab.nameZh))
              : null;
            return (
              <div
                key={`${currentFormId ?? "d"}-${ab.nameZh}-${i}`}
                className={`drawer-ability-pill${ab.isHidden ? " is-hidden" : ""}${isSelected ? " is-active" : ""}`}
              >
                <button
                  type="button"
                  className="drawer-ability-pill-btn"
                  onClick={() => onToggleAbility(ab)}
                  title={ab.description ? `${ab.description}（点击装配特性）` : "点击装配特性"}
                >
                  <span className="drawer-ability-chip-text">
                    {ab.nameZh}{ab.isHidden ? " ✦" : ""}
                  </span>
                  {pct && <em className="drawer-ability-pct">{pct}</em>}
                  {ab.description && (
                    <span className="ability-tooltip">{ab.description}</span>
                  )}
                </button>
                <a
                  className="drawer-ability-ext"
                  href={ab.abilityId ? `/abilities?expand=${ab.abilityId}` : "/abilities"}
                  title={`查看「${ab.nameZh}」详情`}
                >
                  ↗
                </a>
              </div>
            );
          })}
        </div>
      </div>

      {(hasFormSelector || genSwitcher) && (
        <div className="dex-hero-context-bar">
          {hasFormSelector && (
            <div className="dex-hero-ctx-group dex-hero-ctx-forms">
              <span className="drawer-ability-label">形态</span>
              {useFormDropdown ? (
                <div className="dex-hero-ctx-select-wrap">
                  <CustomSelect
                    value={String(currentFormId ?? "")}
                    options={formSelectOptions}
                    onChange={(val) => onFormChange(Number(val))}
                    className="dex-hero-ctx-select"
                  />
                  <span className="dex-hero-ctx-count">共 {display.formOptions.length} 种</span>
                </div>
              ) : (
                <div className="drawer-form-chips">
                  {display.formOptions.map((form) => (
                    <button
                      key={form.id}
                      type="button"
                      className={`drawer-form-chip ${form.id === currentFormId ? "drawer-form-chip-active" : ""}`}
                      onClick={() => onFormChange(form.id)}
                    >
                      {form.nameZh}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}

          {genSwitcher && (
            <div className="dex-hero-ctx-group dex-hero-ctx-gen">
              <span className="drawer-ability-label">世代</span>
              {useGenDropdown ? (
                <CustomSelect
                  value={activeGenTargetValue}
                  options={genSelectOptions}
                  onChange={(val) => onDetailGenerationChange(String(val))}
                  className="dex-hero-ctx-select"
                  align="right"
                />
              ) : (
                <div className="dex-hero-gen-segmented">
                  {genSwitcher.options.map((opt, idx) => (
                    <button
                      key={opt.key}
                      type="button"
                      className={`dex-hero-gen-btn${idx === genSwitcher.activeIndex ? " is-active" : ""}`}
                      onClick={() => onDetailGenerationChange(opt.value)}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              )}
              <span
                className="dex-hero-gen-dims"
                title={`${genSwitcher.changedDimensions.join("、")}在不同世代有所调整`}
              >
                {genSwitcher.changedDimensions.join("·")}
              </span>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
