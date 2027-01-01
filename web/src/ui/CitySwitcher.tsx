import { useEffect, useState } from "react";
import { type CityOption, citySearch, fetchLiveCities } from "../lib/cities";

export type { CityOption };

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

/** Lets a server that has several cities switch between them. */
export function LiveCitySwitcher({
  search,
  navigate,
}: {
  search: string;
  navigate: (search: string) => void;
}) {
  const [cities, setCities] = useState<CityOption[]>([]);
  useEffect(() => {
    let cancelled = false;
    fetchLiveCities()
      .then((found) => {
        if (!cancelled) setCities(found);
      })
      .catch(() => {
        // Without the list the page still shows the city it was opened on.
      });
    return () => {
      cancelled = true;
    };
  }, []);
  return (
    <CitySwitcher
      cities={cities}
      activeId={new URLSearchParams(search).get("city") ?? cities[0]?.id ?? ""}
      onSelect={(id) => {
        navigate(citySearch(search, id));
      }}
    />
  );
}
