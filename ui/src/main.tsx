import { FormEvent, StrictMode, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import ReactMarkdown from 'react-markdown'
import rehypeHighlight from 'rehype-highlight'
import rehypeKatex from 'rehype-katex'
import remarkGfm from 'remark-gfm'
import remarkMath from 'remark-math'
import 'katex/dist/katex.min.css'
import './styles.css'

type Identity = {
  subject: string
  name: string
  email: string
  csrfToken: string
}

type Post = {
  id: string
  contents: string
  author: string
  category: string
  created_at: string
  updated_at: string
}

type APIError = {
  code?: string
  message?: string
}

type Theme = 'light' | 'dark'

const POSTS_PER_PAGE = 5

function initialTheme(): Theme {
  const storedTheme = localStorage.getItem('blog-theme')
  if (storedTheme === 'light' || storedTheme === 'dark') return storedTheme
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

async function request<T>(url: string, options: RequestInit = {}): Promise<T> {
  const response = await fetch(url, { credentials: 'include', ...options })
  const body = await response.json().catch(() => ({}))
  if (!response.ok) {
    const error = body as APIError
    throw new Error(error.message || error.code || `Request failed (${response.status})`)
  }
  return body as T
}

function App() {
  const [identity, setIdentity] = useState<Identity | null>(null)
  const [posts, setPosts] = useState<Post[]>([])
  const [contents, setContents] = useState('')
  const [category, setCategory] = useState('')
  const [categories, setCategories] = useState<string[]>([])
  const [status, setStatus] = useState('')
  const [loading, setLoading] = useState(true)
  const [page, setPage] = useState(0)
  const [hasNextPage, setHasNextPage] = useState(false)
  const [editContents, setEditContents] = useState('')
  const [editCategory, setEditCategory] = useState('')
  const [savingEdit, setSavingEdit] = useState(false)
  const [theme, setTheme] = useState<Theme>(initialTheme)
  const pathname = window.location.pathname
  const editMatch = pathname.match(/^\/edit\/([^/]+)$/)
  const editPostId = editMatch?.[1] || null
  const isHomePage = pathname === '/'
  const isNewPostPage = pathname === '/new'
  const isEditPostPage = editPostId !== null
  const isBlogPage = pathname === '/blog'
  const author = identity?.name.trim() || identity?.email.trim() || identity?.subject || ''
  const selectedCategory = new URLSearchParams(window.location.search).get('category') || ''

  async function loadSession() {
    try {
      setIdentity(await request<Identity>('/auth/me'))
    } catch {
      setIdentity(null)
    }
  }

  async function loadPosts(nextPage = 0) {
    setLoading(true)
    setStatus('')
    try {
      const offset = nextPage * POSTS_PER_PAGE
      const categoryQuery = selectedCategory ? `&category=${encodeURIComponent(selectedCategory)}` : ''
      const response = await request<{ Posts: Post[] }>(
        `/api/posts?limit=${POSTS_PER_PAGE + 1}&offset=${offset}${categoryQuery}`,
      )
      const loadedPosts = response.Posts || []
      setPosts(loadedPosts.slice(0, POSTS_PER_PAGE))
      setHasNextPage(loadedPosts.length > POSTS_PER_PAGE)
      setPage(nextPage)
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'Could not load posts')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('blog-theme', theme)
  }, [theme])

  async function loadPostForEditing() {
    if (!editPostId) return
    setLoading(true)
    setStatus('')
    try {
      const post = await request<Post>(`/api/posts/${editPostId}`)
      setEditContents(post.contents)
      setEditCategory(post.category)
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'Could not load post')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadSession()
    void loadCategories()
    if (editPostId) {
      void loadPostForEditing()
    } else {
      void loadPosts()
    }
  }, [])

  async function createPost(event: FormEvent) {
    event.preventDefault()
    if (!identity) return
    const normalizedCategory = categoryToSlug(category)
    if (!normalizedCategory) {
      setStatus('Category is required')
      return
    }
    setStatus('Saving...')
    try {
      await request<Post>('/api/posts', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': identity.csrfToken,
        },
        body: JSON.stringify({ contents, author, category: normalizedCategory }),
      })
      setContents('')
      setCategory('')
      window.location.assign('/blog')
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'Could not create post')
    }
  }

  async function saveEdit(event: FormEvent) {
    event.preventDefault()
    if (!identity || !editPostId || savingEdit) return
    const normalizedCategory = categoryToSlug(editCategory)
    if (!normalizedCategory) {
      setStatus('Category is required')
      return
    }
    setSavingEdit(true)
    setStatus('Saving...')
    try {
      await request<Post>(`/api/posts/${editPostId}`, {
        method: 'PATCH',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': identity.csrfToken,
        },
        body: JSON.stringify({ contents: editContents, author, category: normalizedCategory }),
      })
      window.location.assign('/blog')
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'Could not update post')
    } finally {
      setSavingEdit(false)
    }
  }

  async function deletePost(id: string) {
    if (!identity) return
    setStatus('Deleting...')
    try {
      await request<void>(`/api/posts/${id}`, {
        method: 'DELETE',
        headers: { 'X-CSRF-Token': identity.csrfToken },
      })
      setPosts((currentPosts) => currentPosts.filter((post) => post.id !== id))
      if (posts.length === 1 && page > 0) await loadPosts(page - 1)
      setStatus('')
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'Could not delete post')
    }
  }

  async function logout() {
    if (!identity) return
    const csrfToken = identity.csrfToken
    setIdentity(null)
    setStatus('Signing out...')
    let destination = '/'
    try {
      const response = await request<{ logoutUrl?: string }>('/auth/logout', {
        method: 'POST',
        headers: { 'X-CSRF-Token': csrfToken },
      })
      destination = response.logoutUrl || '/'
    } catch {
      destination = '/'
    }
    window.location.assign(destination)
  }

  function categoryToSlug(value: string): string {
    return value
      .trim()
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
  }

  async function loadCategories() {
    try {
      const response = await request<{ Categories: string[] }>('/api/categories')
      setCategories(response.Categories || [])
    } catch {
      setCategories([])
    }
  }

  return (
    <main className="shell">
      <header className="topbar">
        <a className="brand" href="/">Field Notes</a>
        <nav className="site-nav" aria-label="Main navigation">
          <a className={isBlogPage ? 'active' : ''} href="/blog">Blog</a>
          <label className="theme-switch">
            <span>Dark</span>
            <input
              type="checkbox"
              checked={theme === 'dark'}
              onChange={(event) => setTheme(event.target.checked ? 'dark' : 'light')}
            />
          </label>
          {identity ? (
            <>
              <span className="identity">{author}</span>
              <a className="primary" href="/new">New post</a>
              <button className="quiet" type="button" onClick={() => void logout()}>Sign out</button>
            </>
          ) : (
            <a className="primary" href="/auth/login">Sign in</a>
          )}
        </nav>
      </header>

      {isHomePage ? (
        <section className="home" aria-labelledby="home-title">
          <p className="eyebrow">Personal journal and project log</p>
          <h1 id="home-title">Field notes from a life spent making things.</h1>
          <div className="intro">
            <p>
              Practical notes, project updates, and ideas from the workbench. A home for
              the things I want to remember, refine, and share.
            </p>
            <a className="primary" href="/blog">Read the blog</a>
          </div>
          {!!categories.length && (
            <nav className="category-picker" aria-label="Browse categories">
              {categories.map((value) => (
                <a key={value} className="category-link" href={`/blog?category=${encodeURIComponent(value)}`}>
                  {value}
                </a>
              ))}
            </nav>
          )}
        </section>
      ) : isNewPostPage ? (
        identity ? (
          <section className="composer" aria-labelledby="composer-title">
            <p className="eyebrow">Publishing as {author}</p>
            <h1 id="composer-title">Write a post</h1>
            <form onSubmit={createPost}>
              <label>
                Contents
                <textarea value={contents} onChange={(event) => setContents(event.target.value)} required />
              </label>
              <label>
                Category
                <input
                  list="category-options"
                  value={category}
                  onChange={(event) => setCategory(event.target.value)}
                  placeholder="philosophy"
                  required
                />
              </label>
              <datalist id="category-options">
                {categories.map((value) => <option key={value} value={value} />)}
              </datalist>
              <button className="primary" type="submit">Publish</button>
            </form>
          </section>
        ) : (
          <p className="empty-state">Sign in to create a post.</p>
        )
      ) : isEditPostPage ? (
        loading ? (
          <p className="empty-state">Loading post...</p>
        ) : identity ? (
          <section className="composer" aria-labelledby="edit-title">
            <p className="eyebrow">Editing as {author}</p>
            <h1 id="edit-title">Edit post</h1>
            <form onSubmit={saveEdit}>
              <label>
                Category
                <input
                  list="category-options"
                  value={editCategory}
                  onChange={(event) => setEditCategory(event.target.value)}
                  disabled={savingEdit}
                  required
                />
              </label>
              <datalist id="category-options">
                {categories.map((value) => <option key={value} value={value} />)}
              </datalist>
              <label>
                Contents
                <textarea
                  value={editContents}
                  onChange={(event) => setEditContents(event.target.value)}
                  disabled={savingEdit}
                  required
                />
              </label>
              <div className="composer-actions">
                <button className="primary" type="submit" disabled={savingEdit}>
                  {savingEdit ? 'Saving...' : 'Save'}
                </button>
                <a className="quiet" href="/blog">Cancel</a>
              </div>
            </form>
          </section>
        ) : (
          <p className="empty-state">Sign in to edit posts.</p>
        )
      ) : (
        <>
          <div className="page-heading">
            <p className="eyebrow">{selectedCategory ? `Category: ${selectedCategory}` : 'The journal'}</p>
            <h1>{selectedCategory ? selectedCategory : 'Recent posts'}</h1>
            {selectedCategory && <a className="quiet category-clear" href="/blog">All categories</a>}
          </div>
          {loading ? (
            <p className="status" role="status">Loading...</p>
          ) : (
            <section className="feed" aria-label="Blog posts">
              {posts.map((post) => (
                <article key={post.id}>
                  <div className="post-meta">
                    <span>{post.author.trim() || 'Unknown author'}</span>
                    <time>{new Date(post.created_at).toLocaleDateString()}</time>
                    <a className="category-link" href={`/blog?category=${encodeURIComponent(post.category)}`}>{post.category}</a>
                  </div>
                  <div className="post-content">
                    <ReactMarkdown
                      remarkPlugins={[remarkGfm, remarkMath]}
                      rehypePlugins={[rehypeKatex, [rehypeHighlight, { detect: true }]]}
                    >
                      {post.contents}
                    </ReactMarkdown>
                  </div>
                  {identity && (
                    <div className="post-actions">
                      <a className="quiet" href={`/edit/${post.id}`}>Edit</a>
                      <button className="danger" type="button" onClick={() => void deletePost(post.id)}>Delete</button>
                    </div>
                  )}
                </article>
              ))}
              {!posts.length && !status && <p className="empty-state">No posts yet.</p>}
              {(page > 0 || hasNextPage) && (
                <nav className="pagination" aria-label="Post pages">
                  <button className="quiet" type="button" disabled={page === 0} onClick={() => void loadPosts(page - 1)}>
                    Newer
                  </button>
                  <span>Page {page + 1}</span>
                  <button className="quiet" type="button" disabled={!hasNextPage} onClick={() => void loadPosts(page + 1)}>
                    Older
                  </button>
                </nav>
              )}
            </section>
          )}
        </>
      )}

      {status && <p className="status" role="status">{status}</p>}
    </main>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
