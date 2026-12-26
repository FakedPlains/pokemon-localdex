import { forwardRef, useState } from "react";
import PokemonEditor from "../PokemonEditor.jsx";
import PokemonPickerList from "../PokemonPickerList.jsx";
import { getPokemonPreviewImage } from "../../utils/helpers.js";

/**
 * 宝可梦配置两步编辑器壳组件（步骤 1 选宝可梦 → 步骤 2 配招与配点）
 *
 * 外层容器（MemberEditorDrawer / TeamInlineMemberEditor）已负责标题与关闭按钮，
 * 本组件不再重复渲染顶部标题栏，避免双层表头错位。
 */
const PokemonConfigInlineEditor = forwardRef(function PokemonConfigInlineEditor({
  className = "cfg-inline-wrap",
  layout = "inline",
  hideFooter = false,
  config,
  pickerSearch,
  onPickerSearchChange,
  onChange,
  onSave,
  onCancel,
  saveLabel,
  seasons = [],
  seasonsLoading = false,
  defaultSeasonId = "",
  defaultFormat = "double",
  onQuickAddUsage,
  quickAddingKey = null,
}, ref) {
  const [pickedUsageCtx, setPickedUsageCtx] = useState(null);

  const handleSelectPokemon = (pokemon, ctx) => {
    const img = getPokemonPreviewImage(pokemon);
    if (ctx) setPickedUsageCtx(ctx);
    onChange({
      ...config,
      pokemonId: String(pokemon.id),
      formId: pokemon.formId ? String(pokemon.formId) : "",
      formName: pokemon.formName || "",
      nameZh: pokemon.nameZh || "",
      primaryType: pokemon.primaryType || "",
      secondaryType: pokemon.secondaryType || "",
      imageUrl: img?.url || "",
      baseStats: pokemon.baseStats || null,
    });
    onPickerSearchChange("");
  };

  // Reset species-coupled fields when switching to another Pokemon so stale abilities/moves do not leak.
  const handleChangePokemon = () => {
    onChange({
      ...config,
      pokemonId: "",
      formId: "",
      formName: "",
      nameZh: "",
      primaryType: "",
      secondaryType: "",
      imageUrl: "",
      shinyImageUrl: "",
      baseStats: null,
      abilityId: "",
      abilityName: "",
      itemId: "",
      itemName: "",
      itemImageUrl: "",
      moves: ["", "", "", ""],
      moveIds: [0, 0, 0, 0],
      _movesInfo: {},
    });
    onPickerSearchChange("");
  };

  const effectiveSeasonId = pickedUsageCtx?.seasonId || defaultSeasonId || (seasons[0] ? String(seasons[0].id) : "");
  const effectiveFormat = pickedUsageCtx?.format || defaultFormat || "double";

  return (
    <div className={`${className}${layout === "drawer" ? " is-drawer-layout" : ""}`} ref={ref}>
      {!config.pokemonId ? (
        <PokemonPickerList
          search={pickerSearch}
          onSearchChange={onPickerSearchChange}
          onSelect={handleSelectPokemon}
          onQuickAddUsage={onQuickAddUsage}
          quickAddingKey={quickAddingKey}
          seasons={seasons}
          seasonsLoading={seasonsLoading}
          defaultSeasonId={defaultSeasonId}
          defaultFormat={defaultFormat}
          layout={layout}
        />
      ) : (
        <PokemonEditor
          config={config}
          onChange={onChange}
          onSave={onSave}
          onCancel={onCancel}
          onChangePokemon={handleChangePokemon}
          saveLabel={saveLabel}
          hideFooter={hideFooter}
          seasonId={effectiveSeasonId}
          format={effectiveFormat}
        />
      )}
    </div>
  );
});

export default PokemonConfigInlineEditor;
