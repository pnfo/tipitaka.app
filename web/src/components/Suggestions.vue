<!-- "Did you mean": queries one letter away from one that found nothing (server/engine/relax.go) -->
<template>
  <div v-if="words?.length" class="flex flex-wrap items-center gap-2 text-sm" data-testid="suggestions">
    <span class="text-muted">{{ t('Did you mean:') }}</span>
    <RouterLink v-for="w in words" :key="w" :to="{ name: to, params: { script, q: w } }" class="chip pali hover:border-primary" data-testid="suggestion"
      @click="countAct('suggest')">{{ conv(w) }}</RouterLink>
  </div>
</template>

<script setup lang="ts">
import { countAct } from '@/composables/stats'
import { useScript } from '@/composables/script'
import { t } from '@/i18n'

defineProps<{ words?: string[]; to: 'search' | 'dict' }>()
const { script, conv } = useScript()
</script>
