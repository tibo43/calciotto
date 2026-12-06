<template>
  <DialogV2 :title="title" @close="$emit('close')">
    <NewGroupForm v-if="mode === 'create'" @created="created = true" />
    <JoinGroupForm v-else :invite="invite" />
  </DialogV2>
</template>

<script>
import DialogV2 from './DialogV2.vue';
import JoinGroupForm from './JoinGroupForm.vue';
import NewGroupForm from './NewGroupForm.vue';

// Creating a group or joining one, in a pop-up over the page that opened it
// (Profile, or the welcome page for a player in no group). Which one comes
// from the URL (?group=create|join, plus ?code=CODE), so /groups/new, /join
// and an invite link opened while signed in all open it (see the router).
export default {
  name: 'GroupDialogV2',
  components: { DialogV2, JoinGroupForm, NewGroupForm },
  props: {
    mode: { type: String, required: true },
    invite: { type: String, default: '' },
  },
  emits: ['close'],
  data() {
    return { created: false };
  },
  computed: {
    title() {
      if (this.mode !== 'create') return this.$t('join.title');
      return this.created ? this.$t('newGroup.createdTitle') : this.$t('newGroup.title');
    },
  },
};
</script>
