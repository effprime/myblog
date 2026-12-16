import { FormEvent, StrictMode, useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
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
  created_at: string
  updated_at: string
}

type APIError = {
  code?: string
  message?: string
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
  const [author, setAuthor] = useState('')
  const [status, setStatus] = useState('')
  const [loading, setLoading] = useState(true)
  const isNewPostPage = window.location.pathname === '/new'

  async function loadSession() {
    try {
      setIdentity(await request<Identity>('/auth/me'))
    } catch {
      setIdentity(null)
    }
  }

  async function loadPosts() {
    try {
      const response = await request<{ Posts: Post[] }>('/api/posts')
      setPosts(response.Posts || [])
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'Could not load posts')
    }
  }

  useEffect(() => {
    void Promise.all([loadSession(), loadPosts()]).finally(() => setLoading(false))
  }, [])

  async function createPost(event: FormEvent) {
    event.preventDefault()
    if (!identity) return
    setStatus('Saving...')
    try {
      await request<Post>('/api/posts', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'X-CSRF-Token': identity.csrfToken,
        },
        body: JSON.stringify({ contents, author }),
      })
      setContents('')
      setAuthor('')
      window.location.assign('/')
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'Could not create post')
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
      await loadPosts()
      setStatus('Post deleted')
    } catch (error) {
      setStatus(error instanceof Error ? error.message : 'Could not delete post')
    }
  }

  async function logout() {
    if (!identity) return
    await fetch('/auth/logout', {
      method: 'POST',
      credentials: 'include',
      headers: { 'X-CSRF-Token': identity.csrfToken },
      redirect: 'follow',
    })
    window.location.assign('/')
  }

  return (
    <main className="shell">
      <header className="topbar">
        <div>
          <p className="eyebrow">The journal</p>
          <h1>{isNewPostPage ? 'New post' : 'Recent posts'}</h1>
        </div>
        {identity ? (
          <div className="account">
            <span>{identity.name || identity.email || identity.subject}</span>
            {isNewPostPage ? (
              <a className="quiet" href="/">All posts</a>
            ) : (
              <a className="primary" href="/new">New post</a>
            )}
            <button className="quiet" type="button" onClick={() => void logout()}>Sign out</button>
          </div>
        ) : (
          <a className="primary" href="/auth/login">Sign in</a>
        )}
      </header>

      {loading ? (
        <p className="status" role="status">Loading...</p>
      ) : isNewPostPage ? (
        identity ? (
          <section className="composer" aria-labelledby="composer-title">
            <h2 id="composer-title">Write a post</h2>
            <form onSubmit={createPost}>
              <label>
                Author
                <input value={author} onChange={(event) => setAuthor(event.target.value)} required />
              </label>
              <label>
                Contents
                <textarea value={contents} onChange={(event) => setContents(event.target.value)} required />
              </label>
              <button className="primary" type="submit">Publish</button>
            </form>
          </section>
        ) : (
          <p className="empty-state">Sign in to create a post.</p>
        )
      ) : (
        <section className="feed" aria-label="Blog posts">
          {posts.map((post) => (
            <article key={post.id}>
              <div className="post-meta">
                <span>{post.author.trim() || 'Unknown author'}</span>
                <time>{new Date(post.created_at).toLocaleDateString()}</time>
              </div>
              <p>{post.contents}</p>
              {identity && (
                <button className="danger" type="button" onClick={() => void deletePost(post.id)}>Delete</button>
              )}
            </article>
          ))}
          {!posts.length && !status && <p className="empty-state">No posts yet.</p>}
        </section>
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
