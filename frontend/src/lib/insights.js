// Presentation helpers for the Insights page. Pure functions, so the maths
// behind every chart is unit-tested rather than eyeballed.

const numberFormat = new Intl.NumberFormat("en");

export const formatNumber = (value) => numberFormat.format(value || 0);

/** percent of total, rounded to one decimal; 0 when there is no total. */
export function percent(value, total) {
  if (!total) return 0;
  return Math.round((value / total) * 1000) / 10;
}

/**
 * niceMax rounds an axis maximum up to 1, 2 or 5 × 10^k so gridline labels are
 * numbers a reader can do arithmetic with. Never below 1, so an all-zero
 * series still draws a baseline instead of dividing by zero.
 */
export function niceMax(value) {
  if (!(value > 0)) return 1;
  const magnitude = 10 ** Math.floor(Math.log10(value));
  for (const step of [1, 2, 5, 10]) {
    if (value <= step * magnitude) return step * magnitude;
  }
  return 10 * magnitude;
}

/** Labels for the fixed buckets the API returns. Unknown keys pass through. */
export const STATUS_LABELS = {
  completed: "Crawled",
  pending: "Queued",
  crawling: "Crawling now",
  failed: "Failed",
  blocked: "Blocked",
  cancelled: "Cancelled",
};

export const HTTP_LABELS = {
  "2xx": "2xx · success",
  "3xx": "3xx · redirect",
  "4xx": "4xx · client error",
  "5xx": "5xx · server error",
  no_response: "No response",
};

export const FAILURE_LABELS = {
  network: "Network or Tor circuit",
  robots: "Disallowed by robots.txt",
  invalid_url: "Invalid address",
  storage: "Could not be stored",
  http_error: "HTTP error",
};

export const FRESHNESS_LABELS = {
  day: "Last 24 hours",
  week: "1–7 days ago",
  month: "7–30 days ago",
  older: "Over 30 days ago",
  never: "Never crawled",
};

export const labelled = (items, labels) =>
  (items || []).map((item) => ({
    ...item,
    label: labels[item.key] || item.key,
  }));

/** Short day label for an ISO date, rendered in UTC so it cannot shift a day. */
export function shortDay(iso) {
  const date = new Date(`${iso}T00:00:00Z`);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleDateString("en", {
    month: "short",
    day: "numeric",
    timeZone: "UTC",
  });
}

/** One-sentence summary of a daily series, used as its accessible name. */
export function describeSeries(days) {
  const total = days.reduce((sum, d) => sum + d.count, 0);
  if (!days.length) return "No data";
  const span = `${days.length} day${days.length === 1 ? "" : "s"}`;
  const peak = days.reduce((best, d) => (d.count > best.count ? d : best));
  if (!total) return `No new sites in the last ${span}`;
  return `${formatNumber(total)} new site${total === 1 ? "" : "s"} in the last ${span}, peaking at ${formatNumber(peak.count)} on ${shortDay(peak.date)}`;
}
