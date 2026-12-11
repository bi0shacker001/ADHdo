<template>
	<div
		v-if="others.length && !isMine"
		class="take-over mbs-2"
	>
		<XButton
			v-if="!open"
			variant="tertiary"
			@click="open = true"
		>
			{{ $t('task.takeOver.open') }}
		</XButton>
		<div v-else>
			<label
				:for="noteId"
				class="label"
			>{{ $t('task.takeOver.note') }}</label>
			<textarea
				:id="noteId"
				v-model="note"
				class="textarea mbe-2"
				:placeholder="$t('task.takeOver.notePlaceholder')"
				maxlength="2000"
			/>
			<p class="help mbe-2">
				{{ $t('task.takeOver.hint', {people: names}) }}
			</p>
			<p
				v-if="failed"
				class="help is-danger mbe-2"
				role="alert"
			>
				{{ $t('task.takeOver.failed') }}
			</p>
			<XButton
				:loading="pending"
				:disabled="pending"
				@click="takeOver"
			>
				{{ $t('task.takeOver.confirm') }}
			</XButton>
			<XButton
				variant="tertiary"
				:disabled="pending"
				@click="cancel"
			>
				{{ $t('misc.cancel') }}
			</XButton>
		</div>
	</div>
</template>

<script setup lang="ts">
import {computed, ref, useId} from 'vue'
import type {User} from '@/client/generated'
import {useAddTaskAssigneeMutation, useRemoveTaskAssigneeMutation} from '@/client/queries/taskMutations'
import {useCreateCommentMutation} from '@/client/queries/comments'
import {getDisplayName} from '@/helpers/user'
import {useAuthStore} from '@/stores/auth'

const props = defineProps<{
	taskId: number
	assignees: User[]
}>()

const emit = defineEmits<{
	takenOver: [assignees: User[]]
}>()

const authStore = useAuthStore()
const addAssignee = useAddTaskAssigneeMutation()
const removeAssignee = useRemoveTaskAssigneeMutation()
const createComment = useCreateCommentMutation()

const noteId = useId()
const open = ref(false)
const note = ref('')
const failed = ref(false)

const me = computed(() => authStore.authUser ? authStore.info : null)
const isMine = computed(() => !me.value?.id || props.assignees.some(person => person.id === me.value?.id))
const others = computed(() => props.assignees.filter(person => person.id !== me.value?.id))
const names = computed(() => others.value.map(person => getDisplayName(person)).join(', '))
const pending = computed(() => addAssignee.isPending.value || removeAssignee.isPending.value || createComment.isPending.value)

// Comments are stored as HTML, so the note is escaped and kept as one paragraph per line.
function noteAsComment(text: string): string {
	const escape = (line: string) => line
		.replaceAll('&', '&amp;')
		.replaceAll('<', '&lt;')
		.replaceAll('>', '&gt;')
		.replaceAll('"', '&quot;')
	return text.split(/\r?\n/).map(line => `<p>${escape(line)}</p>`).join('')
}

function cancel() {
	open.value = false
	note.value = ''
	failed.value = false
}

// Taking over adds you first, so the task is never left with nobody if a later step fails.
// The note goes on the task as a comment, so the people who had it can see why.
async function takeOver() {
	const self = me.value
	if (!self?.id) return
	failed.value = false
	try {
		const user = {...self, id: self.id} as User & {id: number}
		await addAssignee.mutateAsync({taskId: props.taskId, user})
		for (const person of others.value) {
			if (person.id) {
				await removeAssignee.mutateAsync({taskId: props.taskId, user: {...person, id: person.id}})
			}
		}
		const text = note.value.trim()
		if (text) {
			await createComment.mutateAsync({taskId: props.taskId, comment: noteAsComment(text)})
		}
		emit('takenOver', [user])
		cancel()
	} catch {
		failed.value = true
	}
}
</script>
