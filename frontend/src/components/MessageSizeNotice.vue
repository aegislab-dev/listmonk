<template>
  <!-- LST-126: the size of the campaign's mail, with its files, against the limit SES takes. Said under
       the title, outside the tabs, as soon as the files or the content make it too large; and the last
       time the sender stopped the campaign for its size, kept apart from what is true now. -->
  <div class="size-notice" data-cy="size-notice" :data-state="state" :data-pending="pending ? 'yes' : null">
    <div v-if="lastBlock" class="size-box is-past" data-cy="size-last-block">
      <p class="size-head">
        <b-icon icon="pause-circle-outline" size="is-small" />
        <strong>{{ $t('campaigns.size.lastBlock') }}</strong>
        <span class="size-meta" data-cy="size-last-block-when">{{ $t('campaigns.size.lastBlockAt', { time: blockTime, phase: blockPhase }) }}</span>
      </p>
      <p data-cy="size-last-block-message">{{ lastBlock.message }}</p>
      <p class="help">{{ $t('campaigns.size.lastBlockPast') }}</p>
    </div>

    <div v-if="state === 'exceeded'" class="size-box is-over" role="alert" data-cy="size-exceeded">
      <p class="size-head">
        <b-icon icon="warning-empty" size="is-small" />
        <strong>{{ $t('campaigns.size.current') }}</strong>
        <span class="size-meta" data-cy="size-value" :title="bytesTitle">{{ valueText }}</span>
      </p>
      <p data-cy="size-message">{{ report.message }}</p>
    </div>
    <div v-else-if="state === 'ok' && (showOk || lastBlock)" class="size-line" data-cy="size-ok">
      <b-icon icon="check-circle-outline" size="is-small" />
      <span><strong>{{ $t('campaigns.size.current') }}</strong> <span data-cy="size-value" :title="bytesTitle">{{ valueText }}</span>
        · {{ $t('campaigns.size.ok') }}</span>
      <div class="size-meter" aria-hidden="true"><span :style="{ width: `${percent}%` }" /></div>
    </div>
    <div v-else-if="state === 'failed'" class="size-line is-unknown" role="status" data-cy="size-error">
      <b-icon icon="warning-empty" size="is-small" />
      <span>{{ $t('campaigns.size.unknown') }} <span v-if="error" class="has-text-grey">{{ error }}</span></span>
      <a href="#" data-cy="size-retry" @click.prevent="run">{{ $t('campaigns.size.retry') }}</a>
    </div>
  </div>
</template>

<script>
import dayjs from 'dayjs';
import { sizeMB } from '../send-confirm';

const DEBOUNCE = 800;

export default {
  props: {
    campaignId: { type: Number, required: true },
    // The unsaved state of the campaign form (the tracking check's payload, with the files).
    payload: { type: Object, required: true },
    // last_size_block of the campaign (null: none, or it is the past).
    lastBlock: { type: Object, default: null },
    // Show the size when it is within the limit (files are attached).
    showOk: { type: Boolean, default: false },
  },

  data() {
    return {
      report: null,
      error: '',
      pending: true,
      timer: null,
      seq: 0,
      // The files and messenger of the last check: a change of either is checked at once.
      lastNow: '',
    };
  },

  computed: {
    key() { return JSON.stringify(this.payload); },
    // What is checked at once rather than when the typing pauses.
    nowKey() { return JSON.stringify([this.payload.media || [], this.payload.messenger || '']); },
    state() {
      if (this.error) return 'failed';
      if (!this.report) return this.pending ? 'checking' : 'failed';
      if (!this.report.applies) return 'na';
      return this.report.exceeded ? 'exceeded' : 'ok';
    },
    valueText() {
      return this.$t('campaigns.size.value', sizeMB(this.report.estimatedBytes, this.report.limitBytes));
    },
    // The exact bytes, on hover.
    bytesTitle() {
      return `${Number(this.report.estimatedBytes).toLocaleString('en-US')} / ${Number(this.report.limitBytes).toLocaleString('en-US')} bytes`;
    },
    percent() {
      if (!this.report || !this.report.limitBytes) return 0;
      return Math.min(100, Math.round((this.report.estimatedBytes / this.report.limitBytes) * 100));
    },
    blockTime() { return this.lastBlock ? dayjs(this.lastBlock.blockedAt).format('YYYY-MM-DD HH:mm') : ''; },
    blockPhase() { return this.lastBlock ? this.$t(`campaigns.size.phase.${this.lastBlock.phase}`) : ''; },
  },

  watch: {
    key() {
      if (this.nowKey !== this.lastNow) this.run();
      else this.schedule();
    },
    campaignId() { this.run(); },
  },

  mounted() { this.run(); },

  beforeDestroy() {
    clearTimeout(this.timer);
    this.seq += 1;
  },

  methods: {
    // An edit of the content: check again once the typing pauses.
    schedule() {
      // An answer on its way is about the content before this edit.
      this.seq += 1;
      this.pending = true;
      clearTimeout(this.timer);
      this.timer = setTimeout(() => this.run(), DEBOUNCE);
    },

    // Checks the page as it is now. Resolves with the report, or null when it could not be made or
    // a newer check made it void.
    run() {
      clearTimeout(this.timer);
      this.timer = null;
      this.seq += 1;
      const { seq } = this;
      this.pending = true;
      this.lastNow = this.nowKey;
      return this.$api.checkCampaignMessageSize(this.campaignId, this.payload).then((report) => {
        if (seq !== this.seq) return null;
        this.report = report;
        this.error = '';
        this.pending = false;
        this.$emit('result', report);
        return report;
      }).catch((err) => {
        if (seq !== this.seq) return null;
        // Not shown as passed: the last answer is dropped.
        this.report = null;
        this.error = err.response?.data?.message || err.toString();
        this.pending = false;
        this.$emit('result', null);
        return null;
      });
    },
  },
};
</script>

<style scoped>
.size-notice { margin: 0 0 1rem; }
.size-notice:empty { display: none; }
.size-box { border-radius: 6px; padding: 0.65rem 0.85rem; margin-bottom: 0.5rem; font-size: 0.9rem; }
.size-box p { margin: 0; overflow-wrap: anywhere; }
.size-box p + p { margin-top: 0.2rem; }
.size-box.is-over { background: #feecf0; border: 1px solid #f5b5c3; color: #7a0a24; }
.size-box.is-past { background: #fffaeb; border: 1px solid #ffe08a; color: #5c4400; }
.size-head { display: flex; align-items: center; gap: 0.4rem; flex-wrap: wrap; }
.size-meta { color: inherit; opacity: 0.85; }
.size-line { display: flex; align-items: center; flex-wrap: wrap; gap: 0.4rem; font-size: 0.85rem; color: #4a4a4a; }
.size-line > .icon { color: #1a7f37; }
.size-line.is-unknown > .icon { color: #b25e00; }
.size-line a { font-size: 0.8rem; }
.size-meter { flex-basis: 100%; height: 4px; background: #ededed; border-radius: 2px; overflow: hidden; max-width: 22rem; }
.size-meter span { display: block; height: 100%; background: #1a7f37; }
</style>
