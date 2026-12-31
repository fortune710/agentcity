export interface CityOption {
  id: string;
  name: string;
  path: string;
}

export function CitySwitcher({
  cities,
  activeId,
  onSelect,
}: {
  cities: CityOption[];
  activeId: string;
  onSelect: (id: string) => void;
}) {
  if (cities.length <= 1) return null;
  return (
    <label className="city-switcher">
      City
      <select
        value={activeId}
        onChange={(e) => {
          onSelect(e.target.value);
        }}
      >
        {cities.map((c) => (
          <option key={c.id} value={c.id}>
            {c.name}
          </option>
        ))}
      </select>
    </label>
  );
}
