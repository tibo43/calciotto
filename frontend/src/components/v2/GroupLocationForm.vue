<template>
  <section class="sec">
    <div class="sec-head"><h2>{{ $t('group.location.title') }}</h2></div>
    <p class="scope">{{ $t('group.location.note') }}</p>
    <form class="group-location-form" @submit.prevent="save">
      <div class="field">
        <CityPickerV2 id-prefix="group-location" :model-value="city" :disabled="saving" hide-label
          @update:model-value="onPick" />
      </div>
      <div class="group-location-actions">
        <button class="btn" type="submit" :disabled="saving || !changed">{{ saving ? $t('common.saving') : $t('common.save') }}</button>
        <p v-if="feedback" :role="feedback.error ? 'alert' : 'status'"
          :class="{ 'field-error': feedback.error }">{{ showText(feedback.message) }}</p>
      </div>
    </form>
  </section>
</template>

<script>
import { updateGroupLocation } from '@/services/api';
import { apiErrorMessage } from '@/services/apiError';
import { clearMyGroupsCache, getActiveGroupId } from '@/services/activeGroup';
import { setGroupTimeZone } from '@/services/datetime';
import { messageKey, showText } from '@/i18n';
import CityPickerV2 from './CityPickerV2.vue';

// The group's city, in its settings (admins). The city sets the clock the
// group's kick-off times are typed and shown on: matches already scheduled
// keep their moment, written on the new clock. A group created before the
// city was asked for has none, and the default clock (Rome) until one is
// picked.
function cityOf(group) {
  if (!group || !group.city_id) return null;
  return {
    id: group.city_id,
    name: group.city,
    region: '',
    country_code: group.country_code,
    time_zone: group.time_zone,
  };
}

export default {
  name: 'GroupLocationForm',
  components: { CityPickerV2 },
  props: { group: { type: Object, required: true } },
  emits: ['saved'],
  data() {
    return { city: cityOf(this.group), saving: false, feedback: null };
  },
  computed: {
    changed() {
      return Boolean(this.city) && (this.city.id !== this.group.city_id || this.city.name !== this.group.city);
    },
  },
  methods: {
    showText,
    onPick(city) {
      this.city = city;
      this.feedback = null;
    },
    async save() {
      if (this.saving || !this.changed) return;
      if (!this.city) {
        this.feedback = { error: true, message: messageKey('apiError.group_city_required') };
        return;
      }
      this.saving = true;
      this.feedback = null;
      try {
        const group = await updateGroupLocation(this.group.id, { id: this.city.id, name: this.city.name });
        // Every page reads the group's clock from GET /groups/me.
        clearMyGroupsCache();
        if (group.id === getActiveGroupId()) setGroupTimeZone(group.time_zone);
        this.$emit('saved', group);
        this.feedback = { message: messageKey('group.location.saved') };
      } catch (error) {
        this.feedback = { error: true, message: apiErrorMessage(error, messageKey('group.location.saveError')) };
      } finally {
        this.saving = false;
      }
    },
  },
};
</script>

<style scoped>
.group-location-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
}

.group-location-actions p {
  margin: 0;
}
</style>
