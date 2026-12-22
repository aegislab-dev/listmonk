<template>
  <!-- LST-127: the people the campaign's send passed over (their mail could not be made, or the
       mail server refused it). They are neither sent nor errors in the counts above. -->
  <div v-if="notice" class="send-skips" data-cy="send-skips" role="status">
    <p class="send-skips-head">
      <b-icon icon="warning-empty" size="is-small" />
      <strong data-cy="send-skips-title">{{ notice.title }}</strong>
      <span v-if="meta" class="send-skips-meta" data-cy="send-skips-meta">{{ meta }}</span>
    </p>
    <p v-for="(r, i) in notice.rows" :key="i" class="send-skips-row" data-cy="send-skips-row">
      <span class="send-skips-k">{{ r.label }}</span>
      <template v-if="r.text">
        —
        <template v-for="(p, j) in parts(r.text)">
          <code v-if="p.code" :key="j">{{ p.text }}</code>
          <span v-else :key="j">{{ p.text }}</span>
        </template>
      </template>
    </p>
    <p class="help">{{ notice.help }}</p>
  </div>
</template>

<script>
import dayjs from 'dayjs';
import { richParts, skipNotice } from '../send-confirm';

export default {
  name: 'CampaignSendSkips',

  props: {
    // send_skips of the campaign (null: nothing recorded).
    skips: { type: Object, default: null },
    status: { type: String, default: '' },
  },

  computed: {
    notice() {
      return skipNotice(this.skips, this.status, (k, p) => this.$t(k, p));
    },

    lastAt() {
      if (!this.skips || !this.skips.lastAt) return '';
      const d = dayjs(this.skips.lastAt);
      if (d.isSame(dayjs(), 'day')) return this.$t('campaigns.sendSkips.today', { time: d.format('HH:mm') });
      return d.format(d.isSame(dayjs(), 'year') ? 'MM-DD HH:mm' : 'YYYY-MM-DD HH:mm');
    },

    // "· 지금까지 확정된 수 · 마지막 기록 오늘 13:20"
    meta() {
      const parts = [];
      if (this.notice && this.notice.sofar) parts.push(this.$t('campaigns.sendSkips.sofar'));
      if (this.lastAt) parts.push(this.$t('campaigns.sendSkips.lastAt', { time: this.lastAt }));
      return parts.map((p) => `· ${p}`).join(' ');
    },
  },

  methods: {
    parts(text) { return richParts(text); },
  },
};
</script>

<style scoped>
.send-skips {
  margin: 0 0 1rem;
  border-radius: 6px;
  padding: .65rem .85rem;
  font-size: .9rem;
  background: #fffaeb;
  border: 1px solid #ffe08a;
  color: #5c4400;
}
.send-skips p { margin: 0; overflow-wrap: anywhere; }
.send-skips p + p { margin-top: .2rem; }
.send-skips-head { display: flex; align-items: center; gap: .4rem; flex-wrap: wrap; }
.send-skips-meta { opacity: .85; }
.send-skips-k { font-weight: 600; }
.send-skips code { background: #fff3c4; color: #5c4400; padding: 0 .25em; }
.send-skips .help { color: #7a6a3a; }
</style>
