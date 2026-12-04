<template>
  <div class="dynamic-filter" data-cy="dynamic-filter">
    <p class="dynamic-help">{{ $t('lists.dynamic.help') }}</p>
    <b-field :label="$t('lists.dynamic.base')" :message="$t('lists.dynamic.baseHelp')">
      <b-select v-model="form.base.type" expanded data-cy="dynamic-base">
        <option v-if="$can('lists:get_all')" value="all">{{ $t('lists.dynamic.baseAll') }}</option>
        <option value="lists">{{ $t('lists.dynamic.baseLists') }}</option>
      </b-select>
    </b-field>
    <list-selector v-if="form.base.type === 'lists'" data-cy="dynamic-base-lists" :max-height="200" :label="$t('lists.dynamic.baseLists')"
      :placeholder="$t('lists.dynamic.selectBase')" :all="ordinaryLists" :selected="selectedBase"
      @input="setBase" />
    <div class="dynamic-exclude" data-cy="dynamic-exclude">
      <list-selector :label="$t('lists.dynamic.excludeLists')" :placeholder="$t('lists.dynamic.selectExclude')"
        :message="$t('lists.dynamic.excludeHelp')" :max-height="200" :all="ordinaryLists" :selected="selectedExclude" @input="setExclude" />
      <div v-if="canMakeExclude" class="exclude-links">
        <b-button size="is-small" data-cy="exclude-new" @click="openNew('create')">{{ $t('lists.dynamic.excludeNew') }}</b-button>
        <b-button v-if="$can('subscribers:import')" size="is-small" data-cy="exclude-import" @click="importClick">
          {{ madeList ? $t('lists.dynamic.excludeImportMade') : $t('lists.dynamic.excludeImport') }}
        </b-button>
      </div>
      <div v-if="newOpen" class="exclude-new" data-cy="exclude-new-form">
        <p class="label">{{ $t('lists.dynamic.excludeNewTitle') }}</p>
        <div class="exclude-new-row">
          <b-field :label="$t('lists.dynamic.excludeNewName')" :type="newError ? 'is-danger' : ''" :message="newError">
            <b-input v-model="newName" maxlength="200" :has-counter="false" ref="newName" data-cy="exclude-new-name"
              @keydown.native.enter.prevent="makeList(false)" />
          </b-field>
          <b-tag type="is-info is-light" class="exclude-fixed">{{ $t('lists.dynamic.excludeNewFixed') }}</b-tag>
        </div>
        <b-field v-if="showNewTeam" :label="$t('teams.field')" data-cy="exclude-new-team-field">
          <b-select v-if="isAdmin" v-model="newTeam" expanded :placeholder="$t('teams.choose')" required data-cy="exclude-new-team">
            <option v-for="t in adminTeams" :key="t.tag" :value="t.tag">{{ t.name }}</option>
            <option :value="NO_TEAM">{{ $t('teams.noTeamChoice') }}</option>
          </b-select>
          <b-tag v-else type="is-info is-light" data-cy="exclude-new-team-fixed">
            <b-icon icon="account-multiple" size="is-small" /> {{ myTeamName }}
          </b-tag>
        </b-field>
        <p class="help">{{ $t('lists.dynamic.excludeNewHelp') }}</p>
        <div class="exclude-new-buttons">
          <b-button size="is-small" type="is-primary" :loading="making" data-cy="exclude-new-create" @click="makeList(false)">
            {{ $t('lists.dynamic.excludeNewCreate') }}
          </b-button>
          <b-button v-if="$can('subscribers:import')" size="is-small" :loading="making" data-cy="exclude-new-import"
            @click="makeList(true)">
            {{ $t('lists.dynamic.excludeNewImport') }}
          </b-button>
          <b-button size="is-small" type="is-text" data-cy="exclude-new-cancel" @click="newOpen = false">
            {{ $t('lists.dynamic.excludeNewCancel') }}
          </b-button>
        </div>
      </div>
      <div v-if="madeList" class="exclude-made" data-cy="exclude-made">
        {{ $t('lists.dynamic.excludeMade', { name: madeList.name, num: $utils.formatNumber(madeList.subscriberCount || 0) }) }}
        <div class="exclude-new-buttons">
          <b-button v-if="$can('subscribers:import')" size="is-small" type="is-primary" data-cy="exclude-made-import"
            @click="openImport(madeList.id)">
            {{ $t('lists.dynamic.excludeImportMade') }}
          </b-button>
          <b-button size="is-small" :loading="counting" data-cy="exclude-recount" @click="recount">
            {{ $t('lists.dynamic.excludeRecount') }}
          </b-button>
        </div>
        <p class="help">{{ $t('lists.dynamic.excludeMadeHelp') }}</p>
      </div>
    </div>
    <b-field v-if="form.conditions.length" :label="$t('lists.dynamic.match')">
      <b-select v-model="form.match" expanded data-cy="dynamic-match">
        <option value="all">{{ $t('lists.dynamic.matchAll') }}</option>
        <option value="any">{{ $t('lists.dynamic.matchAny') }}</option>
      </b-select>
    </b-field>
    <div v-for="(condition, index) in form.conditions" :key="rowKeys[index]" class="dynamic-condition"
      :data-cy="`dynamic-condition-${index}`">
      <span class="condition-number">{{ index + 1 }}</span>
      <b-field :label="$t('lists.dynamic.key')">
        <b-autocomplete v-model="condition.key" :data="keyOptions(condition.key)" maxlength="64"
          :placeholder="$t('lists.dynamic.keyPlaceholder')" :open-on-focus="true" :keep-first="false"
          @select="key => selectKey(index, key)" :data-cy="`dynamic-key-${index}`">
          <template #default="props">
            <span class="key-option">
              <span>{{ props.option }}</span>
              <span v-if="standardLabel(props.option)" class="key-option-std">{{ standardLabel(props.option) }} · {{ $t('lists.dynamic.standardTag') }}</span>
            </span>
          </template>
        </b-autocomplete>
      </b-field>
      <b-field :label="$t('lists.dynamic.operator')">
        <b-select v-model="condition.op" expanded :data-cy="`dynamic-op-${index}`" @input="changeOp(index)">
          <optgroup :label="$t('lists.dynamic.opsText')">
            <option v-for="op in textOps" :key="op" :value="op">{{ $t(`lists.dynamic.ops.${op}`) }}</option>
          </optgroup>
          <optgroup :label="$t('lists.dynamic.opsNumber')">
            <option v-for="op in numberOps" :key="op" :value="op">{{ $t(`lists.dynamic.ops.${op}`) }}</option>
          </optgroup>
        </b-select>
      </b-field>
      <div v-if="isNumberOp(condition.op)" class="condition-value" role="group" :aria-label="$t('lists.dynamic.value')">
        <span class="label" aria-hidden="true">{{ $t('lists.dynamic.value') }}</span>
        <div class="number-values">
          <div v-for="field in numberFields(condition.op)" :key="field" class="number-value">
            <div class="number-input">
              <b-input v-model="condition[field]" inputmode="decimal" autocomplete="off" maxlength="64"
                :has-counter="false" :custom-class="numberError(index, field) ? 'is-danger' : ''"
                :placeholder="$t('lists.dynamic.numberPlaceholder')"
                :aria-label="$t(`lists.dynamic.numberLabel.${condition.op === 'between' ? field : 'single'}`)"
                @blur="blurNumber(index, field)" :data-cy="`dynamic-${field}-${index}`" />
              <span v-if="condition.op === 'between'" class="number-suffix" aria-hidden="true">
                {{ $t(`lists.dynamic.range.${field}`) }}
              </span>
            </div>
            <p v-if="numberError(index, field)" class="help is-danger" role="alert"
              :data-cy="`dynamic-${field}-error-${index}`">
              {{ numberError(index, field) }}
            </p>
            <p v-else-if="numberHint(condition[field])" class="help number-hint"
              :data-cy="`dynamic-${field}-hint-${index}`">
              {{ numberHint(condition[field]) }}
            </p>
          </div>
        </div>
      </div>
      <b-field v-else :label="$t('lists.dynamic.value')" :addons="false">
        <b-input v-if="condition.op !== 'empty'" v-model="condition.value" maxlength="200"
          :placeholder="$t('lists.dynamic.valuePlaceholder')" :data-cy="`dynamic-value-${index}`" />
        <span v-else class="empty-value">{{ $t('lists.dynamic.noValue') }}</span>
        <p v-if="countryHint(condition)" class="help country-hint" :data-cy="`dynamic-country-hint-${index}`">
          {{ $t('lists.dynamic.countryHint') }}
          <button v-if="countryHint(condition).code" type="button" class="country-use" :data-cy="`dynamic-country-use-${index}`"
            @click="condition.value = countryHint(condition).code">
            {{ $t('lists.dynamic.countryUse', { code: countryHint(condition).code }) }}
          </button>
          <template v-else>{{ $t('lists.dynamic.countryExample') }}</template>
        </p>
      </b-field>
      <b-button type="is-text" icon-left="trash-can-outline" class="condition-remove"
        :aria-label="$t('lists.dynamic.removeCondition', { num: index + 1 })"
        :disabled="form.conditions.length === 1 && !form.exclude.lists.length" @click="removeCondition(index)" :data-cy="`dynamic-remove-${index}`" />
    </div>
    <p v-if="!form.conditions.length" class="dynamic-info" data-cy="dynamic-no-conditions">{{ $t('lists.dynamic.noConditions') }}</p>
    <div class="dynamic-buttons">
      <b-button icon-left="plus" :disabled="form.conditions.length >= 20" @click="addCondition" data-cy="dynamic-add">
        {{ $t('lists.dynamic.addCondition') }}
      </b-button>
      <b-button type="is-text" size="is-small" @click="loadKeys" :loading="sampling">
        {{ $t('lists.dynamic.refreshKeys') }}
      </b-button>
    </div>
    <p class="help">{{ $t('lists.dynamic.sampleHelp') }}</p>
    <p v-if="hasNumberCondition" class="help" data-cy="dynamic-number-help">{{ $t('lists.dynamic.numberHelp') }}</p>
    <div class="dynamic-summary" data-cy="dynamic-summary" aria-live="polite">
      <strong>{{ $t('lists.dynamic.summaryLabel') }}</strong>
      <p v-if="summary">{{ summary }}</p>
      <p v-else class="has-text-grey">{{ $t('lists.dynamic.summaryEmpty') }}</p>
    </div>
    <div class="pick-box" data-cy="pick-box">
      <span class="pick-title">{{ $t('lists.dynamic.pick.title') }}</span>
      <div class="pick-opt">
        <label class="radio">
          <input v-model="form.pick.on" type="radio" :value="false" data-cy="pick-off" />
          {{ $t('lists.dynamic.pick.off') }}
          <span class="has-text-grey">— {{ $t('lists.dynamic.pick.offHelp') }}</span>
        </label>
      </div>
      <div class="pick-opt pick-row">
        <label class="radio">
          <input v-model="form.pick.on" type="radio" :value="true" data-cy="pick-on" />
          {{ $t('lists.dynamic.pick.on') }}
        </label>
        <input v-model.number="form.pick.n" class="input pick-n" type="number" min="1" :max="pickMax" step="1"
          :disabled="!form.pick.on" :aria-label="$t('lists.dynamic.pick.n')" data-cy="pick-n" />
        <span>{{ $t('lists.dynamic.pick.unit') }}</span>
      </div>
      <p v-if="form.pick.on" class="help pick-help">{{ $t('lists.dynamic.pick.onHelp') }}</p>
      <div v-if="form.pick.on" class="pick-keep" data-cy="pick-keep">
        <strong>{{ $t('lists.dynamic.pick.keepTitle') }}</strong>
        <ul>
          <li v-for="i in 4" :key="i"><strong>{{ $t(`lists.dynamic.pick.keep${i}Strong`) }}</strong> {{ $t(`lists.dynamic.pick.keep${i}`) }}</li>
        </ul>
      </div>
      <div v-if="pickUnchanged" class="pick-state" data-cy="pick-state">
        <strong>{{ $t('lists.dynamic.pick.stateTitle') }}</strong>
        · {{ $t('lists.dynamic.pick.stateMeta', { at: pickAt, n: $utils.formatNumber(savedPick.n) }) }}
        <div class="pick-nums">
          <div><strong>{{ $utils.formatNumber(savedPicked) }}</strong><span>{{ $t('lists.dynamic.pick.statePicked') }}</span></div>
          <div>
            <strong data-cy="pick-state-current">{{ pickState ? $utils.formatNumber(pickState.current) : '…' }}</strong>
            <span>{{ $t('lists.dynamic.pick.stateCurrent') }}</span>
          </div>
          <div v-if="pickState && savedPicked > pickState.current">
            <strong>{{ $utils.formatNumber(savedPicked - pickState.current) }}</strong>
            <span>{{ $t('lists.dynamic.pick.stateRemoved') }}</span>
          </div>
        </div>
        <b-button size="is-small" :loading="counting" data-cy="pick-redraw-state" @click="redraw">↻ {{ $t('lists.dynamic.pick.redraw') }}</b-button>
        <span class="pick-state-help">{{ $t('lists.dynamic.pick.redrawHelp') }}</span>
      </div>
      <div v-if="pickWarn" class="pick-warn" data-cy="pick-redraw-warn">
        <strong>{{ $t(pickRuleChanged ? 'lists.dynamic.pick.warnTitle' : 'lists.dynamic.pick.warnRedrawTitle') }}</strong>
        {{ $t('lists.dynamic.pick.warn', { picked: $utils.formatNumber(savedPicked) }) }}
      </div>
      <div v-if="savedPick && !form.pick.on" class="pick-warn" data-cy="pick-off-warn">{{ $t('lists.dynamic.pick.offWarn') }}</div>
      <div v-if="pickChanged" class="pick-err" role="alert" data-cy="pick-changed">{{ changedText }}</div>
    </div>
    <div class="dynamic-preview" aria-live="polite">
      <b-button @click="preview()" :loading="counting" data-cy="dynamic-preview">{{ $t('lists.dynamic.checkCount') }}</b-button>
      <strong v-if="count !== null" data-cy="dynamic-count">{{ countText }}</strong>
      <b-button v-if="count !== null && drawn" size="is-small" data-cy="pick-redraw" @click="redraw">↻ {{ $t('lists.dynamic.pick.redraw') }}</b-button>
      <span v-if="count === null && !(form.pick.on && !pickReady)" class="has-text-grey">{{ $t('lists.dynamic.countHelp') }}</span>
      <span v-if="count === null && form.pick.on && !pickReady" class="pick-need" data-cy="pick-need">{{ $t('lists.dynamic.pick.need') }}</span>
    </div>
    <div v-if="count !== null" class="dynamic-result">
      <p v-if="excludedText" class="excluded" data-cy="dynamic-excluded">{{ excludedText }}</p>
      <p v-if="notNumber > 0" class="not-number" data-cy="dynamic-not-number">
        {{ $t('lists.dynamic.notNumber', { num: $utils.formatNumber(notNumber) }) }}
      </p>
      <p v-if="sample === null" class="help" data-cy="dynamic-sample-denied">{{ $t('lists.dynamic.sampleDenied') }}</p>
      <div v-else-if="sample.length" class="dynamic-sample" data-cy="dynamic-sample">
        <p class="sample-title" data-cy="dynamic-sample-title">{{ sampleTitle }}</p>
        <div class="sample-scroll">
          <table class="table is-narrow is-fullwidth">
            <thead>
              <tr>
                <th>{{ $t('subscribers.email') }}</th>
                <th>{{ $t('globals.fields.name') }}</th>
                <th v-for="key in sampleKeys" :key="key">{{ key }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in sample" :key="row.id">
                <td class="sample-email">{{ row.email }}</td>
                <td>{{ row.name }}</td>
                <td v-for="key in sampleKeys" :key="key" class="sample-attrib" :data-label="key">
                  <span v-if="attribText(row, key) === null" class="has-text-grey">{{ $t('lists.dynamic.sampleNoValue') }}</span>
                  <template v-else>{{ attribText(row, key) }}</template>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <!-- A drawn pick that is shown whole has nothing more to say. -->
        <p v-if="!(form.pick.on && drawn) || count > sample.length" class="sample-more">
          <span v-if="count > sample.length">{{ $t('lists.dynamic.sampleMore', { num: $utils.formatNumber(count - sample.length) }) }} · </span>
          <router-link v-if="isSaved" :to="`/subscribers/lists/${listId}`" data-cy="dynamic-sample-all">
            {{ $t('lists.dynamic.sampleViewAll') }}
          </router-link>
          <span v-else class="has-text-grey">{{ $t('lists.dynamic.sampleSaveHint') }}</span>
        </p>
      </div>
    </div>
    <p v-if="error" role="alert" class="help is-danger" data-cy="dynamic-error">{{ error }}</p>
    <p class="help consent-help">{{ $t('lists.dynamic.unsubscribeHelp') }}</p>
  </div>
</template>

<script>
import { mapState } from 'vuex';
import ListSelector from './ListSelector.vue';
import {
  filterToForm, formatNumberText, formToFilter, isNumberOp, koreanNumberText, NUMBER_OPS, parseNumberText, PICK_MAX, summarizeFilter,
  TEXT_OPS, validateDynamicForm,
} from '../dynamic-list';
import { countryHint, standardByKey, withStandardFirst } from '../lib/standard-attribs';
import {
  NO_TEAM, defaultTeamTag, teamName, teamTags,
} from '../teams';

// The rule without its size limit: a change to it (or to N) makes a new draw.
const ruleKey = (filter) => JSON.stringify({ ...filter, pick: undefined });

export default {
  components: { ListSelector },
  props: {
    value: { type: Object, required: true },
    listId: { type: Number, default: 0 },
    // The pick the saved list has (n, seed, at, matched, picked), null without one.
    savedPick: { type: Object, default: null },
  },
  data() {
    return {
      form: filterToForm(this.value),
      textOps: TEXT_OPS,
      numberOps: NUMBER_OPS,
      // Number inputs the user has left, keyed by row key and field; errors show only for these.
      touched: {},
      notNumber: 0,
      excluded: {},
      // Members shown with the count; null when the user may not read subscribers.
      sample: [],
      sampleKeys: [],
      // The filter as saved, to offer the full member list only while nothing has changed.
      savedFilter: this.listId ? JSON.stringify(formToFilter(filterToForm(this.value))) : '',
      rowKeys: this.value.conditions.map((c, i) => i),
      nextKey: this.value.conditions.length,
      // The shortcut to make a list to exclude: the mini form, the list made last.
      newOpen: false,
      newName: '',
      NO_TEAM,
      // The teams on the lists the user may read, and the team picked for a new exclude list.
      teams: [],
      newTeam: '',
      newError: '',
      making: false,
      madeList: null,
      count: null,
      // The size limit (LST-101): what the last check returned. drawn holds the seed and
      // fingerprint the save sends back; pickState is the saved pick as it stands now.
      drawn: null,
      pickState: null,
      pickMatched: 0,
      pickPicked: 0,
      // A new draw was asked for ("다시 뽑기"); the save then draws again.
      redrawRequested: false,
      // The save was refused because the people matching the rule changed after the check.
      pickChanged: false,
      changedFrom: null,
      pickMax: PICK_MAX,
      // The rule as saved, without its limit: what decides whether the saved pick stays.
      savedRule: this.listId ? ruleKey(formToFilter(filterToForm(this.value))) : '',
      counting: false,
      previewSeq: 0,
      sampling: false,
      error: '',
      keys: [],
      revision: 0,
      sampleRevision: 0,
    };
  },
  computed: {
    ...mapState(['lists', 'serverConfig']),
    // The standard attribute dictionary: its items are offered first, sampled or not.
    standardAttribs() { return this.serverConfig.axm_standard_attribs || []; },
    ordinaryLists() { return (this.lists.results || []).filter((l) => !l.axmFilter); },
    selectedBase() { return this.ordinaryLists.filter((l) => (this.form.base.lists || []).includes(l.id)); },
    selectedExclude() { return this.ordinaryLists.filter((l) => this.form.exclude.lists.includes(l.id)); },
    // The shortcuts make a new standard list, which takes the permission to make lists.
    canMakeExclude() { return this.$canCreateList(); },
    isAdmin() { return this.$can('lists:manage_all'); },
    adminTeams() { return (this.teams || []).filter((t) => t.hasRole); },
    // A new exclude list belongs to a team like any list: a member's own, or one an admin picks
    // (the team of the base list is the likely one).
    showNewTeam() { return this.isAdmin ? this.adminTeams.length > 0 : !!this.$teamTag(); },
    myTeamName() { return teamName(this.$teamTag()); },
    hasNumberCondition() { return this.form.conditions.some((c) => isNumberOp(c.op)); },
    summary() {
      const names = Object.fromEntries(this.ordinaryLists.map((l) => [l.id, l.name]));
      return summarizeFilter(this.form, names, (key, params) => this.$t(key, params), (key) => this.$te(key));
    },
    excludedText() {
      if (this.form.pick.on && this.pickState) {
        const removed = this.pickState.picked - this.pickState.current;
        if (removed <= 0) return '';
        const num = (v) => this.$utils.formatNumber(v);
        const items = [];
        if (this.pickState.blocklisted > 0) items.push(this.$t('lists.dynamic.pick.removedBlock', { num: num(this.pickState.blocklisted) }));
        if (removed > this.pickState.blocklisted) items.push(this.$t('lists.dynamic.pick.removedOther', { num: num(removed - this.pickState.blocklisted) }));
        return this.$t('lists.dynamic.pick.removed', { num: num(removed), items: items.join(' · ') });
      }
      const items = [['unsubscribed', 'excludedUnsubscribed'], ['blocklisted', 'excludedBlocklisted'], ['optedOut', 'excludedOptedOut'],
        ['excludeList', 'excludedExcludeList']]
        .filter(([field]) => this.excluded[field] > 0)
        .map(([field, key]) => this.$t(`lists.dynamic.${key}`, { num: this.$utils.formatNumber(this.excluded[field]) }));
      return items.length ? this.$t('lists.dynamic.excluded', { items: items.join(' · ') }) : '';
    },
    isSaved() { return !!this.savedFilter && this.savedFilter === JSON.stringify(formToFilter(this.form)); },

    // The size limit (LST-101). The saved pick stays while the rule and N are those it was drawn for.
    pickRuleChanged() {
      return !!this.savedPick && (ruleKey(formToFilter(this.form)) !== this.savedRule || Number(this.form.pick.n) !== this.savedPick.n);
    },
    pickUnchanged() { return !!this.savedPick && this.listId > 0 && this.form.pick.on && !this.pickRuleChanged; },
    pickWarn() { return !!this.savedPick && this.form.pick.on && (this.pickRuleChanged || this.redrawRequested); },
    // A pick of nobody is stored without the number (it is zero): read it as zero, not as NaN.
    savedPicked() { return Number(this.savedPick && this.savedPick.picked) || 0; },
    pickAt() { return this.savedPick ? this.$utils.niceDate(this.savedPick.at, true) : ''; },
    // Whether the save may go on: with a limit, a new draw needs a check of the people it picks.
    // A save that stores a draw is allowed only when the latest check is finished and is the one
    // whose seed and fingerprint it sends: not while a check (a new draw, a check after a
    // change) is on its way, and not when it failed.
    pickReady() {
      if (!this.form.pick.on) return true;
      // The saved pick stays as it is: the save carries no draw, so it needs no check.
      if (this.pickUnchanged && !this.redrawRequested) return true;
      if (this.counting || this.count === null) return false;
      return !!this.drawn;
    },
    changedText() {
      if (this.changedFrom === null || this.changedFrom === this.pickMatched) return this.$t('lists.dynamic.pick.changed');
      return this.$t('lists.dynamic.pick.changedCount', {
        from: this.$utils.formatNumber(this.changedFrom), to: this.$utils.formatNumber(this.pickMatched),
      });
    },
    countText() {
      if (this.count === null) return '';
      const num = (v) => this.$utils.formatNumber(v);
      if (this.form.pick.on && this.pickState) {
        return this.$t('lists.dynamic.pick.countState', { picked: num(this.pickState.picked), current: num(this.pickState.current) });
      }
      if (this.form.pick.on && this.drawn) {
        const key = this.pickMatched < Number(this.form.pick.n) ? 'lists.dynamic.pick.countAll' : 'lists.dynamic.pick.countPick';
        return this.$t(key, { matched: num(this.pickMatched), picked: num(this.pickPicked), n: num(this.form.pick.n) });
      }
      return this.$t('lists.dynamic.currentCount', { num: num(this.count) });
    },
    sampleTitle() {
      const shown = (this.sample || []).length;
      if (!this.form.pick.on || !(this.drawn || this.pickState)) return this.$t('lists.dynamic.sampleTitle', { num: shown });
      const num = (v) => this.$utils.formatNumber(v);
      if (this.pickState) {
        return this.$t(this.count > shown ? 'lists.dynamic.pick.sampleNowMore' : 'lists.dynamic.pick.sampleNow', { num: num(this.count), shown });
      }
      const all = this.pickMatched < Number(this.form.pick.n);
      // A draw that replaces the saved one, and the check made again after a refused save, say so.
      let kind = all ? 'All' : 'Random';
      if (!all && this.pickChanged) kind = 'Changed';
      else if (!all && this.savedPick) kind = 'Redraw';
      const key = `lists.dynamic.pick.sample${kind}${this.pickPicked > shown ? 'More' : ''}`;
      return this.$t(key, { picked: num(this.pickPicked), shown });
    },
  },
  watch: {
    // The save button of the form waits for this (a limit that needs a draw needs its check first).
    pickReady: { immediate: true, handler(ready) { this.$emit('pick-ready', ready); } },
    form: {
      deep: true,
      handler() {
        this.count = null;
        this.drawn = null;
        this.pickState = null;
        this.pickChanged = false;
        this.notNumber = 0;
        this.error = '';
        this.revision += 1;
        this.$emit('input', formToFilter(this.form));
      },
    },
    'form.base': {
      deep: true,
      handler() { this.keys = []; this.loadKeys(); },
    },
    // A rule needs conditions or exclude lists: without the last exclude list a blank condition returns.
    'form.exclude.lists': {
      handler(lists) {
        if (!lists.length && !this.form.conditions.length) this.addCondition();
      },
    },
  },
  methods: {
    setBase(lists) { this.$set(this.form.base, 'lists', lists.map((l) => l.id)); },
    setExclude(lists) { this.$set(this.form.exclude, 'lists', lists.map((l) => l.id)); },
    openNew() {
      this.newName = this.$t('lists.dynamic.excludeNewDefault');
      this.newTeam = this.baseTeam();
      this.newError = '';
      this.newOpen = true;
      this.$nextTick(() => { if (this.$refs.newName) this.$refs.newName.focus(); });
    },
    // The CSV shortcut imports into the list made here, or first asks for the name of a new one.
    importClick() {
      if (this.madeList) this.openImport(this.madeList.id);
      else this.openNew();
    },
    // The import runs in its own tab, so the rule being edited here is not lost.
    openImport(id) {
      const { href } = this.$router.resolve({ name: 'import', query: { list_id: id } });
      window.open(href, '_blank', 'noopener');
    },
    // The team of the first base list that has one: the likely team of a list to exclude.
    baseTeam() {
      const ids = this.form.base.lists || [];
      const tags = ids.flatMap((id) => teamTags((this.ordinaryLists.find((l) => l.id === id) || {}).tags));
      return defaultTeamTag(tags, this.adminTeams);
    },
    // Makes the standard list to exclude (private, single opt-in, like any new list) and adds it.
    async makeList(thenImport) {
      const name = this.newName.trim();
      if (!name) { this.newError = this.$t('lists.invalidName'); return; }
      if (this.isAdmin && this.adminTeams.length && !this.newTeam) { this.newError = this.$t('teams.requiredHelp'); return; }
      this.making = true;
      this.newError = '';
      try {
        const data = await this.$api.createList({
          name,
          type: 'private',
          optin: 'single',
          status: 'active',
          tags: this.isAdmin && this.newTeam && this.newTeam !== NO_TEAM ? [this.newTeam] : [],
          ...(this.isAdmin && this.newTeam === NO_TEAM ? { no_team: true } : {}),
          description: '',
        });
        this.$refreshProfile();
        // The new list is not in the lists the form knows; load them, then pick it.
        await this.$api.getLists({ minimal: true, per_page: 'all', status: 'active' });
        this.madeList = data;
        this.newOpen = false;
        if (this.form.exclude.lists.length < 20 && !this.form.exclude.lists.includes(data.id)) this.form.exclude.lists.push(data.id);
        this.$utils.toast(this.$t('globals.messages.created', { name: data.name }));
        if (thenImport) this.openImport(data.id);
      } catch (e) {
        this.newError = e.response?.data?.message || '';
      } finally { this.making = false; }
    },
    // The made list may have people now (imported in the other tab): count again.
    recount() { this.preview(); },
    keyOptions(key) {
      return withStandardFirst(this.standardAttribs, this.keys).filter((k) => k.toLowerCase().includes(key.toLowerCase()));
    },
    standardLabel(key) { return standardByKey(this.standardAttribs, key) ? this.$t(`subscribers.standard.${key}`) : ''; },
    // "같음" compares the stored text exactly, and a country is stored as its code.
    countryHint(c) { return c.op === 'eq' ? countryHint(this.standardAttribs, c.key, c.value) : null; },
    selectKey(index, key) { if (key) this.form.conditions[index].key = key; },
    isNumberOp,
    numberFields(op) { return op === 'between' ? ['value', 'value2'] : ['value']; },
    changeOp(index) {
      const c = this.form.conditions[index];
      if (c.op === 'empty') this.$delete(c, 'value');
      else if (c.value === undefined) this.$set(c, 'value', '');
      if (c.op !== 'between') this.$delete(c, 'value2');
      else if (c.value2 === undefined) this.$set(c, 'value2', '');
      // A value typed for a text condition is checked as a number right away.
      if (isNumberOp(c.op) && c.value) this.blurNumber(index, 'value');
      if (c.op === 'has' && !c.key) c.key = 'tags';
    },
    blurNumber(index, field) {
      const c = this.form.conditions[index];
      this.$set(this.touched, `${this.rowKeys[index]}:${field}`, true);
      const text = formatNumberText(c[field]);
      if (text !== c[field]) c[field] = text;
    },
    numberError(index, field) {
      const c = this.form.conditions[index];
      const text = (c[field] || '').trim();
      if (!text || !this.touched[`${this.rowKeys[index]}:${field}`]) return '';
      if (parseNumberText(text) === null) return this.$t('lists.dynamic.numberInvalid');
      if (field === 'value2' && parseNumberText(c.value) !== null
        && !(Number(parseNumberText(c.value)) < Number(parseNumberText(text)))) return this.$t('lists.dynamic.rangeInvalid');
      return '';
    },
    // The value of a condition's item for a sampled member; null when the member has none.
    attribText(row, key) {
      const v = (row.attribs || {})[key];
      if (v === undefined || v === null || v === '') return null;
      return typeof v === 'string' ? v : JSON.stringify(v);
    },
    // Korean reads large numbers in units of 10,000, which catches a missing or extra zero.
    numberHint(text) { return this.$i18n.locale === 'ko' ? koreanNumberText(text) : ''; },
    addCondition() {
      this.form.conditions.push({ key: '', op: 'eq', value: '' });
      this.rowKeys.push(this.nextKey);
      this.nextKey += 1;
      this.$nextTick(() => {
        const inputs = this.$el.querySelectorAll('.dynamic-condition .autocomplete input');
        if (inputs.length) inputs[inputs.length - 1].focus();
      });
    },
    removeCondition(index) {
      this.form.conditions.splice(index, 1);
      this.rowKeys.splice(index, 1);
      this.$nextTick(() => this.$el.querySelector('[data-cy="dynamic-add"]').focus());
    },
    async loadKeys() {
      this.sampleRevision += 1;
      const revision = this.sampleRevision;
      this.sampling = true;
      const ids = this.form.base.type === 'lists' ? (this.form.base.lists || []).slice(0, 5) : [null];
      const samples = await Promise.all(ids.map((id) => this.$api.getSubscriberAttribSample({
        ...(id ? { list_id: id } : {}), per_page: Math.floor(50 / ids.length), page: 1, order_by: 'id', order: 'desc',
      }).catch(() => ({ results: [] }))));
      if (revision !== this.sampleRevision) return;
      const keys = new Set();
      samples.forEach((sample) => (sample.results || []).forEach((s) => {
        Object.keys(s.attribs || {}).forEach((key) => { if ([...key].length <= 64) keys.add(key); });
      }));
      this.keys = [...keys].sort();
      this.sampling = false;
    },
    // A new draw with the same rule ("다시 뽑기"): it takes effect when the list is saved.
    redraw() {
      this.redrawRequested = true;
      this.preview(true);
    },
    // The save was refused (409): the people matching the rule changed after the check.
    // The check is made again at once, so the screen shows the people who would be saved now.
    async markPickChanged() {
      const before = this.drawn ? this.pickMatched : null;
      this.count = null;
      this.drawn = null;
      this.pickState = null;
      // A new draw is asked for: a saved list whose rule is as saved would otherwise answer with
      // the saved pick (that of the other editor), not with the people that would be saved now.
      this.redrawRequested = true;
      await this.preview(true);
      if (this.count === null) return;
      this.pickChanged = true;
      this.changedFrom = before;
    },
    // What a save sends with a limit that needs a draw: the seed and fingerprint of the check.
    pickPayload() {
      if (!this.form.pick.on) return {};
      return {
        ...(this.drawn ? { pick_seed: this.drawn.seed, pick_fingerprint: this.drawn.fingerprint } : {}),
        ...(this.redrawRequested ? { pick_redraw: true } : {}),
      };
    },
    // fresh: draw with a new seed (the check button repeats the draw of the last check).
    async preview(fresh = false) {
      const invalid = validateDynamicForm(this.form);
      if (invalid) { this.error = this.$t(`lists.dynamic.${invalid}`); return; }
      const { revision } = this;
      this.previewSeq += 1;
      const seq = this.previewSeq;
      this.counting = true;
      this.error = '';
      const body = { filter: formToFilter(this.form), list_id: this.listId };
      if (this.form.pick.on) {
        if (this.drawn && !fresh) body.seed = this.drawn.seed;
        if (this.redrawRequested) body.redraw = true;
        // The people of the earlier check are no longer the ones to save while a new draw is on its way.
        if (fresh || this.redrawRequested) {
          this.drawn = null;
          this.pickState = null;
          this.count = null;
        }
      }
      try {
        const data = await this.$api.previewDynamicList(body);
        // Only the latest check counts: an earlier answer that comes late is dropped.
        if (revision === this.revision && seq === this.previewSeq) {
          this.count = data.count;
          this.notNumber = data.notNumber || 0;
          this.excluded = data.excluded || {};
          this.sample = data.sample || null;
          this.sampleKeys = [...new Set(this.form.conditions.map((c) => c.key.trim()).filter(Boolean))];
          this.pickState = this.form.pick.on ? data.pickState || null : null;
          this.drawn = this.form.pick.on && data.fingerprint ? { seed: data.seed, fingerprint: data.fingerprint } : null;
          this.pickMatched = data.matched || 0;
          this.pickPicked = data.picked || 0;
          this.pickChanged = false;
        }
      } catch (e) {
        if (revision === this.revision && seq === this.previewSeq) {
          this.error = e.response?.data?.message || this.$t('lists.dynamic.previewError');
        }
      } finally { if (seq === this.previewSeq) this.counting = false; }
    },
  },
  mounted() {
    if (!this.$can('lists:get_all') && this.form.base.type === 'all') this.form.base = { type: 'lists', lists: [] };
    this.loadKeys();
    if (this.listId) this.preview();
    this.$api.getListTeams().then((out) => { this.teams = out.teams || []; }).catch(() => { this.teams = []; });
  },
  beforeDestroy() { this.sampleRevision += 1; },
};
</script>

<style scoped>
.dynamic-filter { background: #f8fafb; border: 1px solid #dce3e8; border-radius: 5px; padding: 20px; margin-bottom: 24px; }
.dynamic-help { margin-bottom: 20px; }
.dynamic-exclude { margin-top: 18px; }
.exclude-links { display: flex; flex-wrap: wrap; gap: 8px; margin: -8px 0 12px; }
.exclude-new, .exclude-made { background: #fff; border: 1px solid #b9d3f0; border-radius: 5px; padding: 12px 14px; margin: 0 0 14px; font-size: .9rem; }
.exclude-made { background: #effaf3; border-color: #bfe3cc; color: #14502e; }
.exclude-new-row { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 10px; }
.exclude-new-row .field { margin-bottom: 0; min-width: 260px; flex: 1 1 260px; }
.exclude-fixed { margin-bottom: 4px; }
.exclude-new-buttons { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 10px; }
.dynamic-info { margin: 14px 0; padding: 8px 12px; border-left: 3px solid #2862b1; background: #f1f6fc; font-size: .85rem; }
.dynamic-condition { display: grid; grid-template-columns: 20px minmax(0, 1.1fr) minmax(0, .9fr) minmax(0, 1.2fr) 36px; gap: 10px; align-items: start; margin: 20px 0 12px; }
.dynamic-condition .field, .condition-value { min-width: 0; margin-bottom: 0; }
.condition-number { padding-top: 33px; color: #777; }
.condition-remove { margin-top: 25px; }
.empty-value { display: block; padding-top: 6px; color: #666; font-size: .85rem; }
.key-option { display: flex; justify-content: space-between; align-items: center; gap: 10px; }
.key-option-std { border: 1px solid #b9d3f0; border-radius: 3px; background: #f2f7fd; color: #1d5a9e; padding: 0 5px; font-size: .7rem; white-space: nowrap; }
.country-hint { color: #5c4400; }
.country-use { border: 0; background: none; padding: 0; color: #0055d4; font: inherit; font-weight: 600; text-decoration: underline; cursor: pointer; }
.condition-value .label { display: block; margin-bottom: .5em; }
.number-values { display: grid; gap: 8px; }
.number-value { min-width: 0; }
.number-input { display: flex; align-items: center; gap: 8px; }
.number-input .control { flex: 1; min-width: 0; }
.number-suffix { flex: none; color: #444; }
.number-hint { color: #666; }
.pick-box { margin: 18px 0 6px; padding: 14px 16px; background: #fff; border: 1px solid #cfd8ea; border-radius: 6px; }
.pick-title { display: block; margin-bottom: 8px; font-weight: 700; }
.pick-opt { margin: 6px 0; }
.pick-row { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
.pick-n { width: 120px; }
.pick-help { margin: 2px 0 0 28px; }
.pick-keep { margin-top: 12px; padding: 10px 12px; background: #f3f7ff; border-radius: 5px; font-size: .85rem; }
.pick-keep ul { margin: 4px 0 0; padding-left: 18px; }
.pick-keep li { margin: 2px 0; }
.pick-state { margin-top: 12px; padding: 10px 12px; background: #effaf3; border: 1px solid #bfe3cc; border-radius: 5px; color: #14502e; font-size: .9rem; }
.pick-nums { display: flex; flex-wrap: wrap; gap: 18px; margin: 6px 0 8px; }
.pick-nums strong { display: block; font-size: 1.15rem; font-variant-numeric: tabular-nums; }
.pick-nums span { font-size: .8rem; color: #3b6a4d; }
.pick-state-help { margin-left: 8px; font-size: .85rem; }
.pick-warn { margin-top: 12px; padding: 10px 12px; background: #fffaeb; border: 1px solid #ecd9a0; border-radius: 5px; color: #7a5a00; font-size: .9rem; }
.pick-err { margin-top: 12px; padding: 10px 12px; background: #feecf0; border-radius: 5px; color: #cc0f35; font-size: .9rem; }
.pick-need { font-size: .85rem; color: #946c00; }
.dynamic-summary { border-top: 1px solid #dce3e8; margin-top: 20px; padding-top: 16px; }
.dynamic-summary p { margin: 4px 0 0; }
.dynamic-preview { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; margin-top: 16px; }
.dynamic-result { margin-top: 12px; }
.dynamic-result > * + * { margin-top: 10px; }
.excluded { margin: 0; color: #444; font-size: .9rem; }
.dynamic-sample { background: #fff; border: 1px solid #dce3e8; border-radius: 5px; padding: 12px; }
.sample-title { margin: 0 0 8px; font-weight: 600; font-size: .9rem; }
.sample-scroll { overflow-x: auto; }
.sample-scroll table { margin: 0; font-size: .85rem; background: transparent; }
.sample-scroll th, .sample-scroll td { white-space: nowrap; }
.sample-more { margin: 8px 0 0; font-size: .85rem; }
.not-number { margin: 0; padding: 8px 12px; border-left: 3px solid #d9a100; background: #fff8e1; color: #5c4400; font-size: .85rem; }
.dynamic-buttons { display: flex; flex-wrap: wrap; gap: 8px; }
.consent-help { margin-top: 12px; }
@media screen and (max-width: 600px) {
  .dynamic-filter { padding: 14px; }
  .dynamic-condition { grid-template-columns: minmax(0, 1fr) 36px; border-top: 1px solid #dce3e8; padding-top: 12px; }
  .condition-number { padding: 0; grid-column: 1 / -1; }
  .dynamic-condition .field, .condition-value { grid-column: 1; }
  .condition-remove { grid-column: 2; grid-row: 2; }
  /* One member per block, so the values the conditions read stay on screen. */
  .sample-scroll thead { display: none; }
  .sample-scroll tr { display: block; padding: 8px 0; border-bottom: 1px solid #e6ebef; }
  .sample-scroll tr:last-child { border-bottom: 0; }
  .sample-scroll td { display: block; border: 0; padding: 1px 0; white-space: normal; overflow-wrap: anywhere; }
  .sample-email { font-weight: 600; }
  .sample-attrib::before { content: attr(data-label) ": "; color: #666; }
}
</style>
