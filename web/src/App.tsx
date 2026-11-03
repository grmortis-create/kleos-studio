import { lazy, Suspense, type ReactNode } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { useQuery } from '@tanstack/react-query'
import { api } from '@/lib/api'
import { Shell } from '@/components/layout/Shell'
import { Skeleton } from '@/components/ui'

const Dashboard = lazy(() => import('@/pages/Dashboard'))
const Attention = lazy(() => import('@/pages/Attention'))
const Sponsors = lazy(() => import('@/pages/Sponsors'))
const Creators = lazy(() => import('@/pages/Creators'))
const CreatorPage = lazy(() => import('@/pages/creator/CreatorPage'))
const VideoOptimizer = lazy(() => import('@/pages/VideoOptimizer'))
const Radar = lazy(() => import('@/pages/Radar'))
const Leads = lazy(() => import('@/pages/Leads'))
const AIHub = lazy(() => import('@/pages/AIHub'))
const Arena = lazy(() => import('@/pages/Arena'))
const CreativeLab = lazy(() => import('@/pages/CreativeLab'))
const Clips = lazy(() => import('@/pages/Clips'))
const ClipEditor = lazy(() => import('@/pages/ClipEditor'))
const Methodology = lazy(() => import('@/pages/Methodology'))
const SettingsPage = lazy(() => import('@/pages/Settings'))
const Login = lazy(() => import('@/pages/Login'))
const NotFound = lazy(() => import('@/pages/NotFound'))

function PageFallback() {
  return (
    <div className="space-y-4">
      <Skeleton className="h-9 w-72" />
      <Skeleton className="h-4 w-96" />
      <div className="grid grid-cols-4 gap-4 pt-4">
        {Array.from({ length: 4 }).map((_, i) => (
          <Skeleton key={i} className="h-28" />
        ))}
      </div>
      <Skeleton className="h-80" />
    </div>
  )
}

/** Sends signed-out users to /login when the studio has team accounts. */
function AuthGate({ children }: { children: ReactNode }) {
  const me = useQuery({ queryKey: ['me'], queryFn: api.me, staleTime: 60_000 })
  if (me.isLoading) return null
  if (me.data && (me.data.mode === 'team' || me.data.mode === 'setup') && !me.data.authenticated) return <Navigate to="/login" replace />
  return <>{children}</>
}

const page = (el: ReactNode) => <Suspense fallback={<PageFallback />}>{el}</Suspense>

export default function App() {
  return (
    <BrowserRouter>
      <Routes>
        <Route path="/login" element={<Suspense fallback={null}><Login /></Suspense>} />
        <Route
          element={
            <AuthGate>
              <Shell />
            </AuthGate>
          }
        >
          <Route index element={page(<Dashboard />)} />
          <Route path="attention" element={page(<Attention />)} />
          <Route path="sponsors" element={page(<Sponsors />)} />
          <Route path="creators" element={page(<Creators />)} />
          <Route path="creators/:id" element={page(<CreatorPage />)} />
          <Route path="videos/:id" element={page(<VideoOptimizer />)} />
          <Route path="radar" element={page(<Radar />)} />
          <Route path="leads" element={page(<Leads />)} />
          <Route path="ai" element={page(<AIHub />)} />
          <Route path="arena" element={page(<Arena />)} />
          <Route path="creative" element={page(<CreativeLab />)} />
          <Route path="clips" element={page(<Clips />)} />
          <Route path="clips/:clipId/edit" element={page(<ClipEditor />)} />
          <Route path="methodology" element={page(<Methodology />)} />
          <Route path="settings" element={page(<SettingsPage />)} />
          <Route path="*" element={page(<NotFound />)} />
        </Route>
      </Routes>
    </BrowserRouter>
  )
}
