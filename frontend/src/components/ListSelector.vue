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
      <b-autocomplete ref="autocomplete" v-model="query" :placeholder="placeholder" clearable dropdown-position="top"
        :disabled="all.length === 0 || $props.disabled" :keep-first="true" :clear-on-select="true" :open-on-focus="true"
        :data="visibleLists" :max-height="maxHeight" check-infinite-scroll
        @infinite-scroll="showMore" @select="selectList" field="name">
        <template #default="props">
          <small class="list-option-day" data-cy="list-option-day">{{ days[props.option.id] }}</small>
          {{ props.option.name }}
          <b-tag v-if="props.option.axmFilter" size="is-small" type="is-info is-light">{{ $t('lists.dynamic.dynamic') }}</b-tag>
        </template>
      </b-autocomplete>
    </b-field>
  </div>
</template>

<script>
import Vue from 'vue';
import newestFirst, { createdDay } from '../lib/list-order';

// How many rows the dropdown draws at first, and adds each time it is scrolled to its end.
const PAGE = 60;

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
      // Rows drawn so far: with hundreds of lists, drawing all of them on every keystroke or clear
      // is what costs time (layout), and nobody reads past the first screens: more are added when
      // the box is scrolled to its end, and typing narrows the list.
      shown: PAGE,
    };
  },

  methods: {
    showMore() {
      // Buefy moves the highlight back to the first row whenever its data changes (keep-first).
      // Adding the next rows while the person walks down the box with the arrow keys must leave the
      // highlight where it is: Enter would add a list that is out of sight.
      const ac = this.$refs.autocomplete;
      const hovered = ac ? ac.hovered : null;
      this.shown += PAGE;
      // Buefy puts the highlight on the first row three microtask rounds after the data changed
      // (a watcher, then a tick that schedules one more). Restore ours in the round after that: all
      // of it runs before the next key press can be handled, so Enter never sees the first row.
      const restore = () => {
        if (ac && hovered) {
          ac.setHovered(hovered);
        }
      };
      this.$nextTick(() => {
        this.$nextTick(() => {
          this.$nextTick(restore);
        });
      });
    },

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
    // The part of the matching lists that is drawn.
    visibleLists() {
      return this.filteredLists.slice(0, this.shown);
    },

    // All the lists, newest first. Sorted once per change of the lists, not on every keystroke:
    // filtering keeps the order.
    sortedAll() {
      return newestFirst(this.$props.all);
    },

    // The day each list was made, worked out once per change of the lists (not for every row drawn).
    days() {
      const out = {};
      this.$props.all.forEach((l) => { out[l.id] = createdDay(l); });
      return out;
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
    // A new search starts from the first screen again.
    query() {
      this.shown = PAGE;
    },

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
/* A float, not a flex row: a plain block row is cheaper to lay out when hundreds of rows are drawn again. */
.list-option-day { float: right; margin-left: 0.5rem; color: #8a8f98; font-variant-numeric: tabular-nums; }
</style>
