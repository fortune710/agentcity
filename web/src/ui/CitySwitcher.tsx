import { useQuery } from "@tanstack/react-query";
import { type CityOption, citySearch } from "../lib/cities";
import { liveCitiesQuery } from "../queries/localServer";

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
  // Without the list the page still shows the city it was opened on.
  const { data: cities = [] } = useQuery(liveCitiesQuery);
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
