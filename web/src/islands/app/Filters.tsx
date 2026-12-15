import type { EventType, FilterKey, FilterName } from "@app/api/types";
import { country, visitorShort } from "@app/format";
import { VisitorId } from "@app/islands/app/VisitorId";

/** What each filter is called. */
export const filterNames: Record<FilterKey, string> = {
  type: "Type",
  name: "Name",
  tag: "Tag",
  referrer: "Referrer",
  source: "Source",
  campaign: "Campaign",
  country: "Country",
  browser: "Browser",
  os: "System",
  device: "Device",
  visitor: "Visitor",
  ip: "Address",
};

/** What a filter is called: its name, or for visitor data, "Visitor type". */
export function filterLabel(key: FilterName): string {
  return key.startsWith("visitor.data.")
    ? `Visitor ${key.slice("visitor.data.".length)}`
    : filterNames[key as FilterKey];
}

const devices: Record<string, string> = {
  desktop: "Desktop",
  phone: "Phone",
  tablet: "Tablet",
  unknown: "Unknown",
};

/** A device as the lists say it: Phone, not phone. */
export const deviceName = (d: string) => devices[d] ?? d;

/** "unknown", the lists' word for none, as a person reads it. */
export const orUnknown = (v: string) => (!v || v === "unknown" ? "Unknown" : v);

/** A filter's value as a person reads it: a type by its label, a country by its name. */
export function filterValue(
  key: FilterName,
  value: string,
  types: readonly EventType[],
): string {
  switch (key) {
    case "type":
      return types.find((t) => t.slug === value)?.label ?? value;
    case "country":
      return country(value);
    case "visitor":
      return visitorShort(value);
    case "referrer":
      return value === "direct" ? "Direct" : value;
    case "device":
      return deviceName(value);
    case "browser":
    case "os":
      return orUnknown(value);
    default:
      return value;
  }
}

/**
 * A filter's value as the page shows it: a visitor in the badge the lists and the log give one,
 * anything else as words.
 */
export function FilterValue({
  filterKey,
  value,
  types,
}: {
  filterKey: FilterName;
  value: string;
  types: readonly EventType[];
}) {
  if (filterKey === "visitor") return <VisitorId id={value} />;
  if (filterKey === "ip") {
    return <span className="font-mono text-xs">{value}</span>;
  }
  return <>{filterValue(filterKey, value, types)}</>;
}
