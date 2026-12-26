export default function CatalogMobileList({ items, selectedId, onSelect, renderItem }) {
  return (
    <div className="catalog-mobile-list">
      {items.map((item) => {
        const id = item.id;
        const active = String(selectedId) === String(id);
        return (
          <button
            key={id}
            type="button"
            className={`catalog-mobile-list-item${active ? " catalog-mobile-list-item-active" : ""}`}
            onClick={() => onSelect(id)}
          >
            {renderItem(item)}
          </button>
        );
      })}
    </div>
  );
}
