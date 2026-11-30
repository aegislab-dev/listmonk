<template>
  <div class="flow st" data-cy="flow">
    <div class="flow-head">
      <h4>{{ $t('stats.flow.title') }}</h4>
      <div class="buttons has-addons mb-0">
        <b-button v-for="m in metrics" :key="m" size="is-small" :type="metric === m ? 'is-primary' : ''"
          :data-cy="'flow-tab-' + m" @click="metric = m">
          {{ $t('stats.flow.' + m) }}
        </b-button>
      </div>
      <div class="buttons has-addons mb-0 flow-right">
        <b-button size="is-small" :type="view === 'elapsed' ? 'is-primary' : ''" data-cy="flow-view-elapsed" @click="view = 'elapsed'">
          {{ $t('stats.flow.viewElapsed') }}
        </b-button>
        <b-button size="is-small" :type="view === 'daily' ? 'is-primary' : ''" data-cy="flow-view-daily" :disabled="!single"
          @click="view = 'daily'">
          {{ $t('stats.flow.viewDaily') }}
        </b-button>
      </div>
    </div>

    <p v-if="view === 'daily' && !single" class="flow-banner" data-cy="flow-daily-one">{{ $t('stats.flow.dailyOne') }}</p>
    <p v-else-if="!single" class="flow-banner" data-cy="flow-multi">{{ $t('stats.flow.multi') }}</p>

    <div v-if="stateMessage" class="flow-box" data-cy="flow-state" :data-state="flows[0].state">{{ stateMessage }}</div>
    <p v-else-if="failed" class="flow-banner" data-cy="flow-error">{{ $t('stats.flow.error') }}</p>

    <template v-else-if="flows.length && !(view === 'daily' && !single)">
      <div v-if="single && view === 'elapsed'" class="st-ms flow-figures" data-cy="flow-figures">
        <div class="st-m" data-cy="flow-card-day">
          <div class="l">{{ $t('stats.flow.cardDay', { rate: rateName }) }}</div>
          <div class="v">{{ figureText(figures.day) }}</div>
          <div class="p">{{ figureNote(figures.day) }}</div>
        </div>
        <div class="st-m" data-cy="flow-card-all">
          <div class="l">{{ $t('stats.flow.cardAll', { rate: rateName }) }}</div>
          <div class="v">{{ figureText(figures.all) }}</div>
          <div class="p">{{ figureNote(figures.all) }}</div>
        </div>
        <div class="st-m" data-cy="flow-card-share">
          <div class="l">{{ $t('stats.flow.cardShare') }}</div>
          <div class="v">{{ figures.firstDay === null ? '—' : pctText(figures.firstDay, 0) }}</div>
          <div class="p">{{ $t('stats.flow.cardShareHelp', { noun: $t('stats.flow.noun.' + metric) }) }}</div>
        </div>
      </div>

      <div v-if="single && view === 'elapsed' && metric !== 'bounces'" class="flow-group" data-cy="flow-group">
        <span>{{ $t('stats.flow.group') }}</span>
        <b-select v-model="opts.team" size="is-small" data-cy="flow-opt-team">
          <option :value="true">{{ $t('stats.flow.teamSame') }}</option>
          <option :value="false">{{ $t('stats.flow.teamAll') }}</option>
        </b-select>
        <b-select v-model="opts.ratio" size="is-small" data-cy="flow-opt-ratio">
          <option v-for="r in ratios" :key="r" :value="r">{{ $t('stats.flow.ratio', { p: Math.round(r * 100) }) }}</option>
        </b-select>
        <b-select v-model="opts.months" size="is-small" data-cy="flow-opt-months">
          <option v-for="m in months" :key="m" :value="m">{{ $t('stats.flow.months', { n: m }) }}</option>
        </b-select>
        <b-checkbox v-model="excludeFollowups" size="is-small" data-cy="flow-opt-followups">
          {{ $t('stats.flow.excludeFollowups') }}
        </b-checkbox>
        <span class="flow-count" data-cy="flow-group-n">
          → <b>{{ $t('stats.flow.groupCount', { n: figures.group.n }) }}</b>
          <template v-if="figures.group.n">· {{ $t('stats.flow.groupSent', { min: n(flows[0].groupSentMin), max: n(flows[0].groupSentMax) }) }}</template>
          <a v-if="figures.group.n" href="#" class="ml-2" data-cy="flow-list-toggle" @click.prevent="showList = !showList">
            {{ showList ? $t('stats.flow.groupListHide') : $t('stats.flow.groupList') }}
          </a>
        </span>
      </div>
      <ul v-if="showList && single && view === 'elapsed' && flows[0].group.length" class="flow-list" data-cy="flow-list">
        <li v-for="g in flows[0].group" :key="g.id">
          <a :href="analyticsHref(g.id)" target="_blank" rel="noopener noreferrer">#{{ g.id }} {{ g.name }}</a>
          <span class="st-note"> · {{ $t('stats.flow.groupListSent', { n: n(g.sent) }) }}</span>
        </li>
      </ul>
      <p v-if="single && view === 'elapsed' && metric !== 'bounces' && figures.group.kind === 'short'" class="flow-box" data-cy="flow-short">
        {{ $t('stats.flow.short', { n: figures.group.n, min: groupMin, sent: n(groupSentMin) }) }}
      </p>
      <p v-else-if="single && view === 'elapsed' && metric !== 'bounces' && figures.group.kind === 'line'" class="flow-banner" data-cy="flow-line">
        {{ $t('stats.flow.line', { n: figures.group.n, band: bandMin }) }}
      </p>

      <div class="flow-canvas" data-cy="flow-canvas">
        <b-loading :active="loading" :is-full-page="false" />
        <canvas ref="canvas" />
      </div>
      <div v-if="view === 'elapsed'" class="flow-legend">
        <template v-if="single">
          <span><i class="sw self" /> {{ $t('stats.flow.self') }}</span>
          <template v-if="figures.group.kind !== 'short' && metric !== 'bounces'">
            <span><i class="sw median" /> {{ $t('stats.flow.medianLine') }}</span>
            <span v-if="figures.group.kind === 'band'"><i class="sw band" /> {{ $t('stats.flow.band') }}</span>
          </template>
        </template>
        <span v-for="(c, i) in campaigns" v-else :key="c.id"><i class="sw" :style="{ background: lineColor(i) }" /> {{ c.name }}</span>
      </div>
      <p v-if="single || view === 'daily'" class="st-note mt-2" data-cy="flow-note">{{ view === 'daily' ? $t('stats.flow.dailyNote') : $t('stats.flow.note') }}</p>
    </template>
  </div>
</template>

<script>
import Chart from 'chart.js/auto';
import { colors } from '../constants';
import { FLOW, MIN } from '../stats-definitions';
import {
  changeText, flowDays, flowFigures, fmt, pctText,
} from '../stats';

const METRICS = ['views', 'clicks', 'bounces'];
const KIND = { views: 'open', clicks: 'click', bounces: 'bounce' };
const LINES = [colors.primary, '#d9480f', '#2b8a3e', '#7048e8', '#e8590c'];
const TICKS = [0, 6, 12, 24, 48, 72];
const NARROW_TICKS = [0, 24, 48, 72];
const BAND = 'rgba(0, 85, 212, 0.13)';

export default {
  name: 'CampaignFlow',

  props: {
    // The picked campaigns ({ id, name }). One gets a comparison group, more are laid over each other.
    campaigns: { type: Array, default: () => [] },
    // The picked dates: they limit the daily view only (the hours are counted from the send).
    from: { type: Date, default: null },
    to: { type: Date, default: null },
  },

  data() {
    return {
      metrics: METRICS,
      metric: 'views',
      view: 'elapsed',
      opts: { ...FLOW.defaults },
      ratios: FLOW.ratios,
      months: FLOW.months,
      showList: false,
      flows: [],
      loading: false,
      failed: false,
      groupMin: MIN.groupCampaigns,
      groupSentMin: MIN.groupSent,
      bandMin: FLOW.bandMin,
      token: 0,
    };
  },

  computed: {
    single() {
      return this.campaigns.length === 1;
    },

    // The follow-ups are in the group unless left out (the default).
    excludeFollowups: {
      get() { return !this.opts.followups; },
      set(v) { this.opts.followups = !v; },
    },

    rateName() {
      return this.$t(`stats.flow.rate.${this.metric}`);
    },

    stateMessage() {
      const f = this.flows[0];
      if (!this.single || !f || f.state === 'ok') return '';
      if (f.state === 'small') return this.$t('stats.flow.small', { min: MIN.campaignSent });
      return this.$t(`stats.flow.${f.state}`);
    },

    figures() {
      const f = this.flows[0];
      if (!f || !this.single) {
        return {
          group: { kind: 'short', n: 0 }, day: null, all: null, firstDay: null,
        };
      }
      return flowFigures(f, KIND[this.metric]);
    },

    request() {
      return [this.campaigns.map((c) => c.id).join(','), this.metric, this.view, JSON.stringify(this.opts),
        this.view === 'daily' && this.from ? this.from.getTime() : '', this.view === 'daily' && this.to ? this.to.getTime() : ''].join('|');
    },
  },

  watch: {
    request: { handler: 'load', immediate: true },
    metric() { this.showList = false; },
  },

  beforeDestroy() {
    this.destroy();
  },

  methods: {
    n: fmt,
    pctText,
    lineColor(i) { return LINES[i % LINES.length]; },

    analyticsHref(id) {
      return this.$router.resolve({ name: 'campaignAnalytics', query: { id } }).href;
    },

    figureText(fig) {
      return fig ? pctText(fig.value, 1) : '—';
    },

    figureNote(fig) {
      if (!fig || this.metric === 'bounces') return '';
      if (fig.median === null) return this.$t('stats.flow.noGroup');
      return `${changeText(fig.cmp, (k, p) => this.$t(k, p))} · ${this.$t('stats.flow.median', { value: pctText(fig.median, 1) })}`;
    },

    async load() {
      if (!this.campaigns.length || (this.view === 'daily' && !this.single)) {
        this.flows = [];
        this.failed = false;
        this.destroy();
        return;
      }
      this.token += 1;
      const { token } = this;
      this.loading = true;
      this.failed = false;
      const base = { type: this.metric };
      const query = this.view === 'daily'
        ? {
          ...base, view: 'daily', from: this.from || undefined, to: this.to || undefined,
        }
        : {
          ...base,
          group: this.single ? undefined : 0,
          team: this.opts.team ? 1 : 0,
          ratio: this.opts.ratio,
          months: this.opts.months,
          followups: this.opts.followups ? 1 : 0,
        };
      try {
        const flows = await Promise.all(this.campaigns.map((c) => this.$api.getStatsFlow(c.id, query)));
        if (token !== this.token) return;
        this.flows = flows;
      } catch (e) {
        if (token !== this.token) return;
        this.flows = [];
        this.failed = true;
      } finally {
        if (token === this.token) this.loading = false;
      }
      this.$nextTick(this.draw);
    },

    destroy() {
      if (this.chart) {
        this.chart.destroy();
        this.chart = null;
      }
    },

    tickLabel(v) {
      if (v === 0) return this.$t('stats.flow.send');
      return v >= 24 ? this.$t('stats.flow.days', { n: v / 24 }) : this.$t('stats.flow.hours', { n: v });
    },

    draw() {
      this.destroy();
      const ctx = this.$refs.canvas;
      if (!ctx || !this.flows.length || this.stateMessage || this.failed) return;
      this.chart = new Chart(ctx, this.view === 'daily' ? this.dailyConfig() : this.elapsedConfig());
    },

    elapsedConfig() {
      const xy = (f, key) => f.points.map((p) => ({ x: p.h, y: p[key] }));
      const mark = (c) => (c.raw && [24, FLOW.hours].includes(c.raw.x) ? 4 : 0);
      const datasets = [];
      const { group } = this.figures;
      if (this.single && this.metric !== 'bounces' && group.kind !== 'short') {
        const f = this.flows[0];
        if (group.kind === 'band') {
          datasets.push({
            key: 'p25', label: 'p25', data: xy(f, 'p25'), borderWidth: 0, pointRadius: 0, pointHoverRadius: 0, fill: false,
          });
          datasets.push({
            key: 'band', label: this.$t('stats.flow.band'), data: xy(f, 'p75'), borderWidth: 0, pointRadius: 0, pointHoverRadius: 0, fill: '-1', backgroundColor: BAND,
          });
        }
        datasets.push({
          key: 'median', label: this.$t('stats.flow.medianLine'), data: xy(f, 'p50'), borderColor: '#6b7280', borderWidth: 2, borderDash: [6, 5], pointRadius: 0, pointHoverRadius: 3, fill: false,
        });
      }
      this.flows.forEach((f, i) => {
        datasets.push({
          key: 'target',
          label: this.single ? this.$t('stats.flow.self') : this.campaigns[i].name,
          data: xy(f, 'target'),
          borderColor: this.lineColor(i),
          backgroundColor: '#fff',
          borderWidth: 3,
          pointRadius: mark,
          pointBorderWidth: 2,
          pointHoverRadius: 4,
          fill: false,
          spanGaps: false,
        });
      });
      const band = datasets.find((d) => d.key === 'p25');
      return {
        type: 'line',
        data: { datasets },
        options: {
          responsive: true,
          maintainAspectRatio: false,
          interaction: { intersect: false, mode: 'index' },
          animation: false,
          plugins: {
            legend: { display: false },
            tooltip: {
              backgroundColor: '#fff',
              borderColor: '#ddd',
              borderWidth: 1,
              titleColor: '#666',
              bodyColor: '#444',
              padding: 10,
              filter: (item) => item.dataset.key !== 'p25',
              callbacks: {
                title: (items) => this.$t('stats.flow.afterSend', { h: items[0].raw.x }),
                label: (item) => {
                  if (item.dataset.key === 'band') {
                    const lo = band.data[item.dataIndex].y;
                    return `${item.dataset.label}: ${lo.toFixed(1)}~${item.raw.y.toFixed(1)}%`;
                  }
                  return `${item.dataset.label}: ${item.raw.y === null ? '—' : item.raw.y.toFixed(this.metric === 'bounces' ? 2 : 1)}%`;
                },
              },
            },
          },
          scales: {
            x: {
              type: 'linear',
              min: 0,
              max: FLOW.hours,
              grid: { display: false },
              // A narrow chart keeps the day marks only: 6 and 12 hours would run into each other.
              afterBuildTicks: (axis) => { axis.ticks = (axis.chart.width < 560 ? NARROW_TICKS : TICKS).map((value) => ({ value })); }, // eslint-disable-line no-param-reassign
              ticks: { callback: (v) => this.tickLabel(v) },
            },
            y: {
              beginAtZero: true,
              grid: { color: '#eceff3' },
              ticks: { callback: (v) => `${v}%` },
            },
          },
        },
      };
    },

    dailyConfig() {
      const rows = flowDays(this.flows[0].daily || []);
      const label = {
        id: 'flowCounts',
        afterDatasetsDraw: (chart) => {
          const { ctx } = chart;
          ctx.save();
          ctx.fillStyle = '#111827';
          ctx.font = '600 12px sans-serif';
          ctx.textAlign = 'center';
          chart.getDatasetMeta(0).data.forEach((bar, i) => ctx.fillText(fmt(rows[i].count), bar.x, bar.y - 6));
          ctx.restore();
        },
      };
      return {
        type: 'bar',
        data: { labels: rows.map((r) => r.day.slice(5).replace('-', '/')), datasets: [{ data: rows.map((r) => r.count), backgroundColor: colors.primary, maxBarThickness: 64 }] },
        plugins: [label],
        options: {
          responsive: true,
          maintainAspectRatio: false,
          animation: false,
          layout: { padding: { top: 20 } },
          plugins: {
            legend: { display: false },
            tooltip: {
              backgroundColor: '#fff',
              borderColor: '#ddd',
              borderWidth: 1,
              titleColor: '#666',
              bodyColor: '#444',
              padding: 10,
              callbacks: {
                label: (item) => this.$t('stats.flow.dailyShare', { n: fmt(rows[item.dataIndex].count), share: pctText(rows[item.dataIndex].share, 0) }),
              },
            },
          },
          scales: { x: { grid: { display: false } }, y: { beginAtZero: true, grid: { color: '#eceff3' }, ticks: { precision: 0 } } },
        },
      };
    },
  },
};
</script>

<style scoped>
.flow { margin-top: 1.5rem; margin-bottom: 2rem; }
.flow-head { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; margin-bottom: 12px; }
.flow-head h4 { margin: 0 !important; font-size: 18px; font-weight: 700; }
.flow-right { margin-left: auto; }
.flow-figures { margin-top: 4px; }
.flow-group { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin: 12px 0 6px; font-size: 13px; color: #4b5563; }
.flow-list { font-size: 13px; margin: 0 0 8px 18px; list-style: disc; columns: 2; }
.flow-box { border: 1px dashed #b8c0cc; background: #f7f8fa; border-radius: 8px; padding: 18px 20px; color: #374151; margin: 8px 0; }
.flow-banner { background: #fff7e6; border: 1px solid #f1d49b; color: #7a4b00; border-radius: 8px; padding: 8px 12px; font-size: 13px; margin: 8px 0; }
.flow-canvas { position: relative; height: 330px; margin-top: 8px; }
.flow-legend { display: flex; gap: 16px; flex-wrap: wrap; font-size: 12px; color: #4b5563; margin-top: 6px; }
.flow-legend .sw { display: inline-block; width: 18px; height: 3px; vertical-align: middle; margin-right: 4px; background: #0055d4; }
.flow-legend .sw.median { background: repeating-linear-gradient(90deg, #6b7280 0 6px, transparent 6px 10px); }
.flow-legend .sw.band { height: 10px; background: rgba(0, 85, 212, 0.13); }
</style>
