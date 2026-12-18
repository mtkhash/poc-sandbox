// @ts-check
import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import starlightVersions from 'starlight-versions';
import starlightLinksValidator from 'starlight-links-validator';
import starlightOpenAPI from 'starlight-openapi';

// starlight-openapi の置き場所の印。版のサイドバー（src/content/versions/v1.json）にも同じ印を書くので、固定にする
const v2Group = { label: 'Symbol(openapi-v2)', collapsed: false, items: [] };
const v1Group = { label: 'Symbol(openapi-v1)', collapsed: false, items: [] };

// https://astro.build/config
export default defineConfig({
	integrations: [
		starlight({
			title: 'SNS API ドキュメント',
			defaultLocale: 'root',
			locales: { root: { label: '日本語', lang: 'ja' } },
			plugins: [
				starlightLinksValidator(),
				starlightVersions({
					versions: [
						{
							slug: 'v1',
							label: 'v1（非推奨）',
						},
					],
				}),
				starlightOpenAPI([
					{
						base: 'api',
						label: 'API リファレンス（v2）',
						schema: '../../products/sns/api/oapi/v2.yaml',
						sidebar: { group: v2Group },
					},
					{
						base: 'v1/api',
						label: 'API リファレンス（v1・非推奨）',
						schema: '../../products/sns/api/oapi/v1.yaml',
						sidebar: { group: v1Group },
					},
				]),
			],
			sidebar: [
				{ label: '手引き', items: ['index', 'rate-limit', 'errors'] },
				v2Group,
			],
		}),
	],
});
