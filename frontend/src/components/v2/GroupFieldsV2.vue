<template>
  <div class="group-fields">
    <div class="field">
      <label class="label" :for="`${idPrefix}-name`">{{ $t('groupForm.name') }}</label>
      <input :id="`${idPrefix}-name`" :value="name" type="text" :maxlength="maxGroup" autocomplete="off"
        :placeholder="$t('groupForm.namePlaceholder')" :aria-invalid="String(errorField === 'name')"
        @input="$emit('update:name', $event.target.value)">
      <p v-if="errorField === 'name'" class="field-error">{{ showText(error) }}</p>
    </div>
    <div class="field">
      <CityPickerV2 :id-prefix="idPrefix" :model-value="city" :invalid="errorField === 'city'"
        @update:model-value="$emit('update:city', $event)" />
      <p v-if="errorField === 'city'" class="field-error">{{ showText(error) }}</p>
    </div>
    <fieldset class="field teams">
      <legend class="label">{{ $t('groupForm.teams') }}</legend>
      <div class="team-pair">
        <div>
          <label class="sr-only" :for="`${idPrefix}-first`">{{ $t('groupForm.firstTeam') }}</label>
          <input :id="`${idPrefix}-first`" :value="first" type="text" :maxlength="maxTeam" autocomplete="off"
            :placeholder="$t('groupForm.firstPlaceholder')" :aria-invalid="String(errorField === 'first')"
            @input="$emit('update:first', $event.target.value)">
        </div>
        <div>
          <label class="sr-only" :for="`${idPrefix}-second`">{{ $t('groupForm.secondTeam') }}</label>
          <input :id="`${idPrefix}-second`" :value="second" type="text" :maxlength="maxTeam" autocomplete="off"
            :placeholder="$t('groupForm.secondPlaceholder')" :aria-invalid="String(errorField === 'second')"
            @input="$emit('update:second', $event.target.value)">
        </div>
      </div>
      <p v-if="errorField === 'first' || errorField === 'second'" class="field-error">{{ showText(error) }}</p>
      <p class="hint">{{ $t('groupForm.teamsHint') }}</p>
    </fieldset>
  </div>
</template>

<script>
import { showText } from '@/i18n';
import CityPickerV2 from './CityPickerV2.vue';
import { MAX_GROUP_NAME_LENGTH, MAX_TEAM_NAME_LENGTH } from '@/services/v2Groups';

// The fields of a group to create: its name, its city (whose clock its
// kick-off times are on) and its two teams. Shared by the
// signup page ("Create a group") and NewGroupV2. The parent checks them
// (buildNewGroup) and passes back the field a reason is about.
export default {
  name: 'GroupFieldsV2',
  components: { CityPickerV2 },
  props: {
    idPrefix: { type: String, default: 'group' },
    name: { type: String, default: '' },
    first: { type: String, default: '' },
    second: { type: String, default: '' },
    city: { type: Object, default: null },
    errorField: { type: String, default: '' },
    error: { type: [Object, String], default: '' },
  },
  emits: ['update:name', 'update:first', 'update:second', 'update:city'],
  data() {
    return { maxGroup: MAX_GROUP_NAME_LENGTH, maxTeam: MAX_TEAM_NAME_LENGTH };
  },
  methods: { showText },
};
</script>

<style scoped>
.teams {
  border: 0;
  padding: 0;
  margin: 0 0 16px;
  min-width: 0;
}

.teams legend {
  margin-bottom: 6px;
}

.team-pair {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.team-pair input {
  width: 100%;
  min-width: 0;
}
</style>
