<template>
	<section
		v-if="identity"
		class="content"
	>
		<h1>{{ t('taskSupport.title') }}</h1>
		<p>{{ t('taskSupport.description') }}</p>
		<TaskSupportForm
			:key="`${identity.type}:${identity.id}`"
			:identity="identity"
			:initial-profile="auth.settings.frontend_settings.task_support"
		/>
	</section>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import {useAuthStore} from '@/stores/auth'
import {useTitle} from '@/composables/useTitle'
import TaskSupportForm from './TaskSupportForm.vue'

const {t} = useI18n()
useTitle(() => t('taskSupport.title'))
const auth = useAuthStore()
const identity = computed(() => {
	const session = auth.session
	return session && auth.currentAccount && !auth.isLinkShareAuth
		? {id: session.id, type: session.type} : null
})
</script>
