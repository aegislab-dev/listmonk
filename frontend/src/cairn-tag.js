// LST-123: the Cairn sender marks the campaigns it sends with this tag and keeps them "paused" in
// listmonk while it sends. listmonk must not start, resume or schedule them (two engines would send
// the same campaign), and a save must not drop the tag that the page never saw.

export const CAIRN_TAG = '발송:cairn';

// Whether tags hold the Cairn send tag exactly.
export const hasCairnTag = (tags) => Array.isArray(tags) && tags.includes(CAIRN_TAG);

const sameTags = (a, b) => JSON.stringify(a || []) === JSON.stringify(b || []);
const sameSet = (a, b) => sameTags([...(a || [])].sort(), [...(b || [])].sort());

// What a save of an existing campaign sends about its tags. saved: the tags of the last answer of
// the server; form: the tags on the page; version: the updated_at of that answer, as the server
// wrote it; explicit: the person pressed save (not a save made on the way to something else).
//
// Tags that did not change are left out: the server keeps what it has, also a tag that Cairn put
// on after the page was read. Taking the Cairn tag off goes only with an explicit save, with the
// version the page saw; any other save keeps it (held) and sends the other tag changes only.
// Returns { fields, sent, held }: fields to add to the request, the tags sent (null when left
// out), and whether a removal of the Cairn tag is waiting for an explicit save.
export const tagFields = ({
  saved, form, version, explicit,
}) => {
  const removing = hasCairnTag(saved) && !hasCairnTag(form);
  let tags = [...(form || [])];
  const held = removing && !explicit;
  if (held) tags = [...tags, CAIRN_TAG];
  if (held ? sameSet(saved, tags) : sameTags(saved, tags)) return { fields: {}, sent: null, held };
  const fields = { tags };
  if (removing && !held) fields.updated_at = version || '';
  return { fields, sent: tags, held };
};

// The page's tags after a save answered (answer: the tags the server has now). sentFrom: the
// page's tags when the save left (for a request that sends no tags, such as a status change: the
// tags the page last had from the server, so unsaved edits count as edits); now: the page's tags
// at the answer. Tags that were not touched
// while waiting take the server's. Tags edited while waiting stay as edited, but a Cairn tag
// that the server has and that the page had not seen before is added to them: the person
// never removed it.
export const tagsAfterSave = ({
  before, answer, sentFrom, now,
}) => {
  const server = [...(answer || [])];
  if (sameTags(sentFrom, now)) {
    // The removal that waits for an explicit save stays off the page.
    if (hasCairnTag(before) && !hasCairnTag(now) && hasCairnTag(server)) return server.filter((t) => t !== CAIRN_TAG);
    return server;
  }
  if (hasCairnTag(server) && !hasCairnTag(before) && !hasCairnTag(now)) return [...now, CAIRN_TAG];
  return [...now];
};
