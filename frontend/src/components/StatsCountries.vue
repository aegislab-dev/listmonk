<template>
  <div class="st-card st-co" data-cy="countries-card">
    <h2>
      {{ $t('stats.countries.title') }}
      <small v-if="data && data.computedAt" data-cy="countries-asof">{{ $t('stats.countries.asOf', { at: asOf }) }}</small>
    </h2>

    <div class="st-co-scope">
      <label for="countries-scope" class="st-note">{{ $t('stats.countries.scope') }}</label>
      <b-select id="countries-scope" v-model="scope" size="is-small" :disabled="!choicesLoaded || noChoices" data-cy="countries-scope">
        <option v-if="overall" value="all">{{ $t('stats.countries.scopeAll') }}</option>
        <option v-for="l in activeLists" :key="l.id" :value="l.id">{{ listLabel(l) }}</option>
        <optgroup v-if="archivedLists.length" :label="$t('stats.countries.archived')">
          <option v-for="l in archivedLists" :key="l.id" :value="l.id">{{ listLabel(l) }}</option>
        </optgroup>
      </b-select>
      <span v-if="data && !failure" class="st-note" data-cy="countries-total">
        {{ $t('stats.countries.totalLine', { n: fmt(data.total), countries: countryCount }) }}
      </span>
    </div>

    <div v-if="data && !failure" class="st-co-basis" data-cy="countries-basis">{{ basisText }}</div>

    <div v-if="noChoices" class="px-4 py-3 st-note" data-cy="countries-nolists">{{ $t('stats.countries.noLists') }}</div>
    <div v-else-if="failure" class="st-co-fail" data-cy="countries-failed">
      {{ $t(`stats.countries.fail.${failure}`) }}
      <button v-if="failure !== 'missing'" type="button" class="button is-small is-outlined ml-2" data-cy="countries-retry" @click="reload">{{ $t('stats.countries.retry') }}</button>
    </div>
    <div v-else-if="loading && !data" class="px-4 py-3 st-note" data-cy="countries-loading">{{ $t('stats.countries.loading') }}</div>
    <template v-else-if="data">
      <div v-if="!rows.length" class="px-4 py-3 st-note" data-cy="countries-empty">{{ $t('stats.countries.empty') }}</div>
      <div v-else class="st-co-wrap" :class="{ busy: loading }">
        <table class="st-table st-fit st-co-table" data-cy="countries-table">
          <thead>
            <tr>
              <th>{{ $t('stats.countries.country') }}</th>
              <th>{{ $t('stats.countries.count') }}</th>
              <th>{{ $t('stats.countries.share') }}</th>
              <th class="bar" />
              <th v-for="s in statusCols" :key="s" class="stat">{{ $t(`stats.countries.status.${s}`) }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in shown" :key="r.key" :class="{ mute: r.special }" :data-cy="`country-${r.key || 'none'}`">
              <td>
                <template v-if="r.special">{{ r.label }}</template>
                <template v-else>
                  <b class="code">{{ r.key }}</b> {{ r.label }}
                  <span v-if="r.unknown" class="st-tag dash">{{ $t('stats.countries.unregistered') }}</span>
                </template>
              </td>
              <td><b>{{ fmt(r.total) }}</b></td>
              <td class="st-note">{{ r.share }}</td>
              <td class="bar"><span class="tr"><span class="fl" :class="{ best: !r.special }" :style="{ width: r.width }" /></span></td>
              <td v-for="s in statusCols" :key="s" class="stat">{{ fmt((r.byStatus || {})[s] || 0) }}</td>
            </tr>
            <tr class="tot" data-cy="countries-sum">
              <td>{{ $t('stats.countries.sum') }}</td>
              <td>{{ fmt(data.total) }}</td>
              <td class="st-note">100%</td>
              <td class="bar" />
              <td v-for="s in statusCols" :key="s" class="stat">{{ fmt((data.byStatus || {})[s] || 0) }}</td>
            </tr>
          </tbody>
        </table>
        <div v-if="hiddenCount > 0 || expanded" class="px-4 py-2">
          <a href="#" class="is-size-7" data-cy="countries-more" @click.prevent="expanded = !expanded">
            {{ expanded ? $t('stats.countries.fold') : $t('stats.countries.more', { n: hiddenCount }) }}
          </a>
        </div>
      </div>
      <div class="foot" data-cy="countries-foot">{{ $t('stats.countries.foot') }}</div>
    </template>
  </div>
</template>

<script>
import { COUNTRIES } from '../lib/countries';
import { fmt, formatKST } from '../stats';

const VISIBLE = 10;
const NAMES = new Map(COUNTRIES.map(([code, en, ...rest]) => [code, { en, ko: rest[rest.length - 1] }]));

// Subscribers per country (LST-99), for everybody or for one list. One request at a time is
// shown: a slower answer of an earlier choice is dropped (requestID), as on the dashboard.
export default {
  name: 'StatsCountries',
  data() {
    return {
      overall: false,
      lists: [],
      choicesLoaded: false,
      choicesFailed: false,
      scope: null,
      data: null,
      loading: false,
      failure: '',
      expanded: false,
      requestID: 0,
    };
  },
  computed: {
    activeLists() { return this.lists.filter((l) => l.status !== 'archived'); },
    archivedLists() { return this.lists.filter((l) => l.status === 'archived'); },
    noChoices() { return this.choicesLoaded && !this.overall && !this.lists.length; },
    asOf() {
      if (!this.data || !this.data.computedAt) return '';
      return formatKST(this.data.computedAt, this.$i18n.locale);
    },
    statusCols() {
      if (!this.data || this.data.basis === 'dynamic_members') return [];
      return this.data.basis === 'subscription_status' ? ['confirmed', 'unconfirmed', 'unsubscribed'] : ['enabled', 'disabled', 'blocklisted'];
    },
    basisText() {
      const key = { subscriber_status: 'basisSubscribers', subscription_status: 'basisSubscriptions', dynamic_members: 'basisDynamic' }[this.data.basis];
      return this.$t(`stats.countries.${key}`);
    },
    countryCount() { return this.data ? this.data.rows.filter((r) => r.key && r.key !== '__invalid__').length : 0; },
    allRows() {
      const max = Math.max(1, ...this.data.rows.map((r) => r.total));
      const sum = this.data.total || 1;
      return this.data.rows.map((r) => {
        const special = r.key === '' || r.key === '__invalid__';
        const names = NAMES.get(r.key);
        let label = '';
        if (r.key === '') label = this.$t('stats.countries.unspecified');
        else if (r.key === '__invalid__') label = this.$t('stats.countries.invalid');
        else if (names) label = this.$i18n.locale === 'ko' ? names.ko : names.en;
        return {
          ...r,
          special,
          label,
          unknown: !special && !names,
          width: `${Math.max(1, (r.total / max) * 100)}%`,
          share: this.shareText(r.total / sum),
        };
      });
    },
    rows() { return this.data ? this.allRows : []; },
    shown() { return this.expanded ? this.rows : this.rows.slice(0, VISIBLE); },
    hiddenCount() { return Math.max(0, this.rows.length - VISIBLE); },
  },
  watch: {
    scope(v, old) {
      // '' is "no scope" after a list is gone: nothing is asked for it, the answer would be everybody's.
      if (old !== null && v !== old && v !== '' && v != null) this.load();
    },
  },
  methods: {
    fmt,
    shareText(v) {
      if (v > 0 && v < 0.0001) return '<0.01%';
      return `${(v * 100).toFixed(v < 0.001 ? 2 : 1)}%`;
    },
    listLabel(l) { return l.dynamic ? `${l.name} · ${this.$t('stats.countries.dynamic')}` : l.name; },
    reload() { if (this.choicesFailed || !this.choicesLoaded) this.loadChoices(); else this.load(); },
    // The scope the choices offer: everybody (when allowed) or a list that is still there.
    inChoices(scope) {
      return (scope === 'all' && this.overall) || this.lists.some((l) => l.id === scope);
    },
    loadChoices(afterMissing = false) {
      if (!afterMissing) this.failure = '';
      // The scope that was answered with "gone". The choices come later: if the person picked
      // something else meanwhile, that pick is theirs and stays.
      const missing = this.scope;
      this.$api.getDashboardCountryLists().then((res) => {
        this.overall = !!res.overall;
        this.lists = res.lists || [];
        this.choicesLoaded = true;
        this.choicesFailed = false;
        const keep = this.inChoices(this.scope);
        if (afterMissing) {
          // The list is gone: say so, and let the person pick another from the new choices.
          if (this.scope === missing && !keep) this.scope = '';
          return;
        }
        if (!keep) {
          this.scope = this.overall ? 'all' : (this.lists[0] || {}).id;
        }
        if (this.scope == null) return;
        this.load();
      }).catch(() => {
        this.choicesFailed = true;
        this.failure = 'error';
      });
    },
    load() {
      if (this.scope === '' || this.scope == null) return;
      this.requestID += 1;
      const { requestID } = this;
      this.loading = true;
      this.failure = '';
      this.expanded = false;
      // The numbers of the earlier scope are not shown under the name of this one while it loads.
      this.data = null;
      const params = this.scope === 'all' ? {} : { list_id: this.scope };
      this.$api.getDashboardCountries(params).then((res) => {
        if (requestID !== this.requestID) return;
        this.data = res;
      }).catch((e) => {
        if (requestID !== this.requestID) return;
        const status = e && e.response ? e.response.status : 0;
        this.data = null;
        this.failure = { 503: 'busy', 404: 'missing' }[status] || 'error';
        // A list that is gone is dropped from the choices: ask again.
        if (status === 404) this.loadChoices(true);
      }).finally(() => { if (requestID === this.requestID) this.loading = false; });
    },
  },
  mounted() {
    this.loadChoices();
  },
};
</script>
