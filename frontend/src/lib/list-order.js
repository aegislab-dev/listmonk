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
