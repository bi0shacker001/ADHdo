<template>
	<div>
		<select
			class="select"
			:aria-label="$t('task.plan.effort')"
			:aria-describedby="hintId"
			:value="modelValue ?? ''"
			:disabled="disabled"
			@change="onChange"
		>
			<option value="">
				{{ $t('task.plan.unset') }}
			</option>
			<option
				v-for="points in 20"
				:key="points"
				:value="points"
			>
				{{ points }}
			</option>
		</select>
		<p :id="hintId" class="help">{{ $t('task.plan.effortScale') }}</p>
	</div>
</template>

<script setup lang="ts">
import {useId} from 'vue'

const hintId = useId()
defineProps<{modelValue?: number | null, disabled?: boolean}>()
const emit = defineEmits<{'update:modelValue': [effort: number | null]}>()

function onChange(event: Event) {
	const {value} = event.target as HTMLSelectElement
	emit('update:modelValue', value === '' ? null : Number(value))
}
</script>
