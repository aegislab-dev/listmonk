<template>
  <!-- AXM (LST-108): the switch and the default tenant of the SES tenant header. It is its own
       form with its own button and its own API: saving the settings page does not touch it. -->
  <div class="box ses-tenant" data-cy="ses-tenant-settings">
    <h5 class="title is-5">{{ $t('settings.sesTenant.title') }}</h5>
    <p class="help mb-4">{{ $t('settings.sesTenant.help') }}</p>

    <div v-if="loaded" class="columns">
      <div class="column is-4">
        <b-field :message="$t('settings.sesTenant.offHelp')">
          <b-switch v-model="form.enabled" data-cy="ses-tenant-enabled">{{ $t('settings.sesTenant.enabled') }}</b-switch>
        </b-field>
      </div>
      <div class="column is-5">
        <b-field :label="$t('settings.sesTenant.default')" label-position="on-border"
          :type="error ? 'is-danger' : ''" :message="error || $t('settings.sesTenant.defaultHelp')">
          <b-input v-model="form.default" :maxlength="64" data-cy="ses-tenant-default" placeholder="tenant-name" />
        </b-field>
      </div>
      <div class="column has-text-right">
        <b-button v-if="enabled" type="is-danger is-light" class="mr-2" :loading="saving" data-cy="ses-tenant-off"
          @click="turnOff">
          {{ $t('settings.sesTenant.off') }}
        </b-button>
        <b-button type="is-primary" :loading="saving" :disabled="!dirty" data-cy="ses-tenant-save" @click="save">
          {{ $t('settings.sesTenant.save') }}
        </b-button>
      </div>
    </div>
  </div>
</template>

<script>
import Vue from 'vue';

export default Vue.extend({
  name: 'SesTenantSettings',

  data() {
    return {
      loaded: false,
      saving: false,
      error: '',
      // What the server holds (and its revision): the form below is compared with it.
      enabled: false,
      def: '',
      revision: '',
      form: { enabled: false, default: '' },
    };
  },

  computed: {
    dirty() { return this.form.enabled !== this.enabled || this.form.default.trim() !== this.def; },
  },

  methods: {
    apply(s) {
      this.enabled = !!s.enabled;
      this.def = s.default || '';
      this.revision = s.revision || '';
      this.form = { enabled: this.enabled, default: this.def };
    },

    load() {
      return this.$api.getSesTenantSettings().then((s) => { this.apply(s); this.loaded = true; });
    },

    done(s) {
      this.apply(s);
      this.$utils.toast(this.$t('globals.messages.updated', { name: this.$t('settings.sesTenant.title') }));
    },

    // A change made since the form was read: read again and say so (the server's message is shown).
    failed(err) {
      if (err.response && err.response.status === 409) this.load();
    },

    save() {
      this.error = '';
      const def = this.form.default.trim();
      if (def && !/^[A-Za-z0-9_-]{1,64}$/.test(def)) {
        this.error = this.$t('teams.sesTenantInvalid');
        return;
      }
      this.saving = true;
      // Turning it off sends the switch only: it needs no revision and cannot be refused for a change
      // that someone else made to the default.
      const body = this.form.enabled || def !== this.def
        ? { enabled: this.form.enabled, default: def, revision: this.revision }
        : { enabled: false };
      this.$api.updateSesTenantSettings(body).then((s) => this.done(s)).catch((e) => this.failed(e))
        .finally(() => { this.saving = false; });
    },

    turnOff() {
      this.saving = true;
      this.$api.updateSesTenantSettings({ enabled: false }).then((s) => this.done(s)).catch((e) => this.failed(e))
        .finally(() => { this.saving = false; });
    },
  },

  mounted() {
    this.load().catch(() => {});
  },
});
</script>

<style scoped>
.ses-tenant { margin-top: 1.5rem; }
</style>
