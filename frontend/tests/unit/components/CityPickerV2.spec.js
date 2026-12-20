import { mount, flushPromises } from '@vue/test-utils';
import CityPickerV2 from '@/components/v2/CityPickerV2.vue';
import { searchCities } from '@/services/api';

vi.mock('@/services/api', () => ({ searchCities: vi.fn() }));

const NAPOLI = { id: 3172394, name: 'Napoli', region: 'Campania', country_code: 'IT', time_zone: 'Europe/Rome' };
const NAPLES_FL = { id: 4165565, name: 'Naples', region: 'Florida', country_code: 'US', time_zone: 'America/New_York' };

function mountPicker(props = {}) {
  return mount(CityPickerV2, { attachTo: document.body, props: { idPrefix: 'g', ...props } });
}

async function type(wrapper, text) {
  const input = wrapper.find('#g-city');
  await input.trigger('focus');
  input.element.focus();
  await input.setValue(text);
  vi.advanceTimersByTime(250);
  await flushPromises();
}

describe('CityPickerV2.vue', () => {
  beforeEach(() => {
    vi.useFakeTimers();
    searchCities.mockReset();
  });
  afterEach(() => vi.useRealTimers());

  it('searches as you type and lists each city with its region and country', async () => {
    searchCities.mockResolvedValue([NAPOLI, NAPLES_FL]);
    const wrapper = mountPicker();
    await type(wrapper, 'Napo');
    expect(searchCities).toHaveBeenCalledTimes(1);
    expect(searchCities.mock.calls[0][0]).toBe('Napo');
    const options = wrapper.findAll('[role="option"]');
    expect(options.map((option) => option.find('.city-name').text())).toEqual(['Napoli', 'Naples']);
    expect(options[0].find('.city-where').text()).toBe('Campania, Italy');
    expect(options[1].find('.city-where').text()).toBe('Florida, United States');
    expect(wrapper.find('#g-city').attributes('aria-expanded')).toBe('true');
  });

  it('picks with the keyboard, and says which time zone comes with the city', async () => {
    searchCities.mockResolvedValue([NAPOLI, NAPLES_FL]);
    const wrapper = mountPicker();
    await type(wrapper, 'Napo');
    await wrapper.find('#g-city').trigger('keydown', { key: 'ArrowDown' });
    await wrapper.find('#g-city').trigger('keydown', { key: 'Enter' });
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([NAPLES_FL]);
    expect(wrapper.find('#g-city').element.value).toBe('Naples');
    expect(wrapper.find('.city-zone').text()).toBe('Time zone: America/New York');
    expect(wrapper.find('#g-city').attributes('aria-expanded')).toBe('false');
  });

  it('forgets the picked city as soon as the text changes', async () => {
    const wrapper = mountPicker({ modelValue: NAPOLI });
    expect(wrapper.find('#g-city').element.value).toBe('Napoli');
    searchCities.mockResolvedValue([]);
    await type(wrapper, 'Napol');
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([null]);
    expect(wrapper.find('.city-empty').text()).toBe('No city found. Try a nearby one.');
  });

  it('does not search one letter, and credits GeoNames', async () => {
    const wrapper = mountPicker();
    await type(wrapper, 'N');
    expect(searchCities).not.toHaveBeenCalled();
    expect(wrapper.find('a').attributes('href')).toBe('https://www.geonames.org');
    expect(wrapper.find('a').element.parentElement.textContent).toBe('City list: GeoNames');
  });
});
