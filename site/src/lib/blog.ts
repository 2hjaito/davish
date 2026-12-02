// The blog's posts (ADR 0036): daeviz/blog-davish, fetched into .blog/ at
// build. A post is posts/<slug>/<en|vi>.md; the two languages of one post
// share its slug.
import { getCollection, type CollectionEntry } from 'astro:content'

/** The languages a post can be written in; the others read the English blog. */
export type BlogLang = 'en' | 'vi'

export type Post = CollectionEntry<'blog'> & { slug: string; lang: BlogLang }

/** Every post in lang (all languages when left out), newest first. Drafts show only in `astro dev`. */
export async function posts(lang?: BlogLang): Promise<Post[]> {
  const all = await getCollection('blog', (p) => import.meta.env.DEV || !p.data.draft)
  return all
    .map((p) => {
      const [slug = '', l] = p.id.split('/')
      return Object.assign(p, { slug, lang: (l === 'vi' ? 'vi' : 'en') as BlogLang })
    })
    .filter((p) => !lang || p.lang === lang)
    .sort((a, b) => b.data.date.getTime() - a.data.date.getTime())
}

/** The blog's page in lang, or one post's when slug is given. */
export function blogPath(lang: BlogLang, slug?: string): string {
  return `${lang === 'en' ? '' : `/${lang}`}/blog/${slug ? `${slug}/` : ''}`
}

/** Where a nav link to the blog goes from a page in locale: its own blog, or the English one. */
export function blogFor(locale: string): string {
  return blogPath(locale === 'vi' ? 'vi' : 'en')
}
