import PokemonConfigCard from "../PokemonConfigCard.jsx";

export default function BoxCard({ config, onEdit, onDelete, onDuplicate, onAddToTeam }) {
  const menuActions = [
    ...(onAddToTeam ? [{ label: "加入队伍", onClick: () => onAddToTeam(config) }] : []),
    { label: "编辑", onClick: () => onEdit(config) },
    { label: "复制", onClick: () => onDuplicate(config.configId) },
    { label: "删除", onClick: () => onDelete(config.configId), className: "danger-text" },
  ];

  return <PokemonConfigCard data={config} menuActions={menuActions} />;
}
