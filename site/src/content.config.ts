import { defineCollection } from 'astro:content'
import { glob } from 'astro/loaders'
import { z } from 'astro/zod'
import { docsLoader, i18nLoader } from '@astrojs/starlight/loaders'
import { docsSchema, i18nSchema } from '@astrojs/starlight/schema'

// Blog posts from daeviz/blog-davish, fetched into .blog/ by
// scripts/blog.mjs (ADR 0036): posts/<slug>/<lang>.md in any of the site's
// languages, images beside them.
const blog = defineCollection({
  loader: glob({ base: './.blog/posts', pattern: '*/{en,vi,zh,ko,fr}.md' }),
  schema: ({ image }) =>
    z.object({
      title: z.string().min(1).max(120),
      description: z.string().min(1).max(300),
      date: z.coerce.date(),
      author: z.string().min(1),
      /** Merged but not published yet. */
      draft: z.boolean().default(false),
      cover: image().optional(),
      coverAlt: z.string().optional(),
    }),
})

export const collections = {
  docs: defineCollection({ loader: docsLoader(), schema: docsSchema() }),
  i18n: defineCollection({ loader: i18nLoader(), schema: i18nSchema() }),
  blog,
}
