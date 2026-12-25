import { forwardRef } from "react";
import PokemonEditor from "../PokemonEditor.jsx";
import PokemonPickerList from "../PokemonPickerList.jsx";
import { getPokemonPreviewImage } from "../../utils/helpers.js";

const PokemonConfigInlineEditor = forwardRef(function PokemonConfigInlineEditor({
  className = "cfg-inline-wrap",
  title,
  config,
  pickerSearch,
  onPickerSearchChange,
  onChange,
  onSave,
  onCancel,
  saveLabel,
}, ref) {
  const handleSelectPokemon = (pokemon) => {
    const img = getPokemonPreviewImage(pokemon);
    onChange({
      ...config,
      pokemonId: String(pokemon.id),
      nameZh: pokemon.nameZh || "",
      primaryType: pokemon.primaryType || "",
      secondaryType: pokemon.secondaryType || "",
      imageUrl: img?.url || "",
    });
    onPickerSearchChange("");
  };

  const handleChangePokemon = () => {
    onChange({
      ...config,
      pokemonId: "",
      nameZh: "",
      formKey: "",
      formName: "",
    });
    onPickerSearchChange("");
  };

  return (
    <div className={className} ref={ref}>
      <div className="cfg-toolbar">
        <strong>{title}</strong>
        {!config.pokemonId ? (
          <div className="cfg-toolbar-search">
            <svg className="cfg-toolbar-search-icon" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <circle cx="8.5" cy="8.5" r="5.5" /><path d="M13 13l4 4" />
            </svg>
            <input
              className="cfg-toolbar-search-input"
              placeholder="搜索宝可梦名称 / 编号…"
              value={pickerSearch}
              onChange={(e) => onPickerSearchChange(e.target.value)}
              autoFocus
            />
            {pickerSearch && (
              <button
                type="button"
                className="cfg-toolbar-search-clear"
                onClick={() => onPickerSearchChange("")}
                aria-label="清空搜索"
              >
                <svg width="10" height="10" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" aria-hidden="true">
                  <path d="M4 4l8 8M12 4l-8 8" />
                </svg>
              </button>
            )}
          </div>
        ) : (
          <div className="cfg-toolbar-pokemon">
            <span className="cfg-toolbar-pokemon-name">{config.nameZh || config.pokemonId}</span>
            <span id="cfg-form-slider-portal"></span>
            <button className="cfg-toolbar-pokemon-change" onClick={handleChangePokemon}>更换</button>
          </div>
        )}
        <input
          className="cfg-toolbar-name"
          value={config.configName || ""}
          onChange={(e) => onChange({ ...config, configName: e.target.value })}
          placeholder="配置名称（选填）"
        />
        <button type="button" className="cfg-toolbar-cancel" onClick={onCancel}>取消</button>
      </div>

      {!config.pokemonId ? (
        <PokemonPickerList search={pickerSearch} onSelect={handleSelectPokemon} />
      ) : (
        <PokemonEditor
          config={config}
          onChange={onChange}
          onSave={onSave}
          onCancel={onCancel}
          saveLabel={saveLabel}
        />
      )}
    </div>
  );
});

export default PokemonConfigInlineEditor;
