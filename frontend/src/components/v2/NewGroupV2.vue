<template>
  <main class="page new-group-v2">
    <section v-if="created" class="created">
      <h2 class="created-title">{{ $t('newGroup.createdTitle') }}</h2>
      <p class="lead">{{ $t('newGroup.createdLead') }}</p>
      <template v-if="inviteCode">
        <p class="invite-code">{{ inviteCode }}</p>
        <div class="actions created-actions">
          <ShareButton class="btn btn-ghost" :text="shareText" :label="$t('invite.share')" />
        </div>
      </template>
      <div class="actions created-actions">
        <button class="btn" type="button" @click="openGroup">{{ $t('newGroup.open') }}</button>
      </div>
    </section>

    <form v-else class="narrow-form" novalidate @submit.prevent="create">
      <p class="lead">{{ $t('newGroup.lead') }}</p>
      <GroupFieldsV2 id-prefix="new-group" v-model:name="name" v-model:first="first" v-model:second="second"
        :error-field="invalid.field" :error="invalid.error" />
      <p v-if="formError" class="field-error" role="alert">{{ showText(formError) }}</p>
      <div class="actions">
        <button class="btn" type="submit" :disabled="creating">{{ creating ? $t('newGroup.creating') : $t('newGroup.create') }}</button>
      </div>
    </form>
  </main>
</template>

<script>
import ShareButton from '@/components/ShareButton.vue';
import GroupFieldsV2 from './GroupFieldsV2.vue';
import { createGroup, getInviteCode } from '@/services/api';
import { apiErrorMessage } from '@/services/apiError';
import { messageKey, showText } from '@/i18n';
import { clearMyGroupsCache, loadMyGroups, setActiveGroupId } from '@/services/activeGroup';
import { buildGroupInviteShareText } from '@/services/shareMessages';
import { buildNewGroup, fieldOfGroupError } from '@/services/v2Groups';

// Creating a group, for a signed-in player (POST /groups): its name and its
// two teams. The player becomes its admin. The page then shows the group's
// invite code with a share button, since inviting players is the next thing
// to do, and opens the group (a full load, as every page reads the active
// group once).
export default {
  name: 'NewGroupV2',
  components: { GroupFieldsV2, ShareButton },
  inject: {
    v2Context: { default: () => ({}) },
  },
  data() {
    return {
      name: '',
      first: '',
      second: '',
      invalid: { field: '', error: '' },
      formError: '',
      creating: false,
      created: null,
      inviteCode: '',
    };
  },
  computed: {
    shareText() {
      if (!this.inviteCode) return '';
      return buildGroupInviteShareText({
        inviteUrl: `${window.location.origin}/signup?invite=${this.inviteCode}`,
        groupInviteCode: this.inviteCode,
      });
    },
  },
  watch: {
    '$i18n.locale': {
      handler() {
        this.v2Context.pageTitle = this.$t('newGroup.title');
      },
      immediate: true,
    },
  },
  async created() {
    this.v2Context.hide = true;
    this.v2Context.backTo = '/profile';
    const groups = await loadMyGroups().catch(() => null);
    if (groups && groups.length === 0) this.v2Context.backTo = '/welcome';
  },
  beforeUnmount() {
    this.v2Context.hide = false;
    this.v2Context.pageTitle = '';
    this.v2Context.backTo = '';
  },
  methods: {
    showText,
    async create() {
      if (this.creating) return;
      this.formError = '';
      const built = buildNewGroup({ name: this.name, first: this.first, second: this.second });
      if (built.error) {
        this.invalid = built;
        return;
      }
      this.invalid = { field: '', error: '' };
      this.creating = true;
      try {
        this.created = await createGroup(built.group.name, built.group.teams);
        setActiveGroupId(this.created.id);
        clearMyGroupsCache();
      } catch (error) {
        const message = apiErrorMessage(error, messageKey('newGroup.failed'));
        const field = fieldOfGroupError(error?.response?.data?.code);
        if (field) this.invalid = { field, error: message };
        else this.formError = message;
        return;
      } finally {
        this.creating = false;
      }
      try {
        const { invite_code: code } = await getInviteCode(this.created.id);
        this.inviteCode = code || '';
      } catch {
        // The code is also in the group's settings.
      }
    },
    openGroup() {
      window.location.assign('/');
    },
  },
};
</script>

<style scoped>
.narrow-form,
.created {
  max-width: 420px;
}

.lead {
  color: var(--v2-text-muted);
  margin: 0 0 20px;
}

.created-title {
  font-family: var(--v2-font-display);
  font-weight: 800;
  font-size: 36px;
  line-height: 0.95;
  text-transform: uppercase;
  margin: 0 0 8px;
}

.invite-code {
  font-family: var(--v2-font-label);
  font-size: 28px;
  letter-spacing: 0.16em;
  margin: 0 0 16px;
}

.created-actions {
  margin-top: 12px;
}
</style>
