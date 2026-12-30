import {getFullBaseUrl} from './helpers/getFullBaseUrl'

declare let self: ServiceWorkerGlobalScope & {
	__precacheManifest?: Parameters<typeof precacheAndRoute>[0],
}
declare const workbox: {
	core: typeof import('workbox-core'),
	routing: typeof import('workbox-routing'),
	strategies: typeof import('workbox-strategies'),
	precaching: typeof import('workbox-precaching'),
	setConfig(options: {modulePathPrefix: string}): void,
}
declare const __WORKBOX_VERSION__: string

const fullBaseUrl = getFullBaseUrl()
const workboxVersion = __WORKBOX_VERSION__

importScripts(`${fullBaseUrl}workbox-${workboxVersion}/workbox-sw.js`)
workbox.setConfig({
	modulePathPrefix: `${fullBaseUrl}workbox-${workboxVersion}`,
})

import { precacheAndRoute } from 'workbox-precaching'
import {isApiUrl, isStaticAssetUrl} from './helpers/swRoutes'

// API requests (v1/v2, any origin) always hit the network and are never cached.
// Registered first so no other route can match them.
for (const method of ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE'] as const) {
	workbox.routing.registerRoute(
		({url}: {url: URL}) => isApiUrl(url),
		new workbox.strategies.NetworkOnly({
			fetchOptions: {
				cache: 'no-store',
			},
		}),
		method,
	)
}

precacheAndRoute(self.__WB_MANIFEST)

// Optional runtime cache for known same-origin static assets only
const staticCacheName = `adhdo-static-${self.registration.scope}`
workbox.routing.registerRoute(
	({url}: {url: URL}) => isStaticAssetUrl(url, self.location.origin, fullBaseUrl, `workbox-${workboxVersion}`),
	new workbox.strategies.StaleWhileRevalidate({cacheName: staticCacheName}),
)

// Remove only the old default Workbox runtime cache (it may hold API responses)
self.addEventListener('activate', (event) => {
	event.waitUntil(caches.delete(workbox.core.cacheNames.runtime))
})

// This code listens for the user's confirmation to update the app.
self.addEventListener('message', (e) => {
	if (!e.data) {
		return
	}

	switch (e.data) {
		case 'skipWaiting':
			self.skipWaiting()
			break
		default:
			// NOOP
			break
	}
})

// Notification action
self.addEventListener('notificationclick', function (event) {
	const taskId = event.notification.data.taskId
	event.notification.close()

	switch (event.action) {
		case 'show-task':
			self.clients.openWindow(`${fullBaseUrl}tasks/${taskId}`)
			break
	}
})

workbox.core.clientsClaim()
// The precaching code provided by Workbox.
self.__precacheManifest = [...(self.__precacheManifest ?? [])]
workbox.precaching.precacheAndRoute(self.__precacheManifest, {})

