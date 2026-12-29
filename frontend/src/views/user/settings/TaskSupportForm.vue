<template>
	<form
		:aria-busy="isPending"
		@submit.prevent="save"
	>
		<p>{{ t('taskSupport.privacy') }}</p>
		<fieldset
			:disabled="isPending"
			class="mbs-4"
		>
			<legend class="label">
				{{ t('taskSupport.questions') }}
			</legend>
			<p>{{ t('taskSupport.optional') }}</p>
			<div
				v-for="question in questions"
				:key="question"
				class="field"
			>
				<label
					:for="`task-support-${question}`"
					class="label"
				>{{ t(`taskSupport.${question}`) }}</label>
				<div class="select">
					<select
						:id="`task-support-${question}`"
						v-model="draft[question]"
					>
						<option value="unanswered">
							{{ t('taskSupport.unanswered') }}
						</option>
						<option value="easier">
							{{ t('taskSupport.easier') }}
						</option>
						<option value="harder">
							{{ t('taskSupport.harder') }}
						</option>
					</select>
				</div>
			</div>
		</fieldset>
		<fieldset
			:disabled="isPending"
			class="mbs-4"
		>
			<legend class="label">
				{{ t('taskSupport.presentationHeading') }}
			</legend>
			<p>{{ t('taskSupport.presentationExplanation') }}</p>
			<p v-if="draft.starting === 'harder' || draft.organizing === 'harder'">
				{{ t('taskSupport.startingSuggestion') }}
			</p>
			<p v-if="draft.estimating === 'harder'">
				{{ t('taskSupport.estimatingSuggestion') }}
			</p>
			<div class="field">
				<label
					for="task-support-presentation"
					class="label"
				>{{ t('taskSupport.homePresentation') }}</label>
				<div class="select">
					<select
						id="task-support-presentation"
						v-model="draft.presentation"
					>
						<option value="next">
							{{ t('taskSupport.next') }}
						</option>
						<option value="checklist">
							{{ t('taskSupport.checklist') }}
						</option>
					</select>
				</div>
			</div>
			<label class="checkbox mbe-4">
				<input
					v-model="draft.show_effort"
					type="checkbox"
				>
				{{ t('taskSupport.showEffort') }}
			</label>
		</fieldset>
		<XButton
			type="submit"
			:disabled="isPending"
			:loading="isPending"
			class="mie-2"
		>
			{{ t('misc.save') }}
		</XButton>
		<XButton
			type="button"
			variant="secondary"
			:disabled="isPending || !hasSavedProfile"
			@click="reset"
		>
			{{ t('taskSupport.reset') }}
		</XButton>
		<p
			role="status"
			class="mbs-2"
		>
			{{ status }}
		</p>
	</form>
</template>

<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import XButton from '@/components/input/Button.vue'
import {useUpdateFrontendSettingsMutation, type AccountIdentity} from '@/client/queries/account'
import {normalizeTaskSupport, rebaseTaskSupportDraft, type TaskSupportProfile} from '@/helpers/taskSupport'

const props = defineProps<{
	identity: AccountIdentity
	initialProfile?: TaskSupportProfile | null
}>()

const {t} = useI18n()
const questions = ['starting', 'organizing', 'estimating'] as const
// The form is re-keyed on account change. For a refresh of the same
// account, retain locally edited choices and update untouched fields.
let baseline = normalizeTaskSupport(null)
const draft = ref({...baseline})
const hasSavedProfile = computed(() => props.initialProfile != null)
const status = ref('')
const {mutate, isPending} = useUpdateFrontendSettingsMutation()

watch(() => [props.initialProfile, isPending.value] as const, ([input, pending]) => {
	// The account mutation temporarily publishes optimistic settings and may
	// roll them back. Do not mistake either intermediate state for a refresh.
	if (pending) return
	const refreshed = normalizeTaskSupport(input)
	draft.value = rebaseTaskSupportDraft(baseline, draft.value, refreshed)
	baseline = refreshed
}, {immediate: true})

function adoptSavedProfile(profile: TaskSupportProfile) {
	baseline = profile
	draft.value = {...profile}
}

function save() {
	if (isPending.value) return
	status.value = ''
	const submitted = normalizeTaskSupport(draft.value)
	mutate({...props.identity, frontendSettings: {task_support: submitted}}, {
		onSuccess: () => {
			adoptSavedProfile(submitted)
			status.value = t('taskSupport.saved')
		},
	})
}

function reset() {
	if (isPending.value || !hasSavedProfile.value) return
	status.value = ''
	// JSON merge patch removes only this settings key (including answers).
	mutate({...props.identity, frontendSettings: {task_support: null}}, {
		onSuccess: () => {
			adoptSavedProfile(normalizeTaskSupport(null))
			status.value = t('taskSupport.cleared')
		},
	})
}
</script>
