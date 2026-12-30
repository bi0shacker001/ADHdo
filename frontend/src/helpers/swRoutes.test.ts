import {describe, it, expect} from 'vitest'
import {isApiUrl, isStaticAssetUrl} from './swRoutes'

const origin = 'https://app.example'
const wb = 'workbox-v7.0.0'
const isStatic = (u: string, base: string) => isStaticAssetUrl(new URL(u), origin, base, wb)

describe('isApiUrl', () => {
	it.each([
		['https://app.example/api/v1/tasks', true],
		['https://app.example/api/v2/tasks/1', true],
		['https://app.example/sub/api/v2/projects', true],
		['https://api.other.example/api/v2/info', true],
		['https://app.example/api/v2/avatar.png', true],
		['https://app.example/api/v1', true],
		['https://app.example/api/v3/x', false],
		['https://app.example/apiary/v1/x', false],
		['https://app.example/assets/app.js', false],
	])('%s -> %s', (u, expected) => {
		expect(isApiUrl(new URL(u))).toBe(expected)
	})
})

describe('isStaticAssetUrl', () => {
	it.each([
		['https://app.example/assets/index-abc.js', '/', true],
		['https://app.example/images/icons/favicon-32x32.png', '/', true],
		['https://app.example/workbox-v7.0.0/workbox-sw.js', '/', true],
		['https://app.example/favicon.ico', '/', true],
		['https://app.example/adhdo/assets/index.css', '/adhdo/', true],
		['https://app.example/adhdo/favicon.ico', '/adhdo/', true],
		['https://app.example/assets/index.js', '/adhdo/', false],
		['https://app.example/adhdo/api/v2/assets/x.png', '/adhdo/', false],
		['https://app.example/assets/api/v1/x.js', '/', false],
		['https://app.example/api/v2/assets/x.png', '/', false],
		['https://cdn.example/assets/index.js', '/', false],
		['https://app.example/assets/', '/', false],
		['https://app.example/other/file.js', '/', false],
		['https://app.example/robots.txt', '/', false],
		['https://app.example/workbox-v1.0.0/x.js', '/', false],
		['https://app.example/projects/1', '/', false],
		['https://app.example/assets/../secret.js', '/', false],
	])('%s (base %s) -> %s', (u, base, expected) => {
		expect(isStatic(u, base)).toBe(expected)
	})
})
