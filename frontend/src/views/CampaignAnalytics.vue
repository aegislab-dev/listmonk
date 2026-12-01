<template>
  <section class="analytics content relative">
    <h1 class="title is-4">
      {{ $t('analytics.title') }}
    </h1>
    <div v-if="serverConfig.privacy.disable_tracking || !serverConfig.privacy.individual_tracking"
      class="notification is-info">
      <template v-if="serverConfig.privacy.disable_tracking">
        {{ $t('analytics.trackingDisabled') }}
      </template>
      <template v-else-if="!serverConfig.privacy.individual_tracking">
        {{ $t('analytics.nonIndividualTracking') }}
      </template>
    </div>
    <hr />

    <form @submit.prevent="onSubmit">
      <div class="columns">
        <div class="column is-6">
          <b-field :label="$t('globals.terms.campaigns')" label-position="on-border">
            <b-taginput v-model="form.campaigns" :data="queriedCampaigns" name="campaigns" ellipsis icon="tag-outline"
              :placeholder="$t('globals.terms.campaigns')" autocomplete :allow-new="false" :open-on-focus="true"
              :before-adding="isCampaignSelected" @typing="queryCampaigns" @focus="queryCampaigns" field="name"
              :loading="isSearchLoading" />
          </b-field>
        </div>

        <div class="column is-5">
          <div class="columns">
            <div class="column is-6">
              <b-field data-cy="from" :label="$t('analytics.fromDate')" label-position="on-border">
                <b-datetimepicker :value="form.from" icon="calendar-clock" :timepicker="{ hourFormat: '24' }"
                  :placeholder="$t('stats.analyticsFromDefault')" :datetime-formatter="formatDateTime" @input="onFromDateChange" />
              </b-field>
            </div>
            <div class="column is-6">
              <b-field data-cy="to" :label="$t('analytics.toDate')" label-position="on-border">
                <b-datetimepicker :value="form.to" icon="calendar-clock" :timepicker="{ hourFormat: '24' }"
                  :placeholder="$t('stats.analyticsToDefault')" :datetime-formatter="formatDateTime" @input="onToDateChange" />
              </b-field>
            </div>
          </div><!-- columns -->
        </div><!-- columns -->

        <div class="column is-1">
          <b-button native-type="submit" type="is-primary" icon-left="magnify" :disabled="form.campaigns.length === 0"
            data-cy="btn-search" />
        </div>
      </div><!-- columns -->
    </form>

    <!-- LST-36: copy the counts of one campaign as a proof summary (block v1). -->
    <div v-if="form.campaigns.length" class="proof-summary columns is-vcentered is-mobile mt-1 mb-0" data-cy="proof-summary">
      <div class="column is-narrow">
        <b-button :disabled="!!proofDisabledReason" :loading="proof.loading"
          data-cy="btn-proof-summary" @click="onProofSummary">
          {{ $t('analytics.proofSummary') }}
        </b-button>
      </div>
      <div class="column">
        <p class="is-size-7 has-text-grey" data-cy="proof-summary-help" :data-reason="proofDisabledReason">
          <template v-if="proofDisabledReason === 'one'">{{ $t('analytics.proofSummaryOne') }}</template>
          <template v-else-if="proofDisabledReason === 'notSent'">{{ $t('analytics.proofSummaryNotSent') }}</template>
          <template v-else>{{ $t('analytics.proofSummaryScope') }}</template>
        </p>
      </div>
    </div>

    <b-modal scroll="keep" :aria-modal="true" :active.sync="proof.open" :width="680" has-modal-card>
      <div class="modal-card content proof-summary-modal" style="width: auto">
        <header class="modal-card-head">
          <h4>{{ $t('analytics.proofSummaryTitle') }}</h4>
        </header>
        <section class="modal-card-body">
          <p class="is-size-7 has-text-grey">{{ $t('analytics.proofSummaryModalHelp') }}</p>
          <textarea ref="proofText" class="textarea proof-summary-text" rows="10" readonly spellcheck="false"
            :aria-label="$t('analytics.proofSummaryTitle')"
            data-cy="proof-summary-text" :value="proof.text" @focus="$event.target.select()" />
          <p class="notification is-info is-light is-size-7 mt-3 mb-0">{{ $t('analytics.proofSummaryAsOf') }}</p>
        </section>
        <footer class="modal-card-foot">
          <b-button @click="proof.open = false">{{ $t('globals.buttons.close') }}</b-button>
          <b-button type="is-primary" data-cy="btn-proof-copy" @click="copyProof">
            {{ $t('globals.buttons.copy') }}
          </b-button>
        </footer>
      </div>
    </b-modal>

    <b-button v-if="canReact && reactionPreset !== undefined" type="is-light" icon-left="format-list-bulleted-square"
      class="reaction-analytics-action" data-cy="btn-analytics-reaction"
      @click="openReaction">
      {{ reactionPreset === 'followup' ? $t('campaigns.followup.entry') : $t('campaigns.reactionList.title') }}
    </b-button>
    <campaign-reaction-list v-if="reactionCampaign" :campaign-id="reactionCampaign.id"
      :preset="reactionCampaign.preset" @close="reactionCampaign = null" />

    <campaign-result-summary v-if="form.campaigns.length === 1 && form.campaigns[0].startedAt" class="st"
      :campaign-id="form.campaigns[0].id" :started-at="form.campaigns[0].startedAt" show-links />
    <div v-if="form.campaigns.length === 0" class="st" data-cy="analytics-empty">
      <p class="notification is-light">{{ $t('stats.analyticsEmpty') }}</p>
      <div v-if="recent.length" class="st-card">
        <div v-for="c in recent" :key="c.id" class="p-3" style="border-bottom:1px solid #e5e7eb">
          <b>#{{ c.id }} {{ c.name }}</b>
          <span class="st-note ml-2">{{ $t('stats.sentCount', { n: n(c.sent) }) }} ·
            <template v-if="classify(c).untracked">{{ $t('stats.untracked') }}</template>
            <template v-else>
              {{ $t('stats.clickValue', { rate: pctText(clickRate(c)) }) }} ·
              {{ $t('stats.openValue', { rate: pctText(pct(c.viewers, c.sent)) }) }}
            </template>
            · {{ $t('stats.bounceValue', { rate: pctText(pct(c.hard + c.soft, c.sent)) }) }}
          </span>
          <a class="is-pulled-right" :data-cy="`pick-${c.id}`" href="#" @click.prevent="pickRecent(c)">{{ $t('stats.pick') }}</a>
        </div>
      </div>
    </div>
    <section v-if="form.campaigns.length" class="charts mt-5">
      <campaign-flow :campaigns="form.campaigns" :from="form.from" :to="form.to" />

      <!-- LST-88: a few links are told in a line each, a long list is drawn as bars. -->
      <div class="chart links-block" data-cy="links">
        <b-loading v-if="charts.links.loading" :active="charts.links.loading" :is-full-page="false" />
        <h4>{{ $t('stats.flow.linksTitle') }}</h4>
        <template v-if="!charts.links.loading">
          <chart v-if="linksAsBars(linkRows)" type="bar" :data="charts.links.data" :on-click="charts.links.onClick" />
          <ul v-else-if="linkRows.length" class="link-lines" data-cy="links-lines">
            <li v-for="l in linkRows" :key="l.url">
              <a :href="l.url" target="_blank" rel="noopener noreferrer">{{ l.url }}</a>
              <span class="has-text-grey"> — {{ $t('stats.flow.linkLine', { count: n(l.count) }) }}</span>
            </li>
          </ul>
          <p v-else class="has-text-grey" data-cy="links-none">{{ $t('stats.flow.noLinks') }}</p>
        </template>
      </div>
    </section>
  </section>
</template>

<script>
import dayjs from 'dayjs';
import Vue from 'vue';
import { mapState } from 'vuex';
import { colors } from '../constants';
import reactionStatuses, { isFollowupSourceCandidate, loadReactionPreset } from '../campaign-reaction-list';
import CampaignReactionList from '../components/CampaignReactionList.vue';
import CampaignFlow from '../components/CampaignFlow.vue';
import Chart from '../components/Chart.vue';
import CampaignResultSummary from '../components/CampaignResultSummary.vue';
import {
  classify, clickRate, fmt, linksAsBars, pct, pctText,
} from '../stats';
import { buildProofSummaryV1, teamsOfCampaign, trackingStateFor } from '../proof-summary';

const chartColors = [
  colors.primary,
  '#FFB50D',
  '#41AC9C',
  '#ee7d5b',
  '#7FC7BC',
  '#3a82d6',
  '#688ED9',
  '#FFC43D',
];

export default Vue.extend({
  components: {
    CampaignFlow,
    Chart,
    CampaignResultSummary,
    CampaignReactionList,
  },

  data() {
    return {
      isSearchLoading: false,
      recent: [],
      queriedCampaigns: [],
      reactionCampaign: null,
      reactionCheck: null,

      // The links of the picked campaigns: a few are told in lines, many are drawn as bars.
      urls: [],
      linkRows: [],
      charts: {
        links: {
          name: this.$t('analytics.links'),
          type: 'bar',
          data: null,
          loading: false,
          fn: this.$api.getCampaignLinkCounts,
          chartFn: this.makeLinksChart,
          onClick: this.onLinkClick,
        },
      },

      form: {
        campaigns: [],
        from: null,
        to: null,
        explicitFrom: false,
        explicitTo: false,
      },

      // The proof summary (LST-36): the text of the modal and whether it is being made.
      proof: { open: false, loading: false, text: '' },
    };
  },

  methods: {
    openReaction() {
      this.reactionCampaign = { id: this.form.campaigns[0].id, preset: this.reactionPreset };
    },

    n: fmt,
    linksAsBars,
    classify,
    clickRate,
    pct,
    pctText,
    onFromDateChange(value) {
      this.form.from = value;
      this.form.explicitFrom = !!value;
      if (value && this.form.to && value > this.form.to) {
        this.form.to = dayjs(value).add(7, 'day').toDate();
        this.form.explicitTo = true;
      }
    },

    onToDateChange(value) {
      this.form.to = value;
      this.form.explicitTo = !!value;
      if (value && this.form.from && this.form.from > value) {
        this.form.from = dayjs(value).subtract(7, 'day').toDate();
        this.form.explicitFrom = true;
      }
    },

    formatDateTime(s) {
      return dayjs(s).format('YYYY-MM-DD HH:mm');
    },

    isCampaignSelected(camp) {
      return !this.form.campaigns.find(({ id }) => id === camp.id);
    },

    makeLinksChart(typ, camps, data) {
      this.urls = [];
      this.linkRows = data.map((l) => ({ url: l.url, count: l.count }));
      const labels = data.map((l) => {
        try {
          this.urls.push(l.url);
          const u = new URL(l.url);
          if (l.url.length > 80) {
            return `${u.hostname}${u.pathname.substr(0, 50)}..`;
          }
          return u.hostname + u.pathname;
        } catch {
          return l.url;
        }
      });

      const out = {
        labels,
        datasets: [
          {
            data: data.map((l) => l.count),
            backgroundColor: chartColors,
          }],
      };

      return { points: out, donut: null };
    },

    analyticsQuery(ids) {
      const query = ids === undefined ? {} : { id: ids };
      if (this.form.explicitFrom) query.from = dayjs(this.form.from).unix();
      if (this.form.explicitTo) query.to = dayjs(this.form.to).unix();
      return query;
    },

    onSubmit() {
      this.$router.push({ query: this.analyticsQuery(this.form.campaigns.map((c) => c.id)) });
    },

    // The campaigns the caller may open, newest first, for the empty screen (LST-64).
    loadRecent() {
      if (!this.$can('campaigns:get_analytics')) {
        return;
      }
      this.$api.getStatsCampaigns({}).then((d) => {
        this.recent = d.campaigns.filter((c) => c.own).slice(0, 3);
      }).catch(() => {});
    },

    pickRecent(c) {
      this.$router.replace({ query: this.analyticsQuery(c.id) });
    },

    queryCampaigns(q) {
      this.isSearchLoading = true;
      this.$api.getCampaigns({
        query: q,
        order_by: 'created_at',
        order: 'DESC',
      }).then((data) => {
        this.isSearchLoading = false;
        this.queriedCampaigns = data.results.map((c) => {
          // Change the name to include the ID in the auto-suggest results.
          const camp = c;
          camp.name = `#${c.id}: ${c.name}`;
          return camp;
        });
      });
    },

    getData(typ, camps) {
      this.charts[typ].loading = true;
      // Call the HTTP API.
      this.charts[typ].fn({
        id: camps.map((c) => c.id),
        from: this.form.from,
        to: this.form.to,
      }).then((data) => {
        const { points } = this.charts[typ].chartFn(typ, camps, data);
        this.charts[typ].data = points;
        this.charts[typ].loading = false;
      });
    },

    // The proof summary of the one selected campaign (LST-36). The numbers are those of the
    // campaign's whole life (created .. now), not of the dates picked on this screen, and
    // they do not touch the charts above.
    async onProofSummary() {
      const sel = this.form.campaigns[0];
      if (this.proofDisabledReason || !sel || this.proof.loading) {
        return;
      }

      this.proof.loading = true;
      try {
        // The selector shows "#id: name" in place of the name, so ask for the campaign again.
        const camp = await this.$api.getCampaign(sel.id);
        if (['draft', 'scheduled'].includes(camp.status)) {
          this.$utils.toast(this.$t('analytics.proofSummaryNotSent'), 'is-danger');
          return;
        }

        const at = new Date(Math.floor(Date.now() / 1000) * 1000);
        const range = { id: [camp.id], from: new Date(camp.createdAt), to: at };
        const [views, clicks, bounces] = await Promise.all([
          this.$api.getCampaignViewCounts(range),
          this.$api.getCampaignClickCounts(range),
          this.$api.getCampaignBounceCounts(range),
        ]);
        const total = (rows) => rows.reduce((sum, d) => sum + d.count, 0);

        // The teams are the team tags of the campaign's lists; the lists this screen already
        // has carry the tags, any other list is asked for once.
        let known = (this.lists && this.lists.results) || [];
        if (camp.lists.some((l) => !known.find((k) => k.id === l.id))) {
          const all = await this.$api.queryLists({ minimal: true, per_page: 'all' });
          known = [...known, ...((all && all.results) || [])];
        }

        const sent = camp.sent || 0;
        const tracking = trackingStateFor({
          privacy: this.serverConfig.privacy,
          sent,
          viewsTotal: total(views),
          clicksTotal: total(clicks),
        });
        this.proof.text = buildProofSummaryV1({
          campaign: camp,
          teams: teamsOfCampaign(camp.lists, known),
          sent,
          views: total(views),
          clicks: total(clicks),
          bounces: total(bounces),
          tracking,
          at,
          rootURL: this.serverConfig.root_url,
        });
        this.proof.open = true;
        this.$nextTick(this.fitProofText);
      } catch (e) {
        // The HTTP layer has shown the error.
      } finally {
        this.proof.loading = false;
      }
    },

    // The text box is as tall as its text: the lines wrap on a narrow screen, and the copied
    // text must be seen to the last line.
    fitProofText() {
      const el = this.$refs.proofText;
      if (!el) {
        return;
      }
      el.style.height = 'auto';
      el.style.height = `${el.scrollHeight + 2}px`;
    },

    async copyProof() {
      let ok = false;
      try {
        if (navigator.clipboard && window.isSecureContext) {
          await navigator.clipboard.writeText(this.proof.text);
          ok = true;
        }
      } catch (e) {
        ok = false;
      }
      if (!ok) {
        const el = this.$refs.proofText;
        try {
          el.focus();
          el.select();
          ok = document.execCommand('copy');
        } catch (e) {
          ok = false;
        }
      }
      if (ok) {
        this.$utils.toast(this.$t('analytics.proofSummaryCopied'));
      } else {
        this.$utils.toast(this.$t('analytics.proofSummaryCopyFailed'), 'is-danger');
      }
    },

    onLinkClick(e) {
      const bars = e.chart.getElementsAtEventForMode(e, 'nearest', { intersect: true }, true);
      if (bars.length > 0) {
        window.open(this.urls[bars[0].index], '_blank', 'noopener noreferrer');
      }
    },
  },

  computed: {
    ...mapState(['serverConfig', 'lists']),

    // Why the proof summary button is off: '' (on), 'one' (not exactly one campaign) or
    // 'notSent' (a draft or a scheduled campaign has nothing to count yet).
    proofDisabledReason() {
      if (this.form.campaigns.length !== 1) {
        return 'one';
      }
      return ['draft', 'scheduled'].includes(this.form.campaigns[0].status) ? 'notSent' : '';
    },

    followupCandidateId() {
      const [campaign] = this.form.campaigns;
      return this.canReact && isFollowupSourceCandidate(campaign) ? campaign.id : null;
    },

    reactionPreset() {
      if (this.followupCandidateId === null) return '';
      return this.reactionCheck?.id === this.followupCandidateId ? this.reactionCheck.preset : undefined;
    },

    canReact() {
      return this.form.campaigns.length === 1 && this.$canCreateList()
        && this.$can('campaigns:get_analytics')
        && this.$can('campaigns:get', 'campaigns:get_all')
        && reactionStatuses.includes(this.form.campaigns[0].status);
    },
  },

  watch: {
    'form.campaigns.length': function onCampaignCountChange(length) {
      if (length) return;
      if (this.$route.query.id) {
        this.$router.replace({ query: this.analyticsQuery() });
        return;
      }
      if (!this.form.explicitFrom) this.form.from = null;
      if (!this.form.explicitTo) this.form.to = null;
      if (!this.recent.length) this.loadRecent();
    },
    async followupCandidateId(id) {
      if (id === null) {
        this.reactionCheck = null;
        return;
      }
      const check = { id, preset: undefined };
      this.reactionCheck = check;
      check.preset = await loadReactionPreset(this.$api, id);
    },
  },

  created() {
    const { from, to } = this.$route.query;
    if (from) {
      this.form.from = dayjs.unix(from).toDate();
      this.form.explicitFrom = true;
    }
    if (to) {
      this.form.to = dayjs.unix(to).toDate();
      this.form.explicitTo = true;
    }
  },

  mounted() {
    // Fetch one or more campaigns if there are ?id params, wait for the fetches
    // to finish, add them to the campaign selector and submit the form.
    const ids = this.$utils.parseQueryIDs(this.$route.query.id);
    if (ids.length === 0) {
      this.loadRecent();
    } else {
      this.isSearchLoading = true;
      Promise.allSettled(ids.map((id) => this.$api.getCampaign(id))).then((data) => {
        const starts = [];
        data.forEach((d) => {
          if (d.status !== 'fulfilled') return;
          const camp = d.value;
          this.form.campaigns.push({ ...camp, name: `#${camp.id}: ${camp.name}` });
          const began = camp.startedAt || camp.createdAt;
          if (began) starts.push(new Date(began).getTime());
        });
        if (!this.form.explicitFrom && starts.length) {
          this.form.from = new Date(Math.min(...starts));
        }
        if (!this.form.explicitTo) {
          this.form.to = new Date();
        }
        if (this.form.from && this.form.from > this.form.to) {
          if (!this.form.explicitFrom) this.form.from = dayjs(this.form.to).subtract(7, 'day').toDate();
          if (!this.form.explicitTo) this.form.to = dayjs(this.form.from).add(7, 'day').toDate();
        }
        if (!this.form.campaigns.length) {
          this.isSearchLoading = false;
          this.loadRecent();
          return;
        }

        this.$nextTick(() => {
          this.isSearchLoading = false;

          // Fetch count for each analytics type (views, counts, bounces);
          Object.keys(this.charts).forEach((k) => {
            this.charts[k].data = null;

            // Fetch views, clicks, bounces for every campaign.
            this.getData(k, this.form.campaigns);
          });
        });
      });
    }
  },
});
</script>

<style scoped>
.reaction-analytics-action { border-color: #d7e3f5; color: #1e5ab4; }
</style>
