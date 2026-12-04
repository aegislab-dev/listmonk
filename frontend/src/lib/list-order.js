// Newest lists first: by creation time, then by id (higher id = created later).
// The store's minimal list query returns lists by id ascending, so new lists would
// otherwise sit at the bottom of a scroll box.
export default function newestFirst(lists) {
  const time = (l) => {
    const t = Date.parse(l.createdAt);
    return Number.isNaN(t) ? 0 : t;
  };
  return [...lists].sort((a, b) => (time(b) - time(a)) || (b.id - a.id));
}

// The day a list was made as YYYY-MM-DD in the viewer's time zone, shown beside its name in a
// picker so the order can be read at a glance. A list without a (valid) created time has none.
export function createdDay(list) {
  const d = new Date(list.createdAt);
  if (!list.createdAt || Number.isNaN(d.getTime())) {
    return '';
  }
  const two = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
}
