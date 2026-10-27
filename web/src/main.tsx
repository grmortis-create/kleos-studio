import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { Toaster } from 'sonner'
import { TooltipProvider } from '@/components/ui'
import App from './App'
import './styles.css'

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 15_000,
      retry: (count, err: any) => (err?.status && err.status < 500 ? false : count < 2),
      refetchOnWindowFocus: false,
    },
  },
})

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <TooltipProvider>
        <App />
        <Toaster
          position="bottom-right"
          theme="system"
          toastOptions={{
            className: '!bg-surface-2 !border-line-strong !text-fg',
            descriptionClassName: '!text-fg-3',
          }}
        />
      </TooltipProvider>
    </QueryClientProvider>
  </StrictMode>,
)
