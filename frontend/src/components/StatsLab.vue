<template>
  <span class="lab">
    <span v-for="(p, i) in parts" :key="i" :class="{ w: p.word }">{{ p.t }}</span>
  </span>
</template>

<script>
// Header text wraps only at spaces (LST-85). A browser may otherwise break before "("
// inside one word, so 「열람률(참고)」 and "시작(KST)" became two lines. Each word is its own run.
export default {
  name: 'StatsLab',
  props: { text: { type: String, default: '' } },
  computed: {
    parts() {
      return String(this.text).split(/(\s+)/).filter(Boolean).map((t) => ({ t, word: /\S/.test(t) }));
    },
  },
};
</script>
