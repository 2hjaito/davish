// The blog's posts (ADR 0036): daeviz/blog-davish, fetched into .blog/ at
// build. A post is posts/<slug>/<lang>.md in any of the site's languages;
// the languages of one post share its slug. A post not written in a
// language is read in English there.
import { getCollection, type CollectionEntry } from "astro:content";

import { locales, type Locale } from "../i18n";

/** The languages a post can be written in: the site's. */
export type BlogLang = Locale;

export type Post = CollectionEntry<"blog"> & { slug: string; lang: BlogLang };

const order: string[] = locales.map((l) => l.id);
const langs = new Set(order);

/** Every post in every language, newest first. Drafts show only in `astro dev`. */
export async function posts(): Promise<Post[]> {
  const all = await getCollection(
    "blog",
    (p) => import.meta.env.DEV || !p.data.draft,
  );
  return all
    .map((p) => {
      const [slug = "", l = ""] = p.id.split("/");
      return Object.assign(p, {
        slug,
        lang: (langs.has(l) ? l : "en") as BlogLang,
      });
    })
    .sort((a, b) => b.data.date.getTime() - a.data.date.getTime());
}

/** The posts to list in lang: each post once, in lang when written in it, else in English. */
export function listIn(all: Post[], lang: BlogLang): Post[] {
  const slugs = [...new Set(all.map((p) => p.slug))];
  return slugs
    .map(
      (s) =>
        all.find((p) => p.slug === s && p.lang === lang) ??
        all.find((p) => p.slug === s && p.lang === "en"),
    )
    .filter((p): p is Post => !!p);
}

/** The pages of every post written in lang, with the post's other languages. */
export async function postPaths(lang: BlogLang) {
  const all = await posts();
  return all
    .filter((p) => p.lang === lang)
    .map((post) => ({
      params: { slug: post.slug },
      props: {
        post,
        others: all
          .filter((o) => o.slug === post.slug && o.lang !== lang)
          .sort((a, b) => order.indexOf(a.lang) - order.indexOf(b.lang)),
      },
    }));
}

/** The blog's page in lang, or one post's when slug is given. */
export function blogPath(lang: BlogLang, slug?: string): string {
  return `${lang === "en" ? "" : `/${lang}`}/blog/${slug ? `${slug}/` : ""}`;
}

/** Where a nav link to the blog goes from a page in locale. */
export function blogFor(locale: Locale): string {
  return blogPath(locale);
}
