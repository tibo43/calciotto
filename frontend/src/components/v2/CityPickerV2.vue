<template>
  <div class="city-picker">
    <label :class="hideLabel ? 'sr-only' : 'label'" :for="inputId">{{ $t('groupForm.city') }}</label>
    <div class="combo">
      <input :id="inputId" ref="input" v-model="query" type="text" role="combobox" autocomplete="off"
        :aria-expanded="String(open)" :aria-controls="listId" aria-autocomplete="list"
        :aria-activedescendant="open && active >= 0 ? optionId(active) : null"
        :aria-invalid="String(invalid)" :placeholder="$t('groupForm.cityPlaceholder')" :disabled="disabled"
        @input="onInput" @keydown="onKeydown" @focus="onFocus" @blur="onBlur">
      <ul v-show="open" :id="listId" class="city-list" role="listbox" :aria-label="$t('groupForm.city')">
        <li v-for="(city, index) in results" :id="optionId(index)" :key="city.id + city.name" role="option"
          :aria-selected="String(index === active)" :class="{ 'is-active': index === active }"
          @mousedown.prevent="pick(city)" @mousemove="active = index">
          <span class="city-name">{{ city.name }}</span>
          <span class="city-where">{{ whereOf(city) }}</span>
        </li>
        <li v-if="searched && !results.length" class="city-empty" role="presentation">{{ $t('groupForm.cityNoResult') }}</li>
      </ul>
    </div>
    <p v-if="selected && selected.time_zone" class="hint city-zone">{{ $t('groupForm.cityZone', { zone: zoneLabel(selected.time_zone) }) }}</p>
    <p class="hint">
      <i18n-t keypath="groupForm.cityCredit" scope="global">
        <template #source><a :href="credit.url" target="_blank" rel="noopener noreferrer">{{ credit.name }}</a></template>
      </i18n-t>
    </p>
  </div>
</template>

<script>
import { searchCities } from '@/services/api';
import { activeTag } from '@/services/intl';

const SEARCH_DELAY_MS = 250;
// The list's source, credited under the field (CC BY 4.0). A name, not
// a text to translate.
const CREDIT = { name: 'GeoNames', url: 'https://www.geonames.org' };

// The city of a group, picked in the list GET /cities searches (GeoNames,
// credited under the field as its licence asks). Typing searches; picking a
// line sets the value ({ id, name, region, country_code, time_zone }, or null
// while what is typed is not a picked city). The group's kick-off times are
// typed and shown on that city's clock.
export default {
  name: 'CityPickerV2',
  props: {
    modelValue: { type: Object, default: null },
    idPrefix: { type: String, default: 'city' },
    invalid: { type: Boolean, default: false },
    disabled: { type: Boolean, default: false },
    // Under a heading that already says "City" (the group's settings).
    hideLabel: { type: Boolean, default: false },
  },
  emits: ['update:modelValue'],
  data() {
    return {
      query: this.modelValue ? this.modelValue.name : '',
      selected: this.modelValue,
      results: [],
      active: -1,
      open: false,
      searched: false,
      timer: null,
      controller: null,
      credit: CREDIT,
    };
  },
  computed: {
    inputId() { return `${this.idPrefix}-city`; },
    listId() { return `${this.idPrefix}-city-list`; },
  },
  watch: {
    modelValue(value) {
      if (value === this.selected) return;
      this.selected = value;
      this.query = value ? value.name : '';
    },
  },
  beforeUnmount() {
    clearTimeout(this.timer);
    if (this.controller) this.controller.abort();
  },
  methods: {
    optionId(index) { return `${this.idPrefix}-city-option-${index}`; },
    countryName(code) {
      try {
        return new Intl.DisplayNames([activeTag()], { type: 'region' }).of(code) || code;
      } catch {
        return code;
      }
    },
    whereOf(city) {
      return [city.region, this.countryName(city.country_code)].filter(Boolean).join(', ');
    },
    zoneLabel(zone) {
      return zone.replace(/_/g, ' ');
    },
    onInput() {
      if (this.selected) {
        this.selected = null;
        this.$emit('update:modelValue', null);
      }
      clearTimeout(this.timer);
      this.timer = setTimeout(this.search, SEARCH_DELAY_MS);
    },
    async search() {
      const query = this.query.trim();
      if (this.controller) this.controller.abort();
      if (Array.from(query).length < 2) {
        this.results = [];
        this.searched = false;
        this.open = false;
        return;
      }
      const controller = new AbortController();
      this.controller = controller;
      try {
        const results = await searchCities(query, { signal: controller.signal });
        if (controller.signal.aborted) return;
        this.results = results;
        this.searched = true;
        this.active = results.length ? 0 : -1;
        this.open = document.activeElement === this.$refs.input;
      } catch {
        // A failed search shows nothing; typing again retries.
      }
    },
    pick(city) {
      this.selected = city;
      this.query = city.name;
      this.open = false;
      this.$emit('update:modelValue', city);
    },
    onKeydown(event) {
      if (!this.open || !this.results.length) return;
      if (event.key === 'ArrowDown') {
        event.preventDefault();
        this.active = (this.active + 1) % this.results.length;
      } else if (event.key === 'ArrowUp') {
        event.preventDefault();
        this.active = (this.active - 1 + this.results.length) % this.results.length;
      } else if (event.key === 'Enter' && this.active >= 0) {
        event.preventDefault();
        this.pick(this.results[this.active]);
      } else if (event.key === 'Escape') {
        event.preventDefault();
        this.open = false;
      }
    },
    onFocus() {
      if (!this.selected && this.results.length) this.open = true;
    },
    onBlur() {
      this.open = false;
    },
  },
};
</script>

<style scoped>
.combo {
  position: relative;
}

.combo input {
  width: 100%;
}

.city-list {
  position: absolute;
  z-index: 20;
  top: calc(100% + 4px);
  left: 0;
  right: 0;
  margin: 0;
  padding: 4px 0;
  list-style: none;
  background: var(--v2-surface);
  border: 1px solid var(--v2-outline);
  border-radius: var(--v2-radius);
  max-height: 280px;
  overflow-y: auto;
}

.city-list li {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-height: 44px;
  justify-content: center;
  padding: 6px 12px;
  cursor: pointer;
}

.city-list li.is-active {
  background: var(--v2-rule);
}

.city-name {
  color: var(--v2-text);
}

.city-where {
  color: var(--v2-text-muted);
  font-size: 13px;
}

.city-list .city-empty {
  cursor: default;
  color: var(--v2-text-muted);
}

.hint a {
  color: inherit;
}
</style>
