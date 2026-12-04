<template>
  <div class="field list-selector">
    <div :class="['list-tags', ...classes]">
      <b-taglist>
        <b-tag v-for="l in selectedItems" :key="l.id" :class="[l.subscriptionStatus, { 'is-restricted': l.restricted }]"
          :closable="!$props.disabled && !l.restricted" :data-id="l.id" @close="removeList(l.id)" class="list">
          {{ l.name }}
          <small v-if="l.axmFilter"> · {{ $t('lists.dynamic.dynamic') }}</small>
          <sup v-if="l.optin === 'double' && l.subscriptionStatus">
            {{ $t(`subscribers.status.${l.subscriptionStatus}`) }}
          </sup>
        </b-tag>
      </b-taglist>
    </div>

    <b-field :message="message" :label="label + (selectedItems ? ` (${selectedItems.length})` : '')"
      label-position="on-border">
      <b-autocomplete v-model="query" :placeholder="placeholder" clearable dropdown-position="top"
        :disabled="all.length === 0 || $props.disabled" :keep-first="true" :clear-on-select="true" :open-on-focus="true"
        :data="filteredLists" :max-height="maxHeight" @select="selectList" field="name">
        <template #default="props">
          <span class="list-option" :data-id="props.option.id">
            <span class="list-option-name">
              {{ props.option.name }}
              <b-tag v-if="props.option.axmFilter" size="is-small" type="is-info is-light">{{ $t('lists.dynamic.dynamic') }}</b-tag>
            </span>
            <small class="list-option-day" data-cy="list-option-day">{{ dayOf(props.option) }}</small>
          </span>
        </template>
      </b-autocomplete>
    </b-field>
  </div>
</template>

<script>
import Vue from 'vue';
import newestFirst, { createdDay } from '../lib/list-order';

export default {
  name: 'ListSelector',

  props: {
    label: { type: String, default: '' },
    placeholder: { type: String, default: '' },
    message: { type: String, default: '' },
    required: Boolean,
    disabled: Boolean,
    // Buefy's default is 200px (about 5 lists). The windows that open the list upwards inside a
    // modal pass a smaller one so the box is not cut off by the window.
    maxHeight: { type: Number, default: 340 },
    // Read the lists again when the picker opens: one made in another tab, or just before
    // this screen, is not in the store loaded at app start.
    refresh: Boolean,
    classes: {
      type: Array,
      default: () => [],
    },
    selected: {
      type: Array,
      default: () => [],
    },
    all: {
      type: Array,
      default: () => [],
    },
  },

  data() {
    return {
      query: '',
      selectedItems: [],
    };
  },

  methods: {
    dayOf: createdDay,

    selectList(l) {
      if (!l) {
        return;
      }
      this.selectedItems.push(l);
      this.query = '';

      // Propagate the items to the parent's v-model binding.
      Vue.nextTick(() => {
        this.$emit('input', this.selectedItems);
      });
    },

    removeList(id) {
      this.selectedItems = this.selectedItems.filter((l) => l.id !== id);

      // Propagate the items to the parent's v-model binding.
      Vue.nextTick(() => {
        this.$emit('input', this.selectedItems);
      });
    },
  },

  computed: {
    // All the lists, newest first. Sorted once per change of the lists, not on every keystroke:
    // filtering keeps the order.
    sortedAll() {
      return newestFirst(this.$props.all);
    },

    // Return the list of unselected lists.
    filteredLists() {
      const subIDs = new Set(this.selectedItems.map((l) => l.id));

      // Filter lists from the global lists whose IDs are not in the user's
      // subscribed ist.
      const q = this.query.toLowerCase();
      const found = this.sortedAll.filter(
        (l) => (!subIDs.has(l.id) && l.name.toLowerCase().indexOf(q) >= 0),
      );

      // The first match is picked by Enter (keep-first): a list named exactly as typed comes
      // before newer lists that only contain the text.
      if (q) {
        const exact = found.filter((l) => l.name.toLowerCase() === q);
        return [...exact, ...found.filter((l) => l.name.toLowerCase() !== q)];
      }
      return found;
    },
  },

  watch: {
    // This is required to update the array of lists to propagate from parent
    // components and "react" on the selector.
    selected() {
      // Deep-copy.
      this.selectedItems = JSON.parse(JSON.stringify(this.selected));
    },
  },

  mounted() {
    if (this.refresh) {
      this.$api.getLists({ minimal: true, per_page: 'all', status: 'active' }).catch(() => {});
    }
    if (this.selected) {
      this.selectedItems = JSON.parse(JSON.stringify(this.selected));
    }
  },
};
</script>

<style scoped>
.list-option { display: flex; align-items: baseline; justify-content: space-between; gap: 1rem; }
.list-option-name { min-width: 0; overflow-wrap: anywhere; }
.list-option-day { flex: none; color: #8a8f98; font-variant-numeric: tabular-nums; }
</style>
