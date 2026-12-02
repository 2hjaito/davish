// The blog's posts live in their own repo, daeviz/blog-davish (ADR 0036):
// content only, CC BY 4.0, no CLA, so anyone can write one without
// contributing to the app. The site renders them under /blog/.
//
// On CI the posts are cloned into .blog/ before the build, unless .blog/
// is there already (the blog repo's own check puts its checkout there).
// Locally nothing is fetched: the blog is empty unless .blog/ holds the
// posts, e.g. `ln -s ../../../daeviz/blog-davish .blog` from site/.
import { execFileSync } from 'node:child_process'
import { existsSync, mkdirSync } from 'node:fs'

const dir = '.blog'
const repo = process.env.BLOG_REPO ?? 'https://github.com/daeviz/blog-davish.git'

if (!existsSync(dir) && process.env.CI) {
  execFileSync('git', ['clone', '--depth', '1', repo, dir], { stdio: 'inherit' })
}
// The collection reads .blog/posts; an empty one is a blog with no posts.
mkdirSync(`${dir}/posts`, { recursive: true })
