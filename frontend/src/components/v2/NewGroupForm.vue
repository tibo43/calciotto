<template>
  <div class="new-group-form">
    <section v-if="created" class="created">
      <p class="lead">{{ $t('newGroup.createdLead') }}</p>
      <template v-if="inviteCode">
        <p class="invite-code">{{ inviteCode }}</p>
        <ShareButton class="btn btn-ghost btn-block" :text="shareText" :label="$t('invite.share')" />
      </template>
      <button class="btn btn-block created-open" type="button" @click="openGroup">{{ $t('newGroup.open') }}</button>
    </section>

    <form v-else novalidate @submit.prevent="create">
      <p class="lead">{{ $t('newGroup.lead') }}</p>
      <GroupFieldsV2 id-prefix="new-group" v-model:name="name" v-model:first="first" v-model:second="second"
        v-model:city="city" :error-field="invalid.field" :error="invalid.error" />
      <p v-if="formError" class="field-error" role="alert">{{ showText(formError) }}</p>
      <button class="btn btn-block" type="submit" :disabled="creating">{{ creating ? $t('newGroup.creating') : $t('newGroup.create') }}</button>
    </form>
  </div>
</template>

<script>
import ShareButton from '@/components/ShareButton.vue';
import GroupFieldsV2 from './GroupFieldsV2.vue';
import { createGroup, getInviteCode } from '@/services/api';
import { apiErrorMessage } from '@/services/apiError';
import { messageKey, showText } from '@/i18n';
import { clearMyGroupsCache, setActiveGroupId } from '@/services/activeGroup';
import { buildGroupInviteShareText } from '@/services/shareMessages';
import { buildNewGroup, fieldOfGroupError } from '@/services/v2Groups';

// Creating a group, for a signed-in player (POST /groups): its name, its
// city and its two teams. The player becomes its admin. It then shows the group's invite
// code with a share button, since inviting players is the next thing to do,
// and opens the group (a full load, as every page reads the active group
// once). Shown in GroupDialogV2's pop-up, which `created` retitles.
export default {
  name: 'NewGroupForm',
  components: { GroupFieldsV2, ShareButton },
  emits: ['created'],
  data() {
    return {
      name: '',
      first: '',
      second: '',
      city: null,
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
  methods: {
    showText,
    async create() {
      if (this.creating) return;
      this.formError = '';
      const built = buildNewGroup({ name: this.name, first: this.first, second: this.second, city: this.city });
      if (built.error) {
        this.invalid = built;
        return;
      }
      this.invalid = { field: '', error: '' };
      this.creating = true;
      try {
        this.created = await createGroup(built.group.name, built.group.teams, built.group.city);
        setActiveGroupId(this.created.id);
        clearMyGroupsCache();
        this.$emit('created');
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
.lead {
  color: var(--v2-text-muted);
  margin: 0 0 20px;
}

.invite-code {
  font-family: var(--v2-font-label);
  font-size: 28px;
  letter-spacing: 0.16em;
  margin: 0 0 16px;
}

.created .btn + .btn {
  margin-top: 8px;
}
</style>
